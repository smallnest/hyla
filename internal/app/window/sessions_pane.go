package window

import (
	"github.com/egoist/mygo/ui"

	agentreg "hyla/internal/agents"

	"hyla/internal/proto"
	"hyla/internal/ui/sessionsview"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// The app, as a sessions pane asks it.
var _ sessionsview.App = (*App)(nil)

// AgentSessionsNow is what a sessions pane shows.
func (a *App) AgentSessionsNow() *sessionsview.Info { return a.AgentSessions }

// SetAgentSessions holds what a sessions pane shows.
func (a *App) SetAgentSessions(st *sessionsview.Info) { a.AgentSessions = st }

// openSessions splits a sessions pane beside the coding agent pane: its
// sessions, next to the agent, which clicking one switches. The pane is
// open once: asking again goes to it.
func (a *App) openSessions() {
	s := a.session(a.Selected)
	if s == nil {
		return
	}
	if p := sessionsPaneOf(s); p != nil {
		a.setFocus(s, p.ID)
		return
	}
	at := a.sessionsTarget(s)
	if at == "" {
		a.toast(locales.SessionsNoAgent())
		return
	}
	a.split(s, proto.CreateParams{Split: at, Direction: "right", Sessions: at})
}

// sessionsPaneOf is the pane of a session that shows its agent's sessions,
// nil when none does.
func sessionsPaneOf(s *proto.Session) *proto.Pane {
	for i := range s.Panes {
		if s.Panes[i].SessionsPane() {
			return &s.Panes[i]
		}
	}
	return nil
}

// sessionsTarget is the pane whose agent the sessions pane lists: the one
// the user is in when it runs a supported agent, else one of the session's
// that does.
func (a *App) sessionsTarget(s *proto.Session) string {
	if id := a.focusOf(s); id != "" && paneListsSessions(s.PaneByID(id)) {
		return id
	}
	for i := range s.Panes {
		if paneListsSessions(&s.Panes[i]) {
			return s.Panes[i].ID
		}
	}
	return ""
}

// paneListsSessions reports whether a pane runs a coding agent whose
// sessions Hyla can list.
func paneListsSessions(p *proto.Pane) bool {
	if p == nil || p.Shown() {
		return false
	}
	agent := p.Agent
	if agent == "" && p.AgentSession != nil {
		agent = p.AgentSession.Agent
	}
	return agentreg.ListsSessions(agent)
}

// SessionsBody draws a sessions pane: the sessions of the coding agent in
// the pane it names.
func (a *App) SessionsBody(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	sessionsview.Pane(a, c, pal, s, p)
}
