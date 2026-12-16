// Package runtime owns the window's plugin runtime: coordinator lifecycle,
// theme/locale snapshots, daemon status cache, reload wiring, plugin host
// addressing and the daemon caller adapter.
package runtime

import (
	"encoding/json"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"

	"hyla/internal/app/host"
	"hyla/internal/build"
	"hyla/internal/feishu"
	"hyla/internal/pets"
	"hyla/internal/plugins/daemonhost"
	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/rpc"
	"hyla/internal/plugins/uihost"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/marks"
	"hyla/internal/ui/mdeditor"
	"hyla/internal/ui/theme"
	"hyla/internal/ui/wash"
)

// Host is what the plugin runtime asks of the window app.
type Host interface {
	Main(fn func())
	Update(fn func())
	UpdateNow(fn func())
	Toast(msg string)
	SetSettingsToast(msg string)
	Window() *mygo.Window
	SettingsWindow() *mygo.Window
	Menu() *mygo.Menu
	ApplyGlobalShortcuts()
	ReloadPetSet()
	BumpPetGeneration()
	Settings() *settings.Settings
	AppFontFamilies() string
	Local() *host.Host
	Hosts() []*host.Host
	HostOf(id string) *host.Host
	Bridge() daemonhost.HostBridge
	InvalidatePluginUICache()
	InvalidatePluginUICacheFor(id string)
	InvalidatePluginStatusCache()
}

// RegisterPluginProtocol registers the global custom scheme handlers
// (hylaplugin:// and hylamd://) before MainWindow creation.
func RegisterPluginProtocol() error {
	_ = mdeditor.RegisterProtocol()
	return uihost.RegisterProtocol(uihost.NewWebBridge(manifest.DefaultStore(), nil, nil))
}

var (
	preseedMu         sync.Mutex
	preseededPlugSnap *manifest.Snapshot
)

// PreseedPluginSnapshot hands the GUI window the plugin snapshot already
// computed during startup skill/hook syncing so startup avoids scanning disk again.
func PreseedPluginSnapshot(snap *manifest.Snapshot) {
	preseedMu.Lock()
	preseededPlugSnap = snap
	preseedMu.Unlock()
}

// ConsumePreseededSnapshot takes the preseeded snapshot, if any.
func ConsumePreseededSnapshot() *manifest.Snapshot {
	preseedMu.Lock()
	snap := preseededPlugSnap
	preseededPlugSnap = nil
	preseedMu.Unlock()
	return snap
}

// PreloadBase applies Layer 1 plugin actions, agent providers, detect rules
// and wash backgrounds before settings.Load validates config values.
func PreloadBase() {
	_ = PreloadBaseWithSnap(nil)
}

// PreloadBaseWithSnap preloads the base plugin layer using preseed when given.
func PreloadBaseWithSnap(preseed *manifest.Snapshot) *manifest.Snapshot {
	store := manifest.DefaultStore()
	snap := preseed
	if snap == nil {
		var err error
		snap, err = manifest.ApplyBase(store)
		if err != nil {
			return nil
		}
	}
	wash.ReloadPlugins(snap.Washes)
	var washIDs []string
	for _, w := range wash.PluginList() {
		washIDs = append(washIDs, w.ID)
	}
	settings.SetPluginBackgrounds(washIDs)
	_ = feishu.MigratePluginConfig(store)
	for _, p := range snap.Plugins {
		if p.Entry.ID == "hyla.feishu" {
			if reg, err := store.LoadRegistry(); err == nil && reg != nil {
				if _, ok := reg.Plugins["hyla.feishu"]; !ok {
					return nil
				}
			}
			break
		}
	}
	return snap
}

type themeSnap struct {
	locale     string
	appearance string
	background string
	dark       bool
}

// Runtime is the app's plugin runtime state machine. It lives on the main
// thread except where the host schedules callbacks.
type Runtime struct {
	host Host

	Plugins *uihost.Coordinator

	daemonStatusMu sync.RWMutex
	daemonStatuses map[string][]rpc.PluginStatus

	localReloadPending atomic.Int32
	theme              atomic.Pointer[themeSnap]

	quitOnce     sync.Once
	shuttingDown atomic.Bool
	quitCh       chan struct{}
	themeOff     func()

	lastPluginState proto.State
	lastPluginDark  bool
}

// New returns a plugin runtime backed by host.
func New(host Host) *Runtime {
	return &Runtime{
		host:           host,
		daemonStatuses: map[string][]rpc.PluginStatus{},
		quitCh:         make(chan struct{}),
	}
}

