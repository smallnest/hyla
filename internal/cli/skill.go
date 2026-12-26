package cli

import (
	"hyla/internal/appdir"
	"hyla/internal/paths"

	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"hyla/internal/agenthooks"
	"hyla/internal/plugins/manifest"
)

// skillGuide teaches a coding agent hyla: the skill `hyla skill setup`
// installs, from this binary, so that it follows hyla's updates.
const skillGuide = `---
name: hyla
description: Use inside Hyla ($HYLA_PANE) to drive sessions, run tests and servers, coordinate a Pane Swarm, compare implementations in Parallel Universe, schedule Dream Mode tasks, or transfer work with Agent Wormhole.
---

# Hyla

You run inside Hyla, a terminal whose sessions keep running in the
background. $HYLA_SESSION is your session and $HYLA_PANE your pane; the
` + "`hyla`" + ` command drives them. A target is a session or a pane id (a
prefix works), or a session's name; a session stands for its focused pane.

## Run something beside you

    hyla split --down -- npm run dev          # a pane under yours; prints its id
    hyla new -n review -- claude              # a session of its own
    hyla new -n tests -d ~/code/app -- go test ./...
    hyla split --url localhost:3000           # a browser pane, to show the user a page

## Drive it

    hyla send <target> "some text" --enter    # type, then press Enter
    hyla key <target> ctrl+c                  # enter, escape, up, tab, ctrl+d…
    hyla prompt <target> "run the tests"      # send + Enter, wait, print screen
    hyla wait <target> [--for idle,waiting,error,exited] [--timeout 10m]
    hyla wait <target> --exit                 # until its command ends; exits with its status
    hyla new --worktree <branch> -- claude    # an agent on a new branch, in a worktree of its own
    hyla events [target] [--for waiting,error] [--json]
                                              # a line per change, as it happens
    hyla history [query] [--json]             # agents' past conversations, to resume
    hyla resume <conversation>                # a session resuming one
    hyla read <target> [-n 40] [-a]           # the screen, or with scrollback
    hyla status <target> --json               # status, program, directory
    hyla ls                                   # every session and pane here

A pane's status is working, waiting (it needs the user), idle, error or
exited. ` + "`hyla wait`" + ` with no --for waits until it stops working. A
command such as a test run doesn't show as working: wait for it with --exit,
or start it with --wait, which exits with the command's status:

    pane=$(hyla split --down -- go test ./...)
    hyla wait "$pane" --exit || hyla read "$pane" -n 80
    hyla split --down --wait -- make build    # the same, in one step

## Choose a workflow

Check hyla help <command> for available flags and hyla actions for desktop
actions. If the installed CLI lacks a command or the daemon reports an
unknown method, explain the version mismatch. Run commands on the machine
that owns the pane, over SSH when remote. Use the existing daemon.

Match the user's intent in their language, even without a slash command.
Recommend the matching guide and explain the next step. Session → AI Workspace
can copy a prompt. Treat a request for advice as planning only.

- /universe — compare independent attempts at the same task (“给我三个方案”).
- /pane-swarm — divide complementary work (“帮我分工并行开发”).
- /dream — schedule isolated checks (“晚上帮我找问题”). Preview first.
- /wormhole — resume elsewhere (“换台机器继续”). Confirm scope before transfer.

If a guide is unavailable or belongs to another tool, read hyla skill show
<name> for Hyla's built-in instructions. Launch agents only within the user's
authorized scope. Replace placeholders such as <arena> with actual IDs.

## Agent Wormhole — continue a task on another machine

On the source, choose a new package directory outside the repository:

    hyla wormhole pack ../transfer --from "$HYLA_PANE" --task "Finish the failing login test"

For Git state alone, omit --from and pass --repo /path/to/project.
Inspect the package before any authorized transfer. It includes HEAD history,
staged and unstaged changes, non-ignored untracked files and optionally
timeline turns. These may contain secrets. Transfer the private directory
through an approved channel. On the destination, use a trusted package
and a new directory:

    hyla wormhole open ./transfer ./new-project

Append --agent claude to that command to start a fresh agent using
.git/hyla-context.json. The source keeps running. Coordinate edits to
avoid divergent copies. Running processes and submodule checkouts stay behind.

## Use a web page

A browser pane's page is yours to drive, as a user would, to check what
you built: open it with hyla split --url, then

    hyla browser open localhost:3000/todos     # go to a page, wait for it to load
    hyla browser snapshot                      # roles, names and refs: button "Add" [ref=e5]
    hyla browser click --ref e5                # click what a snapshot showed
    hyla browser type --ref e3 "Buy milk"      # fill a field (--enter submits)
    hyla browser click 'button[type=submit]'   # or name an element by CSS selector
    hyla browser wait --text "Welcome"         # or wait <selector>; --timeout 30s
    hyla browser text [selector]               # the page's text, or an element's
    hyla browser html [selector]
    hyla browser eval 'document.title'         # run JavaScript, print its value
    hyla browser screenshot -o /tmp/page.png   # shown or not, without the focus
    hyla browser back|forward|reload
    hyla browser cookies save state.json       # or load: Playwright's, or cookies.txt

Refs last until the page goes to another; one whose element is gone
fails: take a new snapshot.

With no target, hyla browser drives your session's browser pane; name
one (hyla browser <target> text) when there are several. It needs the app
open and Remote Control on, in Settings › Agents.

## Parallel Universe — compare alternatives

    hyla universe start --agents claude,codex --test "go test ./..." "Redesign the search page"
    hyla universe status <arena>
    hyla universe preview <arena> --pane
    hyla universe combine <arena> "Use A's filters with B's layout" --agent codex

Review the lane worktrees before running their scripts. Preview detects
the server or accepts --cmd 'npm run dev -- --port {port}'. Keep preview
running in a separate terminal. Compare checks, RSS, latency and responses.
Mirror only trusted lanes with test inputs. Clicks and requests can change
state, and URLs may include sensitive query strings. Ctrl+C stops preview.
Combine starts another worktree. Pick merges a winner and close discards
worktrees, so confirm the user's intent before either operation.

## Dream Mode — schedule isolated experiments

    hyla dream start --modes quality,testing --cmd "go test ./..." --at 23:00 --dry-run
    hyla dream ls
    hyla dream report <run> --pane
    hyla dream review <run> --json
    hyla dream replay <run> 1 --agent codex
    hyla dream stop <run>

Inspect the dry run first. Remove --dry-run to queue one run at the next
local 23:00 or omit --at to start now. Keep the daemon running. Tasks use
committed code in isolated worktrees and the agent's configured permissions.
Set --max-parallel and --max-minutes. With compatible ps, --max-memory-mb
and --max-cpu-percent sample each process tree. Claude alone supports
--max-tokens and --max-cost-usd per task. Token checks follow messages
and may overshoot. Review changes before integration. Replay starts a new
experiment. Session → Review Dreams shows task status, usage and branches.

## Tell the user

    hyla report working "Migrating the database" --progress 40
    hyla report blocked "Approve the production deploy?" --kind permission
    hyla report done "Deployed to staging"
    hyla notify "Need your API key to continue"

Reports are OSC 7501 sequences: Hyla shows them in its sidebar, and
notifies the user when you are blocked or done while they look elsewhere.
Report blocked only when you truly cannot go on without them.

## Share context between panes

    hyla context set api-contract "POST /v1/login returns {token}" --files auth.go
    hyla context note "Decided on JWT + refresh rotation"
    hyla context ls
    hyla handoff --to codex "Implement and test the endpoints above"

Entries on the session context board are injected incrementally into sibling
agent panes when context changes.

## Swarm: coordinate role workers across panes

When a job splits into distinct roles or parallel tracks, keep your current
pane ($HYLA_PANE) as the coordinator and run a Hyla Swarm across sibling panes:

    hyla swarm init "Refactor auth" --goal "Migrate sessions to JWT with tests"
    hyla swarm add api --role "Backend Engineer" --agent claude --files "internal/auth/*" "Implement JWT signing and middleware"
    hyla swarm add ui --role "Frontend Engineer" --agent codex --workspace worktree "Update login flow"
    hyla swarm add qa --role "Verifier" --agent agy "Run go test and report failures"
    hyla swarm status
    hyla swarm wait --mentions --timeout 20m
    hyla swarm board --unread
    hyla swarm send api "Switch expiry to 15m and re-run tests"
    hyla swarm overview --open
    hyla swarm done "Merged auth migration and verified tests"

For the desktop roster and recent posts, open Session → Swarm Board.
Refresh there or post as the user. For worker roles, stalls and cleanup,
see hyla skill show pane-swarm. Review and preserve worker changes before
closing panes or removing worktrees.

Every worker receives a standalone brief and its own pane (or worktree with
--workspace worktree), and shares a sequenced #seq message board with @mentions
and channels. Claim files with --files so sibling workers do not collide.
Workers report back with ` + "`hyla swarm post \"@coordinator ...\"`" + `. Close the
swarm with ` + "`hyla swarm done`" + ` (which keeps your coordinator pane open).

## Etiquette

- Close what you started when it is done: ` + "`hyla close <target>`" + `.
- Never type into a pane you did not start unless the user asked.
- Exit status 3 means no such target, 4 that Hyla is not running.
`

