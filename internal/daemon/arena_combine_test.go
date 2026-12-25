package daemon

import (
	"os"
	"strings"
	"testing"

	"hyla/internal/proto"
)

func TestArenaCombine(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	ar, err := d.arenaStart(proto.ArenaStartParams{
		Prompt: "redesign the home page",
		Agents: []string{"echo", "printf"},
		Dir:    repo,
	})
	if err != nil {
		t.Fatalf("arenaStart: %v", err)
	}
	t.Cleanup(func() {
		_ = d.arenaClose(proto.ArenaCloseParams{ID: ar.ID, Force: true})
	})
	if _, err := d.arenaCombine(proto.ArenaCombineParams{ID: ar.ID}); err == nil {
		t.Fatal("expected error for an empty combine request")
	}
	res, err := d.arenaCombine(proto.ArenaCombineParams{ID: ar.ID, Request: "A's navigation bar and B's layout", Agent: "true"})
	if err != nil {
		t.Fatalf("arenaCombine: %v", err)
	}
	t.Cleanup(func() {
		_ = d.closeSession(proto.CloseParams{ID: res.Session.ID, RemoveWorktree: true, Force: true})
	})
	if res.Branch != "arena/"+ar.ID+"/combine" || res.Worktree == "" || res.Agent != "true" || res.PaneID == "" {
		t.Fatalf("unexpected combine result: %+v", res)
	}
	if st, err := os.Stat(res.Worktree); err != nil || !st.IsDir() {
		t.Fatalf("worktree missing: %v", err)
	}
	for _, want := range []string{"A's navigation bar and B's layout", "redesign the home page", ar.Contestants[0].Worktree, ar.Contestants[1].Worktree, "Lane 1", "Lane 2"} {
		if !strings.Contains(res.Prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, res.Prompt)
		}
	}
	// A second combine gets its own branch.
	res2, err := d.arenaCombine(proto.ArenaCombineParams{ID: ar.ID, Request: "A's colours", Agent: "true"})
	if err != nil {
		t.Fatalf("second arenaCombine: %v", err)
	}
	t.Cleanup(func() {
		_ = d.closeSession(proto.CloseParams{ID: res2.Session.ID, RemoveWorktree: true, Force: true})
	})
	if res2.Branch != "arena/"+ar.ID+"/combine-2" {
		t.Fatalf("second branch = %q", res2.Branch)
	}
}