// Init creates the coordinator and loads plugins from snap.
func (r *Runtime) Init(snap *manifest.Snapshot) {
	r.daemonStatusMu.Lock()
	if r.daemonStatuses == nil {
		r.daemonStatuses = map[string][]rpc.PluginStatus{}
	}
	r.daemonStatusMu.Unlock()
	r.RefreshLocaleAndTheme()
	coord := uihost.NewCoordinator(manifest.DefaultStore(), r.host.Bridge(), build.Version(), func() {
		r.InvalidatePluginUI()
	})
	coord.OnMessage = r.ShowPluginMessage
	coord.LocaleFunc = r.LocaleValue
	coord.ThemeFunc = r.ThemeValue
	coord.OnPluginSettingsSaved = r.host.InvalidatePluginUICacheFor
	coord.OnStatusChange = func(pluginID, state string) {
		r.host.InvalidatePluginStatusCache()
		r.InvalidatePluginUI()
	}
	coord.DaemonFn = r.DaemonCaller
	coord.RemoteRef = r.RemoteRef
	coord.PaneHostFn = func(sessionID, paneID string) string {
		if sessionID != "" {
			return r.HostKey(r.host.HostOf(sessionID))
		}
		if paneID != "" {
			return r.HostKey(r.host.HostOf(paneID))
		}
		return "local"
	}
	coord.Web.SetCallbacks(
		manifest.DefaultStore(),
		r.Palette,
		nil,
		func(rawURL string) { _ = mygo.Shell.OpenExternal(rawURL) },
		r.host.Main,
	)
	coord.Web.SetUIFontProvider(r.host.AppFontFamilies)
	_ = uihost.RegisterProtocol(coord.Web)
	r.Plugins = coord
	_ = r.ReloadWithSnap(false, snap)
}

// InvalidatePluginUI redraws the windows.
func (r *Runtime) InvalidatePluginUI() {
	r.host.Main(func() {
		if w := r.host.Window(); w != nil {
			w.Invalidate()
		}
		if w := r.host.SettingsWindow(); w != nil {
			w.Invalidate()
		}
	})
}

// ShowPluginMessage toasts msg and redraws the windows.
func (r *Runtime) ShowPluginMessage(msg string) {
	if msg == "" {
		return
	}
	r.host.Main(func() {
		r.host.Toast(msg)
		if w := r.host.SettingsWindow(); w != nil {
			r.host.SetSettingsToast(msg)
			w.Invalidate()
		}
		if w := r.host.Window(); w != nil {
			w.Invalidate()
		}
	})
}

// StartHooks follows system theme changes and refreshes plugin themes.
func (r *Runtime) StartHooks() {
	if r.themeOff != nil {
		r.themeOff()
	}
	r.themeOff = mygo.Theme.OnUpdated(func() {
		r.host.Update(func() {
			r.RefreshLocaleAndTheme()
			r.BroadcastTheme()
		})
	})
}

// Shutdown closes the plugin coordinator and quits waiting bridge calls.
func (r *Runtime) Shutdown() {
	r.shuttingDown.Store(true)
	r.quitOnce.Do(func() {
		if r.quitCh != nil {
			close(r.quitCh)
		}
	})
	if r.themeOff != nil {
		r.themeOff()
		r.themeOff = nil
	}
	if r.Plugins != nil {
		r.Plugins.Shutdown()
	}
}

// ShuttingDown reports whether Shutdown ran.
func (r *Runtime) ShuttingDown() bool { return r.shuttingDown.Load() }

// QuitCh is closed when the runtime shuts down.
func (r *Runtime) QuitCh() <-chan struct{} { return r.quitCh }

// ObserveState tells plugin app hosts about a new session state.
func (r *Runtime) ObserveState(st proto.State) {
	if r.Plugins == nil || r.Plugins.AppMgr == nil {
		return
	}
	curDark := r.IsDark()
	themeName := r.host.Settings().LightTheme
	if curDark {
		themeName = r.host.Settings().DarkTheme
	}
	if themeName == "" {
		themeName = "hyla"
	}
	r.Plugins.AppMgr.DiffAndNotifyState(r.lastPluginState, st, r.lastPluginDark, curDark, themeName)
	r.lastPluginState, r.lastPluginDark = st, curDark
}

func (r *Runtime) loadTheme() themeSnap {
	if s := r.theme.Load(); s != nil {
		return *s
	}
	return themeSnap{}
}

// Palette returns the plugin palette for the current theme.
func (r *Runtime) Palette() *theme.Palette {
	snap := r.loadTheme()
	return theme.PaletteFor(snap.dark, snap.background)
}

