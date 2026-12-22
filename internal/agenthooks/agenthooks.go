// Package agenthooks installs what hooks a coding agent into Hyla, beside
// its skill: a hook in its settings, or a plugin of its own. `hyla skill
// setup` installs them, and hylad installs them when it sees an agent
// start without one: an agent that starts at its start is known to Hyla
// from its first session, without the user running a command.
package agenthooks

import (
	"hyla/internal/appdir"
	"hyla/internal/paths"

	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"hyla/internal/clilink"
	"hyla/internal/proto"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Integration is what Hyla installs in an agent, beside its skill, to
// hook it into Hyla: a hook in its settings, or a plugin of its own.
type Integration interface {
	// Name is the agent, as `hyla hook` takes it.
	Name() string
	// Path is where it goes.
	Path() string
	// State is "current", "outdated" or "missing".
	State() string
	Install() error
	Remove() error
}

// Hooks returns what Hyla installs to hook agents into Hyla: for Claude
// Code, and for Codex, Pi, OpenCode and Pigo when they are installed (or
// named).
func Hooks(home, agent string) []Integration {
	dirOf := func(env string, def ...string) string {
		if d := os.Getenv(env); d != "" {
			return d
		}
		return filepath.Join(append([]string{home}, def...)...)
	}
	claude := dirOf("CLAUDE_CONFIG_DIR", ".claude")
	codex := dirOf("CODEX_HOME", ".codex")
	pi := dirOf("PI_CODING_AGENT_DIR", ".pi", "agent")
	opencode := filepath.Join(dirOf("XDG_CONFIG_HOME", ".config"), "opencode")
	pigo := dirOf("PIGO_HOME", ".pigo")
	installed := func(dir string) bool {
		st, err := os.Stat(dir)
		return err == nil && st.IsDir()
	}
	all := []struct {
		agent, dir string
		it         Integration
	}{
		{"claude", claude, AgentHook{Agent: "claude", File: filepath.Join(claude, "settings.json")}},
		{"codex", codex, AgentHook{Agent: "codex", File: filepath.Join(codex, "hooks.json")}},
		{"pi", pi, AgentPlugin{Agent: "pi", Dir: filepath.Join(pi, "extensions"), Files: map[string]string{"hyla.ts": "agents/pi.ts"}}},
		{"opencode", opencode, AgentPlugin{Agent: "opencode", Dir: filepath.Join(opencode, "plugins", "hyla"), Own: true, Files: map[string]string{
			"package.json": "agents/opencode/package.json", "index.js": "agents/opencode/index.js", "tui.js": "agents/opencode/tui.js",
		}}},
		{"pigo", pigo, AgentHook{Agent: "pigo", File: filepath.Join(pigo, "config.json")}},
	}
	var out []Integration
	for _, a := range all {
		switch {
		case agent == a.agent,
			a.agent == "claude" && agent == "",
			a.agent != "claude" && (agent == "" || agent == "agents") && installed(a.dir):
			out = append(out, a.it)
		}
	}
	return out
}

// For returns the hook Hyla installs for an agent, as Hyla names it in a
// pane, or nil when Hyla installs none for it.
func For(home, agent string) Integration {
	switch agent {
	case "claude", "codex", "pi", "opencode", "pigo":
	default:
		return nil
	}
	for _, it := range Hooks(home, agent) {
		if it.Name() == agent {
			return it
		}
	}
	return nil
}

// Ensure installs the agent's hook, unless it is current.
func Ensure(home, agent string) bool {
	it := For(home, agent)
	if it == nil || it.State() == "current" {
		return false
	}
	return it.Install() == nil
}

// AgentHook is a hook Hyla installs in an agent's settings: a SessionStart
// command running `hyla hook <agent>`.
type AgentHook struct {
	Agent string // as `hyla hook` takes it: "claude", "codex", "pigo"
	File  string // the JSON file holding the agent's hooks
}

func (h AgentHook) Name() string { return h.Agent }
func (h AgentHook) Path() string { return h.File }

//go:embed agents
var assets embed.FS

// Hyla is the hyla command of Hyla's own directory (package clilink),
// which stays where it is as Hyla updates.
func Hyla() string {
	exe := filepath.Join(appdir.Dir(), "bin", "hyla")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	return exe
}

// command is the hook's command line on an event: the hyla command of
// Hyla's own directory (package clilink), which stays where it is as
// Hyla updates.
func (h AgentHook) command(event string) string {
	if runtime.GOOS == "windows" {
		return `"` + Hyla() + `" ` + sub(event) + " " + h.Agent
	}
	return "'" + strings.ReplaceAll(Hyla(), "'", `'\''`) + "' " + sub(event) + " " + h.Agent
}

// events are the hook events Hyla's hooks run on: the start of an
// agent's session, and the end of each turn, whose answer goes to a
// Feishu chat that drives the agent; and, in Claude Code, the start and
// end of the subagents it gives its work to, which the Subagents view
// lists.
func (h AgentHook) events() []string {
	if h.Agent == "claude" {
		return []string{"SessionStart", "UserPromptSubmit", "Stop", "SubagentStart", "SubagentStop"}
	}
	if h.Agent == "pigo" {
		return []string{"SessionStart", "PreToolUse", "Stop"}
	}
	return []string{"SessionStart", "Stop"}
}

// sub is the hook command's subcommand of an event.
func sub(event string) string {
	if event == "Stop" {
		return "answer"
	}
	return "hook"
}

// State is "current", "outdated" (Hyla's hooks, of another command line,
// or not on every event) or "missing".
func (h AgentHook) State() string {
	b, err := os.ReadFile(h.File)
	if err != nil {
		return "missing"
	}
	settings, err := parseObject(b)
	if err != nil {
		return "missing"
	}
	installed, stale := 0, false
	for _, ev := range h.events() {
		if ev == "Stop" && !h.stops() {
			// An agent whose turn's end its hook can't tell has none.
			continue
		}
		current := false
		h.each(settings, ev, func(command string) {
			installed++
			if command == h.command(ev) {
				current = true
			} else {
				stale = true
			}
		})
		if !current {
			// An event Hyla's hooks run on, which has none: an install of
			// another version's, as before the subagents' events.
			stale = true
		}
	}
	switch {
	case installed == 0:
		return "missing"
	case stale:
		return "outdated"
	}
	return "current"
}

// each calls fn with the command of each of Hyla's hooks on an event.
func (h AgentHook) each(settings object, event string, fn func(command string)) {
	hooks, _ := parseObject(settings.get("hooks"))
	var groups []object
	json.Unmarshal(hooks.get(event), &groups)
	for _, g := range groups {
		var handlers []struct{ Type, Command string }
		json.Unmarshal(g.get("hooks"), &handlers)
		for _, hd := range handlers {
			if hd.Type == "command" && h.ours(hd.Command) {
				fn(hd.Command)
			}
		}
	}
}

// ours tells Hyla's hook commands, of this Hyla or another's: its hook at
// start, or its answer at a turn's end.
func (h AgentHook) ours(command string) bool {
	return strings.Contains(command, "hyla") &&
		(strings.HasSuffix(command, " hook "+h.Agent) || strings.HasSuffix(command, " answer "+h.Agent))
}

// Install puts the hooks in the agent's settings, in place of Hyla's
// others, keeping the rest of the file as it is.
func (h AgentHook) Install() error {
	LinkCLI()
	return h.edit(true)
}

// LinkCLI makes the hyla command that hooks and plugins run, should
// hylad not have made it yet.
func LinkCLI() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	bin := filepath.Join(appdir.Dir(), "bin")
	if clilink.Target(bin) == "" {
		clilink.Link(exe, bin)
	}
}

