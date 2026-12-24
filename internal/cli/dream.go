package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hyla/internal/client"
	"hyla/internal/git"
	"hyla/internal/proto"
)

type dreamMode string

var dreamGoals = map[dreamMode]string{
	"quality":      "Trace a user-visible failure or resource leak. Reproduce it, then make a minimal fix with a regression test.",
	"testing":      "Identify an untested edge case on an important path. Add a deterministic test with meaningful assertions.",
	"performance":  "Find a hot path. Measure it repeatedly before and after a small optimization. Retain the change only if it improves the measurement without changing behavior.",
	"architecture": "Look for duplicated logic or inconsistent state ownership. Simplify one concrete case and verify behavior stays the same.",
	"feature":      "Find a recurring friction point in the documented workflow. Prototype one small improvement with a runnable example.",
	"wild":         "Try one unconventional idea inspired by the project. Make a reversible prototype and explain the tradeoff and how to try it.",
}

func (mode dreamMode) prompt() string {
	return "Hyla Dream / " + string(mode) + `
Read the project instructions and README. Inspect recent local commits, source and tests to select one concrete opportunity yourself. Cite the evidence that led you to it.
` + dreamGoals[mode] + `
Work only in this worktree. Avoid unrelated changes. Do not commit, merge, push, publish, install dependencies, access secrets or contact external services. Preserve existing tests and checks.
Run relevant local checks. Leave a reviewable diff. Finish with the finding, changed paths, verification and limitations. If nothing warrants a change, leave the tree clean and explain what you tried.`
}

func dreamDryRun(args []string) bool {
	if len(args) == 0 || args[0] != "start" {
		return false
	}
	for _, arg := range args[1:] {
		name, _, _ := strings.Cut(arg, "=")
		if strings.HasPrefix(name, "-") && strings.TrimLeft(name, "-") == "dry-run" {
			return true
		}
	}
	return false
}

