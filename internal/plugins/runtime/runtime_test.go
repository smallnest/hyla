package runtime

import (
	"sync"
	"testing"

	"github.com/egoist/mygo"

	"hyla/internal/app/host"
	"hyla/internal/client"
	"hyla/internal/plugins/daemonhost"
	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/rpc"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

type fakeRuntimeHost struct {
	mu       sync.Mutex
	local    *host.Host
	hosts    []*host.Host
	byPane   map[string]*host.Host
	settings settings.Settings
	toasts   []string
	petBumps int
}

func newFakeRuntimeHost() *fakeRuntimeHost {
	local := &host.Host{Conn: host.StateReady}
	return &fakeRuntimeHost{
		local:    local,
		hosts:    []*host.Host{local},
		byPane:   map[string]*host.Host{},
		settings: settings.Default(),
	}
}

func (f *fakeRuntimeHost) Main(fn func())              { fn() }
func (f *fakeRuntimeHost) Update(fn func())            { fn() }
func (f *fakeRuntimeHost) UpdateNow(fn func())         { fn() }
func (f *fakeRuntimeHost) Toast(msg string)            { f.toasts = append(f.toasts, msg) }
func (f *fakeRuntimeHost) SetSettingsToast(string)     {}
func (f *fakeRuntimeHost) Window() *mygo.Window        { return nil }
func (f *fakeRuntimeHost) SettingsWindow() *mygo.Window { return nil }
func (f *fakeRuntimeHost) Menu() *mygo.Menu            { return nil }
func (f *fakeRuntimeHost) ApplyGlobalShortcuts()       {}
func (f *fakeRuntimeHost) ReloadPetSet()               {}
func (f *fakeRuntimeHost) BumpPetGeneration()          { f.petBumps++ }
func (f *fakeRuntimeHost) Settings() *settings.Settings {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := f.settings
	return &cp
}
func (f *fakeRuntimeHost) AppFontFamilies() string { return "sans" }
func (f *fakeRuntimeHost) Local() *host.Host       { return f.local }
func (f *fakeRuntimeHost) Hosts() []*host.Host     { return f.hosts }
func (f *fakeRuntimeHost) HostOf(id string) *host.Host {
	return f.byPane[id]
}
func (f *fakeRuntimeHost) Bridge() daemonhost.HostBridge { return nil }
func (f *fakeRuntimeHost) InvalidatePluginUICache()      {}
func (f *fakeRuntimeHost) InvalidatePluginUICacheFor(string) {
}
func (f *fakeRuntimeHost) InvalidatePluginStatusCache() {}

func TestRuntimeHostKeyAndAddressing(t *testing.T) {
	fh := newFakeRuntimeHost()
	r := New(fh)

	// Empty / nil Hosts() must never panic in hostByKey.
	fh.hosts = nil
	if r.RemoteRef("remote:prod") {
		t.Fatal("RemoteRef(remote:prod) with empty Hosts() = true, want false")
	}
	if r.DaemonCaller("remote:prod") != nil {
		t.Fatal("DaemonCaller(remote:prod) with empty Hosts() != nil")
	}
	if r.HostKey(nil) != "local" || r.HostKey(fh.local) != "local" {
		t.Fatal("HostKey for nil/local must be 'local'")
	}

	remoteNamed := &host.Host{
		Name:   "prod",
		Addr:   "10.0.0.5:9000",
		Conn:   host.StateReady,
		Client: &client.Client{Welcome: proto.Welcome{Capabilities: []string{proto.CapPluginsV1}}},
	}
	remoteAddrOnly := &host.Host{
		Addr: "10.0.0.6:9000",
		Conn: host.StateConnecting,
	}
	fh.hosts = []*host.Host{fh.local, nil, remoteNamed, remoteAddrOnly}

	if got := r.HostKey(remoteNamed); got != "remote:prod" {
		t.Fatalf("HostKey(named) = %q, want remote:prod", got)
	}
	if got := r.HostKey(remoteAddrOnly); got != "remote:10.0.0.6:9000" {
		t.Fatalf("HostKey(addr-only) = %q, want remote:10.0.0.6:9000", got)
	}
	if r.RemoteRef("local") {
		t.Fatal("RemoteRef(local) = true")
	}
	if !r.RemoteRef("remote:prod") {
		t.Fatal("RemoteRef(remote:prod) = false")
	}
	if r.DaemonCaller("remote:prod") == nil {
		t.Fatal("DaemonCaller(remote:prod) = nil, want non-nil for plugin-capable host")
	}
	if r.DaemonCaller("remote:10.0.0.6:9000") != nil {
		t.Fatal("DaemonCaller(connecting host) != nil")
	}
	if r.HostSupportsPlugins(nil) {
		t.Fatal("HostSupportsPlugins(nil) = true")
	}
	noCap := &host.Host{Conn: host.StateReady, Client: &client.Client{}}
	if r.HostSupportsPlugins(noCap) {
		t.Fatal("HostSupportsPlugins without CapPluginsV1 = true")
	}
}

func TestRuntimeThemeAndLocaleSnapshots(t *testing.T) {
	fh := newFakeRuntimeHost()
	r := New(fh)

	fh.mu.Lock()
	fh.settings.Language = "zh-Hans"
	fh.settings.Appearance = "dark"
	fh.mu.Unlock()
	r.RefreshLocaleAndTheme()

	if !r.IsDark() {
		t.Fatal("IsDark = false for Appearance=dark")
	}
	if app, dark := r.ThemeValue(); app != "dark" || !dark {
		t.Fatalf("ThemeValue = (%q, %v), want (dark, true)", app, dark)
	}
	if got := r.LocaleValue(); got == "" {
		t.Fatal("LocaleValue should not be empty")
	}
	if r.Palette() == nil {
		t.Fatal("Palette returned nil")
	}

	// Concurrent reads + refreshes must be race-free.
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for range 50 {
				if idx%2 == 0 {
					fh.mu.Lock()
					if idx%4 == 0 {
						fh.settings.Appearance = "light"
					} else {
						fh.settings.Appearance = "system"
					}
					fh.mu.Unlock()
					r.RefreshLocaleAndTheme()
				} else {
					_ = r.IsDark()
					_ = r.LocaleValue()
					_, _ = r.ThemeValue()
					_ = r.Palette()
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestRuntimeLocalReloadCounter(t *testing.T) {
	r := New(newFakeRuntimeHost())

	if r.ConsumeLocalDaemonReload() {
		t.Fatal("ConsumeLocalDaemonReload on 0 returned true")
	}
	r.ExpectLocalDaemonReload()
	r.ExpectLocalDaemonReload()
	if !r.ConsumeLocalDaemonReload() || !r.ConsumeLocalDaemonReload() {
		t.Fatal("expected two pending reloads to be consumed")
	}
	if r.ConsumeLocalDaemonReload() {
		t.Fatal("extra ConsumeLocalDaemonReload succeeded")
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				r.ExpectLocalDaemonReload()
				r.ConsumeLocalDaemonReload()
			}
		}()
	}
	wg.Wait()
	if got := r.localReloadPending.Load(); got < 0 {
		t.Fatalf("localReloadPending underflowed to %d", got)
	}
}

func TestRuntimeDaemonStatusesConcurrent(t *testing.T) {
	r := New(newFakeRuntimeHost())
	if r.DaemonStatuses("local") != nil {
		t.Fatal("expected nil statuses before any update")
	}

	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for range 50 {
				r.SetDaemonStatuses("local", []rpc.PluginStatus{{ID: "p1", State: "running"}})
				_ = r.DaemonStatuses("local")
				_ = r.DaemonStatuses("remote:missing")
			}
		}(i)
	}
	wg.Wait()
	if got := r.DaemonStatuses("local"); len(got) != 1 || got[0].ID != "p1" {
		t.Fatalf("DaemonStatuses(local) = %+v", got)
	}
}

func TestRuntimeShutdownAndPreseed(t *testing.T) {
	// Clean any preseeded state and restore afterwards.
	_ = ConsumePreseededSnapshot()
	snap := &manifest.Snapshot{}
	PreseedPluginSnapshot(snap)
	if got := ConsumePreseededSnapshot(); got != snap {
		t.Fatalf("ConsumePreseededSnapshot = %v, want preseeded snap", got)
	}
	if got := ConsumePreseededSnapshot(); got != nil {
		t.Fatalf("second ConsumePreseededSnapshot = %v, want nil", got)
	}

	r := New(newFakeRuntimeHost())
	if r.ShuttingDown() {
		t.Fatal("ShuttingDown = true before Shutdown")
	}
	r.Shutdown()
	r.Shutdown() // idempotent
	if !r.ShuttingDown() {
		t.Fatal("ShuttingDown = false after Shutdown")
	}
	select {
	case <-r.QuitCh():
	default:
		t.Fatal("QuitCh not closed after Shutdown")
	}
}
