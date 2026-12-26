package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hyla/internal/proto"
)

func newDreamRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %q: %s: %v", args, out, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("-c", "user.name=Hyla", "-c", "user.email=hyla@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "seed", "--allow-empty")
	return dir, git("rev-parse", "HEAD")
}

func TestDreamPreviewAndStart(t *testing.T) {
	dir, head := newDreamRepo(t)
	args := []string{"start", "--repo", dir, "--dry-run", "--json"}
	if !dreamDryRun(args) {
		t.Fatal("preview needs no daemon")
	}
	if err := dreamCmd(nil, args); err != nil {
		t.Fatal(err)
	}
	var p proto.FactoryStartParams
	start := func(method string, params, out any) error {
		if method != "dream.start" {
			t.Fatalf("unexpected method %s", method)
		}
		p = params.(proto.FactoryStartParams)
		out.(*proto.FactoryRun).ID = "fac_123"
		return nil
	}
	if err := runDream(start, args[:3]); err != nil {
		t.Fatal(err)
	}
	if !p.Dream || p.AutoEnqueue || p.Agent != "claude" || p.Base != head || p.MaxMinutes != 45 || p.MaxParallel != 1 || len(p.Tasks) != 2 {
		t.Fatalf("unsafe defaults: %+v", p)
	}

	modes := "testing,performance,quality,architecture,wild,feature"
	if err := runDream(start, []string{"start", "--repo", dir, "--modes", modes, "--agent", "my-wrapper", "--cmd", "go test ./...", "--max-parallel", "2", "--max-minutes", "8", "--max-output-kb", "40", "--max-repeat-errors", "3"}); err != nil {
		t.Fatal(err)
	}
	if len(p.Tasks) != 6 || p.Agent != "my-wrapper" || p.CheckCmd != "go test ./..." || p.MaxParallel != 2 || p.MaxMinutes != 8 || p.MaxOutputKB != 40 || p.MaxRepeatErrors != 3 || p.AutoEnqueue {
		t.Fatalf("wrong run: %+v", p)
	}
	for i, mode := range strings.Split(modes, ",") {
		if !strings.HasPrefix(p.Tasks[i], "Hyla Dream / "+mode+"\n") {
			t.Fatalf("wrong task for %s: %s", mode, p.Tasks[i])
		}
	}
}

func TestDreamInvalidPlansNeverStart(t *testing.T) {
	for _, args := range []string{
		"start --at 29:61", "start --max-cost-usd NaN", "start --max-tokens 0", "start --agent codex --max-cost-usd 1", "start --max-minutes -1", "start --modes unknown", "start --modes wild,wild", "start --agent --dry-run",
		"start --max-output-kb 0", "start --max-parallel 0", "start --max-repeat-errors 1", "start --max-minutes abc",
		"start --agent ../untrusted", "start --auto-enqueue", "start extra", "stop", "stop id extra", "ls bad",
	} {
		if err := dreamCmd(nil, strings.Fields(args)); !errors.Is(err, errUsage) {
			t.Errorf("%s: want usage error, got %v", args, err)
		}
	}
}

func TestDreamStopGuardsFactoryRuns(t *testing.T) {
	run := proto.FactoryRun{ID: "fac_123", Status: "running"}
	stopped := ""
	call := func(method string, params, out any) error {
		switch method {
		case "factory.status":
			*out.(*proto.FactoryRun) = run
		case "factory.stop":
			stopped = params.(proto.FactoryStopParams).ID
		default:
			t.Fatalf("unexpected call %s", method)
		}
		return nil
	}
	args := []string{"stop", "fac_1"}
	if err := runDream(call, args); err == nil || stopped != "" {
		t.Fatal("allowed stopping a non-dream run")
	}
	run.Dream = true
	if err := runDream(call, args); err != nil || stopped != run.ID {
		t.Fatalf("stop=%q err=%v", stopped, err)
	}
}

