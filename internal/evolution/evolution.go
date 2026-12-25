// Package evolution tests successive Go optimizations against a fixed benchmark.
package evolution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Package     string
	Bench       string
	Goal        string
	Generations int
	Duration    time.Duration
	Agent       []string
	// Agents lists extra proposers that run in parallel with Agent each
	// generation. The best measured candidate wins.
	Agents [][]string
	Out    string
	// Budget caps estimated agent spend in US dollars. Zero means no cap.
	Budget float64
	// Price is the cost in US dollars per million tokens for agents that
	// report token counts but no dollar cost.
	Price float64
	// Fuzz names a Fuzz target (for example FuzzParse). When set, candidates
	// must survive a short fuzz run.
	Fuzz     string
	FuzzTime time.Duration
}

type Generation struct {
	Number   int       `json:"number"`
	Parent   int       `json:"parent"`
	Proposer int       `json:"proposer,omitempty"`
	Samples  []float64 `json:"samples,omitempty"`
	Median   float64   `json:"median"`
	Cost     float64   `json:"cost,omitempty"`
	Decision string    `json:"decision"`
	Reason   string    `json:"reason,omitempty"`
}

type Report struct {
	Base        string       `json:"base"`
	Package     string       `json:"package"`
	Bench       string       `json:"bench"`
	Unit        string       `json:"unit"`
	Out         string       `json:"out"`
	Best        int          `json:"best"`
	Spent       float64      `json:"spent"`
	Budget      float64      `json:"budget,omitempty"`
	StopReason  string       `json:"stop_reason,omitempty"`
	Generations []Generation `json:"generations"`
}

var goals = map[string]string{
	"latency": "ns/op",
	"bytes":   "B/op",
	"allocs":  "allocs/op",
	"binary":  "bytes",
}

func (c Config) Validate() error {
	if !token.IsIdentifier(c.Bench) || !strings.HasPrefix(c.Bench, "Benchmark") {
		return errors.New("--bench needs an exact Go benchmark name, e.g. BenchmarkDispatch")
	}
	if unit(c.Goal) == "" {
		return errors.New("--goal must be latency, bytes, allocs or binary")
	}
	if c.Duration <= 0 || c.Generations <= 0 {
		return errors.New("--duration and --generations must be positive")
	}
	if c.Budget < 0 || c.Price < 0 {
		return errors.New("--budget and --price must not be negative")
	}
	if c.Fuzz != "" && (!token.IsIdentifier(c.Fuzz) || !strings.HasPrefix(c.Fuzz, "Fuzz")) {
		return errors.New("--fuzz needs a Go fuzz target name, e.g. FuzzParse")
	}
	if len(c.Agent) == 0 || c.Agent[0] == "" {
		return errors.New("--agent needs a command")
	}
	for _, a := range c.Agents {
		if len(a) == 0 || a[0] == "" {
			return errors.New("--agents needs commands")
		}
	}
	return nil
}

func unit(goal string) string {
	if u, ok := goals[goal]; ok {
		return u
	}
	return ""
}

