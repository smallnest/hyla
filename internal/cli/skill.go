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
description: Drive terminal sessions in Hyla — start agents and commands in their own sessions or panes, here or on another machine, give each subagent of a swarm a pane of its own, type into them, wait for them, read their screens, and report your own status. Use when running inside Hyla ($HYLA_PANE is set) and the task needs another terminal, a long-running process, a parallel agent or swarm, or the user's attention.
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

## Hand work to another machine

The user may have added other machines to Hyla, each with a hylad of its
own: ` + "`hyla ls --all`" + ` lists the sessions here and on every one of them,
under the name that ` + "`-H`" + ` takes, before the command:

    hyla ls --all [--json]                    # every machine's sessions; a host out of reach says why
    hyla hosts                                # the machines, and their addresses
    hyla -H build new -n tests -d ~/code/app -- go test ./...
    hyla -H build new -n review -- claude     # an agent there
    hyla -H build prompt review "run the tests and fix them"
    hyla -H build wait review
    hyla -H build read review -n 80
    hyla -H build close review

Every command acting on sessions takes -H. An id or a name is of its own
machine's sessions: give the same -H each time you act on one. With -H,
your own session is no default target, so name one each time, even for
split or notify. Paths there are that machine's, and without -d a session
starts in its project's directory, or in the home. hyla focus, hyla do
and hyla browser drive the user's app, which a host may do only with its
Remote Control on, in Settings › Hosts: if it is off, say so rather than
work around it.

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

## Swarm: a pane for each subagent

When a job splits into parts that several subagents can do at the same
time, give each subagent a pane of its own rather than one pane taking
turns — one pane per subagent, each running its own agent:

    a=$(hyla split --down -- claude)          # one pane per subagent; prints its id
    b=$(hyla split "$a" --right -- claude)
    c=$(hyla split "$b" --right -- codex)
    hyla send "$a" "Own the API: …" --enter
    hyla send "$b" "Own the UI: …" --enter
    hyla send "$c" "Own the tests: …" --enter
    hyla wait "$a" --timeout 20m
    hyla read "$a" -n 60
    hyla close "$a"

Each brief stands alone — what to do, which files are its own, what to
report back — as a subagent in a pane has not seen your conversation.
Put what all of them must agree on the session context board (hyla context),
and claim the files each owns (hyla claim add), so they do not edit the same
ones. Wait for each, read what it reports, and close the panes when the
swarm is done with them.

## Etiquette

