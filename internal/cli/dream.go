package cli

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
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
		{"max-tokens", &p.MaxTokens, 1, 1000000000},
		{"max-memory-mb", &p.MaxMemoryMB, 1, 1048576},
		{"max-cpu-percent", &p.MaxCPUPercent, 1, 10000},
	} {
		if raw, ok := f.vals[limit.name]; ok {
			n, err := strconv.Atoi(raw)
			if err != nil || n < limit.min || n > limit.max {
				return p, usageErr("--%s must be between %d and %d", limit.name, limit.min, limit.max)
			}
			*limit.ptr = n
		}
	}
	if raw, ok := f.vals["max-cost-usd"]; ok {
		n, e := strconv.ParseFloat(raw, 64)
		if e != nil || !(n > 0) || math.IsInf(n, 0) {
			return p, usageErr("--max-cost-usd needs a positive amount")
		}
		p.MaxCostUSD = n
	}
	if (p.MaxTokens > 0 || p.MaxCostUSD > 0) && p.Agent != "claude" {
		return p, usageErr("token and cost budgets require --agent claude")
	}
	if raw, ok := f.vals["at"]; ok {
		clock, e := time.Parse("15:04", raw)
		if e != nil {
			return p, usageErr("--at needs local HH:MM")
		}
		now := time.Now()
		next := time.Date(now.Year(), now.Month(), now.Day(), clock.Hour(), clock.Minute(), 0, 0, now.Location())
		if !next.After(now) {
			next = next.AddDate(0, 0, 1)
		}
		p.StartAt = next.UnixMilli()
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
		return usageErr("hyla dream <start|ls|report|review|replay|stop> [args…]")
	}
	sub := args[0]
	var valued map[string]string
	boolean := map[string]string{"json": "json"}
	switch sub {
	case "start":
		valued = map[string]string{}
		for _, name := range []string{"modes", "repo", "agent", "cmd", "max-minutes", "max-parallel", "max-output-kb", "max-repeat-errors", "max-memory-mb", "max-cpu-percent", "max-tokens", "max-cost-usd", "at"} {
			valued[name] = name
		}
		boolean["dry-run"] = "dry-run"
	case "ls", "report", "review":
		boolean["pane"] = "pane"
	case "replay":
		valued = map[string]string{"agent": "agent", "prompt": "prompt", "task": "task"}
		boolean["focus"] = "focus"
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
	if sub == "replay" {
		if len(pos) > 2 || len(pos) == 0 || strings.TrimSpace(pos[0]) == "" {
			return usageErr("hyla dream replay <id> [task] [--agent name] [--prompt text]")
		}
	} else if len(pos) > 1 || len(pos) == 1 && (sub == "start" || sub == "ls" || strings.TrimSpace(pos[0]) == "") {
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
			if run.Status != "running" && run.Status != "scheduled" {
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
	switch sub {
	case "replay":
		return replayDream(call, run, f, pos)
	case "review":
		review := dreamReviewOf(run)
		if f.set["json"] {
			return printJSON(review)
		}
		fmt.Print(dreamReviewTable(review))
		if f.set["pane"] {
			return openDreamPane(call, run, "review", "dream review", "dream review", dreamReviewTable(review))
		}
		return nil
	case "report":
		if f.set["json"] {
			return printJSON(run)
		}
		fmt.Print(dreamReport(run))
		if f.set["pane"] {
			return openDreamPane(call, run, "morning", "dream report", "morning report", dreamReport(run))
		}
		return nil
	}
	if f.set["json"] {
		return printJSON(run)
	}
	return nil
}

// replayDream retries one task of a dream run with an agent chosen by the
// user, beside the original experiment's record.
func replayDream(call dreamCall, run proto.FactoryRun, f *flags, pos []string) error {
	task := strings.TrimSpace(f.vals["task"])
	if task == "" && len(pos) > 1 {
		task = pos[1]
	}
	var res proto.DreamReplayResult
	if err := call("dream.replay", proto.DreamReplayParams{
		Run: run.ID, Task: task, Agent: f.vals["agent"], Prompt: f.vals["prompt"],
	}, &res); err != nil {
		return err
	}
	if f.set["focus"] {
		_ = call("select", proto.FocusParams{Session: res.Session.ID, Pane: res.PaneID}, nil)
	}
	if f.set["json"] {
		return printJSON(res)
	}
	fmt.Printf("replaying %s (%s) with %s as session %s (pane %s, branch %s)\n", res.Original.ID, res.Original.Title, res.Agent, res.Session.ID, res.PaneID, res.Branch)
	if res.BriefPane != "" {
		fmt.Printf("original experiment: pane %s (%s)\n", res.BriefPane, res.BriefPath)
	}
	fmt.Printf("worktree: %s\n", res.Worktree)
	return nil
}

// openDreamPane writes dream output to a file and shows it in a Hyla file
// pane: beside the current pane inside Hyla, else in a new session.
func openDreamPane(call dreamCall, run proto.FactoryRun, suffix, name, label, content string) error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, "hyla", "dreams")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	id := run.ID
	if id == "" {
		id = "dream"
	}
	path := filepath.Join(dir, id+"-"+suffix+".md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return err
	}
	var sess proto.Session
	if pane := os.Getenv("HYLA_PANE"); pane != "" {
		err = call("split", proto.CreateParams{Split: pane, Direction: "down", Ratio: 0.5, File: path}, &sess)
	} else {
		err = call("create", proto.CreateParams{Dir: run.Repo, Name: name, File: path}, &sess)
	}
	if err != nil {
		return err
	}
	fmt.Printf("%s: pane %s (%s)\n", label, sess.Focus, path)
	return nil
}

