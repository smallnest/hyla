package profile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hyla/internal/app/prefs"
	"hyla/internal/plugins/manifest"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

func home(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HYLA_HOME", dir)
	t.Setenv("HYLA_CONFIG", filepath.Join(dir, "config"))
	t.Setenv("HYLA_NO_KEYCHAIN", "1")
	settings.Reload()
	return dir
}

func sampleFile(t *testing.T) *File {
	t.Helper()
	set := settings.Default()
	set.ListenToken = "secret-token"
	return &File{
		Version:  Version,
		Name:     "demo",
		SavedAt:  1700000000000,
		Settings: set,
		Prefs:    prefs.Prefs{Selected: "s1"},
		Daemon: Daemon{
			Version:  2,
			Projects: []proto.Project{{ID: "p1", Name: "repo", Dir: "/tmp"}},
			Sessions: []DaemonSession{{
				ID: "s1", Project: "p1", Focus: "a",
				Panes: []DaemonPane{{ID: "a", Dir: "/tmp", Agent: &proto.AgentSession{Agent: "claude", ID: "11111111-1111-1111-1111-111111111111"}}},
			}},
		},
	}
}

func TestSettingsAndPrefsValid(t *testing.T) {
	home(t)
	f := sampleFile(t)
	if err := f.Validate(); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}
	bad := sampleFile(t)
	bad.Settings.FontSize = 100
	if err := bad.Validate(); err == nil {
		t.Fatal("invalid font size accepted")
	}
	bad2 := sampleFile(t)
	bad2.Prefs.SidebarWidth = 10
	if err := bad2.Validate(); err == nil {
		t.Fatal("invalid sidebar width accepted")
	}
}

