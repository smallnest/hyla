// Package actions names what hyla's app does, for its menus, its command
// palette, the shortcuts the user rebinds in Settings, and `hyla do`,
// which runs them from a shell or an agent (Remote Control).
package actions

import (
	"runtime"
	"slices"
	"strings"
	"sync"
)

// Action is something the app does.
type Action struct {
	ID    string
	Title string
	Menu  string // the menu it shows in
	Keys  string // the default accelerator, as "CmdOrCtrl+Shift+D"; "" none
	// Remote tells that `hyla do` may run it: what needs no dialog or
	// focus of the user's.
	Remote bool
	// Global tells that its shortcut works in every app, as the system's
	// global shortcut, rather than as a key of the app's menus.
	Global bool
	// PluginID names the owning plugin when this action is registered by
	// a plugin; empty for built-in actions.
	PluginID string
	// NoPalette hides a plugin action from the command palette when
	// [[actions]].palette is false.
	NoPalette bool
	// When is an optional activation context expression for plugin actions
	// (e.g. "pane.terminal", "pane.agent", "session.selected").
	When string
}

// All are the app's actions, in their menus' order.
var All = []Action{
	{ID: "settings.open", Title: "Settings…", Menu: "Hyla", Keys: "CmdOrCtrl+,", Remote: true},
	{ID: "profile.save", Title: "Save Profile…", Menu: "Hyla"},
	{ID: "profile.load", Title: "Load Profile…", Menu: "Hyla"},
	{ID: "cli.install", Title: "Install Command Line Tool…", Menu: "Hyla"},
	{ID: "app.quitAll", Title: "Quit and End All Sessions…", Menu: "Hyla", Keys: "CmdOrCtrl+Alt+Q"},

	{ID: "project.open", Title: "Open Project…", Menu: "Session", Keys: "CmdOrCtrl+O"},
	{ID: "session.new", Title: "New Session", Menu: "Session", Keys: "CmdOrCtrl+T", Remote: true},
	{ID: "session.newHome", Title: "New Session in Home", Menu: "Session", Keys: "CmdOrCtrl+Shift+T", Remote: true},
	{ID: "session.newWorktree", Title: "New Session in Worktree", Menu: "Session", Keys: "CmdOrCtrl+Alt+T", Remote: true},
	{ID: "arena.open", Title: "Multi-Agent Arena…", Menu: "Session", Keys: "CmdOrCtrl+Shift+A", Remote: true},
	{ID: "mq.open", Title: "Merge Queue…", Menu: "Session", Keys: "CmdOrCtrl+Shift+M", Remote: true},
	{ID: "dream.open", Title: "Review Dreams", Menu: "Session", Remote: true},
	{ID: "workspace.open", Title: "AI Workspace", Menu: "Session", Keys: "CmdOrCtrl+Shift+I", Remote: true},
	{ID: "swarm.open", Title: "Swarm Board", Menu: "Session", Remote: true},
	{ID: "palette.open", Title: "Go to Session…", Menu: "Session", Keys: "CmdOrCtrl+P", Remote: true},
	{ID: "session.attention", Title: "Jump to Session Needing You", Menu: "Session", Keys: "CmdOrCtrl+J", Remote: true},
	{ID: "session.next", Title: "Next Session", Menu: "Session", Keys: "CmdOrCtrl+Shift+]", Remote: true},
	{ID: "session.previous", Title: "Previous Session", Menu: "Session", Keys: "CmdOrCtrl+Shift+[", Remote: true},
	{ID: "session.rename", Title: "Rename Session", Menu: "Session", Keys: "CmdOrCtrl+R"},
	{ID: "pane.restart", Title: "Restart Pane", Menu: "Session", Keys: "CmdOrCtrl+Shift+R", Remote: true},
	{ID: "pane.close", Title: "Close", Menu: "Session", Keys: "CmdOrCtrl+W"},
	{ID: "session.close", Title: "Close Session", Menu: "Session", Keys: "CmdOrCtrl+Shift+W"},

	{ID: "find.open", Title: "Find…", Menu: "Edit", Keys: "CmdOrCtrl+F"},
	{ID: "find.next", Title: "Find Next", Menu: "Edit", Keys: "CmdOrCtrl+G"},
	{ID: "find.previous", Title: "Find Previous", Menu: "Edit", Keys: "CmdOrCtrl+Shift+G"},

	{ID: "pane.split.right", Title: "Split Right", Menu: "Pane", Keys: "CmdOrCtrl+D", Remote: true},
	{ID: "pane.split.down", Title: "Split Down", Menu: "Pane", Keys: "CmdOrCtrl+Shift+D", Remote: true},
	{ID: "pane.fork", Title: "Fork Agent Session", Menu: "Pane", Keys: "CmdOrCtrl+Shift+F", Remote: true, When: "pane.agentForkable"},
	{ID: "pane.crossReview", Title: "Cross-Review with Another Agent", Menu: "Pane", Keys: "CmdOrCtrl+Shift+V", Remote: true, When: "pane.terminal"},
	{ID: "pane.handoff", Title: "Handoff to Another Agent…", Menu: "Pane", Keys: "CmdOrCtrl+Shift+X", Remote: true, When: "pane.terminal"},
	{ID: "pane.browser", Title: "New Browser Pane", Menu: "Pane", Keys: "CmdOrCtrl+Shift+B", Remote: true},
	{ID: "prompt.toggle", Title: "Prompt Box", Menu: "Pane", Keys: "CmdOrCtrl+Shift+U"},
	{ID: "pane.zoom", Title: "Zoom Pane", Menu: "Pane", Keys: "CmdOrCtrl+Shift+Enter", Remote: true},
	{ID: "pane.next", Title: "Next Pane", Menu: "Pane", Keys: "CmdOrCtrl+]", Remote: true},
	{ID: "pane.previous", Title: "Previous Pane", Menu: "Pane", Keys: "CmdOrCtrl+[", Remote: true},
	{ID: "pane.left", Title: "Pane Left", Menu: "Pane", Keys: "CmdOrCtrl+Alt+Left", Remote: true},
	{ID: "pane.right", Title: "Pane Right", Menu: "Pane", Keys: "CmdOrCtrl+Alt+Right", Remote: true},
	{ID: "pane.up", Title: "Pane Above", Menu: "Pane", Keys: "CmdOrCtrl+Alt+Up", Remote: true},
	{ID: "pane.down", Title: "Pane Below", Menu: "Pane", Keys: "CmdOrCtrl+Alt+Down", Remote: true},

	{ID: "sidebar.toggle", Title: "Toggle Sidebar", Menu: "View", Keys: "CmdOrCtrl+B", Remote: true},
	{ID: "side.toggle", Title: "Toggle Side Panel", Menu: "View", Keys: "CmdOrCtrl+Shift+E", Remote: true},
	{ID: "changes.toggle", Title: "Toggle Changes", Menu: "View", Keys: "CmdOrCtrl+Alt+G", Remote: true},
	{ID: "files.toggle", Title: "Toggle Files", Menu: "View", Keys: "CmdOrCtrl+Alt+F", Remote: true},
	{ID: "info.toggle", Title: "Toggle Info", Menu: "View", Keys: "CmdOrCtrl+Alt+I", Remote: true},
	{ID: "subagents.open", Title: "Open Subagents Pane", Menu: "Pane", Keys: "CmdOrCtrl+Alt+S", Remote: true},
	{ID: "sessions.open", Title: "Open Session List", Menu: "Pane", Keys: "CmdOrCtrl+Alt+O", Remote: true},
	// The chat's toggle is no menu item and has no shortcut: the palette
	// lists every action, which is where a terminal's pane takes the
	// conversation in place of its terminal.
	{ID: "pane.chat", Title: "Toggle Chat"},
	{ID: "pet.toggle", Title: "Toggle Hyla", Menu: "View", Keys: "CmdOrCtrl+Shift+K"},
	{ID: "text.bigger", Title: "Bigger", Menu: "View", Keys: "CmdOrCtrl+=", Remote: true},
	{ID: "text.smaller", Title: "Smaller", Menu: "View", Keys: "CmdOrCtrl+-", Remote: true},
	{ID: "text.reset", Title: "Actual Size", Menu: "View", Keys: "CmdOrCtrl+0", Remote: true},
	// Control+`, which Ghostty's documentation gives and works in every
	// app: the user may give it another, or none, in Settings › Keyboard.
	{ID: "quickTerminal.toggle", Title: "Quick Terminal", Menu: "View", Keys: "Ctrl+`", Remote: true, Global: true},

	{ID: "skill.install", Title: "Install Skill for Agents", Menu: "Plugins", Remote: true},
	{ID: "window.record", Title: "Record Window", Menu: "Plugins", Keys: "CmdOrCtrl+Alt+R", Remote: true},
}

