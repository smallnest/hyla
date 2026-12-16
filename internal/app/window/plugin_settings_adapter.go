package window

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/plugins/rpc"
	"hyla/internal/plugins/uihost"
	"hyla/internal/ui/pluginsettings"
	uisettings "hyla/internal/ui/settings"
	"hyla/internal/ui/theme"
)

// pluginSettingsHost adapts *App to the plugin settings package without
// exporting the app's internals.
type pluginSettingsHost struct{ a *App }

func (h pluginSettingsHost) Coordinator() *uihost.Coordinator { return h.a.Plugins }
func (h pluginSettingsHost) SettingsState() *uisettings.State { return &h.a.Ss }
func (h pluginSettingsHost) Locale() string                   { return h.a.pluginLocaleValue() }
func (h pluginSettingsHost) Toast(msg string)                 { h.a.toast(msg) }
func (h pluginSettingsHost) Main(fn func())                   { h.a.main(fn) }
func (h pluginSettingsHost) InvalidatePluginUI()              { h.a.InvalidatePluginUI() }
func (h pluginSettingsHost) InvalidatePluginUICache()         { h.a.pluginSettingsView().InvalidateUICache() }
func (h pluginSettingsHost) InvalidatePluginUICacheFor(id string) {
	h.a.pluginSettingsView().InvalidateUICacheFor(id)
}
func (h pluginSettingsHost) ShowPluginMessage(msg string) { h.a.ShowPluginMessage(msg) }
func (h pluginSettingsHost) ReloadPlugins(notifyDaemon bool) error {
	return h.a.reloadPlugins(notifyDaemon)
}
func (h pluginSettingsHost) SyncSoon()         { h.a.State.Soon() }
func (h pluginSettingsHost) Local() *host.Host { return h.a.Local() }
func (h pluginSettingsHost) DaemonStatuses(key string) []rpc.PluginStatus {
	return h.a.daemonPluginStatuses(key)
}
func (h pluginSettingsHost) HostSupportsPlugins(host *host.Host) bool {
	return h.a.hostSupportsPlugins(host)
}
func (h pluginSettingsHost) RefreshDaemonPluginStatuses(host *host.Host) {
	h.a.RefreshDaemonPluginStatuses(host)
}
func (h pluginSettingsHost) ExpectLocalDaemonReload()     { h.a.localDaemonReloadPending.Add(1) }
func (h pluginSettingsHost) ConsumeLocalDaemonReload()    { h.a.consumeLocalDaemonReload() }
func (h pluginSettingsHost) SettingsWindow() *mygo.Window { return h.a.SetWin }
func (h pluginSettingsHost) RenderPluginSlot(c *ui.Context, pal *theme.Palette, hostKey string, sl uihost.SlotEntry, sessID, paneID string, cr uihost.CachedRender, settingsSearch bool) {
	h.a.pluginView().RenderPluginSlot(c, pal, hostKey, sl, sessID, paneID, cr, settingsSearch)
}

// pluginSettingsView returns the app's persistent plugin settings adapter.
func (a *App) pluginSettingsView() *pluginsettings.Settings {
	if a.pluginSettings == nil {
		a.pluginSettings = pluginsettings.New(pluginSettingsHost{a: a})
	}
	return a.pluginSettings
}

func (a *App) invalidatePluginStatusCache() { a.pluginSettingsView().InvalidateStatusCache() }
func (a *App) invalidatePluginUICache()     { a.pluginSettingsView().InvalidateUICache() }
func (a *App) invalidatePluginUICacheFor(id string) {
	a.pluginSettingsView().InvalidateUICacheFor(id)
}
