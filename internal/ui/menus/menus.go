// Package menus holds the app's menu, its items and the actions' titles:
// what a menu, the command palette and the tray show of an action, and
// the shortcut it takes.
package menus

import (
	"bytes"
	"image"
	"image/png"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"hyla/internal/actions"
	"hyla/internal/settings"
	"hyla/internal/ui/glyph"
	uisettings "hyla/internal/ui/settings"
	"hyla/locales"
)

// App is what the menus ask of the app they act on.
type App interface {
	// Settings are the settings, whose shortcuts the menus show, and
	// Recording is the action a shortcut is typed for, while one is.
	Settings() *settings.Settings
	Recording() string
	// Run runs an action, as a menu's item does, and Update runs fn on
	// the main thread.
	RunID(id string, args map[string]string)
	Update(fn func())
	// SettingsWindow is the Settings window, while it is open, and
	// CloseSettings closes it.
	SettingsWindow() *mygo.Window
	CloseSettings()
	// WindowRecording reports whether window screen recording is active.
	WindowRecording() bool
}

// QuickAction is the quick terminal's action.
const QuickAction = "quickTerminal.toggle"

// KeyNames are the keys a shortcut may name, as Settings names them.
var KeyNames = uisettings.KeyNames

// blankMenuIcon is the icon of an item without one of the set, made once:
// an image as clear as the menus' own, it holds the menus' icon column as
// wide as the icons of the items that have one.
var blankMenuIcon = sync.OnceValue(func() *mygo.MenuIcon {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		return nil
	}
	ic, err := mygo.NewMenuIcon(b.Bytes(), true)
	if err != nil {
		return nil
	}
	return ic
})

// alignIcons gives a menu's items the icon column, which the labels of a
// menu line up in: the items without an icon of the set get a clear one.
func alignIcons(items []*mygo.MenuItem) []*mygo.MenuItem {
	for _, it := range items {
		if it.Type == mygo.MenuItemSeparator || it.Icon != nil {
			continue
		}
		it.Icon = blankMenuIcon()
	}
	return items
}

// Item is the menu item of an action, which runs it on the main thread.
func Item(a App, id string) *mygo.MenuItem {
	act, _ := actions.Find(id)
	return &mygo.MenuItem{
		ID:          id,
		Label:       Title(a, id),
		Icon:        itemIcon(a, id),
		Accelerator: accelerator(a, act),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			// Closing is the window's in front: Settings closes itself.
			if (id == "pane.close" || id == "session.close") && a.SettingsWindow() != nil && mygo.FocusedWindow() == a.SettingsWindow() {
				a.CloseSettings()
				return
			}
			a.Update(func() { a.RunID(id, nil) })
		},
	}
}

