package window

import (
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
