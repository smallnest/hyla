package window

import (
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"

	"hyla/internal/app/host"
	"hyla/internal/settings"
	"hyla/internal/ui/arenadialog"
	"hyla/internal/ui/changesview"
	"hyla/internal/ui/checkpointdialog"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/handoffdialog"
	"hyla/internal/ui/k8sdialog"
	"hyla/internal/ui/mqdialog"
	"hyla/internal/ui/picker"
	"hyla/internal/ui/sshdialog"
	"hyla/internal/ui/webpane"
	"hyla/internal/ui/worktree"
)

func TestPluginPaletteRaceFree(t *testing.T) {
	a := testApp(t)
	a.refreshPluginLocaleAndTheme()

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					pal := a.pluginPalette()
					if pal == nil {
						t.Error("pluginPalette returned nil")
						return
					}
					_ = a.pluginIsDark()
					_ = a.pluginLocaleValue()
					_, _ = a.pluginThemeValue()
				}
			}
		}()
	}

	bgs := []string{"", "inkstone", "sand"}
	apps := []string{"auto", "dark", "light"}
	langs := []string{"en", "zh-Hans", "ja"}
	for i := range 200 {
		a.settingsIn.Background = bgs[i%len(bgs)]
		a.settingsIn.Appearance = apps[i%len(apps)]
		a.settingsIn.Language = langs[i%len(langs)]
		a.refreshPluginLocaleAndTheme()
	}
	close(stop)
	wg.Wait()
}

func TestHasModalOpenAndSidebarTakesFilesExclusivity(t *testing.T) {
	modals := []struct {
		name string
		set  func(*App)
	}{
		{"palette", func(a *App) { a.Pal.Open = true }},
		{"picker", func(a *App) { a.Picker = picker.State{Open: true} }},
		{"confirm", func(a *App) { a.Confirm = &confirm.Ask{Open: true} }},
		{"worktree", func(a *App) { a.WtAsk = &worktree.Ask{} }},
		{"ssh", func(a *App) { a.SshAsk = &sshdialog.Ask{} }},
		{"k8s", func(a *App) { a.K8sAsk = &k8sdialog.Ask{} }},
		{"arena", func(a *App) { a.ArenaAsk = &arenadialog.Ask{} }},
		{"mq", func(a *App) { a.MQAsk = &mqdialog.Ask{} }},
		{"checkpoint", func(a *App) { a.CheckpointAsk = &checkpointdialog.Ask{} }},
		{"handoff", func(a *App) { a.HandoffAsk = &handoffdialog.Ask{} }},
		{"replay", func(a *App) { a.ReplayAsk = &webpane.ReplayAsk{} }},
		{"deny", func(a *App) { a.Side.Changes.Deny = &changesview.DenyAsk{} }},
	}

	base := testDropApp(t)
	if base.hasModalOpen() {
		t.Fatal("fresh app unexpectedly reports hasModalOpen() == true")
	}
	if !base.SidebarTakesFiles() {
		t.Fatal("fresh ready app should accept sidebar file drops")
	}

	for _, tc := range modals {
		t.Run(tc.name, func(t *testing.T) {
			a := testDropApp(t)
			tc.set(a)
			if !a.hasModalOpen() {
				t.Fatalf("%s: expected hasModalOpen() == true", tc.name)
			}
			if a.SidebarTakesFiles() {
				t.Fatalf("%s: expected SidebarTakesFiles() == false while modal is open", tc.name)
			}
		})
	}
}

func TestFeishuSettingsChangedGate(t *testing.T) {
	base := settings.Settings{
		FontSize:      13,
		WindowOpacity: 1,
		FeishuYolo:    false,
		Feishu:        &settings.Feishu{App: "cli_123"},
	}

	uiOnly := base.Clone()
	uiOnly.FontSize = 16
	uiOnly.WindowOpacity = 0.85
	uiOnly.Language = "zh-Hans"
	if feishuSettingsChanged(base, uiOnly) {
		t.Fatal("unrelated UI setting change triggered feishuSettingsChanged")
	}

	yoloChanged := base.Clone()
	yoloChanged.FeishuYolo = true
	if !feishuSettingsChanged(base, yoloChanged) {
		t.Fatal("FeishuYolo change did not trigger feishuSettingsChanged")
	}

	feishuAppChanged := base.Clone()
	feishuAppChanged.Feishu.App = "cli_456"
	if !feishuSettingsChanged(base, feishuAppChanged) {
		t.Fatal("Feishu config change did not trigger feishuSettingsChanged")
	}
}

func TestFeishuRestartNotCalledOnUnrelatedApply(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady

	var restarts atomic.Int32
	cl, stop := projectClient(t, func(method string, _ json.RawMessage) (any, error) {
		if method == "feishu.restart" {
			restarts.Add(1)
		}
		return true, nil
	})
	a.Local().Client = cl
	defer stop()

	base := settings.Default()
	base.Feishu = &settings.Feishu{App: "cli_123"}
	a.Applied = base.Clone()
	a.settingsIn = base.Clone()

	// Note: a.Win is nil in headless unit tests, so we also exercise the helper logic directly above;
	// verify apply(save=true) with unchanged Feishu fields does not error or mutate unrelated state.
	uiOnly := base.Clone()
	uiOnly.FontSize = 15
	a.apply(uiOnly, false)
	if restarts.Load() != 0 {
		t.Fatalf("got %d restarts, want 0", restarts.Load())
	}
}
