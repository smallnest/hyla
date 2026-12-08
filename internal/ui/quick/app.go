package quick

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/internal/ui/panes"
	"hyla/internal/ui/theme"
)

// App is what the quick terminal asks of the app whose session it shows: the
// panes of a session, as the window draws them, and the state of the panel
// itself.
type App interface {
	panes.App
	// Quick is the quick terminal's state.
	Quick() *State
	// Settings are the settings the app follows, and Recording the
	// shortcut the user types in Settings.
	Recording() string
	// Quitting tells that the app leaves.
	Quitting() bool
	// Update runs fn on the main thread, and Toast tells a failure.
	Update(fn func())
	Toast(msg string)
	// LocalHost, HostOf and SessionOf find the machines and sessions.
	LocalHost() *host.Host
	SessionOf(id string) *proto.Session
	// QuickSession is the session the quick terminal shows, which
	// SetQuickSession keeps, and SavePrefs the settings. QuickSize is the
	// size the user last gave the panel, 0 by 0 while none, which
	// SetQuickSize keeps.
	QuickSession() string
	SetQuickSession(id string)
	SavePrefs()
	QuickSize() (w, h int)
	SetQuickSize(w, h int)
	// MainFrame is where the app's window is, which the panel grows to and
	// lies over, or none while there is no window to lie over.
	MainFrame() (mygo.Rectangle, bool)
	AddPending(h *host.Host, s proto.Session)
	// ReportView tells the tray what the app shows.
	ReportView()
	// DrainLater runs what the panes' handlers queued for after a frame, and
	// reports whether any ran.
	DrainLater() bool
	// ClaimShown gives the session's panes the size the panel shows them at,
	// which another view may have taken, as the window's do.
	ClaimShown()
	// Message says what the panel cannot show.
	PaneMessageOfQuick(c *ui.Context, pal *theme.Palette, title, detail, action string, fn func())
}
