package menus

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo"

	"hyla/internal/actions"
	"hyla/internal/settings"
	"hyla/locales"
)

type stubMenusApp struct {
	st  settings.Settings
	rec bool
}

func (s *stubMenusApp) Settings() *settings.Settings            { return &s.st }
func (s *stubMenusApp) Recording() string                       { return "" }
func (s *stubMenusApp) RunID(id string, args map[string]string) {}
func (s *stubMenusApp) Update(fn func())                        { fn() }
func (s *stubMenusApp) SettingsWindow() *mygo.Window            { return nil }
func (s *stubMenusApp) CloseSettings()                          {}
func (s *stubMenusApp) WindowRecording() bool                   { return s.rec }

// The menus show an icon beside the actions of the set, and the menus made
// again, as they open, show the one icon made for them.
func TestMenuItemsShowIcons(t *testing.T) {
	app := &stubMenusApp{}
	for _, id := range []string{"settings.open", "session.new", "pane.split.right", "sidebar.toggle", "text.bigger", "text.smaller", "text.reset", QuickAction, "window.record"} {
		if it := Item(app, id); it.Icon == nil {
			t.Errorf("%s has no icon", id)
		}
	}
	if a, b := Item(app, "session.new"), Item(app, "session.new"); a.Icon != b.Icon {
		t.Error("an icon is made for each item, where one serves them all")
	}
	// The actions the menus go without: a quit of all, a pane or session
	// closed, the next pane, and a size of the text.
	for _, id := range []string{"app.quitAll", "session.rename", "pane.close", "session.close", "pane.next", "pane.previous", "session.next", "session.previous", "side.toggle"} {
		if it := Item(app, id); it.Icon != nil {
			t.Errorf("%s has an icon, where the menu goes without", id)
		}
	}
	for role, icon := range map[mygo.MenuRole]string{mygo.RoleUndo: "edit.undo", mygo.RoleRedo: "edit.redo"} {
		if it := roleItem(role, icon); it.Icon == nil {
			t.Errorf("the system's item %v has no icon", role)
		}
	}
	// The window's recording stops: the item shows the square, not the dot.
	rec := &stubMenusApp{rec: true}
	if it := Item(rec, "window.record"); it.Icon != menuIcon("window.stop") {
		t.Error("the recording item shows the dot while it records")
	}
}

// The Plugins menu's own items show their icons too.
func TestPluginMenuItemsShowIcons(t *testing.T) {
	for _, it := range PluginMenuItems(&stubMenusApp{}) {
		if it.ID == "settings.plugins" && it.Icon == nil {
			t.Error("Manage Plugins has no icon")
		}
	}
}

// A menu's items hold an icon each, so that their labels start together:
// the items without one of the set get the clear icon, and a separator
// takes none.
func TestMenuItemIconsLineUp(t *testing.T) {
	app := &stubMenusApp{}
	items := alignIcons([]*mygo.MenuItem{Item(app, "settings.open"), Item(app, "text.bigger"), mygo.Separator()})
	if items[1].Icon == nil {
		t.Error("an item without an icon of the set has none: its label does not line up")
	}
	if items[0].Icon == items[1].Icon {
		t.Error("the clear icon is the one of an action that has its own")
	}
	if items[2].Icon != nil {
		t.Error("a separator takes an icon")
	}
}

// The Window menu is the app's, so that Bring All to Front keeps the icon
// column the other menus' labels start in.
func TestWindowMenuItemsKeepTheIconColumn(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the Window menu's items are macOS's")
	}
	items := windowMenuItems()
	if len(items) != 4 || items[2].Type != mygo.MenuItemSeparator || items[3].Role != mygo.RoleFront {
		t.Fatalf("Window menu items = %+v, want minimize, zoom, a separator, and Bring All to Front", items)
	}
	for _, it := range alignIcons(items) {
		if it.Type == mygo.MenuItemSeparator {
			continue
		}
		if it.Icon == nil {
			t.Errorf("the Window menu's item %q has no icon column", it.Role)
		}
	}
	if items[0].Icon == blankMenuIcon() || items[1].Icon == blankMenuIcon() {
		t.Error("the Window menu's minimize and zoom take the clear icon, not their own")
	}
}

// The View menu opens the command palette, under the name it goes by, and
// leaves the side panel's toggle out.
func TestViewMenuOpensThePalette(t *testing.T) {
	var pal, side bool
	for _, it := range viewMenuItems(&stubMenusApp{}) {
		switch it.ID {
		case "palette.open.view":
			pal = true
			if it.Label != locales.ActionCommandPalette() {
				t.Errorf("the command palette's label = %q, want %q", it.Label, locales.ActionCommandPalette())
			}
			if it.Accelerator == "" {
				t.Error("the command palette's item shows no shortcut")
			}
		case "side.toggle":
			side = true
		}
	}
	if !pal {
		t.Fatal("the View menu has no command palette")
	}
	if side {
		t.Error("the View menu has the side panel's toggle")
	}
}

