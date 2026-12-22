package agenthooks

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hyla/internal/proto"
)

// Pigo's hook is installed in its config.json, alongside the hooks and
// keys it already has, and is the set of events Pigo answers.
func TestPigoHooks(t *testing.T) {
	home := t.TempDir()
	pigoDir := filepath.Join(home, ".pigo")
	if err := os.MkdirAll(pigoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PIGO_HOME", pigoDir)
	t.Setenv("HYLA_HOME", filepath.Join(home, ".hyla"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	cfg := filepath.Join(pigoDir, "config.json")
	existing := `{
  "model": "keep-me",
  "hooks": {
    "Stop": [
      {"hooks": [{"type": "command", "command": "/usr/bin/user-stop"}]}
    ]
  }
}
`
	if err := os.WriteFile(cfg, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	var pigo Integration
	for _, it := range Hooks(home, "pigo") {
		if it.Name() == "pigo" {
			pigo = it
		}
	}
	if pigo == nil {
		t.Fatal("no pigo hook")
	}
	if pigo.Path() != cfg {
		t.Errorf("hook path = %s, want %s", pigo.Path(), cfg)
	}
	if got := pigo.State(); got != "missing" {
		t.Errorf("state before install = %q", got)
	}
	if err := pigo.Install(); err != nil {
		t.Fatal(err)
	}
	if got := pigo.State(); got != "current" {
		t.Errorf("state after install = %q", got)
	}
	b, _ := os.ReadFile(cfg)
	s := string(b)
	for _, want := range []string{"keep-me", "/usr/bin/user-stop", "hook pigo", "answer pigo"} {
		if !strings.Contains(s, want) {
			t.Errorf("config lacks %q:\n%s", want, s)
		}
	}
	var raw struct {
		Hooks map[string]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{"SessionStart", "PreToolUse", "Stop"} {
		if _, ok := raw.Hooks[ev]; !ok {
			t.Errorf("no %s hook", ev)
		}
	}

	// The shared "agents" install finds Pigo when its directory exists.
	found := false
	for _, it := range Hooks(home, "") {
		if it.Name() == "pigo" {
			found = true
		}
	}
	if !found {
		t.Error("Hooks(home, \"\") lacks pigo when installed")
	}
	if For(home, "pigo") == nil {
		t.Error("For(pigo) = nil")
	}

	if err := pigo.Remove(); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(cfg)
	s = string(b)
	if strings.Contains(s, "hook pigo") || strings.Contains(s, "answer pigo") {
		t.Errorf("pigo hooks left after remove:\n%s", s)
	}
	if !strings.Contains(s, "/usr/bin/user-stop") || !strings.Contains(s, "keep-me") {
		t.Errorf("existing config lost:\n%s", s)
	}
}

// A SessionStart's output is shaped for the agent that reads it: Pigo
// takes a top-level additionalContext, Claude Code its hookSpecificOutput.
func TestSessionStartOutputShapes(t *testing.T) {
	b, err := sessionStartOutput("pigo", "hello")
	if err != nil {
		t.Fatal(err)
	}
	var pigo map[string]any
	if err := json.Unmarshal(b, &pigo); err != nil {
		t.Fatal(err)
	}
	if pigo["additionalContext"] != "hello" {
		t.Errorf("pigo output = %s", b)
	}
	if _, ok := pigo["hookSpecificOutput"]; ok {
		t.Errorf("pigo output carries Claude's field: %s", b)
	}

	b, err = sessionStartOutput("claude", "hello")
	if err != nil {
		t.Fatal(err)
	}
	var claude struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(b, &claude); err != nil {
		t.Fatal(err)
	}
	if claude.HookSpecificOutput.HookEventName != "SessionStart" || claude.HookSpecificOutput.AdditionalContext != "hello" {
		t.Errorf("claude output = %s", b)
	}
}

// Pigo's PreToolUse decision is a block with a reason, or context, in
// Pigo's hook output shape.
func TestPigoPreToolUseDecision(t *testing.T) {
	if _, ok := preToolUseDecisionFor("pigo", proto.PathClaimCheckResult{Allowed: true}); ok {
		t.Fatal("expected no output without conflicts")
	}
	conflict := []proto.PathClaim{{Pattern: "internal/auth/*", Mode: "block"}}
	deny, ok := preToolUseDecisionFor("pigo", proto.PathClaimCheckResult{Allowed: false, Conflicts: conflict, Message: "claimed"})
	if !ok || !strings.Contains(string(deny), `"decision":"block"`) || !strings.Contains(string(deny), "claimed") {
		t.Fatalf("deny = %s, %v", deny, ok)
	}
	warn, ok := preToolUseDecisionFor("pigo", proto.PathClaimCheckResult{Allowed: true, Conflicts: conflict, Message: "claimed"})
	if !ok || !strings.Contains(string(warn), `"additionalContext"`) || strings.Contains(string(warn), "decision") {
		t.Fatalf("warn = %s, %v", warn, ok)
	}
}

// runHookCmd runs HookCmd with stdin and returns its stdout.
func runHookCmd(t *testing.T, args []string, stdin string) string {
	t.Helper()
	oldIn, oldOut := os.Stdin, os.Stdout
	defer func() { os.Stdin, os.Stdout = oldIn, oldOut }()
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inW.WriteString(stdin); err != nil {
		t.Fatal(err)
	}
	inW.Close()
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin, os.Stdout = inR, outW
	err = HookCmd(args)
	outW.Close()
	os.Stdin, os.Stdout = oldIn, oldOut
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(outR)
	return string(b)
}

// Pigo names its hook event event_type, and its working directory
// project_dir; the session-start hook reads both.
func TestPigoHookCmdInput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HYLA_HOME", filepath.Join(home, ".hyla"))
	t.Setenv("HYLA_PANE", "pane-1")
	t.Setenv("HYLA_SESSION", "sess-1")
	out := runHookCmd(t, []string{"pigo"}, `{"event_type":"SessionStart","project_dir":"/tmp/repo","source":"startup"}`)
	var got map[string]string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output %q: %v", out, err)
	}
	if !strings.Contains(got["additionalContext"], "You are running in Hyla") {
		t.Errorf("additionalContext = %q", got["additionalContext"])
	}
	if strings.Contains(out, "hookSpecificOutput") {
		t.Errorf("pigo got Claude's hook output: %s", out)
	}
}
