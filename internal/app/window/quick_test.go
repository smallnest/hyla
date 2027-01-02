package window

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hyla/internal/ui/quick"
	"hyla/locales"
)

// The panel shows the session's panes, their headers saying the shell, its
// directory, and the ways to split, zoom and close them.
func TestQuickPanelPanes(t *testing.T) {
	a := testApp(t)
	a.Prefs.QuickSession = "s1"
	tt := newUITester(t, quick.Panel(a), 640, 400)
	tt.Frame()
	for _, want := range []string{"fish", "/tmp", locales.ActionSplitRight(), locales.PaneClose()} {
		if !tt.HasText(want) {
			t.Errorf("the panel has no %q; texts %q", want, tt.Texts())
		}
	}
	shot(t, tt, "quick-panel")
}

// The card of the session the panel shows leaves its panes to it, and says
// so.
func TestQuickSessionCardLeavesItsPanes(t *testing.T) {
	a := testApp(t)
	a.Prefs.QuickSession = "s1"
	a.Prefs.Selected = "s1"
	a.quick.Shown = true
	tt := newUITester(t, a.testView, 1100, 700)
	tt.Frame()
	for _, want := range []string{locales.QuickShowsTitle(), locales.QuickHide()} {
		if !tt.HasText(want) {
			t.Errorf("the card has no %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("fish") || tt.HasText("/tmp") {
		t.Error("the card shows the panes the panel has")
	}
}

// Closing the panel's last pane hides the panel, whose session keeps running:
// the panel shows it again, as it was.
func TestQuickPanelClosesToHide(t *testing.T) {
	a := testApp(t)
	a.Prefs.QuickSession = "s1"
	a.quick.Shown = true
	// Its last pane is the one the panel's close button closes.
	s := a.session("s1")
	s.Panes, s.Layout = s.Panes[:1], nil
	tt := newUITester(t, quick.Panel(a), 640, 600)
	tt.Frame()
	var close ui.AccessInfo
	for _, it := range tt.AccessAll() {
		if it.Role == ui.RoleButton && strings.Contains(it.Name, locales.PaneClose()) {
			close = it
			break
		}
	}
	if close.Role != ui.RoleButton {
		t.Fatalf("no close button; buttons %+v", tt.AccessAll())
	}
	if err := tt.Click(close.Name); err != nil {
		t.Fatalf("click %q: %v", close.Name, err)
	}
	// Closing must not require a frame in either window.
	a.drainPump()
	if a.quick.Shown {
		t.Error("closing the panel's last pane leaves the panel shown")
	}
	if a.session("s1") == nil {
		t.Error("closing the panel's last pane closed its session")
	}
}

// The panel's zoom button grows the panel to the window, over it, and
// pressed again, takes it back to the frame it came with: the quick terminal
// fills Hyla rather than a pane filling the panel.
func TestQuickPanelZoomButton(t *testing.T) {
	a := testApp(t)
	a.Prefs.QuickSession = "s1"
	a.quick.Shown = true
	tt := newUITester(t, quick.Panel(a), 640, 400)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		for _, it := range tt.AccessAll() {
			if it.Role == ui.RoleButton && strings.Contains(it.Name, label) {
				if err := tt.Click(it.Name); err != nil {
					t.Fatalf("click %q: %v", it.Name, err)
				}
				a.drainPump()
				return
			}
		}
		t.Fatalf("no %q button; buttons %+v", label, tt.AccessAll())
	}
	click(locales.QuickGrow())
	if !a.quick.Big {
		t.Error("the panel's zoom button leaves the panel its size")
	}
	tt.Frame() // render the changed button label
	click(locales.QuickBack())
	if a.quick.Big {
		t.Error("the panel's zoom button does not take the panel back")
	}
}

// The sidebar lists none of the quick terminal's session: it is the panel's.
func TestQuickSessionIsNotInTheSidebar(t *testing.T) {
	a := testApp(t)
	a.St.Projects[0].Name = "proj"
	a.St.Sessions[0].Name = "快速终端"
	a.Prefs.QuickSession = "s1"
	tt := newUITester(t, a.testView, 1100, 700)
	tt.Frame()
	if tt.HasText("快速终端") {
		t.Errorf("the sidebar lists the quick terminal's session; texts %q", tt.Texts())
	}
	if !tt.HasText("proj") {
		t.Errorf("the sidebar leaves its project out; texts %q", tt.Texts())
	}
}
