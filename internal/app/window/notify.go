package window

import (
	"github.com/egoist/mygo"

	"hyla/internal/app/sound"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/locales"
)

// chimeSound is the sound an agent's session rings as it comes to status
// from prev: done as it stops working, waiting as it needs the user,
// failed as it fails, exited as its session ends, whatever it did before.
// agent is the session's agent, lastAgent the one it ran as last seen:
// a session that ended has none, and its end rings for the agent it ran.
// "" is none: the session runs no agent, the state has no chime, or its
// chime is off or silent.
func chimeSound(prev, status proto.Status, agent, lastAgent string, c settings.Chimes) string {
	if agent == "" && status == proto.Exited {
		agent = lastAgent
	}
	if agent == "" {
		return ""
	}
	var w *settings.When
	switch status {
	case proto.Idle:
		if prev == proto.Working {
			w = &c.WhenDone
		}
	case proto.Waiting:
		w = &c.WhenWaiting
	case proto.Failed:
		w = &c.WhenFailed
	case proto.Exited:
		w = &c.WhenExited
	}
	if w == nil || !w.On || w.Sound == "" || w.Sound == "none" {
		return ""
	}
	return w.Sound
}

// showNotification shows a notification about a session, which a click
// on it selects.
func (a *App) showNotification(id, title, body string) {
	if !mygo.NotificationsSupported() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{ID: "session/" + id, Group: id, Title: title, Body: body})
	n.OnClick(func() {
		a.UpdateNow(func() {
			a.selectSession(id)
			a.ShowWindow()
		})
		n.Close()
	})
	go n.Show()
}

// notify tells about sessions that came to need the user, or finished,
// while the user was elsewhere: a notification.
func (a *App) notify(first bool) {
	if a.Names == nil {
		a.Names = map[string]string{}
	}
	live := make(map[string]bool, len(a.St.Sessions))
	for i := range a.St.Sessions {
		s := &a.St.Sessions[i]
		live[s.ID] = true
		prev, seen := a.Statuses[s.ID]
		lastAgent := a.Agents[s.ID]
		name := a.hostedName(s)
		a.Statuses[s.ID] = s.Status
		a.Agents[s.ID] = s.Agent
		a.Names[s.ID] = name
		if first {
			continue
		}
		if !seen {
			continue
		}
		// An agent's session rings its state's chime as it comes to it,
		// whether or not the user watches it, as Rex does; the
		// notification below stays to those the user is away from.
		if prev != s.Status {
			if chime := chimeSound(prev, s.Status, s.Agent, lastAgent, a.settingsIn.Chimes); chime != "" {
				sound.Play(chime)
			}
		}
		if prev == s.Status || a.watching(s.ID) {
			continue
		}
		var title, body string
		switch {
		case s.Status == proto.Waiting && a.settingsIn.NotifyWaiting:
			title, body = locales.NotifyNeedsYouTitle(name), s.Message
			if body == "" {
				body = locales.NotifyWaitingBody()
			}
		case s.Status == proto.Failed && a.settingsIn.NotifyFailed:
			title, body = locales.NotifyFailedTitle(name), s.Message
			if body == "" {
				body = locales.NotifyFailedBody(s.PaneName())
			}
		case s.Status == proto.Idle && prev == proto.Working && s.Unread && a.settingsIn.NotifyDone && (s.Agent != "" || s.Message != ""):
			title, body = locales.NotifyDoneTitle(name), s.Message
			if body == "" {
				body = locales.NotifyDoneBody(s.Agent, a.HostOf(s.ID).ShortDir(s.WorkDir()))
			}
		default:
			continue
		}
		a.showNotification(s.ID, title, body)
	}
	// The sessions gone closed.
	for id := range a.Statuses {
		if live[id] {
			continue
		}
		delete(a.Statuses, id)
		delete(a.Agents, id)
		delete(a.Names, id)
	}
}

// UpdateTitle refreshes the main window's title to match the selected session.
func (a *App) UpdateTitle() {
	if a.Win == nil {
		return
	}
	title := "Hyla"
	if s := a.session(a.Selected); s != nil {
		title = a.hostedName(s)
	}
	a.Win.SetTitle(title)
}