// titles are the actions' titles in the language the app shows; an
// Action's Title stays English, for `hyla actions`.
var titles = map[string]func() string{
	"settings.open":       locales.ActionSettings,
	"profile.save":        locales.ActionProfileSave,
	"profile.load":        locales.ActionProfileLoad,
	"cli.install":         locales.ActionInstallCli,
	"skill.install":       locales.ActionSkillInstall,
	"app.quitAll":         locales.ActionQuitAll,
	"session.new":         locales.ActionNewSession,
	"session.newHome":     locales.ActionNewSessionHome,
	"session.newWorktree": locales.ActionNewSessionWorktree,
	"arena.open":          locales.ActionArenaOpen,
	"mq.open":             locales.ActionMergeQueueOpen,
	"dream.open":          locales.DreamBoard,
	"workspace.open":      locales.WorkspaceTitle,
	"swarm.open":          locales.SwarmBoard,
	"project.open":        locales.ActionOpenProject,
	"palette.open":        locales.ActionGoToSession,
	"conversation.resume": locales.ActionResumeConversation,
	"session.attention":   locales.ActionJumpToAttention,
	"session.next":        locales.ActionNextSession,
	"session.previous":    locales.ActionPreviousSession,
	"session.rename":      locales.ActionRenameSession,
	"pane.restart":        locales.ActionRestartPane,
	"pane.close":          locales.ActionClose,
	"session.close":       locales.ActionCloseSession,
	"find.open":           locales.ActionFind,
	"find.next":           locales.ActionFindNext,
	"find.previous":       locales.ActionFindPrevious,
	"pane.split.right":    locales.ActionSplitRight,
	"pane.split.down":     locales.ActionSplitDown,
	"pane.fork":           locales.ActionForkSession,
	"pane.crossReview":    locales.ActionCrossReview,
	"pane.handoff":        locales.ActionHandoff,
	"pane.browser":        locales.ActionNewBrowser,
	"prompt.toggle":       locales.ActionPromptBox,
	"pane.zoom":           locales.ActionZoomPane,
	"pane.next":           locales.ActionNextPane,
	"pane.previous":       locales.ActionPreviousPane,
	"pane.left":           locales.ActionPaneLeft,
	"pane.right":          locales.ActionPaneRight,
	"pane.up":             locales.ActionPaneAbove,
	"pane.down":           locales.ActionPaneBelow,
	"sidebar.toggle":      locales.ActionToggleSidebar,
	"side.toggle":         locales.ActionTogglePanel,
	"changes.toggle":      locales.ActionToggleChanges,
	"files.toggle":        locales.ActionToggleFiles,
	"info.toggle":         locales.ActionToggleInfo,
	"subagents.open":      locales.ActionSubagentsOpen,
	"sessions.open":       locales.ActionSessionsOpen,
	"pane.chat":           locales.ActionToggleChat,
	"text.bigger":         locales.ActionBigger,
	"text.smaller":        locales.ActionSmaller,
	"text.reset":          locales.ActionActualSize,
	"pet.toggle":          locales.ActionTogglePet,
	"window.record":       locales.ActionRecordWindow,
	QuickAction:           locales.ActionQuickTerminal,
}

// icons are the menus' icons, by action, or by the system's item they draw
// for: the app's own set, drawn beside the labels where a platform shows
// them, which macOS does on every item.
// An action without one of the set has none, rather than another's: a
// shortcut item of the text's size, or a recording, reads as well alone.
var icons = map[string]*ui.SVG{
	"settings.open":       glyph.Gear,
	"profile.save":        glyph.Archive,
	"profile.load":        glyph.History,
	"settings.plugins":    glyph.Plugins,
	"cli.install":         glyph.Terminal,
	"skill.install":       glyph.Sparkles,
	"project.open":        glyph.Folder,
	"session.new":         glyph.Plus,
	"session.newHome":     glyph.Terminal,
	"session.newWorktree": glyph.Branch,
	"arena.open":          glyph.Swap,
	"mq.open":             glyph.ChevronsUpDown,
	"workspace.open":      glyph.Archive,
	"pane.handoff":        glyph.Link,
	"palette.open":        glyph.Search,
	"session.attention":   glyph.Bell,
	"pane.restart":        glyph.Reload,
	"find.open":           glyph.Search,
	"find.next":           glyph.ChevronDown,
	"find.previous":       glyph.ChevronUp,
	"pane.split.right":    glyph.SplitRight,
	"pane.split.down":     glyph.SplitDown,
	"pane.fork":           glyph.Branch,
	"pane.crossReview":    glyph.Diff,
	"pane.browser":        glyph.Globe,
	"prompt.toggle":       glyph.Sparkles,
	"pane.zoom":           glyph.Zoom,
	"pane.left":           glyph.ChevronLeft,
	"pane.right":          glyph.Chevron,
	"pane.up":             glyph.ChevronUp,
	"pane.down":           glyph.ChevronDown,
	"subagents.open":      glyph.Chat,
	"sessions.open":       glyph.History,
	"pane.chat":           glyph.Chat,
	"sidebar.toggle":      glyph.Sidebar,
	"changes.toggle":      glyph.Diff,
	"files.toggle":        glyph.Doc,
	"info.toggle":         glyph.Info,
	"pet.toggle":          glyph.Sparkles,
	"text.bigger":         glyph.TextBigger,
	"text.smaller":        glyph.TextSmaller,
	"text.reset":          glyph.TextActual,
	QuickAction:           glyph.Terminal,

	// The Window menu's, which the app draws for the column too.
	"window.minimize": glyph.Minimize,
	"window.zoom":     glyph.Zoom,

	// The window's recording, which shows the stop while it records.
	"window.record": glyph.Record,
	"window.stop":   glyph.StopSquare,

	// The Edit menu's own items, which the app draws.
	"edit.undo":  glyph.Undo,
	"edit.redo":  glyph.Redo,
	"edit.cut":   glyph.Cut,
	"edit.copy":  glyph.CopyPages,
	"edit.paste": glyph.Paste,
}

