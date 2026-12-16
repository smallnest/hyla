// Package pluginview renders plugin slots in the window, side panel, pane
// bodies, menus and footers. It asks the app for window actions through Host.
package pluginview

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/actions"
	"hyla/internal/app/host"
	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/rpc"
	pluginrt "hyla/internal/plugins/runtime"
	"hyla/internal/plugins/uihost"
	"hyla/internal/proto"
	"hyla/internal/ui/files"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/info"
	"hyla/internal/ui/side"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// Host is what plugin views ask of the windows app.
type Host interface {
	Local() *host.Host
	HostOf(id string) *host.Host
	Session(id string) *proto.Session
	FocusOf(s *proto.Session) string
	SetFocus(s *proto.Session, pane string)
	RunLater(fn func())
	Main(fn func())
	Toast(msg string)
	Window() *mygo.Window
	Run(id string, args map[string]string)
	RunPluginAction(id string, args map[string]string) bool
	OpenPluginPane(s *proto.Session, pluginID, slotID, title, direction string, args map[string]string)
	RestartSession(id string)
	PaneRef(id string) *ui.Handle
	PaneMessage(c *ui.Context, pal *theme.Palette, title, detail, action string, fn func())
	SideMessage(c *ui.Context, pal *theme.Palette, title, detail string)
	ChangesSide(c *ui.Context, pal *theme.Palette, s *proto.Session, width float32)
	ClosePane(s *proto.Session, pane string, ask bool)
	SplitPane(s *proto.Session, at, direction string)
	ForkPane(s *proto.Session, at, direction string)
	CrossReviewPane(s *proto.Session, at, direction string)
	ZoomPane(s *proto.Session, pane string)
	MenuShortcut(item *ui.MenuItem, id string) *ui.MenuItem
	InfoApp() info.App
}

// View renders plugin contributions for one app.
type View struct {
	Host
	rt      *pluginrt.Runtime
	infoApp info.App
}

// New returns a plugin view backed by host and runtime rt.
func New(host Host, rt *pluginrt.Runtime) *View {
	return &View{Host: host, rt: rt, infoApp: host.InfoApp()}
}

func (a *View) coordinator() *uihost.Coordinator {
	if a.rt == nil {
		return nil
	}
	return a.rt.Plugins
}

func (a *View) locale() string {
	if a.rt == nil {
		return ""
	}
	return a.rt.LocaleValue()
}

func (a *View) hostKey(h *host.Host) string {
	if a.rt == nil {
		return "local"
	}
	return a.rt.HostKey(h)
}

func (a *View) hostSupportsPlugins(h *host.Host) bool {
	return a.rt != nil && a.rt.HostSupportsPlugins(h)
}

func (a *View) daemonStatuses(hostKey string) []rpc.PluginStatus {
	if a.rt == nil {
		return nil
	}
	return a.rt.DaemonStatuses(hostKey)
}

