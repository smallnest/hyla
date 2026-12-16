package window

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/ui/quick"
	"hyla/internal/ui/theme"
)

// The quick terminal's state, and its panel, are internal/ui/quick's,
// which this file answers. QuickAction is the settings page's name of
// its action.
const QuickAction = quick.Action

type quickTerm = quick.State

func (a *App) Quick() *quick.State { return &a.quick }

func (a *App) Recording() string { return a.Ss.Recording }

func (a *App) Quitting() bool { return a.quittingApp }

func (a *App) LocalHost() *host.Host { return a.Local() }

// QuickSession is the session the quick terminal shows, which
// SetQuickSession keeps.
func (a *App) QuickSession() string { return a.Prefs.QuickSession }
func (a *App) SetQuickSession(id string) {
	a.Prefs.QuickSession = id
	if a.quick.Shown {
		a.ensureTermsOf(a.session(id))
	}
}

// QuickSize is the size the user last gave the quick terminal's panel, 0 by 0
// while none, and SetQuickSize keeps it.
func (a *App) QuickSize() (w, h int) { return a.Prefs.QuickWidth, a.Prefs.QuickHeight }
func (a *App) SetQuickSize(w, h int) { a.Prefs.QuickWidth, a.Prefs.QuickHeight = w, h; a.savePrefs() }

// MainFrame is where the window is, which the quick terminal's panel grows
// to and lies over, or none while there is no window to lie over.
func (a *App) MainFrame() (mygo.Rectangle, bool) {
	if a.Win == nil {
		return mygo.Rectangle{}, false
	}
	r := a.Win.Bounds()
	return r, r.Width > 0 && r.Height > 0
}

func (a *App) PaneMessageOfQuick(c *ui.Context, pal *theme.Palette, title, detail, action string, fn func()) {
	a.PaneMessage(c, pal, title, detail, action, fn)
}

func (a *App) RightShown() bool { return a.rightShown() }

func (a *App) SideWidth(rowW float32) float32 { return a.sideWidth(rowW) }

func (a *App) ReportView() { a.ReportViewNow() }

// applyGlobalShortcuts registers the quick terminal's shortcut.
func (a *App) applyGlobalShortcuts() { quick.ApplyGlobalShortcuts(a) }

func (a *App) toggleQuick() { quick.Toggle(a) }

func (a *App) showQuick() { quick.Show(a) }

func (a *App) quickChanged() { quick.Changed(a) }

// quickShowsPane tells that the quick terminal's panel shows the pane, whose
// view then takes its size.
func (a *App) quickShowsPane(id string) bool {
	if !a.quick.Shown {
		return false
	}
	s := a.sessionOfPane(id)
	return s != nil && s.ID == a.Prefs.QuickSession
}

// ClaimShown gives the panes the views show the size they show them at.
func (a *App) ClaimShown() { a.claimShown() }

// QuickShows tells that the quick terminal's panel shows the session, whose
// card leaves its panes to it, and HideQuick hides the panel.
func (a *App) QuickShows(id string) bool { return a.quick.Shown && a.Prefs.QuickSession == id }

func (a *App) HideQuick() { quick.Hide(a) }

// TermFor returns the terminal of a pane, else nil.
func (a *App) TermFor(id string) *terminal.Terminal {
	if e := a.Terms[id]; e != nil {
		return e.Term
	}
	return nil
}
