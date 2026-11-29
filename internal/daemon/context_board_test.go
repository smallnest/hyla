package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hyla/internal/proto"
)

func TestContextBoardCRUDAndIncrementalDelta(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	ses, err := d.create(proto.CreateParams{Project: "ctx", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	p1 := ses.Panes[0].ID

	ns, err := d.split(proto.CreateParams{Split: p1, Direction: "right", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	p2 := ns.Focus

	pn1 := d.findPane(p1)
	pn1.mu.Lock()
	pn1.info.Agent = "claude"
	pn1.mu.Unlock()

	pn2 := d.findPane(p2)
	pn2.mu.Lock()
	pn2.info.Agent = "codex"
	pn2.mu.Unlock()

	// Pane 1 posts an architecture contract entry.
	e1, err := d.contextSet(proto.ContextSetParams{
		Session: ses.ID,
		Pane:    p1,
		Key:     "api-contract",
		Content: "POST /v1/login returns {token, expiresAt}",
		Files:   []string{"internal/auth/login.go"},
	})
	if err != nil {
		t.Fatalf("contextSet: %v", err)
	}
	if e1.Rev != 1 || e1.AuthorAgent != "claude" || e1.AuthorPane != p1 {
		t.Fatalf("unexpected entry: %+v", e1)
	}

	// Author pane 1 should NOT see its own entry echoed back in delta.
	d1, err := d.contextDelta(proto.ContextDeltaParams{Session: ses.ID, Pane: p1})
	if err != nil {
		t.Fatal(err)
	}
	if len(d1.Entries) != 0 {
		t.Fatalf("expected 0 delta entries for author pane, got %+v", d1.Entries)
	}

	// Pane 2 peeks: sees entry 1 without advancing its cursor.
	peek2, err := d.contextDelta(proto.ContextDeltaParams{Session: ses.ID, Pane: p2, Peek: true})
	if err != nil || len(peek2.Entries) != 1 || peek2.Entries[0].Key != "api-contract" {
		t.Fatalf("unexpected peek delta for pane 2: (%+v, %v)", peek2, err)
	}

	// Pane 2 consumes delta: gets entry 1 and advances seen rev.
	consume2, err := d.contextDelta(proto.ContextDeltaParams{Session: ses.ID, Pane: p2})
	if err != nil || len(consume2.Entries) != 1 {
		t.Fatalf("unexpected consumed delta for pane 2: (%+v, %v)", consume2, err)
	}

	// Next delta on pane 2 with no changes returns empty (0 Token overhead).
	empty2, err := d.contextDelta(proto.ContextDeltaParams{Session: ses.ID, Pane: p2})
	if err != nil || len(empty2.Entries) != 0 {
		t.Fatalf("expected 0 delta entries after consumption, got %+v", empty2.Entries)
	}

	// Pane 1 posts a second entry; pane 2 only gets the new entry.
	_, err = d.contextSet(proto.ContextSetParams{
		Session: ses.ID,
		Pane:    p1,
		Key:     "db-note",
		Content: "Use parameterized SQL in store.go",
	})
	if err != nil {
		t.Fatal(err)
	}
	second2, err := d.contextDelta(proto.ContextDeltaParams{Session: ses.ID, Pane: p2})
	if err != nil || len(second2.Entries) != 1 || second2.Entries[0].Key != "db-note" {
		t.Fatalf("expected only db-note on incremental delta, got %+v", second2.Entries)
	}

	// Verify persistence across Daemon reload.
	d2 := &Daemon{dir: d.dir}
	d2.loadContextBoards()
	if d2.contextBoards[ses.ID] == nil || len(d2.contextBoards[ses.ID].Entries) != 2 {
		t.Fatalf("expected 2 persisted entries after reload, got %+v", d2.contextBoards)
	}

	// Toggle AutoSync via RPC, remove one entry, clear, and verify cleanup on removeSession.
	cfgRaw, _ := json.Marshal(proto.ContextConfigParams{Session: ses.ID, AutoSync: true})
	cfgRes, err := d.call(nil, "context.config", cfgRaw)
	if err != nil {
		t.Fatalf("context.config failed: %v", err)
	}
	if !cfgRes.(proto.ContextBoard).AutoSync {
		t.Fatal("expected AutoSync=true")
	}

	if err := d.contextRemove(proto.ContextRemoveParams{Session: ses.ID, Key: "db-note"}); err != nil {
		t.Fatal(err)
	}
	board, err := d.contextList(proto.ContextListParams{Session: ses.ID})
	if err != nil || len(board.Entries) != 1 {
		t.Fatalf("expected 1 entry after remove, got (%+v, %v)", board, err)
	}
	if err := d.contextClear(proto.ContextClearParams{Session: ses.ID}); err != nil {
		t.Fatal(err)
	}
	board, _ = d.contextList(proto.ContextListParams{Session: ses.ID})
	if len(board.Entries) != 0 {
		t.Fatalf("expected 0 entries after clear, got %+v", board)
	}
}

func TestAutoContextSyncOnTurnEnd(t *testing.T) {
	d := testDaemon(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := initTestGitRepo(t)

	// Create a fake Claude transcript JSONL matching internal/timeline expectations.
	projDir := filepath.Join(home, ".claude", "projects", "-tmp-test")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatal(err)
	}
	convID := "conv-auto-sync-1"
	trFile := filepath.Join(projDir, convID+".jsonl")
	lines := []string{
		`{"type":"user","timestamp":"2026-11-29T10:00:00Z","message":{"role":"user","content":"Design auth middleware"}}`,
		`{"type":"assistant","timestamp":"2026-11-29T10:00:05Z","message":{"role":"assistant","content":[{"type":"text","text":"Decided on stateless JWT with 15m TTL and refresh rotation in internal/auth."}]}}`,
	}
	if err := os.WriteFile(trFile, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ses, err := d.create(proto.CreateParams{Project: "auto", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	pID := ses.Panes[0].ID
	pn := d.findPane(pID)
	pn.mu.Lock()
	pn.info.Agent = "claude"
	pn.info.AgentSessionID = convID
	pn.info.Dir = repo
	pn.mu.Unlock()

	if _, err := d.contextConfig(proto.ContextConfigParams{Session: ses.ID, AutoSync: true}); err != nil {
		t.Fatal(err)
	}

	// Simulate Working -> Idle transition which triggers autoContextSync goroutine.
	pn.mu.Lock()
	pn.setStatus(proto.Working)
	pn.setStatus(proto.Idle)
	pn.mu.Unlock()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		board, _ := d.contextList(proto.ContextListParams{Session: ses.ID})
		if len(board.Entries) > 0 {
			got := board.Entries[0]
			if got.Key != "auto:"+pID || !got.Auto || !strings.Contains(got.Content, "stateless JWT") {
				t.Fatalf("unexpected auto context entry: %+v", got)
			}
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("timed out waiting for autoContextSync entry")
}