// infoPluginCards renders enabled info.card slots contributed by plugins.
func (a *View) InfoPluginCards(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	coord := a.coordinator()
	if coord == nil {
		return
	}
	h := a.pluginHostForSession(s)
	hostKey := a.hostKey(h)

	for _, sl := range a.effectivePluginSlots(h, "info.card", s, p) {
		if sl.Host == "daemon" && (coord.DaemonFn == nil || coord.DaemonFn(hostKey) == nil) {
			continue
		}
		var sessID, paneID, projID string
		if s != nil {
			sessID, projID = s.ID, s.Project
		}
		if p != nil {
			paneID = p.ID
		}
		req := rpc.UIRenderParams{
			SlotID:    sl.Slot.ID,
			Mount:     "info.card",
			SessionID: sessID,
			PaneID:    paneID,
			ProjectID: projID,
			Dark:      pal.Dark,
			Locale:    a.locale(),
		}
		cr := coord.RenderSlot(hostKey, sl, req)
		// Skip slots that explicitly returned no UI tree (e.g., unconfigured optional plugin).
		if !cr.Loading && cr.Error == "" && cr.Result != nil && cr.Result.Root == nil {
			continue
		}
		title := sl.Slot.Title
		aside := ""
		if cr.Result != nil {
			if cr.Result.Title != "" {
				title = cr.Result.Title
			}
			if cr.Result.Badge != "" {
				aside = cr.Result.Badge
			} else if cr.Result.Subtitle != "" {
				aside = cr.Result.Subtitle
			}
			// Unwrap outer infoCard root so info.Card isn't double-nested.
			if cr.Result.Root != nil && cr.Result.Root.Type == "infoCard" {
				if title == "" {
					if t, ok := cr.Result.Root.Props["title"].(string); ok {
						title = t
					}
				}
				if aside == "" {
					if as, ok := cr.Result.Root.Props["aside"].(string); ok {
						aside = as
					}
				}
				unwrapped := *cr.Result
				unwrapped.Root = &rpc.UINode{
					Type:     "column",
					Key:      cr.Result.Root.Key,
					Style:    cr.Result.Root.Style,
					Children: cr.Result.Root.Children,
				}
				cr.Result = &unwrapped
			}
		}
		svg, _ := coord.IconForSlot(sl.PluginDir, sl.Slot.Icon)
		if svg == nil {
			svg = glyph.Plugins
		}
		foldKey := "plugin:" + sl.PluginID + ":" + sl.Slot.ID
		slotCopy := sl
		info.Card(c, a.infoApp, pal, foldKey, svg, title, aside, func() {
			ui.Column(c.Key("plg-card-body-"+foldKey)).Padding(8, 12, 12, 12).Gap(6).AlignItems(ui.Stretch).Children(func() {
				a.RenderPluginSlot(c, pal, hostKey, slotCopy, sessID, paneID, cr, false)
			})
		})
	}
}

// PluginTabs returns custom side-panel tabs registered by enabled plugins.
func (a *View) PluginTabs(s *proto.Session) []side.PluginTab {
	coord := a.coordinator()
	if coord == nil {
		return nil
	}
	var p *proto.Pane
	if s != nil {
		p = s.FocusPane()
	}
	h := a.pluginHostForSession(s)
	hostKey := a.hostKey(h)
	var tabs []side.PluginTab
	for _, sl := range a.effectivePluginSlots(h, "side.tab", s, p) {
		if sl.Host == "daemon" && (coord.DaemonFn == nil || coord.DaemonFn(hostKey) == nil) {
			continue
		}
		svg, _ := coord.IconForSlot(sl.PluginDir, sl.Slot.Icon)
		tabs = append(tabs, side.PluginTab{
			ID:    "plugin:" + sl.PluginID + ":" + sl.Slot.ID,
			Title: sl.Slot.Title,
			Icon:  svg,
		})
	}
	return tabs
}

// PluginSide renders the body of a custom plugin side-panel tab.
func (a *View) PluginSide(c *ui.Context, pal *theme.Palette, s *proto.Session, tabID string, width float32) {
	coord := a.coordinator()
	if coord == nil {
		a.ChangesSide(c, pal, s, width)
		return
	}
	pluginID, slotID, ok := ParseTabID(tabID)
	if !ok {
		a.ChangesSide(c, pal, s, width)
		return
	}
	h := a.pluginHostForSession(s)
	hostKey := a.hostKey(h)
	sl, found := a.FindEffectiveSlot(h, pluginID, slotID)
	if !found || sl.Slot.Mount != "side.tab" {
		a.ChangesSide(c, pal, s, width)
		return
	}
	if sl.Host == "daemon" && (coord.DaemonFn == nil || coord.DaemonFn(hostKey) == nil) {
		a.SideMessage(c, pal, locales.PluginUnavailableTitle(), locales.PluginUnavailableDetail(pluginID))
		return
	}
	var sessID, paneID, projID string
	if s != nil {
		sessID, projID = s.ID, s.Project
		paneID = a.FocusOf(s)
	}
	req := rpc.UIRenderParams{
		SlotID:    sl.Slot.ID,
		Mount:     "side.tab",
		SessionID: sessID,
		PaneID:    paneID,
		ProjectID: projID,
		Dark:      pal.Dark,
		Locale:    a.locale(),
		Width:     width,
	}
	cr := coord.RenderSlot(hostKey, sl, req)
	ui.Scroll(c.Key("plg-side-" + tabID)).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c.Key("plg-side-col-"+tabID)).Padding(8, 12, 12, 12).Gap(8).AlignItems(ui.Stretch).Children(func() {
			a.RenderPluginSlot(c, pal, hostKey, sl, sessID, paneID, cr, false)
		})
	})
}