func TestDreamReportWorktree(t *testing.T) {
	dir, head := newDreamRepo(t)
	wt := filepath.Join(t.TempDir(), "dream trial")
	out, err := exec.Command("git", "-C", dir, "worktree", "add", "-b", "trial", "--", wt, head).CombinedOutput()
	if err != nil {
		t.Fatalf("worktree: %s: %v", out, err)
	}
	run := proto.FactoryRun{
		Dream: true, Base: head, Repo: dir, Status: "done",
		Tasks: []proto.FactoryTask{
			{Prompt: dreamMode("quality").prompt(), Worktree: wt, Status: "verified", Branch: "trial", SessionID: "s1"},
			{Prompt: dreamMode("testing").prompt(), Status: "failed", Error: "test failed"},
		},
	}
	if got := dreamReport(run); !strings.Contains(got, "No changes.") || strings.Contains(got, "check passed") || strings.Contains(got, "verified") {
		t.Fatalf("misleading clean report: %s", got)
	}
	if err := os.WriteFile(filepath.Join(wt, "candidate"), []byte("change"), 0600); err != nil {
		t.Fatal(err)
	}
	run.CheckCmd = "go test ./..."
	got := dreamReport(run)
	for _, want := range []string{"check passed", "Review candidate", "git -C " + shellQuote(wt) + " status --short", "diff " + head, "hyla read s1", "test failed"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q from %q", want, got)
		}
	}
}

func TestDreamReplayCommand(t *testing.T) {
	var got proto.DreamReplayParams
	var selected bool
	run := proto.FactoryRun{Dream: true, ID: "fac_1", Status: "done", Tasks: []proto.FactoryTask{{ID: "ft_1", Title: "Hyla Dream / quality"}}}
	call := func(method string, params, out any) error {
		switch method {
		case "factory.list":
			*out.(*[]proto.FactoryRun) = []proto.FactoryRun{run}
		case "dream.replay":
			got = params.(proto.DreamReplayParams)
			*out.(*proto.DreamReplayResult) = proto.DreamReplayResult{
				Session: proto.Session{ID: "s1"}, PaneID: "p_replay", BriefPane: "p_brief",
				Branch: "dream-replay/x-1", Agent: "codex",
				Original: proto.FactoryTask{ID: "ft_1", Title: "Hyla Dream / quality"},
			}
		case "select":
			selected = params.(proto.FocusParams).Pane == "p_replay"
		default:
			t.Fatalf("unexpected call %s", method)
		}
		return nil
	}
	if err := runDream(call, []string{"replay", "fac_1", "2", "--agent", "codex", "--prompt", "again", "--focus"}); err != nil {
		t.Fatal(err)
	}
	if got.Run != "fac_1" || got.Task != "2" || got.Agent != "codex" || got.Prompt != "again" || !selected {
		t.Fatalf("replay params %+v selected %v", got, selected)
	}
	if err := runDream(call, []string{"replay"}); !errors.Is(err, errUsage) {
		t.Fatalf("replay without a run: %v", err)
	}
	if err := runDream(call, []string{"replay", "fac_1", "1", "extra"}); !errors.Is(err, errUsage) {
		t.Fatalf("replay with extra arguments: %v", err)
	}
}

func TestDreamReviewTable(t *testing.T) {
	dir, head := newDreamRepo(t)
	run := proto.FactoryRun{
		Dream: true, ID: "fac_1", Base: head, Repo: dir, Agent: "claude", Status: "done", CheckCmd: "go test ./...",
		Tasks: []proto.FactoryTask{
			{Prompt: dreamMode("quality").prompt(), Status: "verified", Branch: "factory/x-task-1", Worktree: dir},
			{Prompt: dreamMode("testing").prompt(), Status: "failed", Branch: "factory/x-task-2", Error: "test failed"},
		},
	}
	if err := os.WriteFile(filepath.Join(dir, "candidate"), []byte("change"), 0600); err != nil {
		t.Fatal(err)
	}
	got := dreamReviewTable(dreamReviewOf(run))
	for _, want := range []string{"Review Dreams · fac_1 · done", "quality", "candidate", "replay: hyla dream replay fac_1 1 --agent claude", "review: git -C " + shellQuote(dir) + " diff " + head, "test failed"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q from %q", want, got)
		}
	}
}

