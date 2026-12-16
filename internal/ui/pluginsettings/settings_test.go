package pluginsettings

import (
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"hyla/internal/app/host"
	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/market"
	"hyla/internal/plugins/rpc"
	uisettings "hyla/internal/ui/settings"
)

type fakeSettingsHost struct {
	local *host.Host
	state uisettings.State
}

func (f *fakeSettingsHost) SettingsState() *uisettings.State { return &f.state }
func (f *fakeSettingsHost) Toast(string)                     {}
func (f *fakeSettingsHost) Main(fn func())                   { fn() }
func (f *fakeSettingsHost) SyncSoon()                        {}
func (f *fakeSettingsHost) Local() *host.Host                { return f.local }
func (f *fakeSettingsHost) SettingsWindow() *mygo.Window     { return nil }

func TestSlotHasHostProcess(t *testing.T) {
	app := &manifest.InstalledPlugin{Manifest: &manifest.Manifest{App: &manifest.HostProcessSpec{}}}
	daemon := &manifest.InstalledPlugin{Manifest: &manifest.Manifest{Daemon: &manifest.HostProcessSpec{}}}
	if !slotHasHostProcess(app, "app") || slotHasHostProcess(app, "daemon") {
		t.Fatal("app host process detection wrong")
	}
	if slotHasHostProcess(daemon, "app") || !slotHasHostProcess(daemon, "daemon") {
		t.Fatal("daemon host process detection wrong")
	}
	if !slotHasHostProcess(app, "") || slotHasHostProcess(nil, "") {
		t.Fatal("default host process detection wrong")
	}
}

func TestCacheInvalidationScopedAndConcurrent(t *testing.T) {
	p := New(&fakeSettingsHost{local: &host.Host{}}, nil, nil)
	p.cache.configs = map[string]cachedPluginConfig{
		"p1": {exists: true, cfg: map[string]any{"k": "v1"}},
		"p2": {exists: true, cfg: map[string]any{"k": "v2"}},
	}
	p.cache.secrets = map[string]cachedPluginSecret{
		"p1\x00token":  {has: true, at: time.Now()},
		"p12\x00token": {has: true, at: time.Now()}, // must NOT be evicted by p1
	}
	p.cache.appStatuses = []rpc.PluginStatus{{ID: "p1", State: "running"}}
	p.cache.appStatusAt = time.Now()

	p.InvalidateUICacheFor("p1")
	if _, ok := p.cache.configs["p1"]; ok {
		t.Fatal("p1 config was not evicted")
	}
	if _, ok := p.cache.configs["p2"]; !ok {
		t.Fatal("p2 config was wrongly evicted")
	}
	if _, ok := p.cache.secrets["p1\x00token"]; ok {
		t.Fatal("p1 secret was not evicted")
	}
	if _, ok := p.cache.secrets["p12\x00token"]; !ok {
		t.Fatal("p12 secret was wrongly evicted by p1 prefix")
	}

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for range 50 {
				switch idx % 3 {
				case 0:
					p.InvalidateStatusCache()
				case 1:
					p.InvalidateUICacheFor("p1")
				case 2:
					p.InvalidateUICache()
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestHasSettingsGroupOrCard(t *testing.T) {
	if hasSettingsGroupOrCard(nil) {
		t.Fatal("nil returned true")
	}
	if !hasSettingsGroupOrCard(&rpc.UINode{Type: "settingsGroup"}) {
		t.Fatal("settingsGroup returned false")
	}
	if !hasSettingsGroupOrCard(&rpc.UINode{Type: "column", Children: []*rpc.UINode{{Type: "infoCard"}}}) {
		t.Fatal("nested infoCard returned false")
	}
	if hasSettingsGroupOrCard(&rpc.UINode{Type: "column", Children: []*rpc.UINode{{Type: "text"}}}) {
		t.Fatal("plain text column returned true")
	}
}

func TestAppendCachedNodeSearchEntries(t *testing.T) {
	root := &rpc.UINode{
		Type: "settingsGroup",
		Props: map[string]any{
			"title": "Relay",
			"note":  "encrypted",
		},
		Children: []*rpc.UINode{
			{Type: "settingsRow", Props: map[string]any{"label": "Pair code", "detail": "bt1"}},
			{Type: "button", Props: map[string]any{"title": "Reconnect"}},
		},
	}
	out := appendCachedNodeSearchEntries(nil, "plugins", "com.example", "radar", root, 0)
	if len(out) != 3 {
		t.Fatalf("entries len = %d, want 3: %+v", len(out), out)
	}
	if out[0].Label != "Relay" || out[1].Label != "Pair code" || out[2].Label != "Reconnect" {
		t.Fatalf("unexpected labels: %+v", out)
	}
	if out := appendCachedNodeSearchEntries(nil, "plugins", "", "base", root, 33); len(out) != 0 {
		t.Fatalf("depth > 32 returned %d entries", len(out))
	}
}

func TestMarketStateConcurrentRead(t *testing.T) {
	p := New(&fakeSettingsHost{local: &host.Host{}}, nil, nil)
	cat, err := market.Embedded()
	if err != nil {
		t.Skipf("no embedded market catalog: %v", err)
	}
	p.market.mu.Lock()
	p.market.catalog = cat
	p.market.loaded = true
	p.market.installing = map[string]bool{"com.example.a": true}
	p.market.mu.Unlock()

	st := p.Market()
	if st.Loading || !maps.Equal(st.Installing, map[string]bool{"com.example.a": true}) {
		t.Fatalf("Market() = %+v", st)
	}

	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 30 {
				_ = p.Market()
			}
		}()
	}
	wg.Wait()
}
