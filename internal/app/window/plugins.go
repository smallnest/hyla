package window

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"hyla/internal/actions"
	"hyla/internal/app/host"
	"hyla/internal/plugins/rpc"
	"hyla/internal/plugins/uihost"
	"hyla/internal/proto"
	"hyla/internal/ui/menus"
)

// runPluginAction handles action IDs registered by enabled plugins.
func (a *App) runPluginAction(id string, args map[string]string) bool {
	if a.Plugins == nil {
		return false
	}
	snap := a.Plugins.Snapshot()
	if snap == nil {
		return false
	}
	meta, ok := snap.ActionTargets[id]
	if !ok {
		return false
	}

	s := a.session(a.Selected)
	var sessID, paneID, projectID string
	var h *host.Host = a.Local()
	if s != nil {
		sessID = s.ID
		projectID = s.Project
		h = a.HostOf(s.ID)
		paneID = a.focusOf(s)
	}

	// Open-pane actions open the declared plugin pane directly without an RPC round-trip.
	if meta.Action.Target == "open_pane" && meta.Action.View != "" {
		title := a.pluginSlotTitle(h, meta.PluginID, meta.Action.View, meta.Action.Title)
		a.openPluginPane(s, meta.PluginID, meta.Action.View, title, "", args)
		return true
	}

	hostKey := a.pluginHostKey(h)
	req := rpc.ActionInvokeParams{
		ActionID:  meta.Action.ID,
		Args:      args,
		SessionID: sessID,
		PaneID:    paneID,
		ProjectID: projectID,
		Host:      hostKey,
		Locale:    a.pluginLocaleValue(),
	}
	go func() {
		res, err := a.Plugins.CallAction(hostKey, meta, req)
		a.main(func() {
			if err != nil {
				a.toast(err.Error())
				if a.Win != nil {
					a.Win.Invalidate()
				}
				return
			}
			if res != nil && res.Message != "" {
				a.toast(res.Message)
			}
			if a.Plugins != nil {
				a.Plugins.Invalidate(meta.PluginID, nil)
			}
			if a.Win != nil {
				a.Win.Invalidate()
			}
		})
	}()
	return true
}

// pluginSlotTitle returns the localized title of a declared plugin slot,
// falling back to the plugin's localized display name and then fallback.
func (a *App) pluginSlotTitle(h *host.Host, pluginID, slotID, fallback string) string {
	if sl, ok := a.pluginView().FindEffectiveSlot(h, pluginID, slotID); ok {
		if t := strings.TrimSpace(sl.Slot.Title); t != "" {
			return t
		}
	}
	if a.Plugins != nil {
		if snap := a.Plugins.Snapshot(); snap != nil {
			for _, p := range snap.Plugins {
				if p.Entry.ID == pluginID && p.Manifest != nil {
					if t := strings.TrimSpace(p.Manifest.Name); t != "" {
						return t
					}
					break
				}
			}
		}
	}
	return strings.TrimSpace(fallback)
}

func (a *App) openPluginPane(s *proto.Session, pluginID, slotID, title, direction string, args map[string]string) {
	a.openPluginPaneWithOptions(s, pluginID, slotID, title, direction, "", args, false)
}

func (a *App) openPluginPaneWithOptions(s *proto.Session, pluginID, slotID, title, direction, splitPane string, args map[string]string, focusExisting bool) {
	if s == nil {
		h := a.Local()
		if h.Client == nil {
			return
		}
		if strings.TrimSpace(title) == "" {
			title = a.pluginSlotTitle(h, pluginID, slotID, "")
		}
		a.create(h, proto.CreateParams{
			Plugin:      pluginID,
			PluginView:  slotID,
			PluginTitle: title,
			PluginArgs:  args,
		}, "")
		return
	}
	h := a.HostOf(s.ID)
	if a.remoteControl(h) == false && h.Remote() {
		return
	}
	if strings.TrimSpace(title) == "" {
		title = a.pluginSlotTitle(h, pluginID, slotID, "")
	}
	if focusExisting {
		for i := range s.Panes {
			pn := &s.Panes[i]
			if pn.Plugin == pluginID && pn.PluginView == slotID && maps.Equal(pn.PluginArgs, args) {
				a.setFocus(s, pn.ID)
				return
			}
		}
	}
	if direction == "" {
		direction = "right"
	}
	at := splitPane
	if at == "" || s.PaneByID(at) == nil {
		at = a.focusOf(s)
	}
	a.split(s, proto.CreateParams{
		Split:       at,
		Direction:   direction,
		Plugin:      pluginID,
		PluginView:  slotID,
		PluginTitle: title,
		PluginArgs:  args,
	})
}

