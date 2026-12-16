package pluginview

import (
	"sync"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/client"
	"hyla/internal/plugins/daemonhost"
	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/rpc"
	pluginrt "hyla/internal/plugins/runtime"
	"hyla/internal/plugins/uihost"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/info"
	"hyla/internal/ui/theme"
)

type fakeViewHost struct {
	local  *host.Host
	remote *host.Host
}

func (f fakeViewHost) Local() *host.Host                     { return f.local }
func (f fakeViewHost) HostOf(string) *host.Host              { return f.remote }
func (f fakeViewHost) Session(string) *proto.Session         { return nil }
func (f fakeViewHost) FocusOf(*proto.Session) string         { return "" }
func (f fakeViewHost) SetFocus(*proto.Session, string)       {}
func (f fakeViewHost) RunLater(func())                       {}
func (f fakeViewHost) Main(fn func())                        { fn() }
func (f fakeViewHost) Toast(string)                          {}
func (f fakeViewHost) Window() *mygo.Window                  { return nil }
func (f fakeViewHost) Run(string, map[string]string)         {}
func (f fakeViewHost) RunPluginAction(string, map[string]string) bool {
	return false
}
func (f fakeViewHost) OpenPluginPane(*proto.Session, string, string, string, string, map[string]string) {
}
func (f fakeViewHost) RestartSession(string)                       {}
func (f fakeViewHost) PaneRef(string) *ui.Handle                   { return nil }
func (f fakeViewHost) PaneMessage(*ui.Context, *theme.Palette, string, string, string, func()) {
}
func (f fakeViewHost) SideMessage(*ui.Context, *theme.Palette, string, string)          {}
func (f fakeViewHost) ChangesSide(*ui.Context, *theme.Palette, *proto.Session, float32) {}
func (f fakeViewHost) ClosePane(*proto.Session, string, bool)                           {}
func (f fakeViewHost) SplitPane(*proto.Session, string, string)                         {}
func (f fakeViewHost) ForkPane(*proto.Session, string, string)                          {}
func (f fakeViewHost) CrossReviewPane(*proto.Session, string, string)                   {}
func (f fakeViewHost) ZoomPane(*proto.Session, string)                                  {}
func (f fakeViewHost) MenuShortcut(item *ui.MenuItem, _ string) *ui.MenuItem            { return item }
func (f fakeViewHost) InfoApp() info.App                                                { return nil }

type fakeRuntimeHost struct {
	local  *host.Host
	hosts  []*host.Host
	cfg    settings.Settings
}

func (f fakeRuntimeHost) Main(fn func())               { fn() }
func (f fakeRuntimeHost) Update(fn func())             { fn() }
func (f fakeRuntimeHost) UpdateNow(fn func())          { fn() }
func (f fakeRuntimeHost) Toast(string)                 {}
func (f fakeRuntimeHost) SetSettingsToast(string)      {}
func (f fakeRuntimeHost) Window() *mygo.Window         { return nil }
func (f fakeRuntimeHost) SettingsWindow() *mygo.Window { return nil }
func (f fakeRuntimeHost) Menu() *mygo.Menu             { return nil }
func (f fakeRuntimeHost) ApplyGlobalShortcuts()        {}
func (f fakeRuntimeHost) ReloadPetSet()                {}
func (f fakeRuntimeHost) BumpPetGeneration()           {}
func (f fakeRuntimeHost) Settings() *settings.Settings { return &f.cfg }
func (f fakeRuntimeHost) AppFontFamilies() string      { return "sans" }
func (f fakeRuntimeHost) Local() *host.Host            { return f.local }
func (f fakeRuntimeHost) Hosts() []*host.Host          { return f.hosts }
func (f fakeRuntimeHost) HostOf(string) *host.Host     { return f.local }
func (f fakeRuntimeHost) Bridge() daemonhost.HostBridge { return nil }
func (f fakeRuntimeHost) InvalidatePluginUICache()     {}
func (f fakeRuntimeHost) InvalidatePluginUICacheFor(string) {
}
func (f fakeRuntimeHost) InvalidatePluginStatusCache() {}

