package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func goalFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	return t.TempDir(), home
}

func goalWrite(t *testing.T, root, file, body string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGoalSession(t *testing.T) {
	root, home := goalFixture(t)
	const text = "实现用户登录\n--wait '$(echo unsafe)'"
	f := &flags{vals: map[string]string{}, pos: []string{text}}
	if _, err := goalSession(root, "plan", f); err == nil {
		t.Fatal("started without /goal")
	}
	goalWrite(t, home, ".agents/skills/goal/SKILL.md", "global")
	path := goalWrite(t, root, ".claude/skills/goal/SKILL.md", "project")
	for _, mode := range []string{"plan", "execute"} {
		args, err := goalSession(root, mode, f)
		if err != nil {
			t.Fatal(err)
		}
		if len(args) != 8 || args[0] != "new" || args[2] != root || args[5] != "--" || args[6] != "codex" || !strings.HasSuffix(args[7], text) || !strings.Contains(args[7], "/goal --"+mode) || !strings.Contains(args[7], strings.ReplaceAll(path, "\\", "\\\\")) {
			t.Fatalf("wrong launch %#v", args)
		}
	}
	if _, err := goalSession(root, "setup", f); err == nil {
		t.Fatal("started without setup skill")
	}
	goalWrite(t, home, ".codex/skills/goal-workflow-setup/SKILL.md", "setup")
	f.vals["agent"] = "claude"
	args, err := goalSession(root, "setup", f)
	if err != nil || args[6] != "claude" || !strings.Contains(args[7], "/goal-workflow-setup") {
		t.Fatalf("%v %v", args, err)
	}
	f.vals["agent"] = "unrecognized"
	if _, err := goalSession(root, "plan", f); !errors.Is(err, errUsage) {
		t.Fatalf("unknown agent: %v", err)
	}
}

func TestGoalResume(t *testing.T) {
	root, _ := goalFixture(t)
	f := &flags{vals: map[string]string{}}
	goalWrite(t, root, ".agents/skills/goal/SKILL.md", "router")
	if _, err := goalSession(root, "resume", f); err == nil {
		t.Fatal("resumed without checkpoint")
	}
	goalWrite(t, root, ".graph_state", "{}")
	if _, err := goalSession(root, "resume", f); err == nil {
		t.Fatal("resumed without /graph")
	}
	goalWrite(t, root, ".agents/skills/graph/SKILL.md", "graph")
	args, err := goalSession(root, "resume", f)
	if err != nil || !strings.Contains(args[7], ".graph_state") {
		t.Fatalf("%v %v", args, err)
	}
	goalWrite(t, root, ".loop-state.json", "{}")
	goalWrite(t, root, ".agents/skills/loop-it/SKILL.md", "loop")
	if _, err := goalSession(root, "resume", f); !errors.Is(err, errUsage) {
		t.Fatalf("ambiguous resume: %v", err)
	}
	f.vals["runner"] = "loop"
	args, err = goalSession(root, "resume", f)
	if err != nil || !strings.Contains(args[7], ".loop-state.json") || strings.Contains(args[7], ".graph_state") {
		t.Fatalf("%v %v", args, err)
	}
}

func TestGoalStatus(t *testing.T) {
	root, _ := goalFixture(t)
	var b bytes.Buffer
	if err := goalStatus(&b, root, false); err == nil {
		t.Fatal("status passed without skills")
	}
	goalWrite(t, root, ".agents/skills/goal/SKILL.md", "router")
	goalWrite(t, root, ".agents/skills/goal-workflow-setup/SKILL.md", "setup")
	goalWrite(t, root, "docs/agents/workflow.md", "contract")
	b.Reset()
	if err := goalStatus(&b, root, false); err != nil || !strings.Contains(b.String(), "No checkpoints") || !strings.Contains(b.String(), "Workflow contract") {
		t.Fatalf("%s: %v", b.String(), err)
	}
	goalWrite(t, root, ".loop-state.json", "{}")
	goalWrite(t, root, ".graph_state", "{}")
	goalWrite(t, root, ".agents/skills/goal/scripts/state.py", `import sys, os
assert sys.argv[2]=="--status" and os.path.isfile(sys.argv[1])
assert os.environ["GIT_OPTIONAL_LOCKS"] == "0"
if sys.argv[1]==".loop-state.json":
    print('{"reconcile":"dirty worktree"}')
elif sys.argv[1]==".graph_state":
    print('{"verified_tip":"abc"}')
`)
	b.Reset()
	if err := goalStatus(&b, root, false); err == nil || !strings.Contains(err.Error(), "--trust-project") || strings.Contains(b.String(), "verified_tip") {
		t.Fatalf("%s: %v", b.String(), err)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	b.Reset()
	if err := goalStatus(&b, root, true); err == nil || !strings.Contains(err.Error(), "unverified") || !strings.Contains(b.String(), "verified_tip") || !strings.Contains(b.String(), "dirty worktree") {
		t.Fatalf("%s: %v", b.String(), err)
	}
}