// pcKeys are the defaults on Windows and Linux, where Control is the
// terminal's: Control+T, D, W or R belong to the shell, so the shortcuts add
// Shift, as Windows Terminal's do, or Alt; "" leaves an action without one.
var pcKeys = map[string]string{
	"settings.open":     "Ctrl+,",
	"app.quitAll":       "",
	"session.new":       "Ctrl+Shift+T",
	"session.newHome":   "",
	"arena.open":        "Ctrl+Alt+A",
	"mq.open":           "Ctrl+Alt+M",
	"project.open":      "Ctrl+Shift+O",
	"palette.open":      "Ctrl+Shift+P",
	"session.attention": "Ctrl+Shift+J",
	"session.next":      "Ctrl+PageDown",
	"session.previous":  "Ctrl+PageUp",
	"session.rename":    "",
	"pane.restart":      "Ctrl+Shift+R",
	"pane.close":        "Ctrl+Shift+W",
	"session.close":     "",
	"find.open":         "Ctrl+Shift+F",
	"find.next":         "",
	"find.previous":     "",
	"pane.split.right":  "Alt+Shift+=",
	"pane.split.down":   "Alt+Shift+-",
	"pane.fork":         "Ctrl+Alt+D",
	"pane.crossReview":  "Ctrl+Alt+R",
	"pane.handoff":      "Ctrl+Alt+X",
	"pane.browser":      "Alt+Shift+B",
	"subagents.open":    "Ctrl+Alt+S",
	"sessions.open":     "Ctrl+Alt+O",
	"pane.zoom":         "Ctrl+Shift+Enter",
	"pane.next":         "Ctrl+Shift+]",
	"pane.previous":     "Ctrl+Shift+[",
	"pane.left":         "Alt+Left",
	"pane.right":        "Alt+Right",
	"pane.up":           "Alt+Up",
	"pane.down":         "Alt+Down",
	"sidebar.toggle":    "Ctrl+Shift+B",
	"side.toggle":       "Ctrl+Shift+E",
	"changes.toggle":    "Ctrl+Shift+G",
	"files.toggle":      "Ctrl+Alt+F",
	"info.toggle":       "Ctrl+Alt+I",
	"pet.toggle":        "Ctrl+Shift+K",
	"window.record":     "",
	"text.bigger":       "Ctrl+=",
	"text.smaller":      "Ctrl+-",
	"text.reset":        "Ctrl+0",
}