// Remove takes Hyla's hooks out of the agent's settings.
func (h AgentHook) Remove() error {
	if _, err := os.Stat(h.File); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return h.edit(false)
}

// edit puts Hyla's hooks on each event, or takes them out.
func (h AgentHook) edit(add bool) error {
	b, err := os.ReadFile(h.File)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	settings := object{}
	if len(bytes.TrimSpace(b)) > 0 {
		if settings, err = parseObject(b); err != nil {
			return fmt.Errorf("%s: %w", paths.ShortDir(h.File), err)
		}
	}
	hooks, err := parseObject(settings.get("hooks"))
	if err != nil {
		return fmt.Errorf("%s: hooks: %w", paths.ShortDir(h.File), err)
	}
	changed := false
	for _, ev := range h.events() {
		o, err := h.editEvent(hooks, ev, add)
		if err != nil {
			return err
		}
		if o == nil {
			continue
		}
		changed = true
		if len(o) > 2 {
			hooks = hooks.set(ev, o)
		} else {
			hooks = hooks.del(ev)
		}
	}
	if !changed {
		return nil
	}
	if len(hooks) > 0 {
		settings = settings.set("hooks", hooks.marshal())
	} else {
		settings = settings.del("hooks")
	}
	out := settings.marshal()
	pretty, err := jsonIndentRaw(out)
	if err != nil {
		return err
	}
	pretty = append(pretty, '\n')
	if bytes.Equal(pretty, b) {
		return nil
	}
	return writeFileAtomic(h.File, pretty)
}

