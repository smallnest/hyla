package window

import (
	"time"

	"github.com/egoist/mygo/transfer"

	"github.com/egoist/mygo/plugins/terminal"

	"hyla/internal/app/host"
	"hyla/internal/app/terms"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

// termsHost adapts *App to the terminal manager without exporting internals.
type termsHost struct{ a *App }

func (h termsHost) HostOf(id string) *host.Host {
	return h.a.HostOf(id)
}
func (h termsHost) Settings() *settings.Settings { return &h.a.settingsIn }
func (h termsHost) Session(id string) *proto.Session {
	return h.a.session(id)
}
func (h termsHost) Sessions() []proto.Session { return h.a.St.Sessions }
func (h termsHost) SelectedID() string        { return h.a.Selected }
func (h termsHost) QuickSessionID() string    { return h.a.Prefs.QuickSession }
func (h termsHost) QuickShown() bool          { return h.a.quick.Shown }
func (h termsHost) Focused() bool             { return h.a.focused }
func (h termsHost) IdleTime() time.Duration {
	if h.a.IdleTime == nil {
		return 0
	}
	return h.a.IdleTime()
}
func (h termsHost) Shows(id string) bool          { return h.a.Shows(id) }
func (h termsHost) UpdateNow(fn func())           { h.a.UpdateNow(fn) }
func (h termsHost) Main(fn func())                { h.a.main(fn) }
func (h termsHost) FocusTerminal()                { h.a.focusTerminal() }
func (h termsHost) Zoom(steps int, reset bool)    { h.a.zoom(steps, reset) }
func (h termsHost) OpenLink(id, link string) bool { return h.a.openLink(id, link) }
func (h termsHost) PasteImage(id string, d transfer.Data) bool {
	return h.a.PasteImage(id, d)
}
func (h termsHost) Toast(msg string) { h.a.toast(msg) }
func (h termsHost) HasWindow() bool  { return h.a.Win != nil }
func (h termsHost) InvalidateWindow() {
	if h.a.Win != nil {
		h.a.Win.Invalidate()
	}
}
func (h termsHost) TerminalChanged(id string) { h.a.changed(terminalChanged) }
func (h termsHost) FindPane() string          { return h.a.Find.Pane }
func (h termsHost) ClearFindPane(id string) {
	if h.a.Find.Pane == id {
		h.a.Find.Pane = ""
	}
}
func (h termsHost) TermFamily() string             { return h.a.termFamily() }
func (h termsHost) Log(format string, args ...any) { appLog(format, args...) }

// The app, as panes and views ask for terminals.

func (a *App) EnsureTerm(id string) { a.Terms.Ensure(id) }
func (a *App) Touch(id string)      { a.Terms.Touch(id) }
func (a *App) TermOptions(id string, conn *terms.Gated) terminal.Options {
	return a.Terms.TermOptions(id, conn)
}