// IsDark reports whether the effective appearance is dark.
func (r *Runtime) IsDark() bool { return r.loadTheme().dark }

// LocaleValue returns the language code plugin UI receives.
func (r *Runtime) LocaleValue() string { return r.loadTheme().locale }

// ThemeValue returns the appearance and dark flag for plugin UI.
func (r *Runtime) ThemeValue() (string, bool) {
	snap := r.loadTheme()
	return snap.appearance, snap.dark
}

// RefreshLocaleAndTheme snapshots locale and appearance for plugin UI.
func (r *Runtime) RefreshLocaleAndTheme() {
	s := r.host.Settings()
	r.theme.Store(&themeSnap{
		locale:     settings.LanguageOf(s.Language),
		appearance: s.Appearance,
		background: s.Background,
		dark:       r.computeIsDark(),
	})
}

func (r *Runtime) computeIsDark() bool {
	switch r.host.Settings().Appearance {
	case "dark":
		return true
	case "light":
		return false
	default:
		if r.host.Window() == nil {
			return false
		}
		return mygo.Theme.IsDark()
	}
}

// BroadcastTheme tells plugin WebViews and app hosts that the theme changed.
func (r *Runtime) BroadcastTheme() {
	if r.Plugins == nil || r.host.Window() == nil {
		return
	}
	dark := r.IsDark()
	name := r.host.Settings().LightTheme
	if dark {
		name = r.host.Settings().DarkTheme
	}
	if name == "" {
		name = "hyla"
	}
	if r.Plugins.Web != nil {
		r.Plugins.Web.BroadcastThemeChange(dark, name)
	}
	if r.Plugins.AppMgr != nil {
		r.Plugins.AppMgr.NotifyTopic("theme.changed", map[string]any{
			"dark":      dark,
			"themeName": name,
		})
	}
}

// Reload re-discovers plugins and updates the Layer 1 registries.
func (r *Runtime) Reload(notifyDaemon bool) error {
	return r.ReloadWithSnap(notifyDaemon, nil)
}

// ReloadWithSnap is Reload using preseed when given.
func (r *Runtime) ReloadWithSnap(notifyDaemon bool, preseed *manifest.Snapshot) error {
	if r.Plugins == nil {
		return nil
	}
	r.host.InvalidatePluginUICache()
	var (
		snap *manifest.Snapshot
		err  error
	)
	if preseed != nil {
		snap, err = r.Plugins.ReloadWithSnapshot(preseed)
	} else {
		snap, err = r.Plugins.Reload()
	}
	if err != nil {
		return err
	}
	if r.Plugins.Web != nil {
		enabledWeb := make(map[string]bool)
		for _, p := range snap.Plugins {
			if p.Entry.Enabled && !p.Entry.PendingInstall && p.Entry.HasPermission(manifest.PermUIWebView) {
				enabledWeb[p.Entry.ID] = true
			}
		}
		r.Plugins.Web.ReleaseDisabledPlugins(enabledWeb)
	}
	marks.LoadPluginMarks(snap.Marks)
	wash.ReloadPlugins(snap.Washes)
	var washIDs []string
	for _, w := range wash.PluginList() {
		washIDs = append(washIDs, w.ID)
	}
	settings.SetPluginBackgrounds(washIDs)
	_ = theme.ReloadPluginThemes(snap.Themes)
	pets.ReloadPlugins(snap.Pets)
	r.host.BumpPetGeneration()
	if r.Plugins.AppMgr != nil {
		r.Plugins.AppMgr.NotifyTopic("settings.changed", nil)
	}

	if r.host.Window() != nil {
		mygo.App.SetMenu(r.host.Menu())
		r.host.ApplyGlobalShortcuts()
		r.host.ReloadPetSet()
		r.host.Window().Invalidate()
	}
	if w := r.host.SettingsWindow(); w != nil {
		w.Invalidate()
	}
	if notifyDaemon {
		h := r.host.Local()
		if r.HostSupportsPlugins(h) && h.Client != nil {
			r.localReloadPending.Add(1)
			h.Client.Go("plugin.reload", nil, func(err error) {
				if err != nil {
					r.ConsumeLocalDaemonReload()
					r.host.Main(func() { r.host.Toast(err.Error()) })
					return
				}
				r.host.Main(func() { r.RefreshDaemonPluginStatuses(h) })
			})
		}
	}
	return nil
}

// ExpectLocalDaemonReload records one pending local daemon reload notice.
func (r *Runtime) ExpectLocalDaemonReload() { r.localReloadPending.Add(1) }