// stops tells whether the agent's Stop hook says a turn's end for an
// answer file: of the agents Hyla hooks, Claude Code's and Pigo's say it.
func (h AgentHook) stops() bool { return h.Agent == "claude" || h.Agent == "pigo" }

// editEvent is an event's groups of hooks of Hyla's, or nil when they
// are as they should be: already there, alone, for add; none, for
// remove.
func (h AgentHook) editEvent(hooks object, event string, add bool) (json.RawMessage, error) {
	var groups []object
	if raw := hooks.get(event); raw != nil {
		if err := json.Unmarshal(raw, &groups); err != nil {
			return nil, fmt.Errorf("%s: hooks.%s: %w", paths.ShortDir(h.File), event, err)
		}
	}
	if event == "Stop" && !h.stops() {
		// An agent whose turn's end the hook can't tell, as Codex's: it
		// asks its question there, and an answer file is no question's.
		return nil, nil
	}
	// Else drop Hyla's handlers, and the groups they leave empty.
	kept, mine, exact := []object{}, 0, false
	for _, g := range groups {
		var handlers []json.RawMessage
		json.Unmarshal(g.get("hooks"), &handlers)
		n := len(handlers)
		handlers = slices.DeleteFunc(handlers, func(raw json.RawMessage) bool {
			var hd struct{ Type, Command string }
			json.Unmarshal(raw, &hd)
			ours := hd.Type == "command" && h.ours(hd.Command)
			if ours && hd.Command == h.command(event) && n == 1 {
				exact = true
			}
			return ours
		})
		mine += n - len(handlers)
		if n > 0 && len(handlers) == 0 {
			continue
		}
		if len(handlers) != n {
			g = g.set("hooks", marshal(handlers))
		}
		kept = append(kept, g)
	}
	if add && mine == 1 && exact || !add && mine == 0 {
		return nil, nil
	}
	groups = kept
	if add {
		handler := object{{"type", marshal("command")}, {"command", marshal(h.command(event))}, {"timeout", marshal(10)}}
		groups = append(groups, object{{"hooks", marshal([]object{handler})}})
	}
	return marshal(groups), nil
}

// AgentPlugin is a plugin Hyla installs for an agent: files of its own,
// in a directory the agent loads plugins from.
type AgentPlugin struct {
	Agent string
	Dir   string            // where the agent loads it from
	Files map[string]string // by name in Dir: the asset (package agents)
	Own   bool              // Dir is the plugin's alone, to remove with it
}

func (p AgentPlugin) Name() string { return p.Agent }

func (p AgentPlugin) Path() string {
	if p.Own || len(p.Files) != 1 {
		return p.Dir
	}
	for name := range p.Files {
		return filepath.Join(p.Dir, name)
	}
	return p.Dir
}

