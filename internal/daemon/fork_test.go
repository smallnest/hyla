package daemon

import (
	agentreg "hyla/internal/agents"

	"context"
	"encoding/json"
	"errors"
	"hyla/internal/proto"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCanForkSession(t *testing.T) {
	agentreg.SetPlugin("com.example.forker", []agentreg.Meta{
		{ID: "forker", Name: "Forker", PluginID: "com.example.forker", ForkArgv: []string{"forker", "clone", "{session_id}"}},
		{ID: "plainagent", Name: "Plain", PluginID: "com.example.forker", ResumeArgv: []string{"plainagent", "--resume", "{session_id}"}},
	})
	t.Cleanup(func() { agentreg.SetPlugin("com.example.forker", nil) })

	cases := []struct {
		name string
		pane *proto.Pane
		want bool
	}{
		{"nil pane", nil, false},
		{"no agent session", &proto.Pane{ID: "p1", Status: proto.Idle}, false},
		{"exited pane", &proto.Pane{ID: "p1", Status: proto.Exited, AgentSession: &proto.AgentSession{Agent: "claude", ID: "sess-1"}}, false},
		{"browser pane", &proto.Pane{ID: "p1", URL: "https://example.com", AgentSession: &proto.AgentSession{Agent: "claude", ID: "sess-1"}}, false},
		{"file pane", &proto.Pane{ID: "p1", File: "/tmp/a.go", AgentSession: &proto.AgentSession{Agent: "claude", ID: "sess-1"}}, false},
		{"invalid session id", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "claude", ID: "../bad"}}, false},
		{"unsupported agent dsh", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "dsh", ID: "sess-1"}}, false},
		{"unsupported agent vim", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "vim", ID: "sess-1"}}, false},
		{"claude", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "claude", ID: "13b997c3-f8b3-4b3e-bb8a-ca1b5d1b9787"}}, true},
		{"codex", &proto.Pane{ID: "p1", Status: proto.Working, AgentSession: &proto.AgentSession{Agent: "codex", ID: "019a2b3c-4d5e"}}, true},
		{"codex without hook AgentSession", &proto.Pane{ID: "p1", Status: proto.Working, Agent: "codex"}, true},
		{"exited codex without hook AgentSession", &proto.Pane{ID: "p1", Status: proto.Exited, Agent: "codex"}, false},
		{"claude without hook AgentSession", &proto.Pane{ID: "p1", Status: proto.Working, Agent: "claude"}, true},
		{"exited claude without hook AgentSession", &proto.Pane{ID: "p1", Status: proto.Exited, Agent: "claude"}, false},
		{"pigo without hook AgentSession", &proto.Pane{ID: "p1", Status: proto.Idle, Agent: "pigo"}, true},
		{"exited pigo without hook AgentSession", &proto.Pane{ID: "p1", Status: proto.Exited, Agent: "pigo"}, false},
		{"opencode without hook AgentSession", &proto.Pane{ID: "p1", Status: proto.Idle, Agent: "opencode"}, false},
		{"pi", &proto.Pane{ID: "p1", Status: proto.Waiting, AgentSession: &proto.AgentSession{Agent: "pi", ID: "0f3c2a1b-8e9d"}}, true},
		{"pigo", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "pigo", ID: "20261222-100000-000001"}}, true},
		{"opencode", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "opencode", ID: "ses_ea7b9b964ffemfrVYxK9yw55Gz"}}, true},
		{"agy", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "agy", ID: "f6999341-108b-450b-9087-3ae193332eed"}}, true},
		{"gemini, which runs as agy", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "gemini", ID: "f6999341-108b-450b-9087-3ae193332eed"}}, true},
		{"qwen, which runs as agy", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "qwen", ID: "f6999341-108b-450b-9087-3ae193332eed"}}, true},
		{"an agent of another kind, of no ID a hook told", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "aider", ID: ""}}, false},
		{"antigravity", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "antigravity", ID: "f6999341-108b-450b-9087-3ae193332eed"}}, true},
		{"plugin agent with fork argv", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "forker", ID: "abc-123"}}, true},
		{"plugin agent without fork argv", &proto.Pane{ID: "p1", Status: proto.Idle, AgentSession: &proto.AgentSession{Agent: "plainagent", ID: "abc-123"}}, false},
	}
	for _, tc := range cases {
		if got := tc.pane.CanForkSession(); got != tc.want {
			t.Errorf("%s: CanForkSession() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestResolveForkCommand(t *testing.T) {
	orig := runOpenCodeFork
	t.Cleanup(func() { runOpenCodeFork = orig })

	for _, tc := range []struct {
		agent string
		id    string
		want  []string
	}{
		{"claude", "13b997c3-f8b3", []string{"claude", "--resume", "13b997c3-f8b3", "--fork-session"}},
		{"codex", "019a2b3c-4d5e", []string{"codex", "fork", "019a2b3c-4d5e"}},
		{"pi", "0f3c2a1b-8e9d", []string{"pi", "--fork", "0f3c2a1b-8e9d"}},
		{"pigo", "20261222-100000-000001", []string{"pigo", "--resume", "20261222-100000-000001", "--fork-session"}},
		{"agy", "f6999341-108b", []string{"agy", "--resume", "f6999341-108b"}},
		{"antigravity", "f6999341-108b", []string{"agy", "--resume", "f6999341-108b"}},
		{"gemini", "f6999341-108b", []string{"agy", "--resume", "f6999341-108b"}},
		{"qwen", "f6999341-108b", []string{"agy", "--resume", "f6999341-108b"}},
	} {
		got, err := resolveForkCommand(context.Background(), &proto.AgentSession{Agent: tc.agent, ID: tc.id}, "/repo")
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.agent, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.agent, got, tc.want)
		}
	}

	// A plugin agent with a fork argv of its own.
	agentreg.SetPlugin("com.example.forker", []agentreg.Meta{{
		ID:       "forker",
		Name:     "Forker",
		PluginID: "com.example.forker",
		ForkArgv: []string{"forker", "clone", "{session_id}"},
	}})
	t.Cleanup(func() { agentreg.SetPlugin("com.example.forker", nil) })
	gotPl, err := resolveForkCommand(context.Background(), &proto.AgentSession{Agent: "forker", ID: "abc-123"}, "/repo")
	if err != nil {
		t.Fatalf("forker: unexpected error: %v", err)
	}
	if want := []string{"forker", "clone", "abc-123"}; !slices.Equal(gotPl, want) {
		t.Errorf("forker: got %v, want %v", gotPl, want)
	}

	// OpenCode v2: server returns forked child session ID.
	var gotID, gotDir string
	runOpenCodeFork = func(_ context.Context, id, dir string) (string, error) {
		gotID, gotDir = id, dir
		return "ses_child_456", nil
	}
	got, err := resolveForkCommand(context.Background(), &proto.AgentSession{Agent: "opencode", ID: "ses_parent_123"}, "/repo/wt")
	if err != nil {
		t.Fatalf("opencode v2 error: %v", err)
	}
	if gotID != "ses_parent_123" || gotDir != "/repo/wt" {
		t.Errorf("opencode hook args = (%q, %q), want (%q, %q)", gotID, gotDir, "ses_parent_123", "/repo/wt")
	}
	if want := []string{"opencode", "--session", "ses_child_456"}; !slices.Equal(got, want) {
		t.Errorf("opencode v2 got %v, want %v", got, want)
	}

	// OpenCode v1 fallback: legacy CLI without `api` subcommand.
	runOpenCodeFork = func(context.Context, string, string) (string, error) {
		return "", errOpenCodeLegacyCLI
	}
	got, err = resolveForkCommand(context.Background(), &proto.AgentSession{Agent: "opencode", ID: "ses_parent_123"}, "/repo")
	if err != nil {
		t.Fatalf("opencode v1 fallback error: %v", err)
	}
	if want := []string{"opencode", "--session", "ses_parent_123", "--fork"}; !slices.Equal(got, want) {
		t.Errorf("opencode v1 fallback got %v, want %v", got, want)
	}

	// OpenCode error propagates.
	runOpenCodeFork = func(context.Context, string, string) (string, error) {
		return "", errors.New("server unreachable")
	}
	if _, err := resolveForkCommand(context.Background(), &proto.AgentSession{Agent: "opencode", ID: "ses_parent_123"}, "/repo"); err == nil {
		t.Error("expected opencode error to propagate")
	}

	// Unsupported or unsafe session ID rejected.
	for _, bad := range []*proto.AgentSession{
		nil,
		{Agent: "claude", ID: "bad;id"},
		{Agent: "dsh", ID: "sess-1"},
	} {
		if _, err := resolveForkCommand(context.Background(), bad, "/repo"); err == nil {
			t.Errorf("expected error for %+v", bad)
		}
	}
}