// linuxKeys are the defaults on Linux alone, where the quick terminal's
// Control+Shift+T is GTK's paste, which the system takes before Hyla
// when something is selected in another app.
var linuxKeys = map[string]string{
	"quickTerminal.toggle": "Ctrl+`",
}

func init() {
	if runtime.GOOS == "darwin" {
		return
	}
	for i, a := range All {
		if k, ok := pcKeys[a.ID]; ok {
			All[i].Keys = k
		}
		if k, ok := linuxKeys[a.ID]; ok && runtime.GOOS == "linux" {
			All[i].Keys = k
		}
	}
}

var (
	pluginMu              sync.RWMutex
	pluginActionsByPlugin = make(map[string][]Action)
	disabledPluginActions = make(map[string]bool)
)

var builtinFirstSegments = func() map[string]bool {
	m := make(map[string]bool, len(All))
	for _, a := range All {
		if seg, _, ok := strings.Cut(a.ID, "."); ok && seg != "" {
			m[seg] = true
		}
	}
	return m
}()

// SetPluginActions replaces all dynamically registered actions belonging to pluginID.
func SetPluginActions(pluginID string, acts []Action) {
	if pluginID == "" {
		return
	}
	pluginMu.Lock()
	defer pluginMu.Unlock()
	if len(acts) == 0 {
		delete(pluginActionsByPlugin, pluginID)
		return
	}
	cp := make([]Action, len(acts))
	copy(cp, acts)
	for i := range cp {
		cp[i].PluginID = pluginID
	}
	pluginActionsByPlugin[pluginID] = cp
}

