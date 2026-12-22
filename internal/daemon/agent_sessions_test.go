package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hyla/internal/proto"
)

func TestAgentSessionsRPC(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	dir := filepath.Join(home, "projects", "-tmp-proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	id := "11111111-1111-1111-1111-111111111111"
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"),
		[]byte(`{"type":"user","cwd":"/tmp/proj","message":{"content":"hello"}}`+"\n"+
			`{"type":"ai-title","aiTitle":"My Session"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := testDaemon(t)
	pn, err := newPane(d, "s1", proto.Pane{ID: "p1", Dir: t.TempDir(), Status: proto.Idle, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pn.term.Close() })
	pn.info.Agent = "claude"
	pn.info.AgentSession = &proto.AgentSession{Agent: "claude", ID: id}
	pn.info.AgentSessionID = id
	d.sessions = []*session{{id: "s1", project: "pr", panes: []*pane{pn}, focus: "p1"}}
	d.panes[pn.info.ID] = pn

	res, err := d.agentSessions(proto.AgentSessionsParams{Session: "s1", Pane: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Pane != "p1" || res.Agent != "claude" || res.Current != id || len(res.Sessions) != 1 {
		t.Fatalf("sessions = %+v", res)
	}
	if got := res.Sessions[0]; got.ID != id || got.Title != "My Session" || got.Dir != "/tmp/proj" {
		t.Errorf("session = %+v", got)
	}

	// The target pane closed: the session's agent pane gives the list again.
	res, err = d.agentSessions(proto.AgentSessionsParams{Session: "s1", Pane: "gone"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Pane != "p1" || len(res.Sessions) != 1 {
		t.Fatalf("fallback = %+v", res)
	}

	// An agent whose sessions Hyla cannot list, and no agent at all, each
	// say what the pane is.
	pn.mu.Lock()
	pn.info.Agent = "pi"
	pn.info.AgentSession, pn.info.AgentSessionID = nil, ""
	pn.mu.Unlock()
	res, err = d.agentSessions(proto.AgentSessionsParams{Session: "s1", Pane: "p1"})
	if err != nil || res.Note == "" || len(res.Sessions) != 0 {
		t.Errorf("unsupported = %+v, %v", res, err)
	}
	pn.mu.Lock()
	pn.info.Agent = ""
	pn.mu.Unlock()
	res, err = d.agentSessions(proto.AgentSessionsParams{Session: "s1", Pane: "p1"})
	if err != nil || res.Note == "" {
		t.Errorf("no agent = %+v, %v", res, err)
	}
}

func TestSwitchAgentSession(t *testing.T) {
	d := agentExitDaemon(t, false)
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	sessDir := t.TempDir()
	id := "22222222-2222-2222-2222-222222222222"
	dir := filepath.Join(home, "projects", "-tmp-proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"),
		[]byte(`{"type":"user","cwd":"`+sessDir+`","message":{"content":"hi"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"FAKE-CLAUDE $@\"\npwd\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	s, err := d.create(proto.CreateParams{})
	if err != nil {
		t.Fatal(err)
	}
	p := d.findPane(s.Panes[0].ID)
	for deadline := time.Now().Add(10 * time.Second); ; {
		p.mu.Lock()
		running := p.proc != nil
		p.mu.Unlock()
		if running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no shell started")
		}
		time.Sleep(20 * time.Millisecond)
	}
	p.mu.Lock()
	p.info.Agent = "claude"
	p.info.AgentSession = &proto.AgentSession{Agent: "claude", ID: "old"}
	p.info.AgentSessionID, p.info.Process = "old", "claude"
	p.mu.Unlock()

	paneID := p.info.ID
	if _, err := d.switchAgentSession(proto.SwitchAgentSessionParams{Pane: paneID, ID: "../escape"}); err == nil {
		t.Error("switched to an invalid session id")
	}
	if _, err := d.switchAgentSession(proto.SwitchAgentSessionParams{Pane: paneID, ID: "00000000-0000-0000-0000-000000000000"}); err == nil {
		t.Error("switched to a session that does not exist")
	}
	ok, err := d.switchAgentSession(proto.SwitchAgentSessionParams{Session: s.ID, Pane: paneID, ID: id})
	if err != nil || !ok {
		t.Fatalf("switch = %v, %v", ok, err)
	}
	for deadline := time.Now().Add(10 * time.Second); ; {
		text := p.readText(true, 0)
		if strings.Contains(text, "FAKE-CLAUDE --resume "+id) && strings.Contains(text, filepath.Base(sessDir)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the switched agent did not start:\n%s", text)
		}
		time.Sleep(20 * time.Millisecond)
	}
	p.mu.Lock()
	as, dirNow, agent, idNow := p.info.AgentSession, p.info.Dir, p.info.Agent, p.info.AgentSessionID
	p.mu.Unlock()
	if as == nil || as.Agent != "claude" || as.ID != id || idNow != id {
		t.Errorf("agent session = %+v, id %q", as, idNow)
	}
	if dirNow != sessDir {
		t.Errorf("dir = %q, want %q", dirNow, sessDir)
	}
	if agent != "claude" {
		t.Errorf("agent = %q", agent)
	}
}

func TestSessionsPaneSplitAndRestore(t *testing.T) {
	d := agentExitDaemon(t, false)
	s, err := d.create(proto.CreateParams{})
	if err != nil {
		t.Fatal(err)
	}
	target := s.Panes[0].ID
	ns, err := d.split(proto.CreateParams{Split: target, Direction: "right", Sessions: target})
	if err != nil {
		t.Fatal(err)
	}
	var paneID string
	for _, p := range ns.Panes {
		if p.ID == target {
			continue
		}
		if !p.SessionsPane() || p.Sessions != target || !p.Shown() || p.Command != nil {
			t.Fatalf("sessions pane = %+v", p)
		}
		paneID = p.ID
	}
	if paneID == "" {
		t.Fatalf("no sessions pane in %+v", ns.Panes)
	}
	d.saveState()
	r := testDaemon(t)
	r.dir = d.dir
	r.restore()
	var restored *pane
	for _, sess := range r.sessions {
		for _, pn := range sess.panes {
			if pn.info.ID == paneID {
				restored = pn
			}
		}
	}
	if restored == nil {
		t.Fatal("the sessions pane was not restored")
	}
	if restored.info.Sessions != target || restored.term != nil || restored.proc != nil {
		t.Errorf("restored = %+v", restored.info)
	}
}

// A pigo pane's sessions pane lists pigo's stored sessions, with the
// current one marked.
func TestAgentSessionsPigo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PIGO_HOME", home)
	sessions := filepath.Join(home, "sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	id := "20261222-100000-000001"
	dir := "/tmp/pigo-proj"
	body := `{"version":3,"id":"` + id + `","updatedAt":"2026-12-22T10:00:00Z","cwd":"` + dir + `"}` + "\n" +
		`{"id":"e1","timestamp":"2026-12-22T10:00:00Z","message":{"role":"user","content":[{"type":"text","text":"Fix the tests"}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(sessions, id+".jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	d := testDaemon(t)
	pn, err := newPane(d, "s1", proto.Pane{ID: "p1", Dir: dir, Status: proto.Idle, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pn.term.Close() })
	pn.info.Agent = "pigo"
	pn.info.AgentSession = &proto.AgentSession{Agent: "pigo", ID: id}
	pn.info.AgentSessionID = id
	d.sessions = []*session{{id: "s1", project: "pr", panes: []*pane{pn}, focus: "p1"}}
	d.panes[pn.info.ID] = pn

	res, err := d.agentSessions(proto.AgentSessionsParams{Session: "s1", Pane: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Agent != "pigo" || res.Current != id || res.Note != "" || len(res.Sessions) != 1 {
		t.Fatalf("sessions = %+v", res)
	}
	if got := res.Sessions[0]; got.ID != id || got.Title != "Fix the tests" || got.Dir != dir {
		t.Errorf("session = %+v", got)
	}
}
