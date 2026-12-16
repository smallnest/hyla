// Package pluginsettings adapts the plugin runtime and uihost coordinator to
// Settings › Plugins: installed list, permissions, config/secret caches,
// logs, standalone settings pages, search entries and the marketplace.
package pluginsettings

import (
	"context"
	"maps"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/build"
	"hyla/internal/cli"
	"hyla/internal/plugins/daemonhost"
	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/market"
	"hyla/internal/plugins/rpc"
	"hyla/internal/plugins/uihost"
	"hyla/internal/ui/glyph"
	uisettings "hyla/internal/ui/settings"
	"hyla/internal/ui/settings/kit"
	"hyla/internal/ui/settings/search"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// Host is what the plugin settings adapter asks of the window app.
type Host interface {
	Coordinator() *uihost.Coordinator
	SettingsState() *uisettings.State
	Locale() string
	Toast(msg string)
	Main(fn func())
	InvalidatePluginUI()
	InvalidatePluginUICache()
	InvalidatePluginUICacheFor(id string)
	ShowPluginMessage(msg string)
	ReloadPlugins(notifyDaemon bool) error
	SyncSoon()
	Local() *host.Host
	DaemonStatuses(hostKey string) []rpc.PluginStatus
	HostSupportsPlugins(h *host.Host) bool
	RefreshDaemonPluginStatuses(h *host.Host)
	ExpectLocalDaemonReload()
	ConsumeLocalDaemonReload()
	SettingsWindow() *mygo.Window
	RenderPluginSlot(c *ui.Context, pal *theme.Palette, hostKey string, sl uihost.SlotEntry, sessID, paneID string, cr uihost.CachedRender, settingsSearch bool)
}

// Settings is the Settings › Plugins adapter. One lives for the app's life so
// its caches and marketplace state persist across views.
type Settings struct {
	host   Host
	cache  pluginUICache
	market pluginMarketState
}

// New returns a Settings adapter backed by host.
func New(host Host) *Settings { return &Settings{host: host} }

// InvalidateStatusCache forgets cached app plugin statuses.
func (p *Settings) InvalidateStatusCache() {
	p.cache.mu.Lock()
	p.cache.appStatuses = nil
	p.cache.appStatusAt = time.Time{}
	p.cache.mu.Unlock()
}

// InvalidateUICache forgets cached plugin configs, secrets and statuses.
func (p *Settings) InvalidateUICache() {
	p.cache.mu.Lock()
	clear(p.cache.configs)
	clear(p.cache.secrets)
	p.cache.appStatuses = nil
	p.cache.appStatusAt = time.Time{}
	p.cache.mu.Unlock()
}

// InvalidateUICacheFor forgets one plugin's cached config and secrets.
func (p *Settings) InvalidateUICacheFor(id string) {
	if id == "" {
		p.InvalidateUICache()
		return
	}
	p.cache.mu.Lock()
	delete(p.cache.configs, id)
	prefix := id + "\x00"
	for k := range p.cache.secrets {
		if strings.HasPrefix(k, prefix) {
			delete(p.cache.secrets, k)
		}
	}
	p.cache.mu.Unlock()
}

type cachedPluginConfig struct {
	modTime time.Time
	size    int64
	exists  bool
	cfg     map[string]any
}

type cachedPluginSecret struct {
	has bool
	at  time.Time
}

type pluginUICache struct {
	mu          sync.Mutex
	configs     map[string]cachedPluginConfig
	secrets     map[string]cachedPluginSecret
	appStatuses []rpc.PluginStatus
	appStatusAt time.Time
}

type pluginMarketState struct {
	mu         sync.Mutex
	catalog    *market.Catalog
	loaded     bool
	loading    bool
	err        string
	installing map[string]bool
	client     *market.Client
}

// How long the market may take: a catalog is small, and an install is a
// package the user waits for, so it waits as long as a slow line needs.
const (
	marketCatalogTimeout = 2 * time.Minute
	marketInstallTimeout = 30 * time.Minute
	// Restarting a plugin starts its process and asks it to initialize,
	// which a slow one takes its time over.
	pluginRestartTimeout = 3 * time.Minute
)

func (m *pluginMarketState) httpClient() *market.Client {
	if m.client != nil {
		return m.client
	}
	return &market.Client{}
}

func (p *Settings) store() *manifest.Store {
	if p.host.Coordinator() != nil && p.host.Coordinator().Store != nil {
		return p.host.Coordinator().Store
	}
	return manifest.DefaultStore()
}

func (p *Settings) List() []manifest.InstalledPlugin {
	if p.host.Coordinator() != nil {
		if snap := p.host.Coordinator().Snapshot(); snap != nil {
			return snap.Plugins
		}
	}
	list, _ := p.store().Discover()
	return list
}

func (p *Settings) DaemonStatuses() []rpc.PluginStatus {
	return p.host.DaemonStatuses("local")
}

func (p *Settings) AppStatuses() []rpc.PluginStatus {
	if p.host.Coordinator() == nil || p.host.Coordinator().AppMgr == nil {
		return nil
	}
	p.cache.mu.Lock()
	if !p.cache.appStatusAt.IsZero() && time.Since(p.cache.appStatusAt) < time.Second {
		out := slices.Clone(p.cache.appStatuses)
		p.cache.mu.Unlock()
		return out
	}
	p.cache.mu.Unlock()

	list := p.host.Coordinator().AppMgr.ListStatuses()
	p.cache.mu.Lock()
	p.cache.appStatuses = slices.Clone(list)
	p.cache.appStatusAt = time.Now()
	p.cache.mu.Unlock()
	return list
}

func (p *Settings) ReloadAll() {
	if err := p.host.ReloadPlugins(true); err != nil {
		p.host.Toast(err.Error())
	}
}

func (p *Settings) InstallPackage() {
	win := p.host.SettingsWindow()
	st := p.store()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       locales.SetPluginsInstallDialog(),
			ButtonLabel: locales.CommonOpen(),
			Filters:     []mygo.FileFilter{{Name: "Hyla Plugin", Extensions: []string{"hylapkg"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		_, ierr := st.InstallPackage(paths[0], manifest.InstallOptions{
			Enable:         true,
			GrantAll:       false,
			CurrentVersion: build.Version(),
		})
		if ierr == nil {
			_ = cli.SyncPluginAgentIntegrations(st, nil)
		}
		p.host.Main(func() {
			if ierr != nil {
				p.host.Toast(ierr.Error())
				if p.host.SettingsWindow() != nil {
					p.host.SettingsWindow().Invalidate()
				}
				return
			}
			p.host.SyncSoon()
			_ = p.host.ReloadPlugins(true)
		})
	}()
}

func (p *Settings) SetEnabled(id string, on bool) {
	st := p.store()
	if err := st.Enable(id, on); err != nil {
		p.host.Toast(err.Error())
		return
	}
	_ = cli.SyncPluginAgentIntegrations(st, nil)
	p.host.SyncSoon()
	_ = p.host.ReloadPlugins(true)
}

func (p *Settings) SetPermission(id, scope string, granted bool) {
	st := p.store()
	if err := st.SetPermission(id, scope, granted); err != nil {
		p.host.Toast(err.Error())
		return
	}
	_ = cli.SyncPluginAgentIntegrations(st, nil)
	p.host.SyncSoon()
	_ = p.host.ReloadPlugins(true)
}

func (p *Settings) Restart(id string) {
	var (
		enabled   bool
		hasApp    bool
		hasDaemon bool
	)
	for _, plg := range p.List() {
		if plg.Entry.ID == id {
			enabled = plg.Entry.Enabled && !plg.Entry.PendingInstall
			hasApp = plg.Manifest != nil && plg.Manifest.App != nil
			hasDaemon = plg.Manifest != nil && plg.Manifest.Daemon != nil
			break
		}
	}
	if !enabled {
		return
	}
	p.host.InvalidatePluginUICache()
	if hasApp && p.host.Coordinator() != nil && p.host.Coordinator().AppMgr != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), pluginRestartTimeout)
			defer cancel()
			_ = p.host.Coordinator().AppMgr.Restart(ctx, id)
			p.host.InvalidatePluginUICache()
			p.host.InvalidatePluginUI()
		}()
	}
	if hasDaemon {
		h := p.host.Local()
		if p.host.HostSupportsPlugins(h) && h.Client != nil {
			p.host.ExpectLocalDaemonReload()
			h.Client.Go("plugin.restart", rpc.PluginControlParams{PluginID: id}, func(err error) {
				if err != nil {
					p.host.ConsumeLocalDaemonReload()
					p.host.Main(func() { p.host.Toast(err.Error()) })
					return
				}
				p.host.RefreshDaemonPluginStatuses(h)
			})
		}
	}
}

