package agenthooks

import (
	"encoding/json"
	"strings"
	"testing"

	"hyla/internal/proto"
)

// These cover what an agent runs as its hook: the paths a tool writes, what
// a pre-tool-use hook answers when a path is claimed, and the context a
// prompt submit hands the agent. They were the tests of cli's copies, which
// no binary calls any more; the code they cover is this package's.

func TestExtractHookWritePath(t *testing.T) {
	tests := []struct {
		tool string
		raw  string
		want string
	}{
		{"Read", `{"file_path":"internal/auth/token.go"}`, ""},
		{"Grep", `{"path":"internal/auth"}`, ""},
		{"Write", `{"file_path":"internal/auth/token.go"}`, "internal/auth/token.go"},
		{"edit_file", `{"target_file":"cmd/hyla/main.go"}`, "cmd/hyla/main.go"},
		{"NotebookEdit", `{"notebook_path":"notebooks/demo.ipynb"}`, "notebooks/demo.ipynb"},
	}
	for _, tc := range tests {
		got := ExtractHookWritePath(tc.tool, json.RawMessage(tc.raw))
		if got != tc.want {
			t.Errorf("ExtractHookWritePath(%q, %s) = %q, want %q", tc.tool, tc.raw, got, tc.want)
		}
	}
}

func TestPreToolUseDecision(t *testing.T) {
	// No conflict emits nothing.
	if _, ok := preToolUseDecision(proto.PathClaimCheckResult{Allowed: true}); ok {
		t.Fatal("expected no output when no conflicts")
	}

	// Warn emits additionalContext without denying.
	warnBytes, ok := preToolUseDecision(proto.PathClaimCheckResult{
		Allowed:   true,
		Conflicts: []proto.PathClaim{{Pattern: "internal/auth/*", Mode: "warn"}},
		Message:   `claude claimed "internal/auth/*" [warn]`,
	})
	if !ok || !strings.Contains(string(warnBytes), "additionalContext") || strings.Contains(string(warnBytes), `"deny"`) {
		t.Fatalf("unexpected warn payload: %s", warnBytes)
	}

	// Block emits permissionDecision=deny.
	denyBytes, ok := preToolUseDecision(proto.PathClaimCheckResult{
		Allowed:   false,
		Conflicts: []proto.PathClaim{{Pattern: "internal/auth/*", Mode: "block"}},
		Message:   `codex claimed "internal/auth/*" [block]`,
	})
	if !ok || !strings.Contains(string(denyBytes), `"permissionDecision":"deny"`) {
		t.Fatalf("unexpected deny payload: %s", denyBytes)
	}
}

func TestUserPromptSubmitContextDelta(t *testing.T) {
	if _, ok := userPromptSubmitOutput(proto.ContextDeltaResult{}); ok {
		t.Fatal("expected zero output when delta is empty")
	}
	out, ok := userPromptSubmitOutput(proto.ContextDeltaResult{
		SessionID: "ses_1",
		Rev:       2,
		Entries: []proto.ContextEntry{
			{
				Key:         "arch",
				AuthorAgent: "claude",
				AuthorPane:  "p1",
				Content:     "Use SQLite WAL mode",
				Files:       []string{"store.go"},
			},
		},
	})
	if !ok {
		t.Fatal("expected UserPromptSubmit output for non-empty delta")
	}
	s := string(out)
	for _, want := range []string{`"hookEventName":"UserPromptSubmit"`, "hyla-session-context", "Use SQLite WAL mode", "store.go"} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in output %s", want, s)
		}
	}
}

func TestUserPromptSubmitSwarmDelta(t *testing.T) {
	if got := FormatSwarmDelta(proto.SwarmBoardResult{SwarmID: "sw_1", Member: "coordinator"}); got != "" {
		t.Fatalf("expected empty swarm delta with no unread messages, got %q", got)
	}
	out, ok := userPromptSubmitCombinedOutput(
		proto.ContextDeltaResult{
			SessionID: "ses_1",
			Entries:   []proto.ContextEntry{{Key: "api", Content: "REST v2"}},
		},
		proto.SwarmBoardResult{
			SwarmID: "sw_1",
			Title:   "Auth refactor",
			Member:  "coordinator",
			Messages: []proto.SwarmMessage{
				{Seq: 5, From: "backend", Channel: "auth", Body: "@coordinator JWT tests pass"},
			},
		},
	)
	if !ok {
		t.Fatal("expected combined UserPromptSubmit output")
	}
	s := string(out)
	for _, want := range []string{"hyla-session-context", "REST v2", "hyla-swarm", `id=\"sw_1\"`, "#5", "#auth", "@backend", "JWT tests pass"} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q in output %s", want, s)
		}
	}
}

func TestShouldRunSessionStart(t *testing.T) {
	cases := []struct {
		name                         string
		agent, pane, event, agentID  string
		session                      string
		want                         bool
	}{
		{"codex empty HYLA_PANE with session", "codex", "", "SessionStart", "", "019a-sess", true},
		{"codex empty HYLA_PANE without session", "codex", "", "SessionStart", "", "", false},
		{"claude empty HYLA_PANE with session", "claude", "", "SessionStart", "", "sess-1", false},
		{"claude with HYLA_PANE", "claude", "p1", "SessionStart", "", "sess-1", true},
		{"codex subagent skipped", "codex", "", "SessionStart", "sub-1", "019a-sess", false},
		{"non-SessionStart skipped", "codex", "", "Stop", "", "019a-sess", false},
	}
	for _, tc := range cases {
		if got := shouldRunSessionStart(tc.agent, tc.pane, tc.event, tc.agentID, tc.session); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