// ParseTabID splits "plugin:<pluginID>:<slotID>" into its parts.
func ParseTabID(tabID string) (pluginID, slotID string, ok bool) {
	rest, has := strings.CutPrefix(tabID, "plugin:")
	if !has {
		return "", "", false
	}
	pid, sid, sep := strings.Cut(rest, ":")
	if !sep || pid == "" || sid == "" {
		return "", "", false
	}
	return pid, sid, true
}

// PluginPaneBody renders custom declarative or sandboxed WebView panes, or a
// graceful fallback card when the plugin is missing, disabled, or unreachable.
func (a *View) PluginPaneBody(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	if p == nil {
		return
	}
	if p.Plugin == "" && p.Timeline != "" {
		cp := *p
		cp.Plugin = "hyla.timeline"
		cp.PluginView = "timeline"
		cp.PluginArgs = map[string]string{"targetPane": p.Timeline}
		if sl, ok := a.FindEffectiveSlot(a.pluginHostForSession(s), cp.Plugin, cp.PluginView); ok && sl.Slot.Title != "" {
			cp.PluginTitle = sl.Slot.Title
		} else {
			cp.PluginTitle = "Timeline"
		}
		p = &cp
	} else if p.Plugin == "" && p.Hongguo {
		cp := *p
		cp.Plugin = "hyla.hongguo"
		cp.PluginView = "hongguo"
		if sl, ok := a.FindEffectiveSlot(a.pluginHostForSession(s), cp.Plugin, cp.PluginView); ok && sl.Slot.Title != "" {
			cp.PluginTitle = sl.Slot.Title
		} else {
			cp.PluginTitle = locales.HongguoTitle()
		}
		p = &cp
	}
	closeFallback := func() {
		a.PaneMessage(c, pal, locales.PluginUnavailableTitle(), locales.PluginUnavailableDetail(p.Plugin), locales.PluginClosePane(), func() {
			if s != nil {
				sid, pid := s.ID, p.ID
				a.RunLater(func() {
					if cur := a.Session(sid); cur != nil {
						a.ClosePane(cur, pid, false)
					}
				})
			}
		})
	}
	coord := a.coordinator()
	h := a.pluginHostForSession(s)
	hostKey := a.hostKey(h)
	if coord == nil || !a.isEffectivePluginEnabled(h, p.Plugin) {
		closeFallback()
		return
	}
	sl, found := a.FindEffectiveSlot(h, p.Plugin, p.PluginView)
	if !found {
		closeFallback()
		return
	}
	// Remote hosts require local plugin static assets for webview panes and daemon support.
	if h.Remote() && sl.Slot.Mode == "webview" && (!a.hostSupportsPlugins(h) || sl.PluginDir == "") {
		closeFallback()
		return
	}
	if sl.Host == "daemon" && (coord.DaemonFn == nil || coord.DaemonFn(hostKey) == nil) {
		closeFallback()
		return
	}

	var sessID, projID string
	if s != nil {
		sessID, projID = s.ID, s.Project
	}

	if sl.Slot.Mode == "webview" {
		entry := coord.Web.EnsurePaneWebView(a.Window(), sessID, p, sl.Slot)
		if entry.Err != "" {
			a.PaneMessage(c, pal, locales.PluginUnavailableTitle(), entry.Err, locales.PluginClosePane(), func() {
				if s != nil {
					sid, pid := s.ID, p.ID
					a.RunLater(func() {
						if cur := a.Session(sid); cur != nil {
							a.ClosePane(cur, pid, false)
						}
					})
				}
			})
			return
		}
		if entry.View == nil {
			// Headless tester environment without native MainWindow.
			ui.Column(c.Key("plg-web-headless-" + p.ID)).Fill().Center().Padding(20).Children(func() {
				ui.Text(c, p.PaneName()).FontSize(style.T(13)).TextColor(pal.TextMuted)
			})
			return
		}
		ui.WebView(c.Key("plg-web-"+p.ID), entry.View).Grow(1).Bind(a.PaneRef(p.ID))
		return
	}

	req := rpc.UIRenderParams{
		SlotID:    sl.Slot.ID,
		Mount:     "pane",
		SessionID: sessID,
		PaneID:    p.ID,
		ProjectID: projID,
		Dark:      pal.Dark,
		Locale:    a.locale(),
		Args:      p.PluginArgs,
	}
	cr := coord.RenderSlot(hostKey, sl, req)
	ui.Scroll(c.Key("plg-pane-" + p.ID)).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c.Key("plg-pane-col-"+p.ID)).Padding(12, 16, 16, 16).Gap(8).AlignItems(ui.Stretch).Children(func() {
			a.RenderPluginSlot(c, pal, hostKey, sl, sessID, p.ID, cr, false)
		})
	})
}