func (p *Settings) Remove(id string) {
	st := p.store()
	if err := st.Remove(id, false); err != nil {
		p.host.Toast(err.Error())
		return
	}
	_ = cli.SyncPluginAgentIntegrations(st, nil)
	if p.host.SettingsState().PluginDetail == id {
		p.host.SettingsState().PluginDetail = ""
	}
	if p.host.SettingsState().PluginLogsID == id {
		p.host.SettingsState().PluginLogsID = ""
		p.host.SettingsState().PluginLogsText = ""
	}
	p.host.SyncSoon()
	_ = p.host.ReloadPlugins(true)
}

func (p *Settings) ReadLogs(id string) string {
	_, text, _, err := daemonhost.ReadPluginLogs(p.store(), id, 100)
	if err != nil {
		return err.Error()
	}
	return strings.TrimRight(text, "\n")
}

func (p *Settings) LoadConfig(id string) map[string]any {
	st := p.store()
	cfgPath, pathErr := st.ConfigPath(id)
	var (
		statOK  bool
		exists  bool
		modTime time.Time
		size    int64
	)
	if pathErr == nil {
		if fi, err := os.Stat(cfgPath); err == nil {
			statOK, exists, modTime, size = true, true, fi.ModTime(), fi.Size()
		} else if os.IsNotExist(err) {
			statOK, exists = true, false
		}
	}

	p.cache.mu.Lock()
	if ent, ok := p.cache.configs[id]; ok && statOK && ent.exists == exists && (!exists || (ent.modTime.Equal(modTime) && ent.size == size)) {
		out := maps.Clone(ent.cfg)
		p.cache.mu.Unlock()
		return out
	}
	p.cache.mu.Unlock()

	cfg, err := st.LoadConfig(id)
	if err != nil {
		return map[string]any{}
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	p.cache.mu.Lock()
	if p.cache.configs == nil {
		p.cache.configs = make(map[string]cachedPluginConfig)
	}
	p.cache.configs[id] = cachedPluginConfig{
		modTime: modTime,
		size:    size,
		exists:  exists,
		cfg:     maps.Clone(cfg),
	}
	p.cache.mu.Unlock()
	return cfg
}

func (p *Settings) SaveConfig(id string, cfg map[string]any) {
	st := p.store()
	if err := st.SaveConfig(id, cfg); err != nil {
		p.host.Toast(err.Error())
		return
	}
	p.host.InvalidatePluginUICacheFor(id)
	p.host.SyncSoon()
	_ = p.host.ReloadPlugins(true)
}

func (p *Settings) HasSecret(id, key string) bool {
	cacheKey := id + "\x00" + key
	p.cache.mu.Lock()
	if ent, ok := p.cache.secrets[cacheKey]; ok && time.Since(ent.at) < 2*time.Second {
		p.cache.mu.Unlock()
		return ent.has
	}
	p.cache.mu.Unlock()

	v, ok, _ := p.store().GetSecret(id, key)
	has := ok && v != ""
	p.cache.mu.Lock()
	if p.cache.secrets == nil {
		p.cache.secrets = make(map[string]cachedPluginSecret)
	}
	p.cache.secrets[cacheKey] = cachedPluginSecret{has: has, at: time.Now()}
	p.cache.mu.Unlock()
	return has
}

func (p *Settings) SetSecret(id, key, val string) {
	if err := p.store().SetSecret(id, key, val); err != nil {
		p.host.Toast(err.Error())
		return
	}
	cacheKey := id + "\x00" + key
	p.cache.mu.Lock()
	if p.cache.secrets == nil {
		p.cache.secrets = make(map[string]cachedPluginSecret)
	}
	p.cache.secrets[cacheKey] = cachedPluginSecret{has: val != "", at: time.Now()}
	p.cache.mu.Unlock()
	p.host.SyncSoon()
	_ = p.host.ReloadPlugins(true)
}

func (p *Settings) SettingsPages() []uisettings.PluginSettingsPage {
	if p.host.Coordinator() == nil {
		return nil
	}
	slots := p.host.Coordinator().Slots(manifest.MountSettingsPage, nil, nil)
	if len(slots) == 0 {
		return nil
	}
	names := map[string]string{}
	if snap := p.host.Coordinator().Snapshot(); snap != nil {
		for _, ip := range snap.Plugins {
			if ip.Manifest != nil {
				names[ip.Entry.ID] = ip.Manifest.Name
			}
		}
	}
	var out []uisettings.PluginSettingsPage
	for _, sl := range slots {
		if sl.Slot.Mode == "webview" {
			continue
		}
		title := sl.Slot.Title
		if title == "" {
			title = names[sl.PluginID]
		}
		if title == "" {
			title = sl.Slot.ID
		}
		svg, _ := p.host.Coordinator().IconForSlot(sl.PluginDir, sl.Slot.Icon)
		if svg == nil && sl.Slot.Icon != "" {
			svg, _ = glyph.Try(sl.Slot.Icon)
		}
		if svg == nil {
			svg = glyph.Plugins
		}
		out = append(out, uisettings.PluginSettingsPage{
			ID:       "plugin:" + sl.PluginID + ":" + sl.Slot.ID,
			PluginID: sl.PluginID,
			SlotID:   sl.Slot.ID,
			Title:    title,
			Icon:     svg,
		})
	}
	return out
}

func slotHasHostProcess(plg *manifest.InstalledPlugin, slHost string) bool {
	if plg == nil || plg.Manifest == nil {
		return false
	}
	switch slHost {
	case "app":
		return plg.Manifest.App != nil
	case "daemon":
		return plg.Manifest.Daemon != nil
	default:
		return plg.Manifest.App != nil || plg.Manifest.Daemon != nil
	}
}

func (p *Settings) RenderSettingsPage(c *ui.Context, pal *theme.Palette, pageID string) bool {
	if p.host.Coordinator() == nil {
		return false
	}
	pluginID, slotID, ok := parsePluginTabID(pageID)
	if !ok {
		return false
	}
	sl, found := p.host.Coordinator().FindSlot(pluginID, slotID)
	if !found || sl.Slot.Mount != manifest.MountSettingsPage || sl.Slot.Mode == "webview" {
		return false
	}
	var plg *manifest.InstalledPlugin
	if snap := p.host.Coordinator().Snapshot(); snap != nil {
		for i := range snap.Plugins {
			if snap.Plugins[i].Entry.ID == pluginID {
				plg = &snap.Plugins[i]
				break
			}
		}
	}
	if plg == nil || plg.Manifest == nil {
		return false
	}
	// Static packs (or slots with no matching host process) render [[settings]] only.
	if !slotHasHostProcess(plg, sl.Host) {
		return false
	}
	if sl.Host == "daemon" && (p.host.Coordinator().DaemonFn == nil || p.host.Coordinator().DaemonFn("local") == nil) {
		if len(plg.Manifest.Settings) == 0 {
			ui.Text(c.Key("plg-page-unavail-"+pageID), locales.PluginUnavailableDetail(pluginID)).
				FontSize(12.5).TextColor(pal.TextMuted).Wrap()
			return true
		}
		return false
	}
	req := rpc.UIRenderParams{
		SlotID: sl.Slot.ID,
		Mount:  manifest.MountSettingsPage,
		Dark:   pal.Dark,
		Locale: p.host.Locale(),
	}
	cr := p.host.Coordinator().RenderSlot("local", sl, req)
	if !cr.Loading && cr.Error == "" && cr.Result != nil && cr.Result.Root == nil {
		return false
	}
	ui.Column(c.Key("plg-page-slot-" + pageID)).Gap(16).AlignItems(ui.Stretch).Children(func() {
		p.host.RenderPluginSlot(c, pal, "local", sl, "", "", cr, true)
	})
	return true
}

func (p *Settings) RenderSettingsMount(c *ui.Context, pal *theme.Palette, mount, pluginID string) {
	if p.host.Coordinator() == nil {
		return
	}
	slots := p.host.Coordinator().Slots(mount, nil, nil)
	if len(slots) == 0 {
		return
	}
	snap := p.host.Coordinator().Snapshot()
	hasHostProc := func(pid, slHost string) bool {
		if snap == nil {
			return true
		}
		for i := range snap.Plugins {
			if snap.Plugins[i].Entry.ID == pid {
				return slotHasHostProcess(&snap.Plugins[i], slHost)
			}
		}
		return false
	}
	for _, sl := range slots {
		if sl.Slot.Mode == "webview" {
			continue
		}
		if pluginID != "" && sl.PluginID != pluginID {
			continue
		}
		if !hasHostProc(sl.PluginID, sl.Host) {
			continue
		}
		if sl.Host == "daemon" && (p.host.Coordinator().DaemonFn == nil || p.host.Coordinator().DaemonFn("local") == nil) {
			if mount == manifest.MountSettingsPlugins {
				ui.Text(c.Key("plg-slot-unavail-"+sl.PluginID+"-"+sl.Slot.ID), locales.PluginUnavailableDetail(sl.PluginID)).
					FontSize(12).TextColor(pal.TextMuted).Wrap()
			}
			continue
		}
		req := rpc.UIRenderParams{
			SlotID: sl.Slot.ID,
			Mount:  mount,
			Dark:   pal.Dark,
			Locale: p.host.Locale(),
		}
		cr := p.host.Coordinator().RenderSlot("local", sl, req)
		if !cr.Loading && cr.Error == "" && cr.Result != nil && cr.Result.Root == nil {
			continue
		}
		title := sl.Slot.Title
		if cr.Result != nil && cr.Result.Title != "" {
			title = cr.Result.Title
		}
		slotCopy := sl
		slotKey := "plg-mount-" + mount + "-" + sl.PluginID + "-" + sl.Slot.ID
		if mount == manifest.MountSettingsPlugins {
			ui.Column(c.Key(slotKey)).Padding(4, 0, 0, 0).Gap(6).AlignItems(ui.Stretch).Children(func() {
				if title != "" && (cr.Loading || cr.Error != "" || (cr.Result != nil && cr.Result.Root != nil && !hasSettingsGroupOrCard(cr.Result.Root))) {
					hdrRow := ui.Row(c.Key(slotKey+"-hdr-row")).Padding(0, 2)
					hdrRow.Children(func() {
						kit.Highlight(c, hdrRow, title, pal, 4, 2)
						ui.Text(c.Key(slotKey+"-hdr"), title).FontSize(style.T(12)).FontWeight(600).TextColor(pal.TextMuted)
					})
				}
				p.host.RenderPluginSlot(c, pal, "local", slotCopy, "", "", cr, true)
			})
			continue
		}
		needsGroupWrap := cr.Loading || cr.Error != "" || (cr.Result != nil && cr.Result.Root != nil && !hasSettingsGroupOrCard(cr.Result.Root))
		if needsGroupWrap {
			kit.Group(c, pal, title, "", func() {
				ui.Column(c.Key(slotKey)).Padding(8, 0).Gap(8).AlignItems(ui.Stretch).Children(func() {
					p.host.RenderPluginSlot(c, pal, "local", slotCopy, "", "", cr, true)
				})
			})
		} else {
			ui.Column(c.Key(slotKey)).Gap(16).AlignItems(ui.Stretch).Children(func() {
				p.host.RenderPluginSlot(c, pal, "local", slotCopy, "", "", cr, true)
			})
		}
	}
}

func hasSettingsGroupOrCard(n *rpc.UINode) bool {
	if n == nil {
		return false
	}
	if n.Type == "settingsGroup" || n.Type == "infoCard" {
		return true
	}
	if n.Type == "column" && len(n.Children) > 0 {
		for _, ch := range n.Children {
			if hasSettingsGroupOrCard(ch) {
				return true
			}
		}
	}
	return false
}

func (p *Settings) SearchEntries() []search.PluginEntry {
	var out []search.PluginEntry
	for _, mp := range p.cachedMarketPlugins() {
		out = append(out, search.PluginEntry{
			Page:  "plugins",
			Label: mp.Name,
			Words: strings.Join([]string{mp.ID, mp.Author, mp.Description, "market marketplace"}, " "),
		})
	}
	installed := p.List()
	if len(installed) == 0 {
		return out
	}
	firstPageByPlugin := map[string]string{}
	for _, pp := range p.SettingsPages() {
		if firstPageByPlugin[pp.PluginID] == "" {
			firstPageByPlugin[pp.PluginID] = pp.ID
		}
	}
	for _, ip := range installed {
		if ip.Manifest == nil || ip.Entry.PendingInstall {
			continue
		}
		m := ip.Manifest
		rowTitle := uisettings.PluginRowTitle(ip)
		plgWords := strings.Join([]string{ip.Entry.ID, m.Name, m.Description, m.Author}, " ")
		out = append(out, search.PluginEntry{
			Page:  "plugins",
			Label: rowTitle,
			Words: plgWords,
		})
		for _, sp := range m.Settings {
			lbl := sp.Title
			if lbl == "" {
				lbl = sp.Key
			}
			words := strings.Join([]string{sp.Key, sp.Description, m.Name, ip.Entry.ID}, " ")
			out = append(out, search.PluginEntry{
				Page:     "plugins",
				Label:    lbl,
				Words:    words,
				PluginID: ip.Entry.ID,
			})
			if pgID := firstPageByPlugin[ip.Entry.ID]; pgID != "" {
				out = append(out, search.PluginEntry{
					Page:  pgID,
					Label: lbl,
					Words: words,
				})
			}
		}
		for _, sc := range m.Permissions.Scopes {
			out = append(out, search.PluginEntry{
				Page:     "plugins",
				Label:    sc,
				Words:    m.Name + " " + ip.Entry.ID + " permission",
				PluginID: ip.Entry.ID,
			})
		}
		if ip.Entry.Enabled && ip.Entry.HasPermission(manifest.PermUISlot) {
			for _, sl := range m.UI.Slots {
				if sl.Mode == "webview" {
					continue
				}
				slotTitle := sl.Title
				if slotTitle == "" {
					slotTitle = m.Name
				}
				if slotTitle == "" {
					slotTitle = sl.ID
				}
				slotWords := strings.Join([]string{sl.ID, sl.Title, m.Name, ip.Entry.ID, m.Description}, " ")
				switch {
				case sl.Mount == manifest.MountSettingsPage:
					pgID := "plugin:" + ip.Entry.ID + ":" + sl.ID
					out = append(out, search.PluginEntry{
						Page:  pgID,
						Label: slotTitle,
						Words: slotWords,
					})
					if p.host.Coordinator() != nil {
						if cr, ok := p.host.Coordinator().CachedRender("local", ip.Entry.ID, sl.ID, "", ""); ok && cr.Result != nil && cr.Result.Root != nil {
							out = appendCachedNodeSearchEntries(out, pgID, "", plgWords, cr.Result.Root, 0)
						}
					}
				case sl.Mount == manifest.MountSettingsPlugins:
					out = append(out, search.PluginEntry{
						Page:     "plugins",
						Label:    slotTitle,
						Words:    slotWords,
						PluginID: ip.Entry.ID,
					})
					if p.host.Coordinator() != nil {
						if cr, ok := p.host.Coordinator().CachedRender("local", ip.Entry.ID, sl.ID, "", ""); ok && cr.Result != nil && cr.Result.Root != nil {
							out = appendCachedNodeSearchEntries(out, "plugins", ip.Entry.ID, plgWords, cr.Result.Root, 0)
						}
					}
				default:
					if targetPage, ok := manifest.BuiltInSettingsMount(sl.Mount); ok {
						out = append(out, search.PluginEntry{
							Page:  targetPage,
							Label: slotTitle,
							Words: slotWords,
						})
						if p.host.Coordinator() != nil {
							if cr, ok := p.host.Coordinator().CachedRender("local", ip.Entry.ID, sl.ID, "", ""); ok && cr.Result != nil && cr.Result.Root != nil {
								out = appendCachedNodeSearchEntries(out, targetPage, "", plgWords, cr.Result.Root, 0)
							}
						}
					}
				}
			}
		}
	}
	return out
}

func appendCachedNodeSearchEntries(out []search.PluginEntry, pageID, drawerPluginID, baseWords string, n *rpc.UINode, depth int) []search.PluginEntry {
	if n == nil || depth > 32 {
		return out
	}
	strProp := func(k string) string {
		if n.Props == nil {
			return ""
		}
		if s, ok := n.Props[k].(string); ok {
			return s
		}
		return ""
	}
	switch n.Type {
	case "settingsGroup":
		if title := strProp("title"); title != "" {
			note := strProp("note")
			out = append(out, search.PluginEntry{
				Page:     pageID,
				Label:    title,
				Words:    strings.TrimSpace(note + " " + baseWords),
				PluginID: drawerPluginID,
			})
		}
	case "settingsRow":
		if lbl := strProp("label"); lbl != "" {
			detail := strProp("detail")
			out = append(out, search.PluginEntry{
				Page:     pageID,
				Label:    lbl,
				Words:    strings.TrimSpace(detail + " " + baseWords),
				PluginID: drawerPluginID,
			})
		}
	case "infoCard":
		if title := strProp("title"); title != "" {
			aside := strProp("aside")
			out = append(out, search.PluginEntry{
				Page:     pageID,
				Label:    title,
				Words:    strings.TrimSpace(aside + " " + baseWords),
				PluginID: drawerPluginID,
			})
		}
	case "text":
		txt := strProp("text")
		if txt == "" {
			txt = strProp("value")
		}
		if txt != "" {
			out = append(out, search.PluginEntry{
				Page:     pageID,
				Label:    txt,
				Words:    baseWords,
				PluginID: drawerPluginID,
			})
		}
	case "button":
		lbl := strProp("label")
		if lbl == "" {
			lbl = strProp("title")
		}
		if lbl != "" {
			out = append(out, search.PluginEntry{
				Page:     pageID,
				Label:    lbl,
				Words:    baseWords,
				PluginID: drawerPluginID,
			})
		}
	}
	for _, ch := range n.Children {
		out = appendCachedNodeSearchEntries(out, pageID, drawerPluginID, baseWords, ch, depth+1)
	}
	return out
}

func (p *Settings) cachedMarketPlugins() []market.Plugin {
	ms := &p.market
	ms.mu.Lock()
	if ms.catalog == nil {
		ms.catalog, _ = market.Embedded()
	}
	cat := ms.catalog
	ms.mu.Unlock()
	if cat == nil {
		return nil
	}
	return cat.InLanguage(p.host.Locale()).Plugins
}

func (p *Settings) Market() uisettings.MarketState {
	ms := &p.market
	ms.mu.Lock()
	if ms.catalog == nil {
		ms.catalog, _ = market.Embedded()
	}
	needRefresh := !ms.loaded && !ms.loading
	cat := ms.catalog
	loading := ms.loading
	errStr := ms.err
	installing := maps.Clone(ms.installing)
	ms.mu.Unlock()

	if needRefresh {
		p.RefreshMarket()
		ms.mu.Lock()
		loading = ms.loading
		ms.mu.Unlock()
	}

	var plugins []market.Plugin
	if cat != nil {
		plugins = cat.InLanguage(p.host.Locale()).Plugins
	}
	return uisettings.MarketState{
		Plugins:    plugins,
		Loading:    loading,
		Error:      errStr,
		Installing: installing,
	}
}

func (p *Settings) RefreshMarket() {
	ms := &p.market
	ms.mu.Lock()
	if ms.loading {
		ms.mu.Unlock()
		return
	}
	ms.loading = true
	ms.loaded = true
	client := ms.httpClient()
	ms.mu.Unlock()
	p.host.InvalidatePluginUI()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), marketCatalogTimeout)
		defer cancel()
		cat, _, err := client.FetchWithFallback(ctx)

		ms.mu.Lock()
		ms.loading = false
		if cat != nil {
			ms.catalog = cat
		}
		if err != nil {
			ms.err = err.Error()
		} else {
			ms.err = ""
		}
		ms.mu.Unlock()
		p.host.InvalidatePluginUI()
	}()
}