// runPluginShortcuts evaluates shortcuts of enabled plugin actions not already bound to the menu bar.
func (a *App) runPluginShortcuts(c *ui.Context) {
	if a.Plugins == nil {
		return
	}
	s := a.session(a.Selected)
	var p *proto.Pane
	if s != nil {
		p = s.PaneByID(a.focusOf(s))
	}
	for _, act := range actions.List() {
		if act.PluginID == "" {
			continue
		}
		// Menubar items claim their accelerators at OS level when Menu != "" and Menu != "Context".
		// Still match non-menubar / Context-menu items via UI shortcut polling.
		if act.Menu != "" && !strings.EqualFold(act.Menu, "Context") {
			continue
		}
		if !uihost.MatchesWhen(act.When, s, p) {
			continue
		}
		accel := actions.Keys(act, a.settingsIn.Shortcuts)
		mods, k, ok := menus.ParseShortcut(accel)
		if !ok {
			continue
		}
		if c.Shortcut(mods, k) {
			a.run(act.ID, nil)
		}
	}
}

func (a *App) callMainSync(ctx context.Context, fn func()) error {
	if a.ShuttingDown() {
		return context.Canceled
	}
	win := a.Win
	if win == nil {
		win = a.SetWin
	}
	if win == nil {
		fn()
		return nil
	}
	done := make(chan struct{})
	win.Update(func() {
		defer close(done)
		fn()
	})
	select {
	case <-done:
		return nil
	case <-a.QuitCh():
		return context.Canceled
	case <-ctx.Done():
		return ctx.Err()
	}
}

// appPluginBridge implements daemonhost.HostBridge for [app]-hosted plugin processes.
type appPluginBridge struct {
	a *App
}

func (b *appPluginBridge) GetState(ctx context.Context, pluginID string, p rpc.HostGetStateParams) (*rpc.HostGetStateResult, error) {
	res := &rpc.HostGetStateResult{}
	if err := b.a.callMainSync(ctx, func() {
		st := b.a.St
		st.Projects = slices.Clone(b.a.St.Projects)
		st.Sessions = slices.Clone(b.a.St.Sessions)
		var focusedPane string
		if s := b.a.session(b.a.Selected); s != nil {
			focusedPane = b.a.focusOf(s)
		}
		res = &rpc.HostGetStateResult{
			State:          st,
			ActiveSession:  b.a.Selected,
			FocusedPane:    focusedPane,
			Dark:           b.a.pluginIsDark(),
			Appearance:     b.a.settingsIn.Appearance,
			ControlAllowed: b.a.remoteControl(b.a.Local()),
		}
	}); err != nil {
		return nil, err
	}
	return res, nil
}

func (b *appPluginBridge) ReadScreen(ctx context.Context, pluginID string, p rpc.PaneReadScreenParams) (*rpc.PaneReadScreenResult, error) {
	h := b.a.Local()
	if h.Client == nil {
		return nil, rpc.NewError(rpc.ErrCodeCapabilityUnsupported, "local daemon not connected")
	}
	var out proto.ReadResult
	if err := h.Client.Call("read", proto.ReadParams{ID: p.Pane, Scrollback: p.Scrollback, Lines: p.Lines}, &out); err != nil {
		return nil, err
	}
	return &rpc.PaneReadScreenResult{Text: out.Text}, nil
}