func TestPaneForkRPC(t *testing.T) {
	d := testDaemon(t)
	dir := d.projects[0].Dir
	worktreeDir := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(worktreeDir, 0o755); err != nil {
		t.Fatal(err)
	}

	ses, err := d.create(proto.CreateParams{Project: "pr", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	pID := ses.Panes[0].ID

	// Pane without AgentSession fails cleanly.
	rawBad, _ := json.Marshal(proto.ForkParams{Pane: pID})
	if _, err := d.call(nil, "pane.fork", rawBad); err == nil {
		t.Fatal("expected pane.fork on pane without agent session to fail")
	}

	// Set a forkable agent session in a worktree (ProcessDir).
	pn := d.findPane(pID)
	pn.mu.Lock()
	pn.info.ProcessDir = worktreeDir
	pn.info.Agent = "claude"
	pn.info.AgentSession = &proto.AgentSession{Agent: "claude", ID: "sess-abc-123"}
	pn.info.AgentSessionID = "sess-abc-123"
	pn.mu.Unlock()

	rawOK, _ := json.Marshal(proto.ForkParams{Pane: pID})
	res, err := d.call(nil, "pane.fork", rawOK)
	if err != nil {
		t.Fatalf("pane.fork failed: %v", err)
	}
	ns, ok := res.(proto.Session)
	if !ok {
		t.Fatalf("unexpected result type %T", res)
	}
	if len(ns.Panes) != 2 {
		t.Fatalf("expected 2 panes after fork, got %d", len(ns.Panes))
	}
	forked := ns.PaneByID(ns.Focus)
	if forked == nil || forked.ID == pID {
		t.Fatalf("expected focus on newly forked pane, got %+v", forked)
	}
	if want := "claude --resume sess-abc-123 --fork-session"; strings.Join(forked.Command, " ") != want {
		t.Errorf("forked command = %q, want %q", strings.Join(forked.Command, " "), want)
	}
	if forked.Dir != worktreeDir {
		t.Errorf("forked dir = %q, want %q", forked.Dir, worktreeDir)
	}
	if forked.AgentSession != nil {
		t.Errorf("expected new forked pane to start without parent's AgentSession, got %+v", forked.AgentSession)
	}
	if ns.Layout == nil || !ns.Layout.Row {
		t.Errorf("expected default right split (Row layout), got %+v", ns.Layout)
	}
}

func TestIsOpenCodeLegacyOutput(t *testing.T) {
	cases := []struct {
		name   string
		output string
		want   bool
	}{
		{
			name: "opencode 1.x yargs help dump",
			output: `Commands:
  opencode [project]  start opencode tui
  opencode session    manage sessions

Options:
  -s, --session  session id to continue
      --fork     fork the session when continuing`,
			want: true,
		},
		{
			name:   "explicit unknown command",
			output: "error: unknown command: api",
			want:   true,
		},
		{
			name:   "explicit unknown subcommand",
			output: "Unknown subcommand 'api'",
			want:   true,
		},
		{
			name:   "explicit unexpected argument",
			output: "error: unexpected argument 'api' found",
			want:   true,
		},
		{
			name: "opencode v2 help with api subcommand",
			output: `Commands:
  opencode api   call server API
Options:
  --fork`,
			want: false,
		},
		{
			name:   "json error from server",
			output: `{"error":"session not found"}`,
			want:   false,
		},
		{
			name:   "connection refused",
			output: "connection refused",
			want:   false,
		},
	}
	for _, tc := range cases {
		if got := isOpenCodeLegacyOutput(tc.output); got != tc.want {
			t.Errorf("%s: isOpenCodeLegacyOutput = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAgyConversationFromPath(t *testing.T) {
	cases := []struct {
		path     string
		wantID   string
		wantPrio int
	}{
		{"/Users/u/.gemini/antigravity-cli/presence/2859d64d-df68-4d7c-ac4c-1e1cb49256ad.lock", "2859d64d-df68-4d7c-ac4c-1e1cb49256ad", 2},
		{"/Users/presence/.gemini/antigravity-cli/presence/531fdd28-a20e-4fbc-9b17-1d984e1c74b6.lock", "531fdd28-a20e-4fbc-9b17-1d984e1c74b6", 2},
		{"/Users/presence/ai/hyla/bun.lock", "", 0},
		{"/Users/presence/.codex/auth.lock", "", 0},
		{"/Users/u/.gemini/antigravity-cli/conversations/2859d64d-df68-4d7c-ac4c-1e1cb49256ad.db", "2859d64d-df68-4d7c-ac4c-1e1cb49256ad", 1},
		{"/Users/u/.gemini/antigravity-cli/conversation_summaries.db", "", 0},
		{"/Users/u/.gemini/antigravity-cli/conversations/2859d64d-df68-4d7c-ac4c-1e1cb49256ad.db-wal", "", 0},
		{"/Users/u/.gemini/antigravity-cli/conversations/2859d64d-df68-4d7c-ac4c-1e1cb49256ad.db-shm", "", 0},
		{"/Users/u/.gemini/antigravity-cli/presence/bad;id.lock", "", 0},
	}
	for _, tc := range cases {
		gotID, gotPrio := agyConversationFromPath(tc.path)
		if gotID != tc.wantID || gotPrio != tc.wantPrio {
			t.Errorf("agyConversationFromPath(%q) = (%q, %d), want (%q, %d)", tc.path, gotID, gotPrio, tc.wantID, tc.wantPrio)
		}
	}
}

func TestAgyPromptReady(t *testing.T) {
	cases := []struct {
		name   string
		screen string
		want   bool
	}{
		{
			name:   "signing in screen",
			screen: "Welcome to the Antigravity CLI.\nSigning in...\n────────\n>\n────────",
			want:   false,
		},
		{
			name:   "trust prompt",
			screen: "Do you trust the contents of this project?\n> Yes, I trust this folder",
			want:   false,
		},
		{
			name:   "ready prompt box",
			screen: "Antigravity CLI 1.5.18\n────────────────────────\n>\n────────────────────────",
			want:   true,
		},
		{
			name:   "ready prompt with advisory banner above",
			screen: "This conversation is already open in another instance. Use /fork.\n────────────────────────\n>\n────────────────────────",
			want:   true,
		},
	}
	for _, tc := range cases {
		if got := agyPromptReady(tc.screen); got != tc.want {
			t.Errorf("%s: agyPromptReady = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPaneForkAgyRPC(t *testing.T) {
	orig := startAgyFork
	t.Cleanup(func() { startAgyFork = orig })

	var triggeredPaneID string
	startAgyFork = func(pn *pane) {
		if pn != nil {
			triggeredPaneID = pn.info.ID
		}
	}

	d := testDaemon(t)
	dir := d.projects[0].Dir
	ses, err := d.create(proto.CreateParams{Project: "pr", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	pID := ses.Panes[0].ID

	pn := d.findPane(pID)
	pn.mu.Lock()
	pn.info.Agent = "agy"
	pn.info.AgentSession = &proto.AgentSession{Agent: "agy", ID: "2859d64d-df68-4d7c-ac4c-1e1cb49256ad"}
	pn.info.AgentSessionID = "2859d64d-df68-4d7c-ac4c-1e1cb49256ad"
	pn.mu.Unlock()

	raw, _ := json.Marshal(proto.ForkParams{Pane: pID})
	res, err := d.call(nil, "pane.fork", raw)
	if err != nil {
		t.Fatalf("pane.fork agy failed: %v", err)
	}
	ns := res.(proto.Session)
	forked := ns.PaneByID(ns.Focus)
	if forked == nil || forked.ID == pID {
		t.Fatalf("expected focus on newly forked pane, got %+v", forked)
	}
	if want := "agy --resume 2859d64d-df68-4d7c-ac4c-1e1cb49256ad"; strings.Join(forked.Command, " ") != want {
		t.Errorf("forked command = %q, want %q", strings.Join(forked.Command, " "), want)
	}
	if triggeredPaneID != forked.ID {
		t.Errorf("startAgyFork triggered on %q, want %q", triggeredPaneID, forked.ID)
	}
}

func TestPaneForkCodexFallbackRPC(t *testing.T) {
	orig := codexLatestSession
	t.Cleanup(func() { codexLatestSession = orig })

	d := testDaemon(t)
	dir := d.projects[0].Dir
	ses, err := d.create(proto.CreateParams{Project: "pr", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	pID := ses.Panes[0].ID

	pn := d.findPane(pID)
	pn.mu.Lock()
	pn.info.Agent = "codex"
	pn.info.AgentSession = nil
	pn.info.AgentSessionID = ""
	pn.mu.Unlock()

	// 1. Latest rollout found on disk: forks that exact session ID.
	codexLatestSession = func(gotDir string) string {
		if gotDir != dir {
			t.Errorf("codexLatestSession dir = %q, want %q", gotDir, dir)
		}
		return "019a2b3c-4d5e-7000-8000-123456789abc"
	}
	raw, _ := json.Marshal(proto.ForkParams{Pane: pID})
	res, err := d.call(nil, "pane.fork", raw)
	if err != nil {
		t.Fatalf("pane.fork codex rollout fallback failed: %v", err)
	}
	ns := res.(proto.Session)
	forked := ns.PaneByID(ns.Focus)
	if want := "codex fork 019a2b3c-4d5e-7000-8000-123456789abc"; strings.Join(forked.Command, " ") != want {
		t.Errorf("forked command = %q, want %q", strings.Join(forked.Command, " "), want)
	}

	// 2. No matching rollout found on disk: falls back to `codex fork --last`.
	codexLatestSession = func(string) string { return "" }
	res2, err := d.call(nil, "pane.fork", raw)
	if err != nil {
		t.Fatalf("pane.fork codex --last fallback failed: %v", err)
	}
	ns2 := res2.(proto.Session)
	forked2 := ns2.PaneByID(ns2.Focus)
	if want := "codex fork --last"; strings.Join(forked2.Command, " ") != want {
		t.Errorf("forked command = %q, want %q", strings.Join(forked2.Command, " "), want)
	}
}

func TestPaneForkClaudeAndPigoFallbackRPC(t *testing.T) {
	for _, tc := range []struct {
		agent string
		want  string
	}{
		{"claude", "claude --continue --fork-session"},
		{"pigo", "pigo --continue --fork-session"},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			d := testDaemon(t)
			dir := d.projects[0].Dir
			ses, err := d.create(proto.CreateParams{Project: "pr", Dir: dir})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { d.removeSession(ses.ID) })
			pID := ses.Panes[0].ID

			pn := d.findPane(pID)
			pn.mu.Lock()
			pn.info.Agent = tc.agent
			pn.info.AgentSession = nil
			pn.info.AgentSessionID = ""
			pn.mu.Unlock()

			raw, _ := json.Marshal(proto.ForkParams{Pane: pID})
			res, err := d.call(nil, "pane.fork", raw)
			if err != nil {
				t.Fatalf("pane.fork %s fallback failed: %v", tc.agent, err)
			}
			ns := res.(proto.Session)
			forked := ns.PaneByID(ns.Focus)
			if got := strings.Join(forked.Command, " "); got != tc.want {
				t.Errorf("forked command = %q, want %q", got, tc.want)
			}
		})
	}
}
