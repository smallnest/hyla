package window

import (
	"github.com/egoist/mygo"

	"hyla/internal/app/host"
	uisettings "hyla/internal/ui/settings"
)

// pluginSettingsHost adapts *App to the plugin settings package without
// exporting the app's internals.
type pluginSettingsHost struct{ a *App }

func (h pluginSettingsHost) SettingsState() *uisettings.State { return &h.a.Ss }
func (h pluginSettingsHost) Toast(msg string)                 { h.a.toast(msg) }
func (h pluginSettingsHost) Main(fn func())                   { h.a.main(fn) }
func (h pluginSettingsHost) SyncSoon()                        { h.a.State.Soon(h.a) }
func (h pluginSettingsHost) Local() *host.Host                { return h.a.Local() }
func (h pluginSettingsHost) SettingsWindow() *mygo.Window     { return h.a.SetWin }