func TestManagedLifecycleAndPermissions(t *testing.T) {
	home(t)
	f := sampleFile(t)
	if err := SaveManaged("work", f, false); err != nil {
		t.Fatal(err)
	}
	path, _ := ManagedPath("work")
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o, want 0600", st.Mode().Perm())
	}
	if err := SaveManaged("work", f, false); err == nil {
		t.Fatal("same-name save without overwrite succeeded")
	}
	list, err := List()
	if err != nil || len(list) != 1 || list[0].Name != "work" || list[0].Sessions != 1 || !list[0].HasSecrets {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := Rename("work", "play"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManaged("work"); err == nil {
		t.Fatal("old name still loads")
	}
	loaded, err := LoadManaged("play")
	if err != nil || loaded.Name != "play" {
		t.Fatalf("loaded = %+v, %v", loaded, err)
	}
	exportPath := filepath.Join(t.TempDir(), "out.json")
	if err := Export("play", exportPath, false); err != nil {
		t.Fatal(err)
	}
	meta, err := Import(exportPath, "", false)
	if err != nil || meta.Name != "out" {
		t.Fatalf("import = %+v, %v", meta, err)
	}
	if err := SaveManaged("mywork", sampleFile(t), false); err != nil {
		t.Fatal(err)
	}
	if err := WritePrevious(sampleFile(t)); err != nil {
		t.Fatal(err)
	}
	if prev, err := ReadPrevious(); err != nil || prev.Version != Version {
		t.Fatalf("previous = %+v, %v", prev, err)
	}
	if err := Delete("play"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManaged("play"); err == nil {
		t.Fatal("deleted profile loads")
	}
}

func TestValidationRejectsBadFiles(t *testing.T) {
	home(t)
	good, err := Encode(sampleFile(t))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		data string
	}{
		{"unknown field", strings.Replace(string(good), `"version": 1,`, `"version": 1, "extra": true,`, 1)},
		{"bad version", strings.Replace(string(good), `"version": 1,`, `"version": 99,`, 1)},
		{"trailing", string(good) + "{}"},
	}
	for _, c := range cases {
		if _, err := Parse([]byte(c.data)); err == nil {
			t.Errorf("%s accepted", c.name)
		}
	}
	dup := sampleFile(t)
	dup.Daemon.Sessions[0].Panes = append(dup.Daemon.Sessions[0].Panes, DaemonPane{ID: "a"})
	if _, err := Encode(dup); err == nil {
		t.Error("duplicate pane id accepted")
	}
	layout := sampleFile(t)
	layout.Daemon.Sessions[0].Panes = append(layout.Daemon.Sessions[0].Panes, DaemonPane{ID: "b"})
	layout.Daemon.Sessions[0].Layout = &proto.Layout{Pane: "a"}
	if _, err := Encode(layout); err == nil {
		t.Error("layout mismatch accepted")
	}
	ended := sampleFile(t)
	ended.Daemon.Ended = []proto.EndedSession{{AgentSession: proto.AgentSession{Agent: "claude", ID: "x"}}}
	if _, err := Encode(ended); err == nil {
		t.Error("ended history accepted")
	}
}

func TestPluginsCaptureAndApply(t *testing.T) {
	home(t)
	useKC := false
	st := &manifest.Store{BaseDir: t.TempDir(), UseKeychain: &useKC}
	if err := st.SaveRegistry(&manifest.Registry{Version: 1, Plugins: map[string]manifest.RegistryEntry{
		"com.example.demo": {ID: "com.example.demo", Enabled: true, Source: "package"},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveConfig("com.example.demo", map[string]any{"endpoint": "https://one"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSecret("com.example.demo", "token", "secret-one"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(st.DataRoot(), "com.example.demo"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.DataRoot(), "com.example.demo", "data"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := CapturePlugins(st)
	if err != nil {
		t.Fatal(err)
	}
	if p.Config["com.example.demo"]["endpoint"] != "https://one" || p.Secrets["com.example.demo"]["token"] != "secret-one" {
		t.Fatalf("captured = %+v", p)
	}
	if reg := p.Registry; reg == nil || !reg.Plugins["com.example.demo"].Enabled {
		t.Fatalf("registry = %+v", p.Registry)
	}
	// Change the live state, then apply the snapshot: config and secrets
	// return and plugin-data is untouched.
	if err := st.SaveConfig("com.example.demo", map[string]any{"endpoint": "https://two"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSecret("com.example.demo", "token", "secret-two"); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPlugins(st, p); err != nil {
		t.Fatal(err)
	}
	cfg, err := st.LoadConfig("com.example.demo")
	if err != nil || cfg["endpoint"] != "https://one" {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	sec, ok, err := st.GetSecret("com.example.demo", "token")
	if err != nil || !ok || sec != "secret-one" {
		t.Fatalf("secret = %q %v %v", sec, ok, err)
	}
	if b, err := os.ReadFile(filepath.Join(st.DataRoot(), "com.example.demo", "data")); err != nil || string(b) != "keep" {
		t.Fatalf("plugin data changed: %q %v", b, err)
	}
	// State the profile does not contain is removed.
	if err := st.SaveConfig("com.example.extra", map[string]any{"x": 1}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSecret("com.example.extra", "token", "extra"); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPlugins(st, p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mustConfigPath(t, st, "com.example.extra")); !os.IsNotExist(err) {
		t.Errorf("extra plugin config survived: %v", err)
	}
	if _, ok, _ := st.GetSecret("com.example.extra", "token"); ok {
		t.Error("extra plugin secret survived")
	}
	// JSON round trip.
	data, err := json.Marshal(sampleFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("round trip rejected: %v", err)
	}
}

func TestFeishuSecretRoundTripAndRemoval(t *testing.T) {
	home(t)
	useKC := false
	st := &manifest.Store{BaseDir: t.TempDir(), UseKeychain: &useKC}
	want := settings.FeishuSecret{AppID: "cli_a", AppSecret: "secret"}
	if err := settings.SaveFeishuSecret(want); err != nil {
		t.Fatal(err)
	}
	_, sec, _, _, err := CaptureFiles(st)
	if err != nil || sec == nil || sec.AppSecret != "secret" {
		t.Fatalf("captured feishu = %+v, %v", sec, err)
	}
	f := sampleFile(t)
	f.Feishu = sec
	if err := ApplyFiles(st, f); err != nil {
		t.Fatal(err)
	}
	got, err := settings.LoadFeishuSecret()
	if err != nil || got.AppSecret != "secret" {
		t.Fatalf("applied feishu = %+v, %v", got, err)
	}
	f.Feishu = nil
	if err := ApplyFiles(st, f); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.LoadFeishuSecret(); err != settings.ErrFeishuNotConfigured {
		t.Fatalf("feishu secret still there: %v", err)
	}
}

func TestProfileNameRulesAndFromPath(t *testing.T) {
	if err := ValidName("work"); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	for _, bad := range []string{"", " work", "work ", ".hidden", "a/b", "a\\b"} {
		if err := ValidName(bad); err == nil {
			t.Errorf("ValidName(%q) accepted", bad)
		}
	}
	if got := NameFromPath("/tmp/team.profile"); got != "team" {
		t.Errorf("NameFromPath = %q, want team", got)
	}
}

func TestSettingsCheckAcceptsZeroChimes(t *testing.T) {
	s := sampleFile(t)
	s.Settings.Chimes = settings.Chimes{}
	if err := s.Validate(); err != nil {
		t.Fatalf("zero chimes rejected: %v", err)
	}
}

func TestPrefsValidateReportsOneSidebarError(t *testing.T) {
	if errs := prefs.Validate(prefs.Prefs{SidebarWidth: -10}); len(errs) != 1 {
		t.Fatalf("errors = %v, want one", errs)
	}
}

func mustConfigPath(t *testing.T, st *manifest.Store, id string) string {
	t.Helper()
	p, err := st.ConfigPath(id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExportImportAndPreviousPermissions(t *testing.T) {
	home(t)
	f := sampleFile(t)
	if err := SaveManaged("work", f, false); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "out.json")
	if err := Export("work", dest, false); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(dest); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("export mode = %v, %v", st, err)
	}
	if err := WritePrevious(f); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(PreviousPath()); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("previous mode = %v, %v", st, err)
	}
}
