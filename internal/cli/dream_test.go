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
		"start --max-minutes -1", "start --modes unknown", "start --modes wild,wild", "start --agent --dry-run",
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