- Close what you started when it is done: ` + "`hyla close <target>`" + `.
- Never type into a pane you did not start unless the user asked.
- Exit status 3 means no such target, 4 that Hyla is not running.
`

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
	dirs, hooks := skillDirs(agent), hooksFor(agent)
	switch sub {
	case "show":
		fmt.Print(skillGuide)
		return nil
	case "status":
		for _, name := range sortedKeys(dirs) {
			fmt.Printf("%-8s skill  %-9s %s\n", name, skillState(dirs[name]), paths.ShortDir(dirs[name]))
		}
		for _, h := range hooks {
			fmt.Printf("%-8s hook   %-9s %s\n", h.Name(), h.State(), paths.ShortDir(h.Path()))
		}
		return nil
	case "setup", "remove":
		for _, name := range sortedKeys(dirs) {
			dir := dirs[name]
			switch {
			case f.set["dry"]:
				fmt.Printf("would %s %s (%s)\n", sub, paths.ShortDir(dir), name)
			case sub == "remove":
				if err := os.RemoveAll(dir); err != nil {
					return err
				}
				fmt.Printf("removed %s\n", paths.ShortDir(dir))
			default:
				if err := writeSkill(dir); err != nil {
					return err
				}
				fmt.Printf("installed %s (%s)\n", paths.ShortDir(dir), name)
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
			if err := applyPluginAgentIntegrations(manifest.DefaultStore(), agent, sub != "remove"); err != nil {
				return err
			}
		}
		if sub == "setup" && !f.set["dry"] && len(hooks) > 0 {
			fmt.Println("\nAgents started from now on in Hyla learn which session they're in.")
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
	return usageErr("hyla skill setup|show|status|remove [--agent claude|codex|pi|opencode|pigo|agents] [--dry-run]")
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
	b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	switch {
	case err != nil:
		return "missing"
	case string(b) != skillGuide:
		return "outdated"
	}
	return "current"
}

// skillFile is Hyla's own copy of the skill, in Hyla's directory, which
// each hyla rewrites as it runs (SyncSkill): the agents' SKILL.md links to
// it, so they read the skill of the Hyla installed, as it updates.
func skillFile() string { return filepath.Join(appdir.Dir(), "skills", "hyla", "SKILL.md") }

// syncSkillFile writes Hyla's own copy of the skill, unless it is current.
func syncSkillFile() error {
	if b, err := os.ReadFile(skillFile()); err == nil && string(b) == skillGuide {
		return nil
	}
	return agenthooks.WriteFileAtomic(skillFile(), []byte(skillGuide))
}

// writeSkill installs the skill in an agent's directory: its SKILL.md a
// link to Hyla's own copy. The directory is a real one, as agents list
// theirs and may pass over links to directories.
func writeSkill(dir string) error {
	if err := syncSkillFile(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := filepath.Join(dir, "SKILL.md")
	if t, err := os.Readlink(p); err == nil && t == skillFile() {
		return nil
	}
	os.Remove(p) // a copy, as older hylas wrote, or a link to another's
	if os.Symlink(skillFile(), p) == nil {
		return nil
	}
	// Where links need a right the user lacks (Windows, out of Developer
	// Mode): a copy, which SyncSkill keeps current.
	return agenthooks.WriteFileAtomic(p, []byte(skillGuide))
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
	for _, dir := range skillDirs("") {
		p := filepath.Join(dir, "SKILL.md")
		if t, err := os.Readlink(p); err == nil {
			if t == skillFile() {
				syncSkillFile()
			}
			continue // or another Hyla's
		}
		if b, err := os.ReadFile(p); err == nil && string(b) != skillGuide && adoptCopies() {
			writeSkill(dir)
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

// skillDirs returns where agents read skills: Claude Code's, and the
// shared one of Codex, OpenCode and others.
func skillDirs(agent string) map[string]string {
	home := paths.Home()
	claude := os.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = filepath.Join(home, ".claude")
	}
	all := map[string]string{
		"claude": filepath.Join(claude, "skills", "hyla"),
		"agents": filepath.Join(home, ".agents", "skills", "hyla"),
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
	State string // "current", "outdated" (or partly installed) or "missing"
}

// SkillStates returns the state of hyla's skill and hooks for each kind
// of agent.
func SkillStates() []SkillState {
	var out []SkillState
	for _, agent := range []string{"claude", "agents"} {
		dir := skillDirs(agent)[agent]
		states := []string{skillState(dir)}
		for _, h := range hooksFor(agent) {
			states = append(states, h.State())
		}
		st := "outdated"
		switch {
		case !slices.ContainsFunc(states, func(s string) bool { return s != "current" }):
			st = "current"
		case !slices.ContainsFunc(states, func(s string) bool { return s != "missing" }):
			st = "missing"
		}
		out = append(out, SkillState{Agent: agent, Dir: dir, State: st})
	}
	return out
}

// InstallSkill installs, or updates, hyla's skill and hooks for a kind of
// agent.
func InstallSkill(agent string) error {
	dir := skillDirs(agent)[agent]
	if dir == "" {
		return fmt.Errorf("no agent %q", agent)
	}
	if err := writeSkill(dir); err != nil {
		return err
	}
	for _, h := range hooksFor(agent) {
		if err := h.Install(); err != nil {
			return err
		}
	}
	return applyPluginAgentIntegrations(manifest.DefaultStore(), agent, true)
}

// RemoveSkill removes hyla's skill and hooks for a kind of agent.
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
	return os.RemoveAll(dir)
}