func dreamPlan(f *flags) (proto.FactoryStartParams, error) {
	p := proto.FactoryStartParams{
		Dream: true, Agent: "claude", CheckCmd: strings.TrimSpace(f.vals["cmd"]),
		MaxMinutes: 45, MaxParallel: 1, MaxOutputKB: 4096, MaxRepeatErrors: 5,
	}
	if agent, ok := f.vals["agent"]; ok {
		if valid, _ := regexp.MatchString(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`, agent); !valid {
			return p, usageErr("--agent needs an executable name")
		}
		p.Agent = agent
	}
	if dir, ok := f.vals["repo"]; ok && strings.TrimSpace(dir) == "" {
		return p, usageErr("--repo needs a directory")
	}
	if _, ok := f.vals["cmd"]; ok && p.CheckCmd == "" {
		return p, usageErr("--cmd needs a check command")
	}
	for _, limit := range []struct {
		name     string
		ptr      *int
		min, max int
	}{
		{"max-minutes", &p.MaxMinutes, 1, 1440},
		{"max-parallel", &p.MaxParallel, 1, len(dreamGoals)},
		{"max-output-kb", &p.MaxOutputKB, 1, 1048576},
		{"max-repeat-errors", &p.MaxRepeatErrors, 2, 1000},
	} {
		if raw, ok := f.vals[limit.name]; ok {
			n, err := strconv.Atoi(raw)
			if err != nil || n < limit.min || n > limit.max {
				return p, usageErr("--%s must be between %d and %d", limit.name, limit.min, limit.max)
			}
			*limit.ptr = n
		}
	}
	modes, ok := f.vals["modes"]
	if !ok {
		modes = "quality,testing"
	}
	seen := map[dreamMode]bool{}
	for _, name := range strings.Split(modes, ",") {
		mode := dreamMode(strings.TrimSpace(name))
		if _, ok := dreamGoals[mode]; !ok || seen[mode] {
			return p, usageErr("unknown or repeated dream mode %q", mode)
		}
		seen[mode] = true
		p.Tasks = append(p.Tasks, mode.prompt())
	}
	dir, err := filepath.Abs(f.vals["repo"])
	if err != nil {
		return p, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	repo, err := git.Open(ctx, dir)
	if err != nil {
		return p, err
	}
	st, err := repo.Status(ctx)
	if err != nil {
		return p, err
	}
	if st.Head == "" {
		return p, fmt.Errorf("dream needs a repository with at least one commit")
	}
	p.Repo, p.Base = repo.Root, st.Head
	return p, nil
}

func dreamCmd(c *client.Client, args []string) error {
	return runDream(c.Call, args)
}

type dreamCall func(string, any, any) error

func runDream(call dreamCall, args []string) error {
	if len(args) == 0 {
		return usageErr("hyla dream <start|ls|report|stop> [args…]")
	}
	sub := args[0]
	var valued map[string]string
	boolean := map[string]string{"json": "json"}
	switch sub {
	case "start":
		valued = map[string]string{}
		for _, name := range []string{"modes", "repo", "agent", "cmd", "max-minutes", "max-parallel", "max-output-kb", "max-repeat-errors"} {
			valued[name] = name
		}
		boolean["dry-run"] = "dry-run"
	case "ls", "report":
	case "stop":
		boolean = nil
	default:
		return usageErr("unknown dream command %q", sub)
	}
	f, err := parse(args[1:], valued, boolean)
	if err != nil {
		return err
	}
	pos := append(f.pos, f.rest...)
	if len(pos) > 1 || len(pos) == 1 && (sub == "start" || sub == "ls" || strings.TrimSpace(pos[0]) == "") {
		return usageErr("unexpected dream %s arguments", sub)
	}
	if sub == "start" {
		if dreamDryRun(args) && !f.set["dry-run"] {
			return usageErr("missing value before --dry-run")
		}
		return startDream(call, f)
	}
	if sub == "stop" && len(pos) == 0 {
		return usageErr("hyla dream stop <id>")
	}
	var run proto.FactoryRun
	if len(pos) == 1 {
		if err := call("factory.status", proto.FactoryStatusParams{ID: pos[0]}, &run); err != nil {
			return err
		}
		if !run.Dream {
			return fmt.Errorf("%s is not a dream run", pos[0])
		}
		if sub == "stop" {
			if run.Status != "running" {
				return fmt.Errorf("%s is already %s", run.ID, run.Status)
			}
			return call("factory.stop", proto.FactoryStopParams{ID: run.ID}, nil)
		}
	} else {
		var all []proto.FactoryRun
		if err := call("factory.list", nil, &all); err != nil {
			return err
		}
		dreams := make([]proto.FactoryRun, 0)
		for _, r := range all {
			if r.Dream {
				dreams = append(dreams, r)
			}
		}
		if sub == "ls" && f.set["json"] {
			return printJSON(dreams)
		}
		if len(dreams) == 0 {
			if sub == "report" {
				return fmt.Errorf("no dream runs")
			}
			fmt.Println("no dream runs")
			return nil
		}
		if sub == "ls" {
			for _, r := range dreams {
				fmt.Printf("%s\t%s\t%s\t%d tasks\t%s\n", r.ID, r.Status, r.Agent, len(r.Tasks), r.Repo)
			}
			return nil
		}
		run = dreams[len(dreams)-1]
	}
	if f.set["json"] {
		return printJSON(run)
	}
	fmt.Print(dreamReport(run))
	return nil
}

func startDream(call dreamCall, f *flags) error {
	p, err := dreamPlan(f)
	if err != nil {
		return err
	}
	if f.set["dry-run"] {
		if f.set["json"] {
			return printJSON(p)
		}
		fmt.Printf("Preview only · %s @ %s (committed files only)\n", p.Repo, p.Base)
		fmt.Printf("Agent %s runs with its configured permissions. Up to %d at once, %d min, %d KB and %d repeated errors per task.\n", p.Agent, p.MaxParallel, p.MaxMinutes, p.MaxOutputKB, p.MaxRepeatErrors)
		if p.CheckCmd != "" {
			fmt.Println("Check:", p.CheckCmd)
		}
		for _, task := range p.Tasks {
			fmt.Printf("\n%s\n", task)
		}
		return nil
	}
	var run proto.FactoryRun
	if err := call("dream.start", p, &run); err != nil {
		return err
	}
	if f.set["json"] {
		return printJSON(run)
	}
	fmt.Printf("Started %s · %d tasks from %s · %s uses its configured permissions\n", run.ID, len(p.Tasks), p.Base, p.Agent)
	fmt.Printf("hyla dream report %s\nhyla dream stop %s\n", run.ID, run.ID)
	return nil
}

func dreamReport(run proto.FactoryRun) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Hyla Dream · %s · %s\n%s @ %s · %s\n", run.ID, run.Status, run.Repo, run.Base, run.Agent)
	if run.CheckCmd == "" {
		fmt.Fprintln(&b, "No independent check configured.")
	} else {
		fmt.Fprintln(&b, "Check:", run.CheckCmd)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, task := range run.Tasks {
		title, _, _ := strings.Cut(task.Prompt, "\n")
		status := task.Status
		if status == "verified" {
			status = "finished"
			if run.CheckCmd != "" {
				status = "check passed"
			}
		}
		fmt.Fprintf(&b, "\n%s · %s · %s\n", title, status, task.Branch)
		for _, detail := range []string{task.TripReason, task.Error} {
			if detail != "" {
				fmt.Fprintln(&b, detail)
			}
		}
		if task.SessionID != "" {
			fmt.Fprintf(&b, "  hyla read %s --all --lines 80\n", task.SessionID)
		}
		if task.Worktree == "" {
			continue
		}
		repo, err := git.Open(ctx, task.Worktree)
		var st git.Status
		if err == nil {
			st, err = repo.Status(ctx)
		}
		switch {
		case err != nil:
			fmt.Fprintf(&b, "  Worktree unavailable: %s\n", task.Worktree)
		case st.Files == 0 && st.Head == run.Base:
			fmt.Fprintln(&b, "  No changes.")
		default:
			fmt.Fprintf(&b, "  Review candidate · %d uncommitted files\n", st.Files)
			fmt.Fprintf(&b, "  git -C %s status --short\n  git -C %s diff %s\n", shellQuote(task.Worktree), shellQuote(task.Worktree), run.Base)
		}
	}
	return b.String()
}
