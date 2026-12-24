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
	"time"
)

type Config struct {
	Package     string
	Bench       string
	Goal        string
	Generations int
	Duration    time.Duration
	Agent       []string
	Out         string
}

type Generation struct {
	Number   int       `json:"number"`
	Parent   int       `json:"parent"`
	Samples  []float64 `json:"samples,omitempty"`
	Median   float64   `json:"median"`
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
	Generations []Generation `json:"generations"`
}

func (c Config) Validate() error {
	if !token.IsIdentifier(c.Bench) || !strings.HasPrefix(c.Bench, "Benchmark") {
		return errors.New("--bench needs an exact Go benchmark name, e.g. BenchmarkDispatch")
	}
	if unit(c.Goal) == "" {
		return errors.New("--goal must be latency, bytes or allocs")
	}
	if c.Duration <= 0 || c.Generations <= 0 {
		return errors.New("--duration and --generations must be positive")
	}
	if len(c.Agent) == 0 || c.Agent[0] == "" {
		return errors.New("--agent needs a command")
	}
	return nil
}

func unit(goal string) string {
	switch goal {
	case "latency":
		return "ns/op"
	case "bytes":
		return "B/op"
	case "allocs":
		return "allocs/op"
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

// Run only reads the source checkout. Each round starts from the best patch
// against the same commit. A second clone tests exactly what a user can apply.
func Run(ctx context.Context, c Config, progress func(Generation, string)) (Report, error) {
	var r Report
	if err := c.Validate(); err != nil {
		return r, err
	}
	exe, err := exec.LookPath(c.Agent[0])
	if err != nil {
		return r, err
	}
	c.Agent = slices.Clone(c.Agent)
	c.Agent[0], err = filepath.Abs(exe)
	if err != nil {
		return r, err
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
	r = Report{Base: base, Package: pkg, Bench: c.Bench, Unit: unit(c.Goal), Out: dir}
	var best []byte
	var rejected error
	for n := 0; n <= c.Generations; n++ {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		g := Generation{Number: n, Parent: r.Best}
		patch := best
		var roundErr error
		if n > 0 {
			parent := r.Generations[r.Best]
			prompt := fmt.Sprintf("Optimize %s in package ./%s. Improve the current median %g %s. Preserve behavior. Edit only non-test Go files directly in this package. Do not modify tests, benchmark measurement or build settings. Do not commit or push.", r.Bench, filepath.ToSlash(pkg), parent.Median, r.Unit)
			if n > 1 {
				prev := r.Generations[n-1]
				prompt += fmt.Sprintf(" Last experiment: %s (%g %s). Try a different optimization.", prev.Decision, prev.Median, r.Unit)
			}
			patch, roundErr = propose(ctx, repo, r, best, c.Agent, prompt)
		}
		if roundErr == nil {
			g.Samples, g.Median, roundErr = measure(ctx, repo, r, patch)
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
		data, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return r, err
		}
		if err := save(dir, "report.json", data); err != nil {
			return r, err
		}
		if progress != nil {
			progress(g, r.Unit)
		}
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if n == 0 && roundErr != nil {
			return r, fmt.Errorf("baseline: %w", roundErr)
		}
	}
	for _, candidate := range r.Generations[1:] {
		if candidate.Decision != "rejected" {
			return r, nil
		}
	}
	return r, fmt.Errorf("all candidates rejected: %w", rejected)
}

func save(dir, name string, data []byte) error {
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}