func TestParseTabID(t *testing.T) {
	for _, tc := range []struct {
		in, pluginID, slotID string
		ok                   bool
	}{
		{"plugin:com.example.panel:inspector", "com.example.panel", "inspector", true},
		{"plugin:com.example:slot:extra", "com.example", "slot:extra", true},
		{"plain", "", "", false},
		{"plugin:onlyone", "", "", false},
		{"plugin::slot", "", "", false},
		{"plugin:com:", "", "", false},
	} {
		pid, sid, ok := ParseTabID(tc.in)
		if pid != tc.pluginID || sid != tc.slotID || ok != tc.ok {
			t.Errorf("ParseTabID(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.in, pid, sid, ok, tc.pluginID, tc.slotID, tc.ok)
		}
	}
}

func TestViewNilRuntimeSafety(t *testing.T) {
	v := New(fakeViewHost{local: &host.Host{}}, nil)
	if tabs := v.PluginTabs(nil); tabs != nil {
		t.Fatalf("PluginTabs with nil runtime = %v, want nil", tabs)
	}
	if _, ok := v.FindEffectiveSlot(nil, "com.example", "slot"); ok {
		t.Fatal("FindEffectiveSlot with nil runtime returned true")
	}
	if v.isEffectivePluginEnabled(nil, "com.example") {
		t.Fatal("isEffectivePluginEnabled with nil runtime returned true")
	}
}

func TestViewRemoteDaemonSlotsAndConcurrentAccess(t *testing.T) {
	local := &host.Host{Conn: host.StateReady}
	remote := &host.Host{
		Name:   "prod",
		Addr:   "10.0.0.8:9000",
		Conn:   host.StateReady,
		Client: &client.Client{Welcome: proto.Welcome{Capabilities: []string{proto.CapPluginsV1}}},
	}
	rt := pluginrt.New(fakeRuntimeHost{
		local: local,
		hosts: []*host.Host{local, remote},
		cfg:   settings.Default(),
	})
	st := &manifest.Store{BaseDir: t.TempDir()}
	coord := uihost.NewCoordinator(st, nil, "3.48.0", nil)
	t.Cleanup(coord.Shutdown)
	coord.DaemonFn = func(hostKey string) uihost.DaemonCaller { return nil }
	rt.Plugins = coord

	rt.SetDaemonStatuses("remote:prod", []rpc.PluginStatus{{
		ID:                 "com.example.radar",
		Enabled:            true,
		GrantedPermissions: []string{manifest.PermUISlot},
		Slots: []manifest.SlotSpec{
			{ID: "panel", Mount: manifest.MountSideTab, Title: "Radar", Mode: "declarative", Host: "daemon"},
		},
	}})

	v := New(fakeViewHost{local: local, remote: remote}, rt)

	sl, ok := v.FindEffectiveSlot(remote, "com.example.radar", "panel")
	if !ok || sl.PluginID != "com.example.radar" || sl.Host != "daemon" {
		t.Fatalf("FindEffectiveSlot = (%+v, %v)", sl, ok)
	}
	if _, ok := v.FindEffectiveSlot(remote, "com.example.radar", "missing"); ok {
		t.Fatal("FindEffectiveSlot matched non-existent slot")
	}
	if !v.isEffectivePluginEnabled(remote, "com.example.radar") {
		t.Fatal("isEffectivePluginEnabled = false for enabled remote daemon plugin")
	}

	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for range 40 {
				if idx%2 == 0 {
					rt.SetDaemonStatuses("remote:prod", []rpc.PluginStatus{{
						ID:                 "com.example.radar",
						Enabled:            true,
						GrantedPermissions: []string{manifest.PermUISlot},
						Slots: []manifest.SlotSpec{
							{ID: "panel", Mount: manifest.MountSideTab, Title: "Radar", Mode: "declarative", Host: "daemon"},
						},
					}})
				} else {
					_ = v.isEffectivePluginEnabled(remote, "com.example.radar")
					_, _ = v.FindEffectiveSlot(remote, "com.example.radar", "panel")
				}
			}
		}(i)
	}
	wg.Wait()
}
