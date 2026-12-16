package window

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/plugins/rpc"
	"hyla/internal/plugins/uihost"
	"hyla/internal/proto"
	"hyla/internal/ui/files"
	"hyla/internal/ui/info"
	"hyla/internal/ui/pluginview"
	"hyla/internal/ui/side"
	"hyla/internal/ui/theme"
)

// pluginViewHost adapts *App to the plugin view package without exporting
// the app's internals.
type pluginViewHost struct{ a *App }

func (v pluginViewHost) Coordinator() *uihost.Coordinator      { return v.a.Plugins }
func (v pluginViewHost) Local() *host.Host                     { return v.a.Local() }
func (v pluginViewHost) HostOf(id string) *host.Host           { return v.a.HostOf(id) }
func (v pluginViewHost) Session(id string) *proto.Session      { return v.a.session(id) }
func (v pluginViewHost) FocusOf(s *proto.Session) string       { return v.a.focusOf(s) }
func (v pluginViewHost) SetFocus(s *proto.Session, p string)   { v.a.setFocus(s, p) }
func (v pluginViewHost) RunLater(fn func())                    { v.a.RunLater(fn) }
func (v pluginViewHost) Main(fn func())                        { v.a.main(fn) }
func (v pluginViewHost) Toast(msg string)                      { v.a.toast(msg) }
func (v pluginViewHost) Locale() string                        { return v.a.pluginLocaleValue() }
func (v pluginViewHost) HostKey(h *host.Host) string           { return v.a.pluginHostKey(h) }
func (v pluginViewHost) HostSupportsPlugins(h *host.Host) bool { return v.a.hostSupportsPlugins(h) }
func (v pluginViewHost) DaemonStatuses(key string) []rpc.PluginStatus {
	return v.a.daemonPluginStatuses(key)
}
func (v pluginViewHost) Window() *mygo.Window { return v.a.Win }
func (v pluginViewHost) Run(id string, args map[string]string) {
	v.a.run(id, args)
}
func (v pluginViewHost) RunPluginAction(id string, args map[string]string) bool {
	return v.a.runPluginAction(id, args)
}
func (v pluginViewHost) OpenPluginPane(s *proto.Session, pluginID, slotID, title, direction string, args map[string]string) {
	v.a.openPluginPane(s, pluginID, slotID, title, direction, args)
}
func (v pluginViewHost) RestartSession(id string)     { v.a.RestartSession(id) }
func (v pluginViewHost) PaneRef(id string) *ui.Handle { return v.a.paneRef(id) }
func (v pluginViewHost) PaneMessage(c *ui.Context, pal *theme.Palette, title, detail, action string, fn func()) {
	v.a.PaneMessage(c, pal, title, detail, action, fn)
}
func (v pluginViewHost) SideMessage(c *ui.Context, pal *theme.Palette, title, detail string) {
	v.a.SideMessage(c, pal, title, detail)
}
func (v pluginViewHost) ChangesSide(c *ui.Context, pal *theme.Palette, s *proto.Session, width float32) {
	v.a.ChangesSide(c, pal, s, width)
}
func (v pluginViewHost) ClosePane(s *proto.Session, pane string, ask bool) {
	v.a.closePane(s, pane, ask)
}
func (v pluginViewHost) SplitPane(s *proto.Session, at, direction string) {
	v.a.splitPane(s, at, direction)
}
func (v pluginViewHost) ForkPane(s *proto.Session, at, direction string) {
	v.a.forkPane(s, at, direction)
}
func (v pluginViewHost) CrossReviewPane(s *proto.Session, at, direction string) {
	v.a.crossReviewPane(s, at, direction)
}
func (v pluginViewHost) ZoomPane(s *proto.Session, pane string) { v.a.zoomPane(s, pane) }
func (v pluginViewHost) MenuShortcut(item *ui.MenuItem, id string) *ui.MenuItem {
	return v.a.menuShortcut(item, id)
}

func (v pluginViewHost) InfoApp() info.App { return v.a }

// pluginView returns the app's persistent plugin view renderer.
func (a *App) pluginView() *pluginview.View {
	if a.pluginViewer == nil {
		a.pluginViewer = pluginview.New(pluginViewHost{a: a})
	}
	return a.pluginViewer
}

// The app, as the views ask it for plugin contributions.

func (a *App) infoPluginCards(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	a.pluginView().InfoPluginCards(c, pal, s, p)
}
func (a *App) PluginTabs(s *proto.Session) []side.PluginTab { return a.pluginView().PluginTabs(s) }
func (a *App) PluginSide(c *ui.Context, pal *theme.Palette, s *proto.Session, tabID string, width float32) {
	a.pluginView().PluginSide(c, pal, s, tabID, width)
}
func (a *App) PluginPaneBody(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	a.pluginView().PluginPaneBody(c, pal, s, p)
}
func (a *App) PaneContextMenu(m *ui.Menu, s *proto.Session, p *proto.Pane) {
	a.pluginView().PaneContextMenu(m, s, p)
}
func (a *App) PluginSessionMenu(m *ui.Menu, s *proto.Session) {
	a.pluginView().PluginSessionMenu(m, s)
}
func (a *App) PluginSidebarFooter(c *ui.Context, pal *theme.Palette) {
	a.pluginView().PluginSidebarFooter(c, pal)
}
func (a *App) PluginFloatingFooter(c *ui.Context, pal *theme.Palette, shown float32) {
	a.pluginView().PluginFloatingFooter(c, pal, shown)
}
func (a *App) PluginFileMenu(m *ui.Menu, s *proto.Session, pane string, it files.Item) {
	a.pluginView().PluginFileMenu(m, s, pane, it)
}