func (a *View) RenderPluginSlot(c *ui.Context, pal *theme.Palette, hostKey string, sl uihost.SlotEntry, sessID, paneID string, cr uihost.CachedRender, settingsSearch bool) {
	if cr.Loading {
		ui.Row(c.Key("loading")).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.PluginLoading()).FontSize(style.T(12)).TextColor(pal.TextMuted)
		})
		return
	}
	if cr.Error != "" {
		ui.Text(c.Key("err"), cr.Error).FontSize(style.T(12)).TextColor(pal.Danger).Wrap()
		return
	}
	if cr.Result == nil || cr.Result.Root == nil {
		return
	}
	if !cr.InFlight && cr.Result.RefreshMS > 0 {
		due := time.Duration(cr.Result.RefreshMS)*time.Millisecond - time.Since(cr.FetchedAt)
		if due < 50*time.Millisecond {
			due = 50 * time.Millisecond
		}
		c.After(due)
	}
	coord := a.coordinator()
	if coord == nil {
		return
	}
	uihost.Render(c, uihost.RenderContext{
		PluginID:       sl.PluginID,
		SlotID:         sl.Slot.ID,
		PluginDir:      sl.PluginDir,
		Palette:        pal,
		State:          coord.State,
		SettingsSearch: settingsSearch,
		OnEvent: func(componentID, eventType string, value any) {
			coord.DispatchEvent(hostKey, sl, rpc.UIEventParams{
				SlotID:      sl.Slot.ID,
				ComponentID: componentID,
				EventType:   eventType,
				Value:       value,
				SessionID:   sessID,
				PaneID:      paneID,
				Locale:      a.locale(),
			})
		},
	}, cr.Result.Root)
}