// dreamReview is what Review Dreams shows for one run.
type dreamReview struct {
	Run   proto.FactoryRun `json:"run"`
	Tasks []dreamTaskRow   `json:"tasks"`
}

type dreamTaskRow struct {
	Index   int               `json:"index"`
	Task    proto.FactoryTask `json:"task"`
	Status  string            `json:"status"`
	Verdict string            `json:"verdict"`
	Files   int               `json:"files,omitempty"`
	Added   int               `json:"added,omitempty"`
	Removed int               `json:"removed,omitempty"`
	Commits int               `json:"commits,omitempty"`
	Changed []string          `json:"changed,omitempty"`
}

func dreamTaskStatus(run proto.FactoryRun, task proto.FactoryTask) string {
	if task.Status != "verified" {
		return task.Status
	}
	if run.CheckCmd == "" {
		return "finished"
	}
	return "check passed"
}

func dreamReviewOf(run proto.FactoryRun) dreamReview {
	review := dreamReview{Run: run}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for i, task := range run.Tasks {
		if task.Title == "" {
			task.Title, _, _ = strings.Cut(task.Prompt, "\n")
		}
		row := dreamTaskRow{Index: i + 1, Task: task, Status: dreamTaskStatus(run, task), Verdict: task.Status}
		if task.Worktree != "" {
			if repo, err := git.Open(ctx, task.Worktree); err == nil {
				if st, err := repo.Status(ctx); err == nil {
					row.Files, row.Added, row.Removed = st.Files, st.Added, st.Removed
					row.Commits, row.Changed = aheadAndFiles(ctx, repo, run.Base)
					if task.Status == "verified" {
						if st.Files > 0 || row.Commits > 0 {
							row.Verdict = "candidate"
						} else {
							row.Verdict = "clean"
						}
					}
				}
			}
		}
		review.Tasks = append(review.Tasks, row)
	}
	return review
}