func TestDreamMorningReportPane(t *testing.T) {
	run := proto.FactoryRun{
		Dream: true, ID: "fac_pane", Status: "done", Repo: t.TempDir(),
		Tasks: []proto.FactoryTask{{ID: "ft_1", Title: "Hyla Dream / quality", Prompt: "Hyla Dream / quality\nInspect.", Status: "verified"}},
	}
	t.Setenv("HYLA_PANE", "")
	var opened string
	var content string
	call := func(method string, params, out any) error {
		switch method {
		case "factory.status":
			*out.(*proto.FactoryRun) = run
			return nil
		case "create":
			p := params.(proto.CreateParams)
			data, err := os.ReadFile(p.File)
			if err != nil {
				t.Fatalf("report file: %v", err)
			}
			content, opened = string(data), p.File
			*out.(*proto.Session) = proto.Session{ID: "s1", Focus: "pane1"}
			return nil
		case "select":
			return nil
		default:
			t.Fatalf("unexpected call %s", method)
		}
		return nil
	}
	if err := runDream(call, []string{"report", "fac_pane", "--pane"}); err != nil {
		t.Fatal(err)
	}
	if opened == "" || !strings.Contains(content, "Found:") || !strings.Contains(content, "Hyla Dream / quality") {
		t.Fatalf("opened %q content %q", opened, content)
	}
}

func TestDreamReviewPane(t *testing.T) {
	run := proto.FactoryRun{
		Dream: true, ID: "fac_pane", Status: "done", Repo: t.TempDir(),
		Tasks: []proto.FactoryTask{{ID: "ft_1", Title: "Hyla Dream / quality", Prompt: "Hyla Dream / quality\nInspect.", Status: "verified"}},
	}
	t.Setenv("HYLA_PANE", "")
	var opened, content string
	call := func(method string, params, out any) error {
		switch method {
		case "factory.status":
			*out.(*proto.FactoryRun) = run
			return nil
		case "create":
			p := params.(proto.CreateParams)
			data, err := os.ReadFile(p.File)
			if err != nil {
				t.Fatalf("review file: %v", err)
			}
			content, opened = string(data), p.File
			*out.(*proto.Session) = proto.Session{ID: "s1", Focus: "pane1"}
			return nil
		case "select":
			return nil
		default:
			t.Fatalf("unexpected call %s", method)
		}
		return nil
	}
	if err := runDream(call, []string{"review", "fac_pane", "--pane"}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(opened, "fac_pane-review.md") {
		t.Fatalf("expected *-review.md path, got %q", opened)
	}
	if !strings.Contains(content, "Review Dreams · fac_pane") || !strings.Contains(content, "TASK") {
		t.Fatalf("unexpected review pane content %q", content)
	}
}

func TestDreamScheduleAndBudget(t *testing.T) {
	repo, _ := newDreamRepo(t)
	var plan proto.FactoryStartParams
	err := runDream(func(method string, params, out any) error {
		plan = params.(proto.FactoryStartParams)
		return nil
	}, []string{"start", "--repo", repo, "--at", "23:15", "--max-cost-usd", "1.25", "--max-tokens", "4000", "--max-memory-mb", "1024", "--max-cpu-percent", "160"})
	if err != nil || plan.StartAt == 0 || plan.MaxCostUSD != 1.25 || plan.MaxTokens != 4000 || plan.MaxMemoryMB != 1024 || plan.MaxCPUPercent != 160 {
		t.Fatal(plan, err)
	}
}