type builtinSkill struct {
	name  string
	guide string
}

var builtinSkills = []builtinSkill{
	{name: "hyla", guide: skillGuide},
	{name: "pane-swarm", guide: swarmSkillGuide},
	workflowSkill("universe", "Parallel Universe", "Compare competing implementations of one request in separate Hyla worktrees. Use for alternatives, not complementary roles.", "Agree on a shared check and available agents. For a request for ideas alone, outline options without launching workers."),
	workflowSkill("dream", "Dream Mode", "Plan or review a one-time Hyla experiment, such as overnight testing or quality checks.", "Confirm the local time, repository, checks and budget. Show a dry run before scheduling. For a review, list existing runs first."),
	workflowSkill("wormhole", "Agent Wormhole", "Package or reopen a Hyla task to continue development on another machine.", "Determine which machine and direction the user means. Confirm what may leave the source. Packing does not send anything."),
}

// Share the command examples with the main skill so the guides stay in sync.
func workflowSkill(name, section, description, first string) builtinSkill {
	_, body, ok := strings.Cut(skillGuide, "\n## "+section+" — ")
	if !ok {
		panic("missing skill section " + section)
	}
	body, _, _ = strings.Cut(body, "\n## ")
	title, steps, _ := strings.Cut(body, "\n")
	intro := first + " Run hyla help " + name + " on the pane's host to check compatibility. Use real IDs and adapt examples to this project. Only launch agents or change files within the user's authorized scope."
	return builtinSkill{name, "---\nname: " + name + "\ndescription: " + description + "\n---\n\n<!-- hyla-managed:" + name + " -->\n# " + section + " — " + title + "\n\n" + intro + "\n" + steps}
}

