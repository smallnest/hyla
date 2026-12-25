package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hyla/internal/proto"
)

func TestCheckpointsCreateRestoreForkAndAutoRecord(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)

	s, err := d.create(proto.CreateParams{Dir: repo, Command: []string{"cat"}})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	cp1, err := d.checkpointCreate(proto.CheckpointCreateParams{
		Target: s.Pane.ID,
		Label:  "initial clean state",
	})
	if err != nil {
		t.Fatalf("checkpointCreate: %v", err)
	}

	// Mutate README.md and create an untracked file.
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("broken edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "scratch.tmp"), []byte("untracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Restore back to cp1: README.md reverts and scratch.tmp is removed, while a safety backup is kept.
	res, err := d.checkpointRestore(proto.CheckpointRestoreParams{ID: cp1.ID[:8]})
	if err != nil {
		t.Fatalf("checkpointRestore: %v", err)
	}
	if res.SafetyBackupID == "" {
		t.Fatalf("expected non-empty safety backup id")
	}
	got, err := os.ReadFile(filepath.Join(repo, "README.md"))
	if err != nil || string(got) != "hello\n" {
		t.Fatalf("expected restored README.md = hello, got %q (err=%v)", got, err)
	}
	if _, err := os.Stat(filepath.Join(repo, "scratch.tmp")); !os.IsNotExist(err) {
		t.Fatalf("expected scratch.tmp cleaned on restore, stat err=%v", err)
	}

	// Fork from the safety backup into an isolated worktree session; scratch.tmp must appear in the fork!
	forkRes, err := d.checkpointFork(proto.CheckpointForkParams{
		ID:     res.SafetyBackupID,
		Branch: "fork-experiment",
	})
	if err != nil {
		t.Fatalf("checkpointFork: %v", err)
	}
	if forkRes.Session.Worktree == nil || forkRes.Branch != "fork-experiment" {
		t.Fatalf("unexpected fork session: %+v", forkRes)
	}
	t.Cleanup(func() {
		_ = d.closeSession(proto.CloseParams{ID: forkRes.Session.ID, RemoveWorktree: true, Force: true})
	})
	forkedScratch, err := os.ReadFile(filepath.Join(forkRes.Session.Worktree.Path, "scratch.tmp"))
	if err != nil || string(forkedScratch) != "untracked\n" {
		t.Fatalf("expected scratch.tmp in forked worktree, got %q (err=%v)", forkedScratch, err)
	}

	// Test gitFollow.snapshot auto-recording into checkpoints.
	pn := d.findPane(s.Pane.ID)
	if pn == nil {
		t.Fatal("missing pane")
	}
	d.git = &gitFollow{d: d}
	d.git.snapshot(pn, repo, time.Now())
	list := d.checkpointList(proto.CheckpointListParams{Target: s.Pane.ID})
	foundAuto := false
	for _, c := range list {
		if c.Auto {
			foundAuto = true
			break
		}
	}
	if !foundAuto {
		t.Fatalf("expected auto turn checkpoint from gitFollow.snapshot, list=%+v", list)
	}
}

func gitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestCheckpointCherryPick(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	s, err := d.create(proto.CreateParams{Dir: repo, Command: []string{"cat"}})
	if err != nil {
		t.Fatal(err)
	}
	cp1, err := d.checkpointCreate(proto.CheckpointCreateParams{Target: s.Pane.ID, Label: "before"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello\nchanged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte("added\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cp2, err := d.checkpointCreate(proto.CheckpointCreateParams{Target: s.Pane.ID, Label: "after"})
	if err != nil {
		t.Fatal(err)
	}
	// Restore the main repo back to cp1, then cherry-pick the turn into it.
	if _, err := d.checkpointRestore(proto.CheckpointRestoreParams{ID: cp1.ID}); err != nil {
		t.Fatal(err)
	}
	res, err := d.checkpointCherryPick(proto.CheckpointCherryPickParams{ID: cp2.ID})
	if err != nil {
		t.Fatalf("cherryPick: %v", err)
	}
	if len(res.Files) != 2 || len(res.Patch) == 0 || res.SafetyBackupID == "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	got, _ := os.ReadFile(filepath.Join(repo, "README.md"))
	if string(got) != "hello\nchanged\n" {
		t.Fatalf("README = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(repo, "new.txt")); string(got) != "added\n" {
		t.Fatalf("new.txt = %q", got)
	}
	// Cherry-picking into a separate clone works too.
	target := t.TempDir()
	gitTest(t, repo, "clone", "-q", repo, target)
	res, err = d.checkpointCherryPick(proto.CheckpointCherryPickParams{ID: cp2.ID, Target: target})
	if err != nil || len(res.Files) != 2 {
		t.Fatalf("cherryPick into clone: %+v %v", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(target, "new.txt")); string(got) != "added\n" {
		t.Fatalf("clone new.txt = %q", got)
	}
}

func TestCheckpointRebase(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	s, err := d.create(proto.CreateParams{Dir: repo, Command: []string{"cat"}})
	if err != nil {
		t.Fatal(err)
	}
	cp1, err := d.checkpointCreate(proto.CheckpointCreateParams{Target: s.Pane.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello\nsegment\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cp2, err := d.checkpointCreate(proto.CheckpointCreateParams{Target: s.Pane.ID})
	if err != nil {
		t.Fatal(err)
	}
	// Move the base forward with an unrelated commit, then replay cp1..cp2 on it.
	gitTest(t, repo, "checkout", "--", "README.md")
	if err := os.WriteFile(filepath.Join(repo, "other.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitTest(t, repo, "add", "other.txt")
	gitTest(t, repo, "commit", "-qm", "base moved")
	res, err := d.checkpointRebase(proto.CheckpointRebaseParams{From: cp1.ID, To: cp2.ID, Branch: "rebase-seg", Base: "main"})
	if err != nil {
		t.Fatalf("rebase: %v", err)
	}
	t.Cleanup(func() {
		_ = d.closeSession(proto.CloseParams{ID: res.Session.ID, RemoveWorktree: true, Force: true})
	})
	if res.Session.Worktree == nil || res.Branch != "rebase-seg" {
		t.Fatalf("unexpected session: %+v", res.Session)
	}
	wt := res.Session.Worktree.Path
	if got, _ := os.ReadFile(filepath.Join(wt, "other.txt")); string(got) != "base\n" {
		t.Fatalf("other.txt = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(wt, "README.md")); string(got) != "hello\nsegment\n" {
		t.Fatalf("README in rebase worktree = %q", got)
	}
}

func TestCheckpointBisect(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	s, err := d.create(proto.CreateParams{Dir: repo, Command: []string{"cat"}})
	if err != nil {
		t.Fatal(err)
	}
	var cps []proto.Checkpoint
	for i, content := range []string{"ok 0\n", "ok 1\n", "broken 2\n", "broken 3\n"} {
		if i > 0 {
			if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cp, err := d.checkpointCreate(proto.CheckpointCreateParams{Target: s.Pane.ID, Label: fmt.Sprintf("step %d", i)})
		if err != nil {
			t.Fatal(err)
		}
		cps = append(cps, cp)
	}
	for _, cp := range cps {
		// keep strictly increasing timestamps
		time.Sleep(2 * time.Millisecond)
		_ = cp
	}
	res, err := d.checkpointBisect(proto.CheckpointBisectParams{Target: repo, Check: "! grep -q broken README.md"})
	if err != nil {
		t.Fatalf("bisect: %v", err)
	}
	if res.Total != 4 || res.FirstBad == nil || res.LastGood == nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.FirstBad.ID != cps[2].ID || res.LastGood.ID != cps[1].ID {
		t.Fatalf("first bad %s (%s), last good %s; want %s and %s\nsteps %+v", res.FirstBad.ID, res.FirstBad.Label, res.LastGood.ID, cps[2].ID, cps[1].ID, res.Steps)
	}
	if len(res.Steps) > 5 {
		t.Fatalf("too many bisect steps: %d", len(res.Steps))
	}
	// A check that always passes reports AllGood.
	res, err = d.checkpointBisect(proto.CheckpointBisectParams{Target: repo, Check: "true"})
	if err != nil || !res.AllGood || res.FirstBad != nil {
		t.Fatalf("allGood: %+v %v", res, err)
	}
}

func TestCheckpointReplay(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	s, err := d.create(proto.CreateParams{Dir: repo, Command: []string{"cat"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello\nv1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cp, err := d.checkpointCreate(proto.CheckpointCreateParams{Target: s.Pane.ID, Label: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello\nv2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := d.checkpointReplay(proto.CheckpointReplayParams{ID: cp.ID, Agent: "true", Prompt: "do it again", Branch: "replay-test"})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	t.Cleanup(func() {
		_ = d.closeSession(proto.CloseParams{ID: res.Session.ID, RemoveWorktree: true, Force: true})
	})
	if res.Session.Worktree == nil || res.Branch != "replay-test" || res.Prompt != "do it again" || res.Agent != "true" {
		t.Fatalf("unexpected replay result: %+v", res)
	}
	if got, _ := os.ReadFile(filepath.Join(res.Session.Worktree.Path, "README.md")); string(got) != "hello\nv1\n" {
		t.Fatalf("replay worktree README = %q", got)
	}
	// Without a prompt or recorded timeline instruction, replay is an error.
	if _, err := d.checkpointReplay(proto.CheckpointReplayParams{ID: cp.ID, Agent: "true"}); err == nil {
		t.Fatal("expected error for replay without a prompt")
	}
}

func TestCheckpointBlame(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	s, err := d.create(proto.CreateParams{Dir: repo, Command: []string{"cat"}})
	if err != nil {
		t.Fatal(err)
	}
	cp1, err := d.checkpointCreate(proto.CheckpointCreateParams{Target: s.Pane.ID, Label: "first"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hello\nnew line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cp2, err := d.checkpointCreate(proto.CheckpointCreateParams{Target: s.Pane.ID, Label: "second"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.checkpointBlame(proto.CheckpointBlameParams{Target: repo, Path: filepath.Join(repo, "README.md"), Line: 2})
	if err != nil {
		t.Fatalf("blame: %v", err)
	}
	if res.Checkpoint == nil || res.Checkpoint.ID != cp2.ID || res.SessionID != s.ID || res.Text != "new line" || res.Decision != "second" {
		t.Fatalf("unexpected blame: %+v", res)
	}
	res, err = d.checkpointBlame(proto.CheckpointBlameParams{Target: repo, Path: "README.md", Line: 1})
	if err != nil {
		t.Fatalf("blame: %v", err)
	}
	if res.Checkpoint == nil || res.Checkpoint.ID != cp1.ID {
		t.Fatalf("expected first checkpoint for unchanged line: %+v", res)
	}
}