// RemovePluginActions removes all actions belonging to pluginID.
func RemovePluginActions(pluginID string) {
	pluginMu.Lock()
	delete(pluginActionsByPlugin, pluginID)
	pluginMu.Unlock()
}

// ClearPluginActions clears all dynamic plugin actions and disabled action markers.
func ClearPluginActions() {
	pluginMu.Lock()
	clear(pluginActionsByPlugin)
	clear(disabledPluginActions)
	pluginMu.Unlock()
}

// SetDisabledPluginActions records action IDs belonging to installed-but-disabled
// or pending-install plugins so user keybinds for them are preserved cleanly.
func SetDisabledPluginActions(ids []string) {
	pluginMu.Lock()
	defer pluginMu.Unlock()
	clear(disabledPluginActions)
	for _, id := range ids {
		if id != "" {
			disabledPluginActions[id] = true
		}
	}
}

// List returns built-in actions followed by enabled plugin actions in deterministic order.
func List() []Action {
	pluginMu.RLock()
	defer pluginMu.RUnlock()
	if len(pluginActionsByPlugin) == 0 {
		out := make([]Action, len(All))
		copy(out, All)
		return out
	}
	pids := make([]string, 0, len(pluginActionsByPlugin))
	total := len(All)
	for pid, acts := range pluginActionsByPlugin {
		pids = append(pids, pid)
		total += len(acts)
	}
	slices.Sort(pids)
	out := make([]Action, 0, total)
	out = append(out, All...)
	for _, pid := range pids {
		out = append(out, pluginActionsByPlugin[pid]...)
	}
	return out
}

// IsPluginActionID reports whether id matches a registered plugin action,
// a known disabled plugin action, or valid plugin action ID syntax
// (so keybindings for uninstalled/synced/disabled plugins do not produce
// spurious config problem errors while typos in built-in namespaces still fail).
func IsPluginActionID(id string) bool {
	if id == "" {
		return false
	}
	pluginMu.RLock()
	if disabledPluginActions[id] {
		pluginMu.RUnlock()
		return true
	}
	for _, acts := range pluginActionsByPlugin {
		for _, a := range acts {
			if a.ID == id {
				pluginMu.RUnlock()
				return true
			}
		}
	}
	pluginMu.RUnlock()

	if strings.HasPrefix(id, "plugin.") && len(id) > len("plugin.") {
		return true
	}
	lastDot := strings.LastIndexByte(id, '.')
	if lastDot <= 0 || lastDot == len(id)-1 {
		return false
	}
	prefix := id[:lastDot]
	parts := strings.Split(prefix, ".")
	if len(parts) < 2 || builtinFirstSegments[parts[0]] {
		return false
	}
	for _, seg := range parts {
		if !isDNSLabel(seg) {
			return false
		}
	}
	return true
}

func isDNSLabel(s string) bool {
	if len(s) < 2 || len(s) > 63 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if i == 0 || i == len(s)-1 {
			if !isAlphaNum {
				return false
			}
		} else if !isAlphaNum && c != '-' {
			return false
		}
	}
	return true
}