// menuIcons are the icons made of icons' SVGs, by action: MyGo holds one
// icon for every item that shows it, and the menus are made again as they
// open, so each is drawn once.
var menuIcons = struct {
	sync.Mutex
	m map[string]*mygo.MenuIcon
}{m: map[string]*mygo.MenuIcon{}}

// roleItem is one of the system's items, as the Edit menu's undo and redo,
// with an icon of the set: the menu shows the system's label, and the
// icon, as it shows a pane's.
func roleItem(role mygo.MenuRole, icon string) *mygo.MenuItem {
	it := &mygo.MenuItem{Role: role}
	it.Icon = menuIcon(icon)
	return it
}

// itemIcon is an action's icon, the window's recording showing the square
// of a stop while it records.
func itemIcon(a App, id string) *mygo.MenuIcon {
	if id == "window.record" && a != nil && a.WindowRecording() {
		return menuIcon("window.stop")
	}
	return menuIcon(id)
}

// menuIcon is an action's icon, or nil where the set has none.
func menuIcon(id string) *mygo.MenuIcon {
	svg, ok := icons[id]
	if !ok {
		return nil
	}
	menuIcons.Lock()
	defer menuIcons.Unlock()
	if ic := menuIcons.m[id]; ic != nil {
		return ic
	}
	ic, err := mygo.NewMenuIconSVG(svg, true)
	if err != nil {
		return nil
	}
	menuIcons.m[id] = ic
	return ic
}

// Title is an action's title as the menus, the palette and Settings show
// it.
func Title(a App, id string) string {
	if id == "window.record" && a != nil && a.WindowRecording() {
		return locales.ActionStopRecording()
	}
	if t, ok := titles[id]; ok {
		return t()
	}
	act, _ := actions.Find(id)
	return act.Title
}

// accelerator is an action's shortcut in the menus: none while the user
// types a new one in Settings, and none of a global one, which the system
// takes before the menus.
func accelerator(a App, act actions.Action) string {
	if a.Recording() != "" || act.Global {
		return ""
	}
	return actions.Keys(act, a.Settings().Shortcuts)
}

// Items returns the items of a menu's actions, in their order, with
// separators where the groups change.
func Items(a App, menu string, groups ...[]string) []*mygo.MenuItem {
	var out []*mygo.MenuItem
	for i, g := range groups {
		if i > 0 {
			out = append(out, mygo.Separator())
		}
		for _, id := range g {
			out = append(out, Item(a, id))
		}
	}
	return out
}

