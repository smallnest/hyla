// Package agents holds the registry of built-in and plugin-contributed coding
// agents. It is application state, separate from the wire protocol.
package agents

import (
	"regexp"
	"strings"
	"sync"
)

var sessionIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// builtinNames are the names Hyla shows for its built-in agents.
var builtinNames = map[string]string{
	"claude":      "Claude Code",
	"codex":       "Codex",
	"pi":          "Pi",
	"pigo":        "Pigo",
	"opencode":    "OpenCode",
	"agy":         "Antigravity",
	"antigravity": "Antigravity",
}

// Meta describes a plugin-contributed coding agent.
type Meta struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	PluginID   string   `json:"pluginId,omitempty"`
	Timeline   bool     `json:"timeline,omitempty"`
	Subagents  bool     `json:"subagents,omitempty"`
	Chat       bool     `json:"chat,omitempty"`
	ResumeArgv []string `json:"resumeArgv,omitempty"`
	ForkArgv   []string `json:"forkArgv,omitempty"`
	Processes  []string `json:"processes,omitempty"`
}

var (
	mu         sync.RWMutex
	pluginByID = make(map[string]Meta)
)

// SetPlugin replaces all agent definitions registered by pluginID.
func SetPlugin(pluginID string, metas []Meta) {
	if pluginID == "" {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	for id, m := range pluginByID {
		if m.PluginID == pluginID {
			delete(pluginByID, id)
		}
	}
	for _, m := range metas {
		if m.ID == "" {
			continue
		}
		m.PluginID = pluginID
		if m.Name == "" {
			m.Name = m.ID
		}
		pluginByID[m.ID] = m
	}
}

// RemovePlugin unregisters all agent definitions owned by pluginID.
func RemovePlugin(pluginID string) {
	mu.Lock()
	defer mu.Unlock()
	for id, m := range pluginByID {
		if m.PluginID == pluginID {
			delete(pluginByID, id)
		}
	}
}

// ClearPlugin removes all plugin-contributed agent definitions.
func ClearPlugin() {
	mu.Lock()
	clear(pluginByID)
	mu.Unlock()
}

// DisplayName returns the human-readable name for a built-in or plugin agent.
func DisplayName(agent string) string {
	if agent == "" {
		return ""
	}
	mu.RLock()
	if m, ok := pluginByID[agent]; ok && m.Name != "" {
		mu.RUnlock()
		return m.Name
	}
	mu.RUnlock()
	if n, ok := builtinNames[agent]; ok {
		return n
	}
	return agent
}

// Provider returns the plugin metadata for agent if registered by a plugin.
func Provider(agent string) (Meta, bool) {
	if agent == "" {
		return Meta{}, false
	}
	mu.RLock()
	m, ok := pluginByID[agent]
	mu.RUnlock()
	return m, ok
}

// AllNames returns a snapshot map of built-in and plugin agent display names.
func AllNames() map[string]string {
	out := make(map[string]string, len(builtinNames))
	for k, v := range builtinNames {
		out[k] = v
	}
	mu.RLock()
	for k, m := range pluginByID {
		if _, builtin := out[k]; !builtin || m.Name != "" {
			out[k] = m.Name
		}
	}
	mu.RUnlock()
	return out
}

// MatchProcess checks whether process/arg basename proc matches any
// plugin-registered agent ID or Processes list.
func MatchProcess(proc string) string {
	if proc == "" {
		return ""
	}
	low := strings.ToLower(proc)
	mu.RLock()
	defer mu.RUnlock()
	if _, ok := pluginByID[low]; ok {
		return low
	}
	for id, m := range pluginByID {
		for _, p := range m.Processes {
			pl := strings.ToLower(p)
			if pl == "" {
				continue
			}
			if low == pl || strings.HasPrefix(low, pl+"-") {
				return id
			}
		}
	}
	return ""
}

// StartsTimeline reports whether agent's records can be read as a timeline:
// built-in agents that write them, or a plugin agent with Timeline.
func StartsTimeline(agent string) bool {
	switch agent {
	case "claude", "codex", "dsh", "opencode", "pigo", "agy", "antigravity":
		return true
	}
	mu.RLock()
	m, ok := pluginByID[agent]
	mu.RUnlock()
	return ok && m.Timeline
}

// ListsSessions reports whether Hyla can list the agent's own sessions, for
// the sessions pane: Claude Code, Codex, OpenCode and Antigravity CLI.
func ListsSessions(agent string) bool {
	switch agent {
	case "claude", "codex", "opencode", "pigo", "agy", "antigravity":
		return true
	}
	return false
}

// ValidSessionID reports whether id is safe and well-formed for an agent
// session CLI argument.
func ValidSessionID(id string) bool { return sessionIDRe.MatchString(id) }

// CanFork reports whether agent supports forking an active session into a new
// split pane.
func CanFork(agent string) bool {
	switch agent {
	case "claude", "codex", "pi", "pigo", "opencode", "agy", "antigravity":
		return true
	}
	if meta, ok := Provider(agent); ok && len(meta.ForkArgv) > 0 {
		return true
	}
	// procAgent recognizes any installed agent, but only these branch a
	// session without the agent's own hook telling its ID.
	switch agent {
	case "gemini", "qwen":
		return true
	}
	return false
}
