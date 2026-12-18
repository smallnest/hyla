package daemon

import (
	"errors"
	"fmt"
	"os"
	"time"

	agentreg "hyla/internal/agents"

	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/timeline"
	"hyla/locales"
)

// switchSession is the session a pane's agent switches to as its shell
// restarts: the command to resume it, and the agent and session it is.
type switchSession struct {
	argv  []string
	agent string
	id    string
}

// agentSessionPane returns the pane a sessions request names, or, when it
// closed, the session's pane that runs an agent Hyla lists.
func (d *Daemon) agentSessionPane(paneID, sessionID string) *pane {
	if paneID != "" {
		if pn := d.findPane(paneID); pn != nil {
			return pn
		}
	}
	if sessionID == "" {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.findSessionLocked(sessionID)
	if s == nil {
		return nil
	}
	var fallback *pane
	candidates := append([]*pane{focusedLocked(s)}, s.panes...)
	for _, q := range candidates {
		if q == nil {
			continue
		}
		q.mu.Lock()
		shown := q.info.Shown()
		agent := paneAgentLocked(q)
		q.mu.Unlock()
		if shown {
			continue
		}
		if agentreg.ListsSessions(agent) {
			return q
		}
		if fallback == nil {
			fallback = q
		}
	}
	return fallback
}

// paneAgentLocked is the coding agent a pane runs; p.mu is held.
func paneAgentLocked(p *pane) string {
	if p.info.Agent != "" {
		return p.info.Agent
	}
	if p.info.AgentSession != nil {
		return p.info.AgentSession.Agent
	}
	return ""
}

// agentSessions is a pane's coding agent's sessions, newest first, for the
// sessions pane.
func (d *Daemon) agentSessions(p proto.AgentSessionsParams) (proto.AgentSessions, error) {
	now := time.Now()
	out := proto.AgentSessions{Session: p.Session, Read: now.UnixMilli()}
	words := locales.In(settings.LanguageOf(settings.Load().Language))
	pn := d.agentSessionPane(p.Pane, p.Session)
	if pn == nil {
		out.Note = words.InfoTimelineNoPane()
		return out, nil
	}
	pn.mu.Lock()
	out.Session = pn.sid
	out.Pane = pn.info.ID
	out.Agent = paneAgentLocked(pn)
	out.Current = pn.info.AgentSessionID
	if out.Current == "" && pn.info.AgentSession != nil {
		out.Current = pn.info.AgentSession.ID
	}
	pn.mu.Unlock()
	switch {
	case out.Agent == "":
		out.Note = words.SessionsNoAgent()
		return out, nil
	case !agentreg.ListsSessions(out.Agent):
		out.Note = words.SessionsUnsupported(agentreg.DisplayName(out.Agent))
		return out, nil
	}
	list := timeline.AgentSessions(out.Agent)
	out.Sessions = make([]proto.AgentSessionInfo, 0, len(list))
	for _, s := range list {
		out.Sessions = append(out.Sessions, proto.AgentSessionInfo{
			ID: s.ID, Title: s.Title, Dir: s.Dir, Updated: s.Updated,
		})
	}
	return out, nil
}

// switchAgentSession switches a pane's coding agent to another of its
// sessions: the pane's shell restarts with the agent's own resume command
// for that session, in the session's working directory.
func (d *Daemon) switchAgentSession(p proto.SwitchAgentSessionParams) (bool, error) {
	if p.ID == "" {
		return false, errors.New("sessions.switch: which session?")
	}
	if !agentreg.ValidSessionID(p.ID) {
		return false, fmt.Errorf("invalid session id %q", p.ID)
	}
	pn := d.agentSessionPane(p.Pane, p.Session)
	if pn == nil {
		return false, fmt.Errorf("no pane %q", p.Pane)
	}
	pn.mu.Lock()
	id := pn.info.ID
	agent := paneAgentLocked(pn)
	running := pn.proc != nil && !pn.closed && !pn.info.Shown()
	dir := pn.info.WorkDir()
	pn.mu.Unlock()
	if !running {
		return false, fmt.Errorf("pane %s is not running", id)
	}
	switch {
	case agent == "":
		return false, fmt.Errorf("pane %s runs no coding agent", id)
	case !agentreg.ListsSessions(agent):
		return false, fmt.Errorf("Hyla cannot switch the sessions of %s", agentreg.DisplayName(agent))
	}
	info, ok := timeline.FindAgentSession(agent, p.ID)
	if !ok {
		return false, fmt.Errorf("no %s session %q", agent, p.ID)
	}
	if info.Dir != "" {
		if st, err := os.Stat(info.Dir); err == nil && st.IsDir() {
			dir = info.Dir
		}
	}
	argv := resumeCommand(&proto.AgentSession{Agent: agent, ID: p.ID})
	if len(argv) == 0 {
		return false, fmt.Errorf("agent %s has no resume command for %s", agent, p.ID)
	}
	if err := pn.switchSession(agent, p.ID, argv, dir); err != nil {
		return false, err
	}
	return true, nil
}

// switchSession switches p's agent to another session: the running shell
// is hung up, and the next one starts with argv in dir, keeping the pane,
// its size and its place in the session.
func (s *pane) switchSession(agent, id string, argv []string, dir string) error {
	s.mu.Lock()
	switch {
	case s.closed || s.term == nil || s.info.Shown():
		s.mu.Unlock()
		return errors.New("the pane runs no terminal")
	case s.switchTo != nil:
		s.mu.Unlock()
		return errors.New("the pane is already switching sessions")
	case s.proc == nil:
		s.mu.Unlock()
		return errors.New("the pane has no shell running")
	}
	if old := s.info.AgentSession; old != nil && (old.Agent != agent || old.ID != id) {
		s.d.noteEndedLocked(s)
	}
	s.info.Dir = dir
	s.info.ProcessDir = ""
	s.info.AgentSession = &proto.AgentSession{Agent: agent, ID: id}
	s.info.AgentSessionID = id
	s.info.Status, s.info.Since = proto.Idle, time.Now().UnixMilli()
	s.info.Unread, s.info.Message, s.info.Kind, s.info.Progress, s.info.ExitCode = false, "", "", -1, 0
	s.info.Runtime, s.info.Process, s.info.Agent = "", agent, agent
	s.info.Title, s.lastTitle = "", ""
	s.restartOnExit = false
	s.looked, s.seen, s.statusByScreen = false, "", false
	if s.term.ClearScreen() && s.proc != nil {
		s.proc.ClearScreen()
	}
	s.term.ClearScrollback()
	s.dirty = true
	s.switchTo = &switchSession{argv: argv, agent: agent, id: id}
	s.frameSoon()
	proc := s.proc
	s.mu.Unlock()
	proc.Kill()
	proc.Close()
	s.d.changed()
	return nil
}
