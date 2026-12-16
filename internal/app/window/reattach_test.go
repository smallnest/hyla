package window

import (
	"hyla/internal/app/terms"
	"testing"
	"time"

	"hyla/internal/app/host"
)

// A pane's terminal whose stream ended is dropped and another attached, so
// that the pane takes input again; a terminal another entry replaced is
// left alone, and a pane that is gone gets none.
func TestWatchTerm(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady
	s := a.session("s1")
	p := s.FocusPane()
	ended := make(chan struct{})
	close(ended)

	e := &terms.Entry{Started: time.Now().Add(-time.Second)}
	a.Terms.Entries[p.ID] = e
	a.Terms.Watch(p.ID, e, ended)
	a.drainPump()
	again := a.Terms.Entries[p.ID]
	if again == nil || again == e {
		t.Fatalf("the pane's terminal is %v, want one attached again", again)
	}

	// The entry that replaced it attached on its own: its end is not this
	// one's.
	other := &terms.Entry{Started: time.Now()}
	a.Terms.Entries[p.ID] = other
	a.Terms.Watch(p.ID, e, ended)
	a.drainPump()
	if a.Terms.Entries[p.ID] != other {
		t.Error("a stale terminal's end dropped the one that replaced it")
	}

	// A stream that ended at once is no reason to attach again: it would
	// end as quickly.
	young := &terms.Entry{Started: time.Now()}
	a.Terms.Entries[p.ID] = young
	a.Terms.Watch(p.ID, young, ended)
	a.drainPump()
	if a.Terms.Entries[p.ID] != nil {
		t.Error("a terminal that ended at once left a new one behind")
	}

	// A pane the app no longer knows is dropped, and nothing attaches.
	a.Terms.Entries[p.ID] = e
	s.Panes = nil
	a.Terms.Watch(p.ID, e, ended)
	a.drainPump()
	if a.Terms.Entries[p.ID] != nil {
		t.Error("a terminal of a gone pane stayed")
	}
}