func (p *Settings) InstallMarketPlugin(mp market.Plugin) {
	ms := &p.market
	ms.mu.Lock()
	if ms.installing == nil {
		ms.installing = make(map[string]bool)
	}
	if ms.installing[mp.ID] {
		ms.mu.Unlock()
		return
	}
	ms.installing[mp.ID] = true
	client := ms.httpClient()
	ms.mu.Unlock()
	p.host.InvalidatePluginUI()

	st := p.store()
	go func() {
		// A package comes over a network Hyla does not own: the three
		// minutes this had ended installs of a large one on a slow line.
		ctx, cancel := context.WithTimeout(context.Background(), marketInstallTimeout)
		defer cancel()
		inst, err := client.DownloadAndInstall(ctx, st, mp, runtime.GOOS, runtime.GOARCH, build.Version())
		if err == nil {
			_ = cli.SyncPluginAgentIntegrations(st, nil)
		}
		p.host.Main(func() {
			ms.mu.Lock()
			delete(ms.installing, mp.ID)
			ms.mu.Unlock()
			if err != nil {
				p.host.ShowPluginMessage(err.Error())
				return
			}
			p.host.SyncSoon()
			_ = p.host.ReloadPlugins(true)
			p.host.ShowPluginMessage(locales.ToastPluginInstalled(mp.Name, inst.Entry.Version))
		})
	}()
}

func (p *Settings) OpenPluginURL(rawURL string) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (!strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http")) || strings.TrimSpace(u.Host) == "" {
		return
	}
	_ = mygo.Shell.OpenExternal(u.String())
}

func parsePluginTabID(tabID string) (pluginID, slotID string, ok bool) {
	rest, has := strings.CutPrefix(tabID, "plugin:")
	if !has {
		return "", "", false
	}
	pid, sid, sep := strings.Cut(rest, ":")
	if !sep || pid == "" || sid == "" {
		return "", "", false
	}
	return pid, sid, true
}