// PaneContextMenu builds the context menu on pane headers, including plugin pane.menu items.
func (a *View) PaneContextMenu(m *ui.Menu, s *proto.Session, p *proto.Pane) {
	if s == nil || p == nil {
		return
	}
	sid, pid := s.ID, p.ID
	if a.MenuShortcut(m.Item(locales.ActionSplitRight()), "pane.split.right").Chosen() {
		a.RunLater(func() {
			if cur := a.Session(sid); cur != nil {
				a.SplitPane(cur, pid, "right")
			}
		})
	}
	if a.MenuShortcut(m.Item(locales.ActionSplitDown()), "pane.split.down").Chosen() {
		a.RunLater(func() {
			if cur := a.Session(sid); cur != nil {
				a.SplitPane(cur, pid, "down")
			}
		})
	}
	if p.CanForkSession() {
		if a.MenuShortcut(m.Item(locales.ActionForkSession()), "pane.fork").Chosen() {
			a.RunLater(func() {
				if cur := a.Session(sid); cur != nil {
					a.ForkPane(cur, pid, "right")
				}
			})
		}
	}
	if !p.Shown() {
		if a.MenuShortcut(m.Item(locales.ActionCrossReview()), "pane.crossReview").Chosen() {
			a.RunLater(func() {
				if cur := a.Session(sid); cur != nil {
					a.CrossReviewPane(cur, pid, "right")
				}
			})
		}
		if a.MenuShortcut(m.Item(locales.ActionHandoff()), "pane.handoff").Chosen() {
			a.RunLater(func() {
				if cur := a.Session(sid); cur != nil {
					a.SetFocus(cur, pid)
					a.Run("pane.handoff", nil)
				}
			})
		}
	}
	if len(s.Panes) > 1 {
		if a.MenuShortcut(m.Item(locales.ActionZoomPane()), "pane.zoom").Chosen() {
			a.RunLater(func() {
				if cur := a.Session(sid); cur != nil {
					a.ZoomPane(cur, pid)
				}
			})
		}
	}
	if !p.Shown() {
		if a.MenuShortcut(m.Item(locales.ActionRestartPane()), "pane.restart").Chosen() {
			a.RunLater(func() { a.RestartSession(pid) })
		}
	}
	a.appendPluginMountMenuItems(m, "pane.menu", s, p, nil)
	m.Separator()
	if a.MenuShortcut(m.Item(locales.ActionClose()), "pane.close").Chosen() {
		a.RunLater(func() {
			if cur := a.Session(sid); cur != nil {
				a.ClosePane(cur, pid, true)
			}
		})
	}
}

// PluginSessionMenu injects enabled sidebar.menu plugin actions into sidebar session menus.
func (a *View) PluginSessionMenu(m *ui.Menu, s *proto.Session) {
	var p *proto.Pane
	if s != nil {
		p = s.FocusPane()
	}
	a.appendPluginMountMenuItems(m, "sidebar.menu", s, p, nil)
}

type renderedFooterSlot struct {
	slot uihost.SlotEntry
	cr   uihost.CachedRender
}

func (a *View) activeSidebarFooterSlots(pal *theme.Palette) []renderedFooterSlot {
	coord := a.coordinator()
	if coord == nil {
		return nil
	}
	var out []renderedFooterSlot
	for _, sl := range a.effectivePluginSlots(a.Local(), manifest.MountSidebarFooter, nil, nil) {
		if sl.Host == "daemon" && (coord.DaemonFn == nil || coord.DaemonFn("local") == nil) {
			continue
		}
		cr := coord.RenderSlot("local", sl, rpc.UIRenderParams{
			SlotID: sl.Slot.ID,
			Mount:  manifest.MountSidebarFooter,
			Dark:   pal.Dark,
			Locale: a.locale(),
		})
		if cr.Loading || cr.Error != "" || cr.Result == nil || cr.Result.Root == nil {
			continue
		}
		out = append(out, renderedFooterSlot{slot: sl, cr: cr})
	}
	return out
}

// PluginSidebarFooter draws active sidebar.footer plugin cards docked above the sidebar footer.
func (a *View) PluginSidebarFooter(c *ui.Context, pal *theme.Palette) {
	items := a.activeSidebarFooterSlots(pal)
	if len(items) == 0 {
		return
	}
	ui.Column(c.Key("plg-sidebar-footer")).Padding(0, 10, 6, 10).Gap(6).AlignItems(ui.Stretch).Children(func() {
		for _, item := range items {
			slotCopy := item.slot
			card := ui.Column(c.Key("plg-sf-"+slotCopy.PluginID+":"+slotCopy.Slot.ID)).
				Radius(10).Padding(8, 10).Background(pal.Card).AlignItems(ui.Stretch)
			style.Raised(card, pal)
			card.Children(func() {
				a.RenderPluginSlot(c, pal, "local", slotCopy, "", "", item.cr, false)
			})
		}
	})
}