// Find returns an action by its id, searching built-in and plugin actions.
func Find(id string) (Action, bool) {
	for _, a := range All {
		if a.ID == id {
			return a, true
		}
	}
	pluginMu.RLock()
	defer pluginMu.RUnlock()
	for _, acts := range pluginActionsByPlugin {
		for _, a := range acts {
			if a.ID == id {
				return a, true
			}
		}
	}
	return Action{}, false
}

// Keys returns an action's accelerator: the user's, over the default.
func Keys(a Action, overrides map[string]string) string {
	if k, ok := overrides[a.ID]; ok {
		return k
	}
	return a.Keys
}

// glyphs are the accelerators written already: a view draws a shortcut
// every frame, and writing one splits it and bends it to the system's
// symbols each time.
var glyphs sync.Map // accelerator → its glyphs

// Glyphs writes an accelerator as the system's menus show it: "⇧⌘D" on
// macOS, "Ctrl+Shift+D" elsewhere.
func Glyphs(accel string) string {
	if accel == "" {
		return ""
	}
	if g, ok := glyphs.Load(accel); ok {
		return g.(string)
	}
	g := glyphsOf(accel)
	glyphs.Store(accel, g)
	return g
}

// glyphsOf is Glyphs' own writing, once an accelerator.
func glyphsOf(accel string) string {
	parts := strings.Split(accel, "+")
	key := parts[len(parts)-1]
	if key == "" && len(parts) > 1 { // "CmdOrCtrl++"
		key = "+"
	}
	if runtime.GOOS != "darwin" {
		return words(parts[:len(parts)-1], key)
	}
	var ctrl, alt, shift, cmd bool
	for _, m := range parts[:len(parts)-1] {
		switch strings.ToLower(m) {
		case "cmdorctrl", "commandorcontrol", "cmd", "command", "super", "meta":
			cmd = true
		case "ctrl", "control":
			ctrl = true
		case "alt", "option":
			alt = true
		case "shift":
			shift = true
		}
	}
	var b strings.Builder
	if ctrl {
		b.WriteString("⌃")
	}
	if alt {
		b.WriteString("⌥")
	}
	if shift {
		b.WriteString("⇧")
	}
	if cmd {
		b.WriteString("⌘")
	}
	names := map[string]string{
		"enter": "↩", "return": "↩", "tab": "⇥", "space": "Space", "backspace": "⌫", "delete": "⌦",
		"escape": "⎋", "esc": "⎋", "up": "↑", "down": "↓", "left": "←", "right": "→",
		"home": "↖", "end": "↘", "pageup": "⇞", "pagedown": "⇟", "plus": "+",
	}
	if n, ok := names[strings.ToLower(key)]; ok {
		b.WriteString(n)
	} else {
		b.WriteString(strings.ToUpper(key))
	}
	return b.String()
}

// words writes an accelerator as Windows and Linux menus show it:
// "Ctrl+Shift+D".
func words(mods []string, key string) string {
	var ctrl, alt, shift, super bool
	for _, m := range mods {
		switch strings.ToLower(m) {
		case "cmdorctrl", "commandorcontrol", "ctrl", "control":
			ctrl = true
		case "cmd", "command", "super", "meta":
			super = true
		case "alt", "option":
			alt = true
		case "shift":
			shift = true
		}
	}
	var out []string
	if super && runtime.GOOS == "windows" {
		out = append(out, "Win")
	} else if super {
		out = append(out, "Super")
	}
	if ctrl {
		out = append(out, "Ctrl")
	}
	if alt {
		out = append(out, "Alt")
	}
	if shift {
		out = append(out, "Shift")
	}
	names := map[string]string{
		"enter": "Enter", "return": "Enter", "tab": "Tab", "space": "Space", "backspace": "Backspace", "delete": "Del",
		"escape": "Esc", "esc": "Esc", "up": "↑", "down": "↓", "left": "←", "right": "→",
		"home": "Home", "end": "End", "pageup": "PgUp", "pagedown": "PgDn", "plus": "+",
	}
	if n, ok := names[strings.ToLower(key)]; ok {
		key = n
	} else {
		key = strings.ToUpper(key)
	}
	return strings.Join(append(out, key), "+")
}
