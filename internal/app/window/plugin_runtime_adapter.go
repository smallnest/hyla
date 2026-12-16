package window

import (
	"github.com/egoist/mygo"

	"hyla/internal/app/host"
	"hyla/internal/plugins/daemonhost"
	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/rpc"
	pluginrt "hyla/internal/plugins/runtime"
	"hyla/internal/plugins/uihost"
	"hyla/internal/settings"
	"hyla/internal/ui/pluginsettings"
	"hyla/internal/ui/pluginview"
	"hyla/internal/ui/theme"
)

// pluginRuntimeHost adapts *App to the plugin runtime package.
type pluginRuntimeHost struct{ a *App }

func (h pluginRuntimeHost) Main(fn func())               { h.a.main(fn) }
func (h pluginRuntimeHost) Update(fn func())             { h.a.Update(fn) }
func (h pluginRuntimeHost) UpdateNow(fn func())          { h.a.UpdateNow(fn) }
func (h pluginRuntimeHost) Toast(msg string)             { h.a.toast(msg) }
func (h pluginRuntimeHost) SetSettingsToast(msg string)  { h.a.Ss.Toast = msg }
func (h pluginRuntimeHost) Window() *mygo.Window         { return h.a.Win }
func (h pluginRuntimeHost) SettingsWindow() *mygo.Window { return h.a.SetWin }
func (h pluginRuntimeHost) Menu() *mygo.Menu             { return h.a.menu() }
func (h pluginRuntimeHost) ApplyGlobalShortcuts()        { h.a.applyGlobalShortcuts() }
func (h pluginRuntimeHost) ReloadPetSet() {
	if h.a.Pet.Win != nil {
		h.a.UpdateNow(h.a.petSetReload)
	}
}
func (h pluginRuntimeHost) BumpPetGeneration()            { h.a.petsGen++ }
func (h pluginRuntimeHost) Settings() *settings.Settings  { return &h.a.settingsIn }
func (h pluginRuntimeHost) AppFontFamilies() string       { return appliedSettings().AppFontFamilies() }
func (h pluginRuntimeHost) Local() *host.Host             { return h.a.Local() }
func (h pluginRuntimeHost) Hosts() []*host.Host           { return h.a.Machines }
func (h pluginRuntimeHost) HostOf(id string) *host.Host   { return h.a.HostOf(id) }
func (h pluginRuntimeHost) Bridge() daemonhost.HostBridge { return &appPluginBridge{a: h.a} }
func (h pluginRuntimeHost) InvalidatePluginUICache() {
	if h.a.pluginSettings == nil {
		return
	}
	h.a.pluginSettings.InvalidateUICache()
}
func (h pluginRuntimeHost) InvalidatePluginUICacheFor(id string) {
	if h.a.pluginSettings == nil {
		return
	}
	h.a.pluginSettings.InvalidateUICacheFor(id)
}
func (h pluginRuntimeHost) InvalidatePluginStatusCache() {
	if h.a.pluginSettings == nil {
		return
	}
	h.a.pluginSettings.InvalidateStatusCache()
}

// Compatibility wrappers for callers inside window and its tests.

func RegisterPluginProtocol() error                      { return pluginrt.RegisterPluginProtocol() }
func PreseedPluginSnapshot(snap *manifest.Snapshot)      { pluginrt.PreseedPluginSnapshot(snap) }
func consumePreseededPluginSnapshot() *manifest.Snapshot { return pluginrt.ConsumePreseededSnapshot() }
func preloadPluginBase()                                 { pluginrt.PreloadBase() }
func preloadPluginBaseWithSnap(preseed *manifest.Snapshot) *manifest.Snapshot {
	return pluginrt.PreloadBaseWithSnap(preseed)
}
func (a *App) initPlugins(snap *manifest.Snapshot)   { a.Runtime.Init(snap) }
func (a *App) InvalidatePluginUI()                   { a.Runtime.InvalidatePluginUI() }
func (a *App) ShowPluginMessage(msg string)          { a.Runtime.ShowPluginMessage(msg) }
func (a *App) startPluginHooks()                     { a.Runtime.StartHooks() }
func (a *App) shutdownPlugins()                      { a.Runtime.Shutdown() }
func (a *App) pluginPalette() *theme.Palette         { return a.Runtime.Palette() }
func (a *App) pluginIsDark() bool                    { return a.Runtime.IsDark() }
func (a *App) pluginLocaleValue() string             { return a.Runtime.LocaleValue() }
func (a *App) pluginThemeValue() (string, bool)      { return a.Runtime.ThemeValue() }
func (a *App) refreshPluginLocaleAndTheme()          { a.Runtime.RefreshLocaleAndTheme() }
func (a *App) broadcastPluginTheme()                 { a.Runtime.BroadcastTheme() }
func (a *App) reloadPlugins(notifyDaemon bool) error { return a.Runtime.Reload(notifyDaemon) }
func (a *App) reloadPluginsWithSnap(notifyDaemon bool, preseed *manifest.Snapshot) error {
	return a.Runtime.ReloadWithSnap(notifyDaemon, preseed)
}
func (a *App) consumeLocalDaemonReload() bool        { return a.Runtime.ConsumeLocalDaemonReload() }
func (a *App) hostSupportsPlugins(h *host.Host) bool { return a.Runtime.HostSupportsPlugins(h) }
func (a *App) pluginHostKey(h *host.Host) string     { return a.Runtime.HostKey(h) }
func (a *App) pluginRemoteRef(hostKey string) bool   { return a.Runtime.RemoteRef(hostKey) }
func (a *App) pluginDaemonCaller(hostKey string) uihost.DaemonCaller {
	return a.Runtime.DaemonCaller(hostKey)
}
func (a *App) daemonPluginStatuses(key string) []rpc.PluginStatus {
	return a.Runtime.DaemonStatuses(key)
}
func (a *App) RefreshDaemonPluginStatuses(h *host.Host) { a.Runtime.RefreshDaemonPluginStatuses(h) }

// pluginSettingsView returns the app's persistent plugin settings adapter.
func (a *App) pluginSettingsView() *pluginsettings.Settings {
	if a.pluginSettings == nil {
		a.pluginSettings = pluginsettings.New(pluginSettingsHost{a: a}, a.Runtime, a.pluginView())
	}
	return a.pluginSettings
}
func (a *App) pluginView() *pluginview.View {
	if a.pluginViewer == nil {
		a.pluginViewer = pluginview.New(pluginViewHost{a: a}, a.Runtime)
	}
	return a.pluginViewer
}
func (a *App) invalidatePluginStatusCache() { a.pluginSettingsView().InvalidateStatusCache() }
func (a *App) invalidatePluginUICache()     { a.pluginSettingsView().InvalidateUICache() }
func (a *App) invalidatePluginUICacheFor(id string) {
	a.pluginSettingsView().InvalidateUICacheFor(id)
}
