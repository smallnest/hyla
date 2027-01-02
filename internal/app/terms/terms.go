// Package terms holds the app's attached terminals: one entry per pane,
// pointing at the terminal and its stream to hylad.
package terms

import (
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"hyla/internal/client"
)

// Entry is a pane's attached terminal.
type Entry struct {
	Term    *terminal.Terminal
	Stream  *client.Stream
	Err     string
	Started time.Time
	// Conn is what the terminal reads and writes hylad's stream through,
	// which the prompt box holds the keys back with.
	Conn *Gated
}

// Registry maps pane ids to their attached terminals.
type Registry map[string]*Entry

// New returns an empty registry.
func New() Registry { return Registry{} }

// Get returns a pane's entry, nil when none is attached.
func (r Registry) Get(id string) *Entry { return r[id] }

// Put stores a pane's entry.
func (r Registry) Put(id string, e *Entry) { r[id] = e }

// Delete removes a pane's entry.
func (r Registry) Delete(id string) { delete(r, id) }

// Len returns how many panes have an entry.
func (r Registry) Len() int { return len(r) }
