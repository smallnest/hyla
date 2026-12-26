package cli

import (
	"errors"
	"hyla/internal/paths"

	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"hyla/internal/agenthooks"
)

func TestSkillLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need Developer Mode on Windows: a copy then")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HYLA_HOME", filepath.Join(home, "hyla"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	adopt := adoptCopies
	adoptCopies = func() bool { return true }
	defer func() { adoptCopies = adopt }()
	claude := skillDirs("claude")["claude"]
	agents := skillDirs("agents")["agents"]

	// An older hyla's install: a copy, of another skill.
	os.MkdirAll(claude, 0o755)
	os.WriteFile(filepath.Join(claude, "SKILL.md"), []byte("# Legacy\n# Hyla\nUse $HYLA_PANE"), 0o644)
	SyncSkill()
	if t1, err := os.Readlink(filepath.Join(claude, "SKILL.md")); err != nil || t1 != skillFile() {
		t.Fatalf("the copy is no link to Hyla's own: %q %v", t1, err)
	}
	if skillState(claude) != "current" {
		t.Errorf("state %s", skillState(claude))
	}
	// SyncSkill installs nothing that isn't.
	if _, err := os.Stat(agents); err == nil {
		t.Errorf("SyncSkill installed %s", agents)
	}

	// Hyla updates: its own copy follows, and the install with it.
	os.WriteFile(skillFile(), []byte("of an older Hyla"), 0o644)
	if skillState(claude) != "outdated" {
		t.Errorf("state %s", skillState(claude))
	}
	SyncSkill()
	if b, _ := os.ReadFile(filepath.Join(claude, "SKILL.md")); string(b) != skillGuide {
		t.Errorf("the install reads %q", b)
	}

	if err := InstallSkill("agents"); err != nil {
		t.Fatal(err)
	}
	if t1, _ := os.Readlink(filepath.Join(agents, "SKILL.md")); t1 != skillFile() {
		t.Errorf("installed as %q", t1)
	}
	if err := RemoveSkill("agents"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(skillFile()); err != nil {
		t.Errorf("removing an install took Hyla's own copy: %v", err)
	}

	// Another Hyla's link, as the installed Hyla's to a development
	// build: SyncSkill leaves it, and so does a build that takes no copies.
	other := filepath.Join(home, "other", "SKILL.md")
	os.MkdirAll(filepath.Dir(other), 0o755)
	os.WriteFile(other, []byte("another Hyla's"), 0o644)
	os.Remove(filepath.Join(claude, "SKILL.md"))
	os.Symlink(other, filepath.Join(claude, "SKILL.md"))
	os.MkdirAll(agents, 0o755)
	os.WriteFile(filepath.Join(agents, "SKILL.md"), []byte("a copy"), 0o644)
	adoptCopies = func() bool { return false }
	SyncSkill()
	if t1, _ := os.Readlink(filepath.Join(claude, "SKILL.md")); t1 != other {
		t.Errorf("another Hyla's link taken: %q", t1)
	}
	if b, _ := os.ReadFile(filepath.Join(agents, "SKILL.md")); string(b) != "a copy" {
		t.Errorf("a build that takes no copies took one: %q", b)
	}

	// A plugin of an older hyla is made current; another Hyla's, or one
	// not there, stays as it is.
	pi := filepath.Join(home, ".pi", "agent")
	t.Setenv("PI_CODING_AGENT_DIR", pi)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	ts := filepath.Join(pi, "extensions", "hyla.ts")
	os.MkdirAll(filepath.Dir(ts), 0o755)
	os.WriteFile(ts, []byte(`run("/elsewhere/hyla-dev/bin/hyla")`), 0o644)
	SyncSkill()
	if b, _ := os.ReadFile(ts); string(b) != `run("/elsewhere/hyla-dev/bin/hyla")` {
		t.Errorf("another Hyla's plugin taken: %q", b)
	}
	os.WriteFile(ts, append([]byte("// older\nrun("), append(agenthooks.Marshal(agenthooks.Hyla()), ')')...), 0o644)
	SyncSkill()
	for _, it := range agenthooks.Hooks(paths.Home(), "pi") {
		if it.State() != "current" {
			t.Errorf("%s: %s", it.Name(), it.State())
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "opencode")); err == nil {
		t.Error("SyncSkill installed OpenCode's plugin")
	}
}

func TestSwarmSkillSetupSyncAndShow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need Developer Mode on Windows: a copy then")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HYLA_HOME", filepath.Join(home, "hyla"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	adopt := adoptCopies
	adoptCopies = func() bool { return true }
	defer func() { adoptCopies = adopt }()

	if _, ok := pluginSkillTargetDir("claude", "pane-swarm"); ok {
		t.Fatal("plugins must not overwrite built-in pane-swarm skill")
	}
	if _, ok := pluginSkillTargetDir("claude", "swarm"); !ok {
		t.Fatal("swarm should no longer be reserved against plugins")
	}
	if err := skillCmd([]string{"show", "pane-swarm"}); err != nil {
		t.Fatalf("skill show pane-swarm: %v", err)
	}
	if err := skillCmd([]string{"show", "unknown"}); !errors.Is(err, errUsage) {
		t.Fatalf("skill show unknown: want usage error, got %v", err)
	}

	// Simulate a legacy Hyla swarm symlink in agents and a third-party swarm skill in claude.
	legacyAgentsDir := skillDirsFor("agents", "swarm")["agents"]
	if err := os.MkdirAll(legacyAgentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(skillFileFor("swarm"), filepath.Join(legacyAgentsDir, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	thirdPartyClaudeDir := skillDirsFor("claude", "swarm")["claude"]
	if err := os.MkdirAll(thirdPartyClaudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(thirdPartyClaudeDir, "SKILL.md"), []byte("third-party swarm"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := InstallSkill("agents"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(legacyAgentsDir); !os.IsNotExist(err) {
		t.Fatalf("expected legacy Hyla swarm symlink dir removed, err=%v", err)
	}
	cleanupLegacySwarmSkill("claude")
	if b, err := os.ReadFile(filepath.Join(thirdPartyClaudeDir, "SKILL.md")); err != nil || string(b) != "third-party swarm" {
		t.Fatalf("cleanupLegacySwarmSkill touched third-party swarm skill: %q %v", b, err)
	}

	hylaDir := skillDirsFor("agents", "hyla")["agents"]
	swarmDir := skillDirsFor("agents", "pane-swarm")["agents"]
	if t1, err := os.Readlink(filepath.Join(hylaDir, "SKILL.md")); err != nil || t1 != skillFileFor("hyla") {
		t.Fatalf("hyla skill link = %q, %v", t1, err)
	}
	if t2, err := os.Readlink(filepath.Join(swarmDir, "SKILL.md")); err != nil || t2 != skillFileFor("pane-swarm") {
		t.Fatalf("pane-swarm skill link = %q, %v", t2, err)
	}

	// Removing pane-swarm/SKILL.md marks agents outdated, and SyncSkill restores it because hyla is ours.
	if err := os.Remove(filepath.Join(swarmDir, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	foundOutdated := false
	for _, st := range SkillStates() {
		if st.Agent == "agents" && st.State == "outdated" {
			foundOutdated = true
		}
	}
	if !foundOutdated {
		t.Fatalf("expected agents skill state to be outdated when pane-swarm skill is missing")
	}
	SyncSkill()
	if t2, err := os.Readlink(filepath.Join(swarmDir, "SKILL.md")); err != nil || t2 != skillFileFor("pane-swarm") {
		t.Fatalf("SyncSkill did not restore pane-swarm link: %q, %v", t2, err)
	}

	// Corrupting canonical pane-swarm copy is repaired by SyncSkill.
	if err := os.WriteFile(skillFileFor("pane-swarm"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	SyncSkill()
	if b, _ := os.ReadFile(filepath.Join(swarmDir, "SKILL.md")); string(b) != swarmSkillGuide {
		t.Fatalf("SyncSkill did not update pane-swarm skill content")
	}

	// RemoveSkill deletes both dirs but preserves canonical copies.
	if err := RemoveSkill("agents"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(swarmDir); !os.IsNotExist(err) {
		t.Fatalf("expected swarmDir removed, err=%v", err)
	}
	if _, err := os.Stat(skillFileFor("pane-swarm")); err != nil {
		t.Fatalf("RemoveSkill deleted canonical pane-swarm copy: %v", err)
	}
}

func TestSkillRoadmapWorkflows(t *testing.T) {
	for _, cmd := range []string{
		"universe start", "universe preview", "universe combine",
		"dream start", "dream review", "dream replay", "dream stop",
		"wormhole pack", "wormhole open", "swarm board", "swarm overview",
	} {
		name, _, _ := strings.Cut(cmd, " ")
		if !IsCommand(name) || !strings.Contains(skillGuide, "hyla "+cmd) {
			t.Errorf("missing command or workflow: %s", cmd)
		}
	}
	for _, flag := range []string{"--dry-run", "--at", "--max-tokens", "--max-cost-usd", "--max-memory-mb", "--max-cpu-percent"} {
		if !strings.Contains(skillGuide, flag) {
			t.Errorf("missing %s", flag)
		}
	}
	for _, old := range []string{"hyla hosts", "hyla -H", "hyla ls --all"} {
		if strings.Contains(skillGuide, old) {
			t.Errorf("obsolete example: %s", old)
		}
	}
	for _, sk := range builtinSkills {
		if (sk.name == "hyla" || sk.name == "pane-swarm") && !strings.Contains(sk.guide, "Session → Swarm Board") {
			t.Errorf("%s missing desktop board", sk.name)
		}
	}
}

func TestWorkflowSkillOwnership(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HYLA_HOME", filepath.Join(home, "hyla"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	for _, name := range []string{"hyla", "universe", "dream", "wormhole", "pane-swarm"} {
		sk, ok := lookupBuiltinSkill(name)
		if !ok || !strings.HasPrefix(sk.guide, "---\nname: "+name+"\n") || !strings.Contains(sk.guide, "hyla ") {
			t.Fatal(name)
		}
		if _, ok := pluginSkillTargetDir("agents", name); ok {
			t.Fatal(name)
		}
	}
	dir := skillDirsFor("agents", "dream")["agents"]
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(path, []byte("third-party"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := InstallSkill("agents"); err == nil || !strings.Contains(err.Error(), "dream") {
		t.Fatalf("conflict: %v", err)
	}
	SyncSkill()
	for _, sk := range builtinSkills {
		want := "current"
		if sk.name == "dream" {
			want = "conflict"
		}
		if got := skillStateFor(skillDirsFor("agents", sk.name)["agents"], sk); got != want {
			t.Fatalf("%s: %s", sk.name, got)
		}
	}
	sibling := filepath.Join(skillDirsFor("agents", "wormhole")["agents"], "notes.md")
	if err := os.WriteFile(sibling, []byte("notes"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveSkill("agents"); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{path: "third-party", sibling: "notes"} {
		if b, err := os.ReadFile(p); err != nil || string(b) != want {
			t.Fatalf("lost %s: %v", p, err)
		}
	}
}

func TestSharedSkillDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires symlinks")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HYLA_HOME", filepath.Join(home, "hyla"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	src := skillDirs("agents")["agents"]
	dst := skillDirs("claude")["claude"]
	if err := writeSkill(src); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, dst); err != nil {
		t.Fatal(err)
	}
	SyncSkill()
	if skillState(dst) != "current" {
		t.Fatal("shared main skill was not recognized")
	}
	sk, _ := lookupBuiltinSkill("dream")
	if skillStateFor(skillDirsFor("claude", "dream")["claude"], sk) != "current" {
		t.Fatal("missing workflow")
	}
	if err := removeSkillFor(dst, builtinSkills[0]); err != nil {
		t.Fatal(err)
	}
	if skillState(src) != "current" {
		t.Fatal("removed shared skill")
	}
	if err := os.Remove(filepath.Join(src, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if err := writeSkill(dst); err == nil {
		t.Fatal("wrote through a directory link")
	}
}
