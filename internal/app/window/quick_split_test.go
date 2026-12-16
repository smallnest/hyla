package window

import (
	"hyla/internal/app/terms"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"hyla/internal/ui/quick"
)

// The panel and the window show one session's panes over handles of their
// own: hovering a pane in the panel, which focus-follows-mouse does, focuses
// the panel's, where the window's would be a handle of two windows, which a
// Focus without a window does not know how to take.
func TestQuickPanelPanesKeepTheirHandles(t *testing.T) {
	a := testApp(t)
	a.Prefs.QuickSession = "s1"
	a.settingsIn.FocusFollowsMouse = true
	// The pane's terminal is its handle: the view of it binds the pane's ref,
	// in whichever window shows it.
	s := a.session("s1")
	p := s.PaneByID("b")
	o := a.Terms.TermOptions(p.ID, nil)
	o.Conn = &pipe{}
	trm, err := terminal.New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { trm.Close() })
	a.Terms.Entries[p.ID] = &terms.Entry{Term: trm, Started: time.Now()}

	w := ui.NewTester(a.testView, 1100, 700)
	w.Frame()
	tt := ui.NewTester(quick.Panel(a), 640, 600)
	tt.Frame()
	card, ok := tt.Find("zsh")
	if !ok {
		t.Fatalf("no pane; texts %q", tt.Texts())
	}
	tt.Move(card.X+40, card.Y+60)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if got := a.HoverPane(); got != "b" {
		t.Errorf("the pointer rests in %q, want the pane b", got)
	}
}