// Menu is the app's menu: its own, the sessions', panes' and views', the
// edit menu's and the window's.
func Menu(a App) *mygo.Menu {
	appMenu := []*mygo.MenuItem{{Role: mygo.RoleAbout}, updater.MenuItem(), mygo.Separator(), Item(a, "settings.open"), Item(a, "cli.install"),
		mygo.Separator(), Item(a, "profile.save"), Item(a, "profile.load"),
		mygo.Separator(), {Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(),
		{Label: locales.MenuQuitApp(mygo.App.Name()), Accelerator: QuitKeys, ToolTip: locales.MenuQuitTip(), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		Item(a, "app.quitAll")}
	// The app menu is macOS's: MyGo leaves it out elsewhere, with its items'
	// shortcuts, so they go in a menu of Hyla's there, without macOS's own.
	hyla := &mygo.MenuItem{Role: mygo.RoleAppMenu, Submenu: appMenu}
	if runtime.GOOS != "darwin" {
		hyla = &mygo.MenuItem{Label: "Hyla", Submenu: []*mygo.MenuItem{Item(a, "settings.open"), Item(a, "cli.install"), mygo.Separator(), Item(a, "profile.save"), Item(a, "profile.load"), updater.MenuItem(), mygo.Separator(),
			{Label: locales.MenuQuit(), Accelerator: QuitKeys, ToolTip: locales.MenuQuitTip(), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
			Item(a, "app.quitAll")}}
	}
	view := viewMenuItems(a)
	pluginsSubmenu := PluginMenuItems(a)
	top := []*mygo.MenuItem{
		hyla,
		{Label: locales.MenuSession(), Submenu: Items(a, "Session",
			[]string{"project.open", "session.new", "session.newHome", "session.newWorktree"},
			[]string{"workspace.open", "arena.open", "mq.open", "dream.open", "swarm.open", "pane.handoff"},
			[]string{"palette.open", "session.attention", "session.next", "session.previous"},
			[]string{"session.rename", "pane.restart"},
			[]string{"pane.close", "session.close"})},
		// The Edit menu's own items, then finding.
		{Role: mygo.RoleEditMenu, Submenu: append([]*mygo.MenuItem{roleItem(mygo.RoleUndo, "edit.undo"), roleItem(mygo.RoleRedo, "edit.redo"), mygo.Separator(),
			roleItem(mygo.RoleCut, "edit.cut"), roleItem(mygo.RoleCopy, "edit.copy"), roleItem(mygo.RolePaste, "edit.paste"),
			{Role: mygo.RoleSelectAll}, mygo.Separator()},
			Items(a, "Edit", []string{"find.open", "find.next", "find.previous"})...)},
		{Label: locales.MenuPane(), Submenu: PaneMenuItems(a)},
		{Label: locales.MenuView(), Submenu: view},
		{Label: locales.MenuPlugins(), Submenu: pluginsSubmenu},
		// The Window menu is the system's, and the list of windows comes
		// after these items: they are the app's here for the icon column,
		// which the system's own would not hold (roleSubmenu).
		{Role: mygo.RoleWindowMenu, Submenu: windowMenuItems()},
	}
	for _, it := range top {
		it.Submenu = alignIcons(it.Submenu)
	}
	return mygo.NewMenu(top)
}

// viewMenuItems are the View menu's: the command palette, what the window
// shows, the text's size, the quick terminal, and the window's whole
// screen.
func viewMenuItems(a App) []*mygo.MenuItem {
	// The session switcher is the command palette: the View menu names it
	// what it is, and it keeps the shortcut the Session menu's shows.
	pal := Item(a, "palette.open")
	pal.ID = "palette.open.view"
	pal.Label = locales.ActionCommandPalette()
	view := append([]*mygo.MenuItem{pal, mygo.Separator()},
		Items(a, "View", []string{"sidebar.toggle", "changes.toggle", "files.toggle", "info.toggle", "pet.toggle"},
			[]string{"text.bigger", "text.smaller", "text.reset"}, []string{QuickAction})...)
	view = append(view, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleToggleFullScreen})
	// The inspector is a development build's: a production build leaves it
	// out, and its window's DevTools off, where the item would do nothing.
	if mygo.IsDev() {
		view = append(view, &mygo.MenuItem{Role: mygo.RoleToggleDevTools})
	}
	return view
}

// windowMenuItems are the Window menu's items as the system has them, which
// the app gives the icon column, where the system's own items have none:
// Bring All to Front started its label under the icons of the menus' items.
func windowMenuItems() []*mygo.MenuItem {
	if runtime.GOOS != "darwin" {
		return []*mygo.MenuItem{{Role: mygo.RoleMinimize}, {Role: mygo.RoleClose}}
	}
	return []*mygo.MenuItem{roleItem(mygo.RoleMinimize, "window.minimize"), roleItem(mygo.RoleZoom, "window.zoom"),
		mygo.Separator(), {Role: mygo.RoleFront}}
}

// PaneMenuItems builds the items shown under the top-level Pane menu,
// including enabled plugin actions targeting "Pane".
func PaneMenuItems(a App) []*mygo.MenuItem {
	out := Items(a, "Pane", []string{"pane.split.right", "pane.split.down"})
	out = append(out, mygo.Separator(), Item(a, "sessions.open"))
	out = append(out, Items(a, "Pane", []string{"pane.fork", "pane.crossReview", "pane.handoff"})...)
	out = append(out, mygo.Separator(), Item(a, "pane.browser"), Item(a, "subagents.open"))
	out = append(out, pluginItemsForMenu(a, "Pane")...)
	out = append(out, mygo.Separator())
	out = append(out, Items(a, "Pane",
		[]string{"pane.zoom"},
		[]string{"pane.next", "pane.previous", "pane.left", "pane.right", "pane.up", "pane.down"})...)
	return out
}

func pluginItemsForMenu(a App, menu string) []*mygo.MenuItem {
	var out []*mygo.MenuItem
	for _, act := range actions.List() {
		if act.PluginID == "" || !strings.EqualFold(strings.TrimSpace(act.Menu), menu) {
			continue
		}
		out = append(out, Item(a, act.ID))
	}
	return out
}

func isDedicatedMenu(menu string) bool {
	switch strings.ToLower(strings.TrimSpace(menu)) {
	case "context", "pane", "session", "edit", "view":
		return true
	}
	return false
}

// PluginMenuItems builds the items shown under the top-level Plugins menu.
func PluginMenuItems(a App) []*mygo.MenuItem {
	var out []*mygo.MenuItem
	for _, act := range actions.List() {
		if act.PluginID == "" || act.Menu == "" || isDedicatedMenu(act.Menu) {
			continue
		}
		out = append(out, Item(a, act.ID))
	}
	if len(out) > 0 {
		out = append(out, mygo.Separator())
	}
	out = append(out, &mygo.MenuItem{
		ID:    "settings.plugins",
		Label: locales.MenuManagePlugins(),
		Icon:  menuIcon("settings.plugins"),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			a.Update(func() { a.RunID("settings.open", map[string]string{"page": "plugins"}) })
		},
	}, Item(a, "skill.install"), mygo.Separator(), Item(a, "window.record"))
	return out
}

// Keys is an action's shortcut as the menus show it, "" when it has none.
func Keys(a App, id string) string {
	act, _ := actions.Find(id)
	return actions.Glyphs(actions.Keys(act, a.Settings().Shortcuts))
}

// Tip is a button's tooltip: what it does, with its action's shortcut.
func Tip(a App, title, id string) string {
	if k := Keys(a, id); k != "" {
		return title + " (" + k + ")"
	}
	return title
}

// Shortcut shows an action's shortcut by a context menu's item.
func Shortcut(a App, it *ui.MenuItem, id string) *ui.MenuItem {
	act, _ := actions.Find(id)
	if mods, k, ok := ParseShortcut(actions.Keys(act, a.Settings().Shortcuts)); ok {
		return it.Shortcut(mods, k)
	}
	return it
}

// ParseShortcut converts an accelerator string such as "CmdOrCtrl+Shift+P"
// into UI modifiers and key, returning false when empty or unrecognized.
func ParseShortcut(accel string) (ui.Modifiers, ui.Key, bool) {
	if accel == "" {
		return 0, 0, false
	}
	parts := strings.Split(accel, "+")
	var mods ui.Modifiers
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "cmdorctrl", "commandorcontrol":
			mods |= ui.Cmd
		case "cmd", "command", "super", "meta", "win":
			mods |= ui.Super
		case "ctrl", "control":
			mods |= ui.Ctrl
		case "alt", "option":
			mods |= ui.Alt
		case "shift":
			mods |= ui.Shift
		}
	}
	last := strings.TrimSpace(parts[len(parts)-1])
	for k, name := range KeyNames() {
		if strings.EqualFold(name, last) {
			return mods, k, true
		}
	}
	return 0, 0, false
}

// QuitKeys quits the app: Control+Q is the terminal's on Windows and
// Linux.
var QuitKeys = func() string {
	if runtime.GOOS == "darwin" {
		return "CmdOrCtrl+Q"
	}
	return "Ctrl+Shift+Q"
}()