func skillNames() string {
	var names []string
	for _, sk := range builtinSkills {
		names = append(names, sk.name)
	}
	return strings.Join(names, "|")
}

func lookupBuiltinSkill(name string) (builtinSkill, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, sk := range builtinSkills {
		if sk.name == name {
			return sk, true
		}
	}
	return builtinSkill{}, false
}

func skillCmd(args []string) error {
	f, err := parse(args, map[string]string{"agent": "agent"}, map[string]string{"dry-run": "dry", "n": "dry"})
	if err != nil {
		return err
	}
	sub := "status"
	if len(f.pos) > 0 {
		sub = f.pos[0]
	}
	agent := strings.ToLower(f.vals["agent"])
	hooks := hooksFor(agent)
	switch sub {
	case "show":
		name := "hyla"
		if len(f.pos) > 1 {
			name = f.pos[1]
		}
		if len(f.pos) > 2 {
			return usageErr("hyla skill show [%s]", skillNames())
		}
		sk, ok := lookupBuiltinSkill(name)
		if !ok {
			return usageErr("unknown skill %q: want %s", name, skillNames())
		}
		fmt.Print(sk.guide)
		return nil
	case "status":
		for _, sk := range builtinSkills {
			dirs := skillDirsFor(agent, sk.name)
			for _, name := range sortedKeys(dirs) {
				fmt.Printf("%-8s %-10s %-9s %s\n", name, sk.name, skillStateFor(dirs[name], sk), paths.ShortDir(dirs[name]))
			}
		}
		for _, h := range hooks {
			fmt.Printf("%-8s %-10s %-9s %s\n", h.Name(), "hook", h.State(), paths.ShortDir(h.Path()))
		}
		return nil
	case "setup", "remove":
		for _, sk := range builtinSkills {
			dirs := skillDirsFor(agent, sk.name)
			for _, name := range sortedKeys(dirs) {
				dir := dirs[name]
				switch {
				case skillConflict(dir, sk):
					fmt.Printf("skipped %s (conflict)\n", paths.ShortDir(dir))
				case f.set["dry"]:
					fmt.Printf("would %s %s (%s)\n", sub, paths.ShortDir(dir), name)
				case sub == "remove":
					if err := removeSkillFor(dir, sk); err != nil {
						return err
					}
					fmt.Printf("removed %s\n", paths.ShortDir(dir))
				default:
					if err := writeSkillFor(dir, sk); err != nil {
						return err
					}
					fmt.Printf("installed %s (%s)\n", paths.ShortDir(dir), name)
				}
			}
		}
		for _, h := range hooks {
			switch {
			case f.set["dry"]:
				fmt.Printf("would %s the hook in %s (%s)\n", sub, paths.ShortDir(h.Path()), h.Name())
			case sub == "remove":
				if err := h.Remove(); err != nil {
					return err
				}
				fmt.Printf("removed the hook from %s\n", paths.ShortDir(h.Path()))
			default:
				if err := h.Install(); err != nil {
					return err
				}
				fmt.Printf("installed the hook in %s (%s)\n", paths.ShortDir(h.Path()), h.Name())
			}
		}
		if !f.set["dry"] {
			if sub == "setup" {
				cleanupLegacySwarmSkill(agent)
			}
			if err := applyPluginAgentIntegrations(manifest.DefaultStore(), agent, sub != "remove"); err != nil {
				return err
			}
		}
		if sub == "setup" && !f.set["dry"] && len(hooks) > 0 {
			fmt.Println("\nAgents started from now on in Hyla learn which session they're in and can use the installed workflow skills.")
			for _, h := range hooks {
				if note := map[string]string{
					"claude":   "Claude Code runs hooks only in folders you trust.",
					"codex":    "Codex asks you to approve a new hook: run /hooks in it.",
					"opencode": "OpenCode's background service loads plugins as it starts: run `opencode service restart` when no session is busy.",
				}[h.Name()]; note != "" {
					fmt.Println(note)
				}
			}
		}
		return nil
	}
	return usageErr("hyla skill setup|show [%s]|status|remove [--agent claude|codex|pi|opencode|pigo|agents] [--dry-run]", skillNames())
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func skillState(dir string) string {
	return skillStateFor(dir, builtinSkills[0])
}

// A skill directory may belong to another provider, even when its name
// matches a built-in. Shared directories can expose an existing Hyla link,
// but we must never create or remove files through a directory symlink.
func skillConflict(dir string, sk builtinSkill) bool {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return false
	}
	if err != nil {
		return true
	}
	p := filepath.Join(dir, "SKILL.md")
	if info.Mode()&os.ModeSymlink != 0 {
		target, e := os.Readlink(p)
		return e != nil || target != skillFileFor(sk.name)
	}
	if !info.IsDir() {
		return true
	}
	info, err = os.Lstat(p)
	if os.IsNotExist(err) {
		entries, e := os.ReadDir(dir)
		return e != nil || len(entries) > 0
	}
	if err != nil {
		return true
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t, e := os.Readlink(p)
		return e != nil || t != skillFileFor(sk.name)
	}
	if !info.Mode().IsRegular() {
		return true
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return true
	}
	body := string(b)
	if body == sk.guide || strings.Contains(body, "\n<!-- hyla-managed:"+sk.name+" -->\n") {
		return false
	}
	// Pre-marker copies shipped by older Hyla builds.
	return !(sk.name == "hyla" && strings.Contains(body, "\n# Hyla\n") && strings.Contains(body, "$HYLA_PANE") ||
		sk.name == "pane-swarm" && strings.Contains(body, "# Hyla Pane Swarm (/pane-swarm)"))
}