// content is a file as hyla writes it: the asset, with the hyla command
// it runs.
func (p AgentPlugin) content(asset string) []byte {
	b, _ := assets.ReadFile(asset)
	return bytes.ReplaceAll(b, []byte("__HYLA__"), marshal(Hyla()))
}

func (p AgentPlugin) State() string {
	same, there := 0, 0
	for name, asset := range p.Files {
		b, err := os.ReadFile(filepath.Join(p.Dir, name))
		if err != nil {
			continue
		}
		there++
		if bytes.Equal(b, p.content(asset)) {
			same++
		}
	}
	switch {
	case same == len(p.Files):
		return "current"
	case there == 0:
		return "missing"
	}
	return "outdated"
}

// Ours tells a plugin written to run this Hyla's hyla command, of this
// Hyla or an older one: not another Hyla's, as a development build's.
func (p AgentPlugin) Ours() bool {
	for name := range p.Files {
		if b, err := os.ReadFile(filepath.Join(p.Dir, name)); err == nil && bytes.Contains(b, marshal(Hyla())) {
			return true
		}
	}
	return false
}

func (p AgentPlugin) Install() error {
	LinkCLI()
	if err := os.MkdirAll(p.Dir, 0o755); err != nil {
		return err
	}
	for name, asset := range p.Files {
		if err := writeFileAtomic(filepath.Join(p.Dir, name), p.content(asset)); err != nil {
			return err
		}
	}
	return nil
}

func (p AgentPlugin) Remove() error {
	for name := range p.Files {
		if err := os.Remove(filepath.Join(p.Dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if p.Own {
		os.Remove(p.Dir) // if nothing else is in it
	}
	return nil
}

// WriteFileAtomic replaces a file whole, keeping its mode.
func WriteFileAtomic(path string, b []byte) error { return writeFileAtomic(path, b) }

// Marshal is raw JSON of a value.
func Marshal(v any) json.RawMessage { return marshal(v) }

// Object is a JSON object that keeps its keys' order.
type Object = object

// Member is a key and its value, in an Object.
type Member = member

// NewMember is a key and its value.
func NewMember(key string, v json.RawMessage) Member { return member{Key: key, Val: v} }

// NewObject is an Object of members, in their order.
func NewObject(m ...Member) Object { return object(m) }

// ParseObject reads a JSON object, and nil, without error, for a key an
// object has none of.
func ParseObject(b []byte) (Object, error) {
	if b == nil {
		return nil, nil
	}
	return parseObject(b)
}

// Get is an object's key's value, nil when it has none.
func (o object) Get(key string) json.RawMessage { return o.get(key) }

// Set is the object with a key's value set.
func (o object) Set(key string, v json.RawMessage) object { return o.set(key, v) }

// Del is the object without a key.
func (o object) Del(key string) object { return o.del(key) }

// Raw is the object as JSON.
func (o object) Raw() json.RawMessage { return o.marshal() }

// Pure hook helpers, exported for package cli's tests.

// ExtractHookWritePath is the path a tool writes, "" for tools that write none.
func ExtractHookWritePath(toolName string, raw json.RawMessage) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{"file_path", "target_file", "notebook_path", "path"} {
		if v, ok := m[k].(string); ok && v != "" && !strings.HasPrefix(toolName, "Read") && !strings.HasPrefix(toolName, "Grep") {
			return v
		}
	}
	return ""
}

// PreToolUseDecision is what a PreToolUse hook returns for res, and whether
// it has anything to say.
func PreToolUseDecision(res proto.PathClaimCheckResult) ([]byte, bool) {
	return preToolUseDecision(res)
}

// OneLine is text on one line, of n characters at most.
func OneLine(text string, n int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= n {
		return text
	}
	return text[:n] + "…"
}

// Command is a hook handler's command, and "" for one without it.
func (o object) Command() string {
	var command string
	if b, err := json.Marshal(o.get("command")); err == nil {
		_ = json.Unmarshal(b, &command)
	}
	return command
}

// jsonIndentRaw is raw as indented JSON, which must be one value.
func jsonIndentRaw(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