func TestPluginMenuItemsExcludesContextMenuOnly(t *testing.T) {
	t.Cleanup(actions.ClearPluginActions)
	actions.SetPluginActions("com.example", []actions.Action{
		{ID: "plugin.com.example.menu", Title: "Top Level", Menu: "Plugins", PluginID: "com.example"},
		{ID: "plugin.com.example.ctx", Title: "Context Only", Menu: "Context", PluginID: "com.example"},
	})
	items := PluginMenuItems(&stubMenusApp{})
	var ids []string
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	var hasMenu, hasCtx bool
	for _, id := range ids {
		if id == "plugin.com.example.menu" {
			hasMenu = true
		}
		if id == "plugin.com.example.ctx" {
			hasCtx = true
		}
	}
	if !hasMenu || hasCtx {
		t.Fatalf("PluginMenuItems ids=%v, want top-level included and Context excluded", ids)
	}
}

func TestPluginMenuPaneRoutingExcludesPluginsMenu(t *testing.T) {
	t.Cleanup(actions.ClearPluginActions)
	actions.SetPluginActions("hyla.timeline", []actions.Action{
		{ID: "hyla.timeline.open", Title: "Open Timeline Pane", Menu: "Pane", Keys: "CmdOrCtrl+Alt+T", PluginID: "hyla.timeline"},
	})
	paneItems := PaneMenuItems(&stubMenusApp{})
	var foundInPane bool
	for _, it := range paneItems {
		if it.ID == "hyla.timeline.open" {
			foundInPane = true
			break
		}
	}
	if !foundInPane {
		t.Fatal("expected Pane-targeted plugin action inside PaneMenuItems")
	}
	for _, it := range PluginMenuItems(&stubMenusApp{}) {
		if it.ID == "hyla.timeline.open" {
			t.Fatal("did not expect Pane-targeted plugin action duplicated inside PluginMenuItems")
		}
	}
}

func TestSkillInstallInPluginsMenu(t *testing.T) {
	app := &stubMenusApp{}
	for _, it := range PaneMenuItems(app) {
		if it.ID == "skill.install" {
			t.Fatal("did not expect skill.install in PaneMenuItems")
		}
	}
	var found bool
	for _, it := range PluginMenuItems(app) {
		if it.ID == "skill.install" {
			found = true
			if it.Label != locales.ActionSkillInstall() {
				t.Fatalf("skill.install Label = %q, want %q", it.Label, locales.ActionSkillInstall())
			}
			break
		}
	}
	if !found {
		t.Fatal("expected skill.install in PluginMenuItems")
	}
	act, ok := actions.Find("skill.install")
	if !ok {
		t.Fatal("expected skill.install in actions.Find")
	}
	if act.Menu != "Plugins" {
		t.Fatalf("skill.install Menu = %q, want %q", act.Menu, "Plugins")
	}
}

func TestWindowRecordAtBottomOfPluginsMenu(t *testing.T) {
	items := PluginMenuItems(&stubMenusApp{})
	if len(items) < 2 {
		t.Fatalf("PluginMenuItems len = %d, want >= 2", len(items))
	}
	sep := items[len(items)-2]
	last := items[len(items)-1]
	if sep.Type != mygo.MenuItemSeparator {
		t.Fatalf("second-to-last Plugins menu item Type = %v, want MenuItemSeparator", sep.Type)
	}
	if last.ID != "window.record" {
		t.Fatalf("last Plugins menu item ID = %q, want %q", last.ID, "window.record")
	}
	if last.Label != locales.ActionRecordWindow() {
		t.Fatalf("last Plugins menu item Label = %q, want %q", last.Label, locales.ActionRecordWindow())
	}
	act, ok := actions.Find("window.record")
	if !ok {
		t.Fatal("expected window.record in actions.Find")
	}
	if act.Menu != "Plugins" {
		t.Fatalf("window.record Menu = %q, want %q", act.Menu, "Plugins")
	}
}

func TestSessionsOpenBelowSplitDown(t *testing.T) {
	items := PaneMenuItems(&stubMenusApp{})
	for i, it := range items {
		if it.ID != "pane.split.down" {
			continue
		}
		if i+2 >= len(items) || items[i+1].Type != mygo.MenuItemSeparator || items[i+2].ID != "sessions.open" {
			t.Fatalf("items after pane.split.down = %v, want a separator then sessions.open", menuItemIDs(items[i+1:]))
		}
		return
	}
	t.Fatal("no pane.split.down in PaneMenuItems")
}

func menuItemIDs(items []*mygo.MenuItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		if it.Type == mygo.MenuItemSeparator {
			out[i] = "---"
			continue
		}
		out[i] = it.ID
	}
	return out
}