// PluginFloatingFooter floats active sidebar.footer plugin cards at bottom-left when the sidebar is collapsed.
func (a *View) PluginFloatingFooter(c *ui.Context, pal *theme.Palette, shown float32) {
	if shown >= 0.1 {
		return
	}
	items := a.activeSidebarFooterSlots(pal)
	if len(items) == 0 {
		return
	}
	ui.Column(c.Key("plg-floating-footer")).Absolute().Left(16).Bottom(16).Width(248).Gap(6).AlignItems(ui.Stretch).Children(func() {
		for _, item := range items {
			slotCopy := item.slot
			card := ui.Column(c.Key("plg-ff-"+slotCopy.PluginID+":"+slotCopy.Slot.ID)).
				Radius(12).Padding(8, 10).Background(pal.Popover).AlignItems(ui.Stretch)
			style.Floating(card, pal)
			card.Children(func() {
				a.RenderPluginSlot(c, pal, "local", slotCopy, "", "", item.cr, false)
			})
		}
	})
}

// PluginFileMenu injects enabled files.menu plugin actions into Files context menus.
func (a *View) PluginFileMenu(m *ui.Menu, s *proto.Session, pane string, it files.Item) {
	var p *proto.Pane
	if s != nil {
		p = s.PaneByID(pane)
	}
	args := map[string]string{
		"path": it.Path,
		"rel":  it.Rel,
		"dir":  strconv.FormatBool(it.Dir),
	}
	a.appendPluginMountMenuItems(m, "files.menu", s, p, args)
}

func (a *View) appendPluginMountMenuItems(m *ui.Menu, mount string, s *proto.Session, p *proto.Pane, args map[string]string) bool {
	coord := a.coordinator()
	if coord == nil {
		return false
	}
	h := a.pluginHostForSession(s)
	slots := a.effectivePluginSlots(h, mount, s, p)
	if len(slots) == 0 {
		return false
	}
	var sessID, paneID, projID string
	if s != nil {
		sessID, projID = s.ID, s.Project
	}
	if p != nil {
		paneID = p.ID
	}
	hostKey := a.hostKey(h)
	m.Separator()
	for _, sl := range slots {
		slot := sl
		title := slot.Slot.Title
		if title == "" {
			title = slot.Slot.ID
		}
		if m.Item(title).Chosen() {
			actionID := slot.Slot.Action
			if actionID == "" {
				actionID = slot.Slot.ID
			}
			fullID := manifest.QualifyActionID(slot.PluginID, actionID)
			a.RunLater(func() {
				if _, ok := actions.Find(fullID); ok {
					a.RunPluginAction(fullID, args)
					return
				}
				if slot.Slot.Mode == "declarative" || slot.Slot.Mode == "webview" {
					cur := s
					if sessID != "" {
						cur = a.Session(sessID)
					}
					a.OpenPluginPane(cur, slot.PluginID, slot.Slot.ID, title, "", args)
					return
				}
				// Dispatch direct action.invoke to plugin host.
				var actSpec manifest.ActionSpec
				if snap := coord.Snapshot(); snap != nil {
					if mSpec, ok := snap.ActionTargets[fullID]; ok {
						actSpec = mSpec.Action
					}
				}
				if actSpec.ID == "" {
					actSpec = manifest.ActionSpec{
						ID:     actionID,
						Title:  title,
						Target: slot.Host,
					}
				}
				meta := manifest.PluginActionMeta{
					PluginID: slot.PluginID,
					FullID:   fullID,
					Action:   actSpec,
				}
				locale := a.locale()
				go func() {
					res, err := coord.CallAction(hostKey, meta, rpc.ActionInvokeParams{
						ActionID:  actionID,
						Args:      args,
						SessionID: sessID,
						PaneID:    paneID,
						ProjectID: projID,
						Host:      hostKey,
						Locale:    locale,
					})
					a.Main(func() {
						if err != nil {
							a.Toast(err.Error())
						} else if res != nil && res.Message != "" {
							a.Toast(res.Message)
						}
						if a.Window() != nil {
							a.Window().Invalidate()
						}
					})
				}()
			})
		}
	}
	return true
}

func (a *View) pluginHostForSession(s *proto.Session) *host.Host {
	if s != nil {
		return a.HostOf(s.ID)
	}
	return a.Local()
}