// ConsumeLocalDaemonReload consumes one pending local daemon reload notice.
func (r *Runtime) ConsumeLocalDaemonReload() bool {
	for {
		cur := r.localReloadPending.Load()
		if cur <= 0 {
			return false
		}
		if r.localReloadPending.CompareAndSwap(cur, cur-1) {
			return true
		}
	}
}

// HostSupportsPlugins reports whether h runs a plugin-capable hylad.
func (r *Runtime) HostSupportsPlugins(h *host.Host) bool {
	return h != nil && h.Client != nil && h.Conn == host.StateReady &&
		containsString(h.Client.Welcome.Capabilities, proto.CapPluginsV1)
}

func containsString(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// HostKey names a host for plugin RPCs.
func (r *Runtime) HostKey(h *host.Host) string {
	if h == nil || h == r.host.Local() {
		return "local"
	}
	if h.Name != "" {
		return "remote:" + h.Name
	}
	return "remote:" + h.Addr
}

func (r *Runtime) hostByKey(hostKey string) *host.Host {
	if hostKey == "" || hostKey == "local" {
		return r.host.Local()
	}
	local := r.host.Local()
	for _, h := range r.host.Hosts() {
		if h == nil || h == local {
			continue
		}
		if r.HostKey(h) == hostKey {
			return h
		}
	}
	return nil
}

// RemoteRef reports whether hostKey names a remote host.
func (r *Runtime) RemoteRef(hostKey string) bool {
	h := r.hostByKey(hostKey)
	return h != nil && h.Remote()
}

// DaemonCaller returns the daemon plugin caller for hostKey.
func (r *Runtime) DaemonCaller(hostKey string) uihost.DaemonCaller {
	h := r.hostByKey(hostKey)
	if !r.HostSupportsPlugins(h) {
		return nil
	}
	return &hostDaemonCaller{r: r, h: h, key: hostKey}
}

// DaemonStatuses returns the cached plugin statuses of hostKey.
func (r *Runtime) DaemonStatuses(key string) []rpc.PluginStatus {
	r.daemonStatusMu.RLock()
	defer r.daemonStatusMu.RUnlock()
	if r.daemonStatuses == nil {
		return nil
	}
	return r.daemonStatuses[key]
}

// SetDaemonStatuses replaces the cached daemon plugin statuses for key.
func (r *Runtime) SetDaemonStatuses(key string, list []rpc.PluginStatus) {
	r.daemonStatusMu.Lock()
	if r.daemonStatuses == nil {
		r.daemonStatuses = map[string][]rpc.PluginStatus{}
	}
	r.daemonStatuses[key] = list
	r.daemonStatusMu.Unlock()
}

// RefreshDaemonPluginStatuses asks h's hylad for its plugin list.
func (r *Runtime) RefreshDaemonPluginStatuses(h *host.Host) {
	if !r.HostSupportsPlugins(h) {
		return
	}
	cl := h.Client
	key := r.HostKey(h)
	go func() {
		var list []rpc.PluginStatus
		if err := cl.Call("plugin.list", nil, &list); err != nil {
			return
		}
		r.SetDaemonStatuses(key, list)
		r.host.Main(func() {
			if w := r.host.SettingsWindow(); w != nil {
				w.Invalidate()
			}
			if w := r.host.Window(); w != nil {
				w.Invalidate()
			}
		})
	}()
}

type hostDaemonCaller struct {
	r   *Runtime
	h   *host.Host
	key string
}

func (d *hostDaemonCaller) CallPlugin(pluginID, method string, params any, out any) error {
	if d.h == nil || d.h.Client == nil {
		return rpc.NewError(rpc.ErrCodeCapabilityUnsupported, "daemon client unavailable")
	}
	var rawParams json.RawMessage
	if params != nil {
		if b, ok := params.(json.RawMessage); ok {
			rawParams = b
		} else {
			b, err := json.Marshal(params)
			if err != nil {
				return err
			}
			rawParams = b
		}
	}
	var rawOut json.RawMessage
	if err := d.h.Client.Call("plugin.call", rpc.PluginCallParams{
		PluginID: pluginID,
		Method:   method,
		Params:   rawParams,
	}, &rawOut); err != nil {
		return err
	}
	if out != nil && len(rawOut) > 0 && string(rawOut) != "null" {
		if err := json.Unmarshal(rawOut, out); err != nil {
			return err
		}
	}
	return nil
}

func (d *hostDaemonCaller) PluginStatuses() []rpc.PluginStatus {
	return d.r.DaemonStatuses(d.key)
}
