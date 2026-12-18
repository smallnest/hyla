package daemon

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hyla/internal/app/prefs"
	"hyla/internal/plugins/manifest"
	"hyla/internal/profile"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

func profileTestDaemon(t *testing.T) (*Daemon, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HYLA_HOME", home)
	t.Setenv("HYLA_CONFIG", filepath.Join(home, "config"))
	t.Setenv("HYLA_NO_KEYCHAIN", "1")
	settings.Reload()
	if err := os.MkdirAll(filepath.Join(home, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{
		dir: home, log: log.New(io.Discard, "", 0), panes: map[string]*pane{},
		subs: map[*controlConn]struct{}{}, watchers: map[*controlConn]struct{}{},
		changeCh: make(chan struct{}, 1), saveCh: make(chan struct{}, 1), hooksTried: map[string]bool{},
	}
	d.viewed.Store(new(string))
	d.projects = []proto.Project{{ID: "p1", Name: "work", Dir: t.TempDir()}}
	return d, home
}

func waitPaneStart(t *testing.T, p *pane) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		p.mu.Lock()
		running := p.proc != nil
		p.mu.Unlock()
		if running {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("pane shell did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestProfileSaveLoadAndPrevious(t *testing.T) {
	d, home := profileTestDaemon(t)
	defer func() {
		for _, s := range d.state().Sessions {
			_ = d.removeSession(s.ID)
		}
	}()
	workDir := t.TempDir()
	set := settings.Load()
	set.FontSize = 17
	if err := settings.Save(set); err != nil {
		t.Fatal(err)
	}
	s1, err := d.create(proto.CreateParams{Project: "p1", Dir: workDir, Name: "browser"})
	if err != nil {
		t.Fatal(err)
	}
	// Turn the session's pane into a browser pane so no PTY is needed.
	d.mu.Lock()
	pn := d.panes[s1.Panes[0].ID]
	d.mu.Unlock()
	pn.close()
	browser, err := newPane(d, s1.ID, proto.Pane{ID: "pb", Dir: workDir, URL: "https://example.com", Title: "Example", Status: proto.Idle})
	if err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	d.sessions[0].panes = []*pane{browser}
	d.sessions[0].focus = browser.info.ID
	d.sessions[0].layout = nil
	delete(d.panes, pn.info.ID)
	d.panes[browser.info.ID] = browser
	d.mu.Unlock()
	_ = os.Remove(filepath.Join(d.dir, dirSessions, pn.info.ID+".vt"))

	pref := prefs.Prefs{Selected: s1.ID, SidebarWidth: 300}
	if err := pref.Save(); err != nil {
		t.Fatal(err)
	}
	st := d.pluginStore()
	if err := st.SaveConfig("com.example.demo", map[string]any{"endpoint": "https://one"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSecret("com.example.demo", "token", "one-secret"); err != nil {
		t.Fatal(err)
	}

	summary, err := d.profileSave(profile.SaveParams{Source: profile.Source{Name: "work"}})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if summary.Sessions != 1 || summary.Panes != 1 || !summary.HasSecrets {
		t.Fatalf("summary = %+v", summary)
	}
	path, _ := profile.ManagedPath("work")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("profile mode: %v %v", info, err)
	}

	// Mutate the live state after saving.
	set.FontSize = 12
	if err := settings.Save(set); err != nil {
		t.Fatal(err)
	}
	pref.SidebarWidth = 220
	pref.Save()
	if err := st.SaveConfig("com.example.demo", map[string]any{"endpoint": "https://two"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSecret("com.example.demo", "token", "two-secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.create(proto.CreateParams{Project: "p1", URL: "https://second.example.com"}); err != nil {
		t.Fatal(err)
	}

	// Inspect warns and reports the profile without applying it.
	browser.mu.Lock()
	browser.info.Status = proto.Working
	browser.mu.Unlock()
	ins, err := d.profileInspect(profile.Source{Name: "work"})
	if err != nil || ins.Sessions != 1 || ins.Name != "work" || ins.Running == 0 {
		t.Fatalf("inspect = %+v, %v", ins, err)
	}
	browser.mu.Lock()
	browser.info.Status = proto.Idle
	browser.mu.Unlock()

	res, err := d.profileLoad(profile.Source{Name: "work"})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if res.Sessions != 1 || res.Panes != 1 {
		t.Fatalf("load result = %+v", res)
	}
	if got := settings.Load().FontSize; got != 17 {
		t.Errorf("font size = %v, want 17", got)
	}
	if got := prefs.Load().SidebarWidth; got != 300 {
		t.Errorf("sidebar width = %v, want 300", got)
	}
	state := d.state()
	if len(state.Sessions) != 1 || state.Sessions[0].Name != "browser" || state.Sessions[0].Panes[0].URL != "https://example.com" {
		t.Fatalf("sessions = %+v", state.Sessions)
	}
	cfg, err := st.LoadConfig("com.example.demo")
	if err != nil || cfg["endpoint"] != "https://one" {
		t.Fatalf("plugin config = %+v, %v", cfg, err)
	}
	sec, ok, err := st.GetSecret("com.example.demo", "token")
	if err != nil || !ok || sec != "one-secret" {
		t.Fatalf("plugin secret = %q %v %v", sec, ok, err)
	}
	if _, err := os.Stat(profile.PreviousPath()); err != nil {
		t.Fatalf("previous restore point missing: %v", err)
	}

	// The previous restore point brings back the state before the load.
	res, err = d.profileLoadPrevious()
	if err != nil {
		t.Fatalf("previous: %v", err)
	}
	if res.Sessions != 2 || !res.Previous {
		t.Fatalf("previous result = %+v", res)
	}
	if got := settings.Load().FontSize; got != 12 {
		t.Errorf("font size after previous = %v, want 12", got)
	}
	if got := prefs.Load().SidebarWidth; got != 220 {
		t.Errorf("sidebar after previous = %v, want 220", got)
	}
	if got := len(d.state().Sessions); got != 2 {
		t.Errorf("sessions after previous = %d, want 2", got)
	}
	cfg, _ = st.LoadConfig("com.example.demo")
	if cfg["endpoint"] != "https://two" {
		t.Errorf("plugin config after previous = %+v", cfg)
	}
	_ = home
}

func TestProfileLoadInvalidLeavesStateUntouched(t *testing.T) {
	d, _ := profileTestDaemon(t)
	s, err := d.create(proto.CreateParams{Project: "p1", URL: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`{"version":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.profileLoad(profile.Source{Path: bad}); err == nil {
		t.Fatal("invalid profile loaded")
	}
	state := d.state()
	if len(state.Sessions) != 1 || state.Sessions[0].ID != s.ID {
		t.Fatalf("state changed after failed load: %+v", state.Sessions)
	}
	if _, err := os.Stat(profile.PreviousPath()); err == nil {
		t.Fatal("failed validation wrote a previous restore point")
	}
}

func TestProfileLoadWarnsMissingDirAndResumesNoCommand(t *testing.T) {
	d, _ := profileTestDaemon(t)
	missing := filepath.Join(t.TempDir(), "gone")
	f := &profile.File{
		Version:  profile.Version,
		Name:     "warn",
		Settings: settings.Default(),
		Prefs:    prefs.Prefs{},
		Daemon: profile.Daemon{
			Version:  2,
			Projects: []proto.Project{{ID: "p1", Name: "work", Dir: t.TempDir()}},
			Sessions: []profile.DaemonSession{{
				ID: "s1", Project: "p1", Focus: "p1",
				Panes: []profile.DaemonPane{{ID: "p1", Dir: missing, URL: "https://example.com"}},
			}},
		},
	}
	path := filepath.Join(t.TempDir(), "warn.json")
	if err := profile.WriteTo(path, f, false); err != nil {
		t.Fatal(err)
	}
	res, err := d.profileLoad(profile.Source{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "directory") {
		t.Fatalf("warnings = %+v", res.Warnings)
	}
	state := d.state()
	if len(state.Sessions) != 1 || len(state.Sessions[0].Panes) != 1 {
		t.Fatalf("pane not retained: %+v", state.Sessions)
	}
}

func TestProfileTerminalDoesNotRerunCommandAndClosesOldPane(t *testing.T) {
	d, _ := profileTestDaemon(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	s, err := d.create(proto.CreateParams{Project: "p1", Dir: dir, Command: []string{"touch", marker}})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("initial command did not run")
		}
		time.Sleep(10 * time.Millisecond)
	}
	old := d.findPane(s.Panes[0].ID)
	if _, err := d.profileSave(profile.SaveParams{Source: profile.Source{Name: "term"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if _, err := d.profileLoad(profile.Source{Name: "term"}); err != nil {
		t.Fatal(err)
	}
	old.mu.Lock()
	closed := old.closed
	old.mu.Unlock()
	if !closed {
		t.Error("old pane was not closed by the profile load")
	}
	time.Sleep(250 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("the pane's previous command ran again on profile load")
	}
	state := d.state()
	if len(state.Sessions) != 1 || len(state.Sessions[0].Panes) != 1 || state.Sessions[0].Panes[0].PID == 0 {
		t.Fatalf("terminal pane not restored with a shell: %+v", state.Sessions)
	}
	// Wait briefly for the restored shell to start, then close it.
	np := d.findPane(state.Sessions[0].Panes[0].ID)
	waitPaneStart(t, np)
}

func TestProfileFailedApplyRollsBackFilesAndSessions(t *testing.T) {
	d, _ := profileTestDaemon(t)
	old, err := d.create(proto.CreateParams{Project: "p1", URL: "https://old.example", Name: "old"})
	if err != nil {
		t.Fatal(err)
	}
	set := settings.Load()
	set.FontSize = 12
	if err := settings.Save(set); err != nil {
		t.Fatal(err)
	}
	marker := &profile.File{
		Version: profile.Version, Name: "marker", SavedAt: 1700000000000,
		Settings: settings.Default(), Prefs: prefs.Prefs{},
		Daemon: profile.Daemon{
			Version:  2,
			Projects: []proto.Project{{ID: "p1", Name: "work", Dir: t.TempDir()}},
			Sessions: []profile.DaemonSession{{
				ID: "marker-s", Project: "p1", Focus: "marker-p",
				Panes: []profile.DaemonPane{{ID: "marker-p", URL: "https://marker.example"}},
			}},
		},
	}
	if err := profile.WritePrevious(marker); err != nil {
		t.Fatal(err)
	}
	target := &profile.File{
		Version: profile.Version, Name: "target", SavedAt: 1700000001000,
		Settings: settings.Default(), Prefs: prefs.Prefs{},
		Daemon: profile.Daemon{
			Version:  2,
			Projects: []proto.Project{{ID: "p1", Name: "work", Dir: t.TempDir()}},
			Sessions: []profile.DaemonSession{{
				ID: "target-s", Project: "p1", Focus: "target-p",
				Panes: []profile.DaemonPane{{ID: "target-p", URL: "https://target.example"}},
			}},
		},
	}
	target.Settings.FontSize = 20
	path := filepath.Join(t.TempDir(), "target.json")
	if err := profile.WriteTo(path, target, false); err != nil {
		t.Fatal(err)
	}
	// Make writing prefs fail after the sessions were already built.
	blocker := prefs.Path() + ".tmp"
	if err := os.MkdirAll(blocker, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := d.profileLoad(profile.Source{Path: path}); err == nil {
		t.Fatal("load succeeded with an unwritable prefs file")
	}
	if got := settings.Load().FontSize; got != 12 {
		t.Errorf("font size after rollback = %v, want 12", got)
	}
	state := d.state()
	if len(state.Sessions) != 1 || state.Sessions[0].ID != old.ID || state.Sessions[0].Name != "old" {
		t.Fatalf("sessions after rollback = %+v, want old %s", state.Sessions, old.ID)
	}
	prev, err := profile.ReadPrevious()
	if err != nil || prev.Name != "marker" {
		t.Fatalf("previous restore point clobbered: %+v, %v", prev, err)
	}
}

func TestProfileSilentCloseDoesNotWriteConversationHistory(t *testing.T) {
	d, _ := profileTestDaemon(t)
	p, err := newPane(d, "s1", proto.Pane{
		ID: "agent-pane", Dir: t.TempDir(), Status: proto.Idle,
		AgentSession: &proto.AgentSession{Agent: "claude", ID: "11111111-1111-1111-1111-111111111111"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p.silentEnd = true
	p.close()
	for _, c := range d.conversations() {
		if c.ID == "11111111-1111-1111-1111-111111111111" {
			t.Fatalf("silently closed pane was added to conversation history: %+v", c)
		}
	}
}

func TestProfilePluginWarningsUseTargetRegistry(t *testing.T) {
	d, _ := profileTestDaemon(t)
	st := d.pluginStore()
	const id = "com.example.demo"
	dir, err := st.PluginDir(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestTOML := `api_version = 1
id = "com.example.demo"
name = "Demo"
version = "1.0.0"
`
	if err := os.WriteFile(filepath.Join(dir, "hyla-plugin.toml"), []byte(manifestTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRegistry(&manifest.Registry{Version: 1, Plugins: map[string]manifest.RegistryEntry{
		id: {ID: id, Enabled: false, Source: "package"},
	}}); err != nil {
		t.Fatal(err)
	}
	base := &profile.File{
		Version: profile.Version, Settings: settings.Default(), Prefs: prefs.Prefs{},
		Plugins: profile.Plugins{Registry: &manifest.Registry{Version: 1, Plugins: map[string]manifest.RegistryEntry{
			id: {ID: id, Enabled: true, Source: "package"},
		}}},
		Daemon: profile.Daemon{
			Version:  2,
			Projects: []proto.Project{{ID: "p1", Name: "work", Dir: t.TempDir()}},
			Sessions: []profile.DaemonSession{{
				ID: "s1", Project: "p1", Focus: "p1",
				Panes: []profile.DaemonPane{{ID: "p1", Plugin: id, PluginView: "main", PluginTitle: "Demo"}},
			}},
		},
	}
	if warnings := d.profileWarnings(base); len(warnings) != 0 {
		t.Fatalf("profile enabling the installed plugin warned: %v", warnings)
	}
	base.Plugins.Registry.Plugins[id] = manifest.RegistryEntry{ID: id, Enabled: false, Source: "package"}
	if warnings := d.profileWarnings(base); len(warnings) != 1 || !strings.Contains(warnings[0], "disabled") {
		t.Fatalf("profile disabling the plugin warnings = %v, want one disabled warning", warnings)
	}
}

func TestProfileTerminalMissingDirKeepsPaneWithWarning(t *testing.T) {
	d, _ := profileTestDaemon(t)
	missing := filepath.Join(t.TempDir(), "gone")
	f := &profile.File{
		Version: profile.Version, Settings: settings.Default(), Prefs: prefs.Prefs{},
		Daemon: profile.Daemon{
			Version:  2,
			Projects: []proto.Project{{ID: "p1", Name: "work", Dir: t.TempDir()}},
			Sessions: []profile.DaemonSession{{
				ID: "s1", Project: "p1", Focus: "p1",
				Panes: []profile.DaemonPane{{ID: "p1", Dir: missing}},
			}},
		},
	}
	path := filepath.Join(t.TempDir(), "warn-term.json")
	if err := profile.WriteTo(path, f, false); err != nil {
		t.Fatal(err)
	}
	res, err := d.profileLoad(profile.Source{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "directory") {
		t.Fatalf("warnings = %+v", res.Warnings)
	}
	state := d.state()
	if len(state.Sessions) != 1 || len(state.Sessions[0].Panes) != 1 || state.Sessions[0].Panes[0].PID == 0 {
		t.Fatalf("terminal pane not retained with fallback shell: %+v", state.Sessions)
	}
	p := d.findPane(state.Sessions[0].Panes[0].ID)
	waitPaneStart(t, p)
	_defer := func() { _ = d.removeSession("s1") }
	_defer()
}