func (a *View) effectivePluginSlots(h *host.Host, mount string, s *proto.Session, p *proto.Pane) []uihost.SlotEntry {
	coord := a.coordinator()
	if coord == nil {
		return nil
	}
	if h == nil || !h.Remote() {
		return coord.Slots(mount, s, p)
	}
	var out []uihost.SlotEntry
	seen := map[string]bool{}
	for _, sl := range coord.Slots(mount, s, p) {
		if sl.Host == "app" {
			key := sl.PluginID + ":" + sl.Slot.ID
			seen[key] = true
			out = append(out, sl)
		}
	}
	if a.hostSupportsPlugins(h) {
		hostKey := a.hostKey(h)
		for _, st := range a.daemonStatuses(hostKey) {
			if !st.Enabled || st.PendingInstall {
				continue
			}
			hasSlot := slices.Contains(st.GrantedPermissions, manifest.PermUISlot)
			hasWeb := slices.Contains(st.GrantedPermissions, manifest.PermUIWebView)
			localDir := ""
			if localSl, ok := coord.FindSlot(st.ID, ""); ok {
				localDir = localSl.PluginDir
			} else if snap := coord.Snapshot(); snap != nil {
				for _, ip := range snap.Plugins {
					if ip.Entry.ID == st.ID {
						localDir = ip.RootDir
						break
					}
				}
			}
			for _, spec := range st.Slots {
				if spec.Mount != mount {
					continue
				}
				if spec.Mode == "webview" && !hasWeb {
					continue
				}
				if spec.Mode != "webview" && !hasSlot {
					continue
				}
				slHost := spec.Host
				if slHost == "" {
					slHost = "daemon"
				}
				if slHost == "app" {
					continue
				}
				if !uihost.MatchesWhen(spec.When, s, p) {
					continue
				}
				key := st.ID + ":" + spec.ID
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, uihost.SlotEntry{
					PluginID:  st.ID,
					PluginDir: localDir,
					Slot:      spec,
					Host:      slHost,
				})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Slot.Order != out[j].Slot.Order {
			return out[i].Slot.Order < out[j].Slot.Order
		}
		if out[i].PluginID != out[j].PluginID {
			return out[i].PluginID < out[j].PluginID
		}
		return out[i].Slot.ID < out[j].Slot.ID
	})
	return out
}

func (a *View) FindEffectiveSlot(h *host.Host, pluginID, slotID string) (uihost.SlotEntry, bool) {
	coord := a.coordinator()
	if coord == nil {
		return uihost.SlotEntry{}, false
	}
	if h == nil || !h.Remote() {
		return coord.FindSlot(pluginID, slotID)
	}
	if localSl, ok := coord.FindSlot(pluginID, slotID); ok && localSl.Host == "app" {
		return localSl, true
	}
	if a.hostSupportsPlugins(h) {
		hostKey := a.hostKey(h)
		localDir := ""
		if snap := coord.Snapshot(); snap != nil {
			for _, ip := range snap.Plugins {
				if ip.Entry.ID == pluginID {
					localDir = ip.RootDir
					break
				}
			}
		}
		for _, st := range a.daemonStatuses(hostKey) {
			if st.ID != pluginID || !st.Enabled || st.PendingInstall {
				continue
			}
			for _, spec := range st.Slots {
				if spec.ID == slotID || slotID == "" {
					slHost := spec.Host
					if slHost == "" {
						slHost = "daemon"
					}
					return uihost.SlotEntry{
						PluginID:  st.ID,
						PluginDir: localDir,
						Slot:      spec,
						Host:      slHost,
					}, true
				}
			}
		}
	}
	return uihost.SlotEntry{}, false
}

func (a *View) isEffectivePluginEnabled(h *host.Host, pluginID string) bool {
	coord := a.coordinator()
	if coord == nil || pluginID == "" {
		return false
	}
	if h == nil || !h.Remote() {
		return coord.IsPluginEnabled(pluginID)
	}
	if a.hostSupportsPlugins(h) {
		for _, st := range a.daemonStatuses(a.hostKey(h)) {
			if st.ID == pluginID && st.Enabled && !st.PendingInstall {
				return true
			}
		}
	}
	return coord.IsPluginEnabled(pluginID)
}
