package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hyla/internal/proto"
)

func TestBuildHandoffBriefAndRPC(t *testing.T) {
	d := testDaemon(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := initTestGitRepo(t)

	if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("uncommitted change\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ses, err := d.create(proto.CreateParams{Project: "ho", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	p1 := ses.Panes[0].ID

	pn := d.findPane(p1)
	pn.mu.Lock()
	pn.info.Agent = "claude"
	pn.mu.Unlock()

	// Seed session context board so brief includes shared context too.
	_, err = d.contextSet(proto.ContextSetParams{
		Session: ses.ID,
		Pane:    p1,
		Key:     "arch",
		Content: "Use loopback HTTP server for decrypted segments",
		Files:   []string{"media.go"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Handoff to a new split pane using an installed command ("echo" acts as agent binary).
	raw, _ := json.Marshal(proto.HandoffParams{
		From:      p1,
		ToAgent:   "echo",
		Prompt:    "Implement unit tests next",
		Direction: "right",
	})
	resAny, err := d.call(nil, "pane.handoff", raw)
	if err != nil {
		t.Fatalf("pane.handoff (split) failed: %v", err)
	}
	res := resAny.(proto.HandoffResult)
	if res.TargetPane == "" || res.TargetPane == p1 || res.File == "" {
		t.Fatalf("unexpected handoff result: %+v", res)
	}
	briefBytes, err := os.ReadFile(res.File)
	if err != nil {
		t.Fatalf("read brief %s: %v", res.File, err)
	}
	brief := string(briefBytes)
	for _, want := range []string{
		"# Hyla Agent Context Handoff",
		"Shared Session Context Board",
		"Use loopback HTTP server for decrypted segments",
		"Implement unit tests next",
		"dirty.txt",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("handoff brief missing %q:\n%s", want, brief)
		}
	}

	// 2. Handoff to an existing pane via ToPane.
	ns2, err := d.split(proto.CreateParams{Split: p1, Direction: "down", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	existingTarget := ns2.Focus
	raw2, _ := json.Marshal(proto.HandoffParams{
		From:   p1,
		ToPane: existingTarget,
		Prompt: "Pick up from existing pane",
	})
	res2Any, err := d.call(nil, "pane.handoff", raw2)
	if err != nil {
		t.Fatalf("pane.handoff (existing pane) failed: %v", err)
	}
	res2 := res2Any.(proto.HandoffResult)
	if res2.TargetPane != existingTarget || res2.File == "" {
		t.Fatalf("unexpected existing-pane handoff result: %+v", res2)
	}
}
