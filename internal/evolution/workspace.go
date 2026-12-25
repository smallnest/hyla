package evolution

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"hyla/internal/processgroup"
)

// Keep diagnostics bounded even for verbose agents.
type output struct {
	buf      bytes.Buffer
	overflow bool
}

func (o *output) Write(p []byte) (int, error) {
	n := min(len(p), (8<<20)-o.buf.Len())
	if n < len(p) {
		o.overflow = true
	}
	o.buf.Write(p[:n])
	return len(p), nil
}

func command(ctx context.Context, dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	processgroup.Configure(cmd)
	for _, v := range cmd.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") && !strings.HasPrefix(v, "GOWORK=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GOWORK=auto")
	var stdout, stderr output
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.buf.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.buf.String())
		}
		return nil, fmt.Errorf("%s: %w: %.1200s", args[0], err, msg)
	}
	if stdout.overflow {
		return nil, fmt.Errorf("%s output exceeded 8 MiB", args[0])
	}
	return stdout.buf.Bytes(), nil
}

func source(ctx context.Context, dir string) (string, string, string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", "", "", err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "", "", err
	}
	out, err := command(ctx, abs, nil, "git", "rev-parse", "--show-toplevel", "HEAD")
	if err != nil {
		return "", "", "", err
	}
	repo, base, ok := strings.Cut(strings.TrimSpace(string(out)), "\n")
	repo = strings.TrimSuffix(repo, "\r")
	pkg, err := filepath.Rel(repo, abs)
	if !ok || err != nil || !filepath.IsLocal(pkg) {
		return "", "", "", errors.New("expected a package in a git checkout with a commit")
	}
	return repo, pkg, base, nil
}

func checkout(ctx context.Context, repo string, r Report, patch []byte) (string, error) {
	dir, err := os.MkdirTemp("", "hyla-evolve-")
	if err != nil {
		return "", err
	}
	steps := [][]string{
		{"git", "clone", "--shared", "--no-checkout", "--", repo, dir},
		{"git", "remote", "remove", "origin"},
		{"git", "checkout", "--detach", r.Base},
	}
	if len(patch) > 0 {
		steps = append(steps, []string{"git", "apply", "--index", "-"})
	}
	for _, args := range steps {
		if _, err := command(ctx, dir, patch, args...); err != nil {
			os.RemoveAll(dir)
			return "", err
		}
	}
	return dir, nil
}

func propose(ctx context.Context, repo string, r Report, best []byte, agent []string, prompt string, price float64) ([]byte, float64, error) {
	dir, err := checkout(ctx, repo, r, best)
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(dir)
	out, err := command(ctx, dir, nil, append(agent, prompt)...)
	cost := agentCost(out, price)
	if err != nil {
		return nil, cost, err
	}
	if _, err := command(ctx, dir, nil, "git", "add", "-A"); err != nil {
		return nil, cost, err
	}
	list, err := command(ctx, dir, nil, "git", "diff", "--cached", "--no-renames", "--name-only", "-z", r.Base)
	if err != nil {
		return nil, cost, err
	}
	if len(list) == 0 {
		return nil, cost, errors.New("agent made no new changes")
	}
	for file := range strings.SplitSeq(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if path.Dir(file) != filepath.ToSlash(r.Package) || !strings.HasSuffix(file, ".go") || strings.HasSuffix(strings.ToLower(file), "_test.go") {
			return nil, cost, fmt.Errorf("only non-test Go files in the target package may change: %q", file)
		}
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(file)))
		if err != nil || !info.Mode().IsRegular() {
			return nil, cost, fmt.Errorf("expected a regular source file: %q", file)
		}
	}
	patch, err := command(ctx, dir, nil, "git", "diff", "--cached", "--no-ext-diff", "--no-textconv", "--binary", r.Base)
	if err != nil {
		return nil, cost, err
	}
	if len(patch) == 0 || bytes.Equal(patch, best) {
		return nil, cost, errors.New("agent made no new changes")
	}
	return patch, cost, nil
}

// measure validates behaviour, then measures the requested goal. Behaviour
// checks are the package's tests (each test outcome must match the baseline
// when one is given: a differential test), the race detector and an optional
// fuzz run. It returns the candidate's test outcomes.
func measure(ctx context.Context, repo string, r Report, c Config, patch []byte, baseline map[string]string) ([]float64, float64, map[string]string, error) {
	dir, err := checkout(ctx, repo, r, patch)
	if err != nil {
		return nil, 0, nil, err
	}
	defer os.RemoveAll(dir)
	pkg := filepath.Join(dir, r.Package)
	out, err := command(ctx, pkg, nil, "go", "test", "-json", "-run=.", "-count=1", ".")
	if err != nil {
		return nil, 0, nil, err
	}
	outcomes := parseTestOutcomes(out)
	if err := diffOutcomes(baseline, outcomes); err != nil {
		return nil, 0, outcomes, err
	}
	if _, err := command(ctx, pkg, nil, "go", "test", "-race", "-run=.", "-count=1", "."); err != nil {
		return nil, 0, outcomes, err
	}
	if c.Fuzz != "" {
		d := c.FuzzTime
		if d <= 0 {
			d = 10 * time.Second
		}
		if _, err := command(ctx, pkg, nil, "go", "test", "-run=^$", "-fuzz=^"+c.Fuzz+"$", "-fuzztime="+d.String(), "."); err != nil {
			return nil, 0, outcomes, err
		}
	}
	if r.Unit == unit("binary") {
		size, err := binarySize(ctx, pkg, dir)
		if err != nil {
			return nil, 0, outcomes, err
		}
		return []float64{size}, size, outcomes, nil
	}
	bench, err := command(ctx, pkg, nil, "go", "test", "-run=^$", "-bench=^"+r.Bench+"$", "-benchmem", "-count="+strconv.Itoa(sampleCount), ".")
	if err != nil {
		return nil, 0, outcomes, err
	}
	samples, median, err := parseBenchmark(string(bench), r.Bench, r.Unit)
	return samples, median, outcomes, err
}

func binarySize(ctx context.Context, pkg, dir string) (float64, error) {
	out := filepath.Join(dir, "pkg.test")
	if _, err := command(ctx, pkg, nil, "go", "test", "-c", "-o", out, "."); err != nil {
		return 0, err
	}
	info, err := os.Stat(out)
	if err != nil {
		return 0, err
	}
	return float64(info.Size()), nil
}
