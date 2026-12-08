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
	tt := ui.NewTester(quick.Panel(a), 640, 400)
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
	tt := ui.NewTester(a.view, 1100, 700)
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
	tt := ui.NewTester(quick.Panel(a), 640, 600)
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
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if a.quick.Shown {
		t.Error("closing the panel's last pane leaves the panel shown")
	}
	if a.session("s1") == nil {
		t.Error("closing the panel's last pane closed its session")
	}
}