func removeSkillFor(dir string, sk builtinSkill) error {
	if skillConflict(dir, sk) {
		return nil
	}
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return nil
	}
	err := os.Remove(filepath.Join(dir, "SKILL.md"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	_ = os.Remove(dir) // only if empty
	return nil
}

func skillStateFor(dir string, sk builtinSkill) string {
	if skillConflict(dir, sk) {
		return "conflict"
	}
	b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	switch {
	case err != nil:
		return "missing"
	case string(b) != sk.guide:
		return "outdated"
	}
	return "current"
}

// skillFileFor is Hyla's own copy of a built-in skill, in Hyla's directory,
// which each hyla rewrites as it runs (SyncSkill): the agents' SKILL.md links
// to it, so they read the skill of the Hyla installed, as it updates.
func skillFileFor(name string) string { return filepath.Join(appdir.Dir(), "skills", name, "SKILL.md") }

func skillFile() string { return skillFileFor("hyla") }

// syncSkillFileFor writes Hyla's own copy of sk, unless it is current.
func syncSkillFileFor(sk builtinSkill) error {
	p := skillFileFor(sk.name)
	if b, err := os.ReadFile(p); err == nil && string(b) == sk.guide {
		return nil
	}
	return agenthooks.WriteFileAtomic(p, []byte(sk.guide))
}

func writeSkill(dir string) error {
	return writeSkillFor(dir, builtinSkills[0])
}

// writeSkillFor installs sk in an agent's directory: its SKILL.md a link to
// Hyla's own copy. The directory is a real one, as agents list theirs and may
// pass over links to directories.
func writeSkillFor(dir string, sk builtinSkill) error {
	if skillConflict(dir, sk) {
		return fmt.Errorf("skill conflict at %s", dir)
	}
	if err := syncSkillFileFor(sk); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target := skillFileFor(sk.name)
	p := filepath.Join(dir, "SKILL.md")
	if t, err := os.Readlink(p); err == nil && t == target {
		return nil
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	if os.Symlink(target, p) == nil {
		return nil
	}
	// Where links need a right the user lacks (Windows, out of Developer
	// Mode): a copy, which SyncSkill keeps current.
	return agenthooks.WriteFileAtomic(p, []byte(sk.guide))
}

// SyncSkill keeps what agents load of Hyla current with this hyla.
func SyncSkill() {
	syncSkillWithSnap(nil)
}

// SyncSkillPreload keeps agent skills/hooks current and returns the loaded
// plugin base snapshot if one was computed, avoiding redundant startup scans.
func SyncSkillPreload() *manifest.Snapshot {
	return syncSkillWithSnap(nil)
}

func syncSkillWithSnap(snap *manifest.Snapshot) *manifest.Snapshot {
	primary := builtinSkills[0]
	for _, agent := range []string{"claude", "agents"} {
		dir := skillDirsFor(agent, primary.name)[agent]
		if skillConflict(dir, primary) {
			continue
		}
		p := filepath.Join(dir, "SKILL.md")
		ours := false
		if t, err := os.Readlink(p); err == nil {
			if t == skillFileFor(primary.name) {
				syncSkillFileFor(primary)
				ours = true
			}
		} else if b, err := os.ReadFile(p); err == nil && adoptCopies() {
			ours = true
			if string(b) != primary.guide {
				writeSkillFor(dir, primary)
			}
		}
		for _, sk := range builtinSkills[1:] {
			cdir := skillDirsFor(agent, sk.name)[agent]
			if skillConflict(cdir, sk) {
				continue
			}
			cp := filepath.Join(cdir, "SKILL.md")
			if t, err := os.Readlink(cp); err == nil {
				if t == skillFileFor(sk.name) {
					syncSkillFileFor(sk)
				}
				continue // another Hyla's link
			}
			if !ours {
				continue // never install into an unconfigured agent dir
			}
			if b, err := os.ReadFile(cp); err == nil {
				if string(b) != sk.guide && adoptCopies() {
					writeSkillFor(cdir, sk)
				}
				continue
			}
			writeSkillFor(cdir, sk)
		}
		if ours {
			cleanupLegacySwarmSkill(agent)
		}
	}
	for _, it := range agenthooks.Hooks(paths.Home(), "") {
		switch it := it.(type) {
		case agenthooks.AgentPlugin:
			if it.Ours() && it.State() == "outdated" {
				it.Install()
			}
		case agenthooks.AgentHook:
			if adoptCopies() && it.State() == "outdated" {
				it.Install()
			}
		}
	}
	usedSnap, _ := syncExistingPluginAgentIntegrationsWithSnap(manifest.DefaultStore(), snap)
	return usedSnap
}

// adoptCopies tells the installed Hyla, which takes the skill's copies,
// from a development build or one of another $HYLA_HOME.
var adoptCopies = func() bool { return appdir.Name() == "hyla" && os.Getenv("HYLA_HOME") == "" }

// hooksFor returns the hooks that go with an --agent: Codex's, Pi's,
// OpenCode's and Pigo's with the skill they share.
func hooksFor(agent string) []agenthooks.Integration {
	switch agent {
	case "", "claude", "codex", "pi", "opencode", "pigo", "agents":
		return agenthooks.Hooks(paths.Home(), agent)
	}
	return nil
}

// skillDirs returns where agents read Hyla's primary skill.
func skillDirs(agent string) map[string]string {
	return skillDirsFor(agent, "hyla")
}

// skillDirsFor returns where agents read skillName: Claude Code's, and the
// shared one of Codex, OpenCode, Antigravity and others.
func skillDirsFor(agent, skillName string) map[string]string {
	home := paths.Home()
	claude := os.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = filepath.Join(home, ".claude")
	}
	all := map[string]string{
		"claude": filepath.Join(claude, "skills", skillName),
		"agents": filepath.Join(home, ".agents", "skills", skillName),
	}
	if agent = strings.ToLower(agent); agent != "" {
		if d, ok := all[agent]; ok {
			return map[string]string{agent: d}
		}
		if agent == "codex" || agent == "opencode" || agent == "pi" || agent == "pigo" {
			return map[string]string{"agents": all["agents"]}
		}
	}
	return all
}

// SkillState is where a skill for agents is, and whether it is current,
// with the hooks that go with it.
type SkillState struct {
	Agent string // "claude", or "agents" (Codex, OpenCode, Pi…)
	Dir   string
	State string // "current", "outdated" (or partly installed), "conflict" or "missing"
}

// SkillStates returns the state of hyla's built-in skills and hooks for each
// kind of agent.
func SkillStates() []SkillState {
	var out []SkillState
	for _, agent := range []string{"claude", "agents"} {
		dir := skillDirs(agent)[agent]
		var states []string
		for _, sk := range builtinSkills {
			states = append(states, skillStateFor(skillDirsFor(agent, sk.name)[agent], sk))
		}
		for _, h := range hooksFor(agent) {
			states = append(states, h.State())
		}
		st := "outdated"
		switch {
		case !slices.ContainsFunc(states, func(s string) bool { return s != "current" }):
			st = "current"
		case slices.Contains(states, "conflict"):
			st = "conflict"
		case !slices.ContainsFunc(states, func(s string) bool { return s != "missing" }):
			st = "missing"
		}
		out = append(out, SkillState{Agent: agent, Dir: dir, State: st})
	}
	return out
}

// InstallSkill installs, or updates, hyla's built-in skills and hooks for a
// kind of agent.
func InstallSkill(agent string) error {
	dir := skillDirs(agent)[agent]
	if dir == "" {
		return fmt.Errorf("no agent %q", agent)
	}
	var conflicts []string
	for _, sk := range builtinSkills {
		target := skillDirsFor(agent, sk.name)[agent]
		if skillConflict(target, sk) {
			conflicts = append(conflicts, sk.name)
			continue
		}
		if err := writeSkillFor(target, sk); err != nil {
			return err
		}
	}
	for _, h := range hooksFor(agent) {
		if err := h.Install(); err != nil {
			return err
		}
	}
	cleanupLegacySwarmSkill(agent)
	if err := applyPluginAgentIntegrations(manifest.DefaultStore(), agent, true); err != nil {
		return err
	}
	if len(conflicts) > 0 {
		return fmt.Errorf("skipped conflicting skills: %s", strings.Join(conflicts, ", "))
	}
	return nil
}

// cleanupLegacySwarmSkill removes the old ~/.claude/skills/swarm and
// ~/.agents/skills/swarm symlinks that an earlier Hyla created, leaving any
// user- or third-party-owned swarm skill untouched.
func cleanupLegacySwarmSkill(agent string) {
	legacyTarget := skillFileFor("swarm")
	for _, dir := range skillDirsFor(agent, "swarm") {
		p := filepath.Join(dir, "SKILL.md")
		if t, err := os.Readlink(p); err == nil && t == legacyTarget {
			_ = os.Remove(p)
			_ = os.Remove(dir) // removes dir only when empty
		}
	}
	_ = os.Remove(legacyTarget)
	_ = os.Remove(filepath.Dir(legacyTarget))
}

// RemoveSkill removes hyla's built-in skills and hooks for a kind of agent.
func RemoveSkill(agent string) error {
	dir := skillDirs(agent)[agent]
	if dir == "" {
		return fmt.Errorf("no agent %q", agent)
	}
	if err := applyPluginAgentIntegrations(manifest.DefaultStore(), agent, false); err != nil {
		return err
	}
	for _, h := range hooksFor(agent) {
		if err := h.Remove(); err != nil {
			return err
		}
	}
	for _, sk := range builtinSkills {
		if err := removeSkillFor(skillDirsFor(agent, sk.name)[agent], sk); err != nil {
			return err
		}
	}
	return nil
}