func outputDir(path string) (string, error) {
	if path != "" {
		dir, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		return dir, os.Mkdir(dir, 0700)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	root := filepath.Join(cache, "hyla", "evolve")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	return os.MkdirTemp(root, "run-")
}

func resolve(exe []string) ([]string, error) {
	path, err := exec.LookPath(exe[0])
	if err != nil {
		return nil, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(exe)
	out[0] = path
	return out, nil
}

// Run only reads the source checkout. Each round starts from the best patch
// against the same commit. A second clone tests exactly what a user can apply.
func Run(ctx context.Context, c Config, progress func(Generation, string)) (Report, error) {
	var r Report
	if err := c.Validate(); err != nil {
		return r, err
	}
	agent, err := resolve(c.Agent)
	if err != nil {
		return r, err
	}
	agents := [][]string{agent}
	for _, a := range c.Agents {
		resolved, err := resolve(a)
		if err != nil {
			return r, err
		}
		agents = append(agents, resolved)
	}
	ctx, cancel := context.WithTimeout(ctx, c.Duration)
	defer cancel()
	repo, pkg, base, err := source(ctx, c.Package)
	if err != nil {
		return r, err
	}
	dir, err := outputDir(c.Out)
	if err != nil {
		return r, err
	}
	r = Report{Base: base, Package: pkg, Bench: c.Bench, Unit: unit(c.Goal), Out: dir, Budget: c.Budget}
	var best []byte
	var rejected error
	var baseline map[string]string
	for n := 0; n <= c.Generations; n++ {
		if err := ctx.Err(); err != nil {
			r.StopReason = "duration"
			return r, err
		}
		if n > 0 && c.Budget > 0 && r.Spent >= c.Budget {
			r.StopReason = "budget"
			break
		}
		g := Generation{Number: n, Parent: r.Best}
		var patch []byte
		var roundErr error
		if n > 0 {
			parent := r.Generations[r.Best]
			prompt := fmt.Sprintf("Optimize %s in package ./%s. Improve the current median %g %s. Preserve behavior. Edit only non-test Go files directly in this package. Do not modify tests, benchmark measurement or build settings. Do not commit or push.", r.Bench, filepath.ToSlash(pkg), parent.Median, r.Unit)
			if n > 1 {
				prev := r.Generations[n-1]
				prompt += fmt.Sprintf(" Last experiment: %s (%g %s). Try a different optimization.", prev.Decision, prev.Median, r.Unit)
			}
			g.Proposer, g.Cost, patch, roundErr = runRound(ctx, repo, r, c, baseline, best, agents, prompt, &r.Spent)
		}
		if roundErr == nil {
			var outcomes map[string]string
			g.Samples, g.Median, outcomes, roundErr = measure(ctx, repo, r, c, patch, baseline)
			if n == 0 && roundErr == nil {
				baseline = outcomes
			}
		}
		switch {
		case roundErr != nil:
			g.Decision, g.Reason = "rejected", roundErr.Error()
			rejected = roundErr
		case n == 0:
			g.Decision = "baseline"
		case g.Median < r.Generations[r.Best].Median:
			if err := save(dir, "best.patch", patch); err != nil {
				return r, err
			}
			best, r.Best, g.Decision = patch, n, "improved"
		default:
			g.Decision = "unchanged"
		}
		r.Generations = append(r.Generations, g)
		if err := writeReport(dir, &r); err != nil {
			return r, err
		}
		if progress != nil {
			progress(g, r.Unit)
		}
		if err := ctx.Err(); err != nil {
			r.StopReason = "duration"
			return r, err
		}
		if n == 0 && roundErr != nil {
			return r, fmt.Errorf("baseline: %w", roundErr)
		}
	}
	if r.StopReason == "" {
		r.StopReason = "generations"
	}
	if c.Budget > 0 && r.Spent >= c.Budget {
		r.StopReason = "budget"
	}
	if err := writeReport(dir, &r); err != nil {
		return r, err
	}
	for _, candidate := range r.Generations[1:] {
		if candidate.Decision != "rejected" {
			return r, nil
		}
	}
	if len(r.Generations) == 1 && c.Budget > 0 && r.StopReason == "budget" {
		return r, nil
	}
	return r, fmt.Errorf("all candidates rejected: %w", rejected)
}

func writeReport(dir string, r *Report) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return save(dir, "report.json", data)
}

type proposeResult struct {
	proposer int
	patch    []byte
	cost     float64
	err      error
}

// runRound asks every proposer for a candidate, measures each one and returns
// the best. Cost is charged for every proposer that ran.
func runRound(ctx context.Context, repo string, r Report, c Config, baseline map[string]string, best []byte, agents [][]string, prompt string, spent *float64) (int, float64, []byte, error) {
	results := make([]proposeResult, len(agents))
	var wg sync.WaitGroup
	for i := range agents {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			patch, cost, err := propose(ctx, repo, r, best, agents[i], prompt, c.Price)
			results[i] = proposeResult{proposer: i, patch: patch, cost: cost, err: err}
		}(i)
	}
	wg.Wait()
	var totalCost float64
	for i := range results {
		totalCost += results[i].cost
	}
	*spent += totalCost
	chosen := -1
	var chosenMedian float64
	var firstErr error
	for i := range results {
		res := &results[i]
		if res.err != nil {
			if firstErr == nil {
				firstErr = res.err
			}
			continue
		}
		_, median, _, err := measure(ctx, repo, r, c, res.patch, baseline)
		if err != nil {
			res.err = err
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if chosen < 0 || median < chosenMedian {
			chosen, chosenMedian = i, median
		}
	}
	if chosen < 0 {
		return 0, totalCost, nil, firstErr
	}
	return results[chosen].proposer, totalCost, results[chosen].patch, nil
}

func save(dir, name string, data []byte) error {
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}