func (b *appPluginBridge) GetEnv(ctx context.Context, pluginID string, p rpc.PaneGetEnvParams) (*rpc.PaneGetEnvResult, error) {
	res := &rpc.PaneGetEnvResult{
		Env: os.Environ(),
	}
	if err := b.a.callMainSync(ctx, func() {
		for i := range b.a.St.Sessions {
			for _, pn := range b.a.St.Sessions[i].Panes {
				if pn.ID == p.Pane {
					res.Dir = pn.WorkDir()
					res.Process = pn.Process
					res.Agent = pn.Agent
					res.AgentSessionID = pn.AgentSessionID
					if res.AgentSessionID == "" && pn.AgentSession != nil {
						res.AgentSessionID = pn.AgentSession.ID
					}
					return
				}
			}
		}
	}); err != nil {
		return nil, err
	}
	return res, nil
}

func (b *appPluginBridge) CreateSession(ctx context.Context, pluginID string, p proto.CreateParams) (*rpc.SessionCreateResult, error) {
	h := b.a.Local()
	if h.Client == nil {
		return nil, rpc.NewError(rpc.ErrCodeCapabilityUnsupported, "local daemon not connected")
	}
	var s proto.Session
	if err := h.Client.Call("create", p, &s); err != nil {
		return nil, err
	}
	_ = b.a.callMainSync(ctx, func() {
		b.a.addPending(h, s)
		b.a.selectSession(s.ID)
	})
	return &rpc.SessionCreateResult{SessionID: s.ID, PaneID: s.Focus}, nil
}

func (b *appPluginBridge) SendInput(ctx context.Context, pluginID string, p rpc.PaneSendInputParams) error {
	h := b.a.Local()
	if h.Client == nil {
		return rpc.NewError(rpc.ErrCodeCapabilityUnsupported, "local daemon not connected")
	}
	return h.Client.Call("send", proto.SendParams{ID: p.Pane, Data: p.Data}, nil)
}

func (b *appPluginBridge) SendKey(ctx context.Context, pluginID string, p rpc.PaneSendKeyParams) error {
	h := b.a.Local()
	if h.Client == nil {
		return rpc.NewError(rpc.ErrCodeCapabilityUnsupported, "local daemon not connected")
	}
	data, ok := rpc.EncodeKey(p.Key)
	if !ok {
		return rpc.NewError(rpc.ErrCodeInvalidParams, fmt.Sprintf("unsupported key %q", p.Key))
	}
	return h.Client.Call("send", proto.SendParams{ID: p.Pane, Data: string(data)}, nil)
}

func (b *appPluginBridge) ReportStatus(ctx context.Context, pluginID string, p rpc.PaneReportStatusParams) error {
	h := b.a.Local()
	if h.Client == nil {
		return rpc.NewError(rpc.ErrCodeCapabilityUnsupported, "local daemon not connected")
	}
	st := strings.ToLower(strings.TrimSpace(p.Status))
	switch st {
	case "waiting":
		st = "blocked"
	case "failed":
		st = "error"
	case "running", "busy":
		st = "working"
	case "idle", "working", "done", "blocked", "error", "clear":
	default:
		return rpc.NewError(rpc.ErrCodeInvalidParams, fmt.Sprintf("invalid status %q", p.Status))
	}
	parts := []string{"state=" + st}
	if p.Progress >= 0 {
		parts = append(parts, "progress="+strconv.Itoa(p.Progress))
	}
	if p.Kind != "" && isSafeOSCValue(p.Kind) {
		parts = append(parts, "kind="+p.Kind)
	}
	return h.Client.Call("pane.report", proto.ReportParams{ID: p.Pane, Report: strings.Join(parts, ":")}, nil)
}

