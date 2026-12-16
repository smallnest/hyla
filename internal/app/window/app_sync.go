package window

import (
	"hyla/internal/plugins/manifest"
	"hyla/internal/settings"
	"hyla/locales"
)

// The app as the sync state reads it: the run's own work on the main
// thread, and the lines it says.

func (a *App) StateCame() bool { return a.StateLoaded }

func (a *App) Toast(msg string) { a.toast(msg) }

func (a *App) ToastSyncKept(path string) { a.toast(locales.ToastSyncKept(path)) }

func (a *App) ApplySettings(s settings.Settings) {
	a.applySettings(s)
}

// ApplyPlugins refreshes the plugin runtime with the snapshot a sync pull
// applied, on the main thread.
func (a *App) ApplyPlugins(snap *manifest.Snapshot) {
	if snap == nil || a.shuttingDown.Load() {
		return
	}
	if err := a.reloadPluginsWithSnap(true, snap); err != nil {
		a.toast(err.Error())
	}
}
