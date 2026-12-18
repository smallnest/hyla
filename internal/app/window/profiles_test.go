package window

import (
	"strings"
	"testing"

	"hyla/internal/app/prefs"
	"hyla/internal/profile"
	"hyla/internal/proto"
	"hyla/internal/settings"
	uisettings "hyla/internal/ui/settings"
	"hyla/internal/ui/webpane"
)

func TestProfilesSettingsPage(t *testing.T) {
	a := testApp(t)
	a.Ss.Draft = map[string]string{}
	a.Ss.Page = "profiles"
	a.Ss.ProfilesLoaded = true
	a.Ss.Profiles = []profile.Meta{
		{Name: "work", SavedAt: 1700000000000, Version: 1, Projects: 2, Sessions: 3, Panes: 5},
		{Name: "broken", Error: "read profile: bad json"},
	}
	tt := newUITester(t, uisettings.View(a), 820, 900)
	tt.Frame()
	for _, want := range []string{"Profiles", "work", "broken", "Save Current State", "Restore Previous State", "No profiles"} {
		if want == "No profiles" {
			// The page's empty note is not shown while profiles exist.
			continue
		}
		if !tt.HasText(want) && !containsText(tt.Texts(), want) {
			t.Errorf("profiles page missing %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("No profiles yet.") {
		t.Error("empty note shown with profiles")
	}
}

func containsText(texts []string, want string) bool {
	for _, s := range texts {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

func TestProfileMenuActionOpensProfilesPage(t *testing.T) {
	a := testApp(t)
	a.run("profile.load", nil)
	if a.Ss.Page != "profiles" {
		t.Fatalf("page = %q, want profiles", a.Ss.Page)
	}
}

func TestReloadProfileAppliesFilesAndSelection(t *testing.T) {
	a := testApp(t)
	set := settings.Load()
	set.FontSize = 19
	if err := settings.Save(set); err != nil {
		t.Fatal(err)
	}
	p := prefs.Load()
	p.SidebarWidth = 333
	p.Selected = "s2"
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	// The new state the daemon sent before the profile event.
	a.St.Sessions = []proto.Session{{
		ID: "s2", Project: "p1", Name: "loaded",
		Panes: []proto.Pane{{ID: "c", Dir: "/tmp", Status: proto.Idle, Progress: -1}},
		Focus: "c",
	}}
	a.St.Projects = []proto.Project{{ID: "p1", Name: "demo", Dir: "/tmp"}}
	a.reloadProfile()
	if got := a.settingsIn.FontSize; got != 19 {
		t.Errorf("font size = %v, want 19", got)
	}
	if got := a.Prefs.SidebarWidth; got != 333 {
		t.Errorf("sidebar width = %v, want 333", got)
	}
	if a.Selected != "s2" {
		t.Errorf("selected = %q, want s2", a.Selected)
	}
}

func TestProfileEventBeforeStateKeepsLoadedPrefs(t *testing.T) {
	a := testApp(t)
	target := prefs.Prefs{Selected: "s2", SidebarWidth: 344}
	if err := target.Save(); err != nil {
		t.Fatal(err)
	}
	a.prepareProfileReload()
	if !a.profilePending {
		t.Fatal("profile reload not awaited by state")
	}
	if got := prefs.Load().SidebarWidth; got != 344 {
		t.Fatalf("preparing the profile overwrote prefs with %v", got)
	}
	// The daemon's new state arrives next.
	st := a.St
	st.Sessions = []proto.Session{{
		ID: "s2", Project: "p1", Name: "loaded",
		Panes: []proto.Pane{{ID: "c", Dir: "/tmp", Status: proto.Idle, Progress: -1}},
		Focus: "c",
	}}
	a.TakeStateOf(a.Local(), st)
	if a.profilePending {
		t.Fatal("profile reload stayed pending after state")
	}
	if a.Selected != "s2" {
		t.Fatalf("selected = %q, want s2", a.Selected)
	}
	if got := prefs.Load(); got.SidebarWidth != 344 || got.Selected != "s2" {
		t.Fatalf("prefs after selecting = %+v, want width 344 selected s2", got)
	}
}

func TestProfileReloadDropsReusedPaneViews(t *testing.T) {
	a := testApp(t)
	a.profilePending = true
	a.Webs = map[string]*webpane.Entry{"a": {}}
	state := a.St
	state.Sessions = []proto.Session{{
		ID: "s1", Project: "p1", Name: "reused",
		Panes: []proto.Pane{{ID: "a", Dir: "/tmp", Status: proto.Idle, Progress: -1, URL: "https://new.example"}},
		Focus: "a",
	}}
	a.TakeStateOf(a.Local(), state)
	if _, ok := a.Webs["a"]; ok {
		t.Fatal("webview for reused pane id survived profile load")
	}
}