func (b *appPluginBridge) FocusPane(ctx context.Context, pluginID string, p rpc.PaneFocusParams) error {
	if !b.a.remoteControl(b.a.Local()) {
		return rpc.NewError(rpc.ErrCodeRemoteControlDisabled, "remote control is disabled")
	}
	return b.a.callMainSync(ctx, func() {
		if p.Session != "" {
			b.a.selectSession(p.Session)
		}
		if p.Pane != "" {
			if s := b.a.sessionOfPane(p.Pane); s != nil {
				b.a.selectSession(s.ID)
				b.a.setFocus(s, p.Pane)
			}
		}
		if b.a.Win != nil {
			b.a.ShowWindow()
		}
	})
}

func (b *appPluginBridge) InvalidateUI(ctx context.Context, pluginID string, p rpc.UIInvalidateParams) error {
	if b.a.Plugins != nil {
		b.a.Plugins.Invalidate(pluginID, p.SlotIDs)
	}
	return nil
}

func (b *appPluginBridge) OpenPane(ctx context.Context, pluginID string, p rpc.UIOpenPaneParams) error {
	plug := p.Plugin
	if plug == "" {
		plug = pluginID
	}
	var openErr error
	if err := b.a.callMainSync(ctx, func() {
		var s *proto.Session
		if p.Session != "" {
			s = b.a.session(p.Session)
		} else {
			s = b.a.session(b.a.Selected)
		}
		if s != nil && b.a.HostOf(s.ID).Remote() && !b.a.remoteControl(b.a.HostOf(s.ID)) {
			openErr = rpc.NewError(rpc.ErrCodeRemoteControlDisabled, "remote control is disabled for remote host")
			return
		}
		b.a.openPluginPaneWithOptions(s, plug, p.View, p.Title, p.Direction, p.Split, p.Args, p.FocusExisting)
	}); err != nil {
		return err
	}
	return openErr
}

func (b *appPluginBridge) GetTimeline(ctx context.Context, pluginID string, p rpc.PaneGetTimelineParams) (*rpc.PaneGetTimelineResult, error) {
	var h *host.Host
	if err := b.a.callMainSync(ctx, func() {
		if p.Pane != "" {
			h = b.a.Owner[p.Pane]
		}
		if h == nil && p.Session != "" {
			h = b.a.Owner[p.Session]
		}
		if h == nil && len(b.a.Machines) > 0 {
			h = b.a.Local()
		}
	}); err != nil {
		return nil, err
	}
	if h == nil || h.Client == nil {
		return nil, rpc.NewError(rpc.ErrCodeCapabilityUnsupported, "daemon client unavailable")
	}
	var out proto.Timeline
	if err := h.Client.Call("timeline.get", proto.TimelineParams{Session: p.Session, Pane: p.Pane}, &out); err != nil {
		return nil, err
	}
	return &rpc.PaneGetTimelineResult{Timeline: out}, nil
}

func (b *appPluginBridge) NotifyUI(ctx context.Context, pluginID string, p rpc.UINotifyParams) error {
	return b.a.callMainSync(ctx, func() {
		title := p.Title
		if title == "" {
			title = pluginID
		}
		if p.SessionID != "" {
			b.a.showNotification(p.SessionID, title, p.Body)
			return
		}
		msg := title
		if p.Body != "" {
			msg += ": " + p.Body
		}
		b.a.toast(msg)
		if b.a.SetWin != nil {
			b.a.Ss.Toast = msg
			b.a.SetWin.Invalidate()
		}
	})
}

func (b *appPluginBridge) WebViewPictureInPicture(ctx context.Context, pluginID string, p rpc.WebViewPIPParams) error {
	if b.a.Plugins == nil || b.a.Plugins.Web == nil {
		return fmt.Errorf("plugin web views are not open")
	}
	return b.a.Plugins.Web.PictureInPicture(pluginID)
}

func (b *appPluginBridge) WebViewEmit(ctx context.Context, pluginID string, p rpc.WebViewEmitParams) error {
	if b.a.Plugins == nil || b.a.Plugins.Web == nil {
		return nil
	}
	raw, _ := json.Marshal(p.Data)
	b.a.Plugins.Web.Emit(pluginID, p.SlotID, p.Event, raw)
	return nil
}

func isSafeOSCValue(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_.,+/=-", r):
		default:
			return false
		}
	}
	return true
}