// aheadAndFiles counts the commits a worktree's branch has since base, and
// lists the files it changed.
func aheadAndFiles(ctx context.Context, repo git.Repo, base string) (int, []string) {
	out, err := execCommand(ctx, repo.Root, "git", "rev-list", "--count", base+"..HEAD")
	if err != nil {
		return 0, nil
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	names, _ := execCommand(ctx, repo.Root, "git", "diff", "--name-only", "-z", base+"...HEAD")
	var files []string
	for _, f := range strings.Split(strings.TrimSuffix(string(names), "\x00"), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return n, files
}

func dreamReviewTable(review dreamReview) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Review Dreams · %s · %s\n", review.Run.ID, review.Run.Status)
	w := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "#\tTASK\tSTATUS\tVERDICT\tFILES\t+LINES\t-LINES\tCOMMITS\tBRANCH")
	for _, row := range review.Tasks {
		title := strings.TrimPrefix(row.Task.Title, "Hyla Dream / ")
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%d\t+%d\t-%d\t%d\t%s\n", row.Index, title, row.Status, row.Verdict, row.Files, row.Added, row.Removed, row.Commits, row.Task.Branch)
	}
	_ = w.Flush()
	for _, row := range review.Tasks {
		if row.Status == "queued" || row.Task.Worktree == "" && row.Verdict == "clean" {
			continue
		}
		fmt.Fprintf(&b, "\n%d. %s\n", row.Index, row.Task.Title)
		if len(row.Changed) > 0 {
			fmt.Fprintf(&b, "   changed: %s\n", strings.Join(row.Changed, ", "))
		}
		if row.Task.Error != "" {
			fmt.Fprintf(&b, "   error: %s\n", row.Task.Error)
		}
		if row.Task.TripReason != "" {
			fmt.Fprintf(&b, "   tripped: %s\n", row.Task.TripReason)
		}
		if row.Task.Worktree != "" {
			fmt.Fprintf(&b, "   review: git -C %s diff %s\n", shellQuote(row.Task.Worktree), review.Run.Base)
		}
		fmt.Fprintf(&b, "   replay: hyla dream replay %s %d --agent %s\n", review.Run.ID, row.Index, review.Run.Agent)
	}
	return b.String()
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
		if p.MaxMemoryMB > 0 || p.MaxCPUPercent > 0 {
			fmt.Printf("Caps per task: memory %d MB, CPU %d%% (zero means no cap).\n", p.MaxMemoryMB, p.MaxCPUPercent)
		}
		if p.StartAt > 0 {
			fmt.Println("Scheduled:", time.UnixMilli(p.StartAt))
		}
		if p.MaxTokens > 0 || p.MaxCostUSD > 0 {
			fmt.Printf("Per task: %d tokens, $%g (zero means uncapped)\n", p.MaxTokens, p.MaxCostUSD)
		}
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
	if run.Status == "scheduled" {
		fmt.Println("Scheduled", run.ID, time.UnixMilli(run.StartAt))
		return nil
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
	review := dreamReviewOf(run)
	candidates, clean, failed := 0, 0, 0
	for _, row := range review.Tasks {
		switch row.Verdict {
		case "candidate":
			candidates++
		case "clean":
			clean++
		case "failed", "tripped":
			failed++
		}
	}
	fmt.Fprintf(&b, "\nFound: %d tasks · %d candidates · %d clean · %d failed\n", len(run.Tasks), candidates, clean, failed)
	for _, row := range review.Tasks {
		title := strings.TrimPrefix(row.Task.Title, "Hyla Dream / ")
		fmt.Fprintf(&b, "  %d. %s · %s · %s · %d files +%d −%d\n", row.Index, title, row.Status, row.Verdict, row.Files, row.Added, row.Removed)
	}
	for _, task := range run.Tasks {
		title, _, _ := strings.Cut(task.Prompt, "\n")
		status := dreamTaskStatus(run, task)
		fmt.Fprintf(&b, "\n%s · %s · %s\n", title, status, task.Branch)
		if task.Tokens > 0 || task.CostUSD > 0 {
			fmt.Fprintf(&b, "  %d tokens · $%.4f\n", task.Tokens, task.CostUSD)
		}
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

func execCommand(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	return cmd.Output()
}
