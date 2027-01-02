package window

import (
	"hyla/internal/app/host"
	"hyla/internal/app/link"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/sidebar"
)

// selectedHost is the host of the session shown: this machine.
func (a *App) selectedHost() *host.Host { return a.Local() }

// remoteControl reports whether programs may drive the app (hyla focus,
// hyla do), as Settings › Agents says, or a Feishu bot, which takes
// prompts as the agent runs them.
func (a *App) remoteControl(h *host.Host) bool {
	if h.Remote() {
		// A machine's programs drive the app of the machine they run on.
		return false
	}
	if settings.Load().Feishu != nil && settings.Load().Feishu.App != "" {
		return true
	}
	return a.settingsIn.RemoteControl
}

// hostedName is a session's name, as a notification and the window's
// title say it.
func (a *App) hostedName(s *proto.Session) string {
	name := s.DisplayName(a.settingsIn.SessionName)
	if h := a.HostOf(s.ID); h.Remote() {
		return name + " · " + h.Name
	}
	return name
}

// actionHost is the host an action runs for: this machine.
func (a *App) actionHost() *host.Host { return a.Local() }

// ReselectNow shows another session when the one shown is gone: the
// first, once the state came or failed to. Reselect is the same, under
// the name the hosts' views and the host link ask.
func (a *App) ReselectNow() {
	if a.session(a.Selected) != nil {
		return
	}
	ids := sidebar.VisibleOrder(a.order())
	switch {
	case len(ids) == 0 && a.AllLoaded() && a.Selected != "":
		a.Selected = ""
		a.changed(selectionChanged)
	case len(ids) > 0 && (a.Selected == "" || a.AllLoaded()):
		a.selectSession(ids[0])
	}
}

func (a *App) Reselect() { a.ReselectNow() }

// DropHostTerms lets go of a host's terminals, which attach again as they
// show.
func (a *App) DropHostTerms(h *host.Host) {
	if h != nil && h.BT {
		a.closeRemoteDesktopBridge(h.Name)
	}
	a.Terms.DropWhere(func(id string) bool { return a.HostOf(id) == h })
}

// forgetStatuses forgets the statuses the app last saw of a host's
// sessions.
func (a *App) forgetStatuses(h *host.Host) {
	for _, s := range a.SessionsOf(h) {
		delete(a.Statuses, s.ID)
		delete(a.Agents, s.ID)
		delete(a.Names, s.ID)
	}
}

func (a *App) connect() { link.Connect(a) }
