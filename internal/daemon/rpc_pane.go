package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"hyla/internal/proto"
)

func (d *Daemon) callSessionPane(c *controlConn, method string, raw json.RawMessage) (any, error, bool) {
	switch method {
	case "create", "split":
		var p proto.CreateParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if method == "split" && p.Split == "" {
			return nil, errors.New("split: which pane?"), true
		}
		res, err := d.create(p)
		return res, err, true

	case "pane.fork":
		var p proto.ForkParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if p.Pane == "" {
			return nil, errors.New("pane.fork: which pane?"), true
		}
		res, err := d.forkPane(p)
		return res, err, true

	case "pane.crossReview":
		var p proto.CrossReviewParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if p.Pane == "" {
			return nil, errors.New("pane.crossReview: which pane?"), true
		}
		res, err := d.crossReviewPane(p)
		return res, err, true

	case "pane.handoff":
		var p proto.HandoffParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if p.From == "" {
			return nil, errors.New("pane.handoff: which pane?"), true
		}
		res, err := d.handoffPane(p)
		return res, err, true

	case "pane.answer":
		var p proto.AnswerParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.Pane)
		if err != nil {
			return nil, err, true
		}
		pn.mu.Lock()
		pn.info.FeishuAnswer = p.Dir
		pn.info.AnswerDir = p.Dir
		info := pn.info
		pn.mu.Unlock()
		d.changed()
		return info, nil, true

	case "close":
		// The fork's app closes with {"id"}, upstream's with the
		// worktree choice too (proto.CloseParams), which IDParams leaves
		// out: no worktree removed, as before.
		var p proto.CloseParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.closeSession(p), true

	case "worktree.check":
		var p proto.IDParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.checkWorktree(p.ID)
		return res, err, true

	case "pane.close":
		var p proto.IDParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		return true, d.removePane(pn.info.ID), true

	case "restart":
		var p proto.IDParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		return true, pn.restart(), true

	case "rename":
		var p proto.RenameParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		s := d.findSessionLocked(p.ID)
		if s != nil {
			s.name = strings.TrimSpace(p.Name)
			s.agentNamed = false
			if by := d.panes[p.By]; by != nil && s.name != "" {
				by.mu.Lock()
				s.agentNamed = by.info.Agent != "" || by.info.AgentSession != nil
				by.mu.Unlock()
			}
		}
		d.mu.Unlock()
		if s == nil {
			return nil, fmt.Errorf("no session %q", p.ID), true
		}
		d.changed()
		return true, nil, true

	case "move":
		var p proto.MoveParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, d.move(p), true

	case "focus":
		var p proto.FocusParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		s := d.findSessionLocked(p.Session)
		ok := s != nil && slices.ContainsFunc(s.panes, func(o *pane) bool { return o.info.ID == p.Pane })
		if ok {
			s.focus = p.Pane
			if s.zoomed != "" {
				s.zoomed = p.Pane
			}
		}
		d.mu.Unlock()
		if !ok {
			return nil, fmt.Errorf("no pane %q in session %q", p.Pane, p.Session), true
		}
		d.changed()
		return true, nil, true

	case "zoom":
		var p proto.FocusParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		s := d.findSessionLocked(p.Session)
		if s != nil {
			if p.Pane == "" || s.zoomed == p.Pane {
				s.zoomed = ""
			} else if slices.ContainsFunc(s.panes, func(o *pane) bool { return o.info.ID == p.Pane }) {
				s.zoomed, s.focus = p.Pane, p.Pane
			}
		}
		d.mu.Unlock()
		if s == nil {
			return nil, fmt.Errorf("no session %q", p.Session), true
		}
		d.changed()
		return true, nil, true

	case "layout":
		var p proto.LayoutParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		s := d.findSessionLocked(p.Session)
		ok := s != nil && sameLeaves(p.Layout, s.panes)
		if ok {
			s.layout = p.Layout
			if s.layout.Leaf() {
				s.layout = nil
			}
		}
		d.mu.Unlock()
		if !ok {
			return nil, errors.New("layout: not the session's panes"), true
		}
		d.changed()
		return true, nil, true

	case "send":
		var p proto.SendParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		if pn.term == nil {
			return nil, fmt.Errorf("pane %s is a browser, which takes no input", pn.info.ID), true
		}
		pn.input([]byte(p.Data))
		return true, nil, true

	case "pane.page":
		var p proto.PageParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if p.URL == "" {
			return nil, errors.New("pane.page: which page?"), true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		return true, pn.setPage(p.URL, p.Title), true

	case "read":
		var p proto.ReadParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		return proto.ReadResult{Text: pn.readText(p.Scrollback, p.Lines)}, nil, true

	case "view":
		var p proto.ViewParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		id := ""
		var panes []*pane
		d.mu.Lock()
		if s := d.findSessionLocked(p.ID); s != nil {
			id, panes = s.id, slices.Clone(s.panes)
		}
		d.mu.Unlock()
		d.viewed.Store(&id)
		for _, pn := range panes {
			pn.mu.Lock()
			pn.info.Unread = false
			dir := pn.info.WorkDir()
			pn.mu.Unlock()
			// What the user looks at is up to date.
			d.git.poke(dir)
		}
		d.changed()
		return true, nil, true

	case "select":
		var p proto.FocusParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		s := d.findSessionLocked(p.Session)
		if s != nil && p.Pane != "" {
			if pn := d.findPaneLocked(p.Pane); pn != nil && pn.sid == s.id {
				s.focus = pn.info.ID
			}
		}
		d.mu.Unlock()
		if s == nil {
			return nil, fmt.Errorf("no session %q", p.Session), true
		}
		// The state goes first: the subscribers hear of a session just
		// made, as by hyla new --focus, only once a burst of changes
		// settles (broadcastLoop), and the app shows no session it does
		// not know of.
		st := d.state()
		d.mu.Lock()
		for sub := range d.subs {
			sub.event(proto.Message{Event: "state", State: &st})
			sub.event(proto.Message{Event: "select", Select: s.id})
		}
		n := len(d.subs)
		d.mu.Unlock()
		d.changed()
		return n > 0, nil, true

	case "do":
		var p proto.DoParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		for sub := range d.subs {
			sub.event(proto.Message{Event: "action", Action: p.Action, Args: p.Args})
		}
		n := len(d.subs)
		d.mu.Unlock()
		return n > 0, nil, true

	case "notify":
		var p proto.NotifyParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		pn.mu.Lock()
		pn.flag(p.Title, p.Body)
		pn.mu.Unlock()
		return true, nil, true

	case "pane.report":
		var p proto.ReportParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		rep, ok := parseStatus(p.Report)
		if !ok || rep.query {
			return nil, fmt.Errorf("not a status report: %q", p.Report), true
		}
		pn.mu.Lock()
		pn.applyReport(rep.rec)
		pn.mu.Unlock()
		return true, nil, true

	case "wait":
		var p proto.WaitParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		res, err := d.wait(c, pn, p)
		return res, err, true

	case "timeline.get":
		var p proto.TimelineParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.timelineOf(p)
		return res, err, true

	case "chat.send":
		var p proto.ChatSendParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.chatSend(p)
		return res, err, true

	case "chat.get":
		var p proto.ChatParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.chatOf(p)
		return res, err, true

	case "subagents.get":
		var p proto.SubagentsParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.subagentsOf(p)
		return res, err, true

	case "sessions.get":
		var p proto.AgentSessionsParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.agentSessions(p)
		return res, err, true

	case "sessions.switch":
		var p proto.SwitchAgentSessionParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.switchAgentSession(p)
		return res, err, true

	case "pane.subagent":
		var p proto.SubagentParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.subagentSet(p)
		return res, err, true

	case "pane.agentSession":
		var p proto.AgentSessionParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if p.Session == "" {
			// The agent's session as the pane is told of it.
			pn, _ := d.agentPane(p.PID, p.Agent, p.Dir)
			if pn == nil {
				return nil, fmt.Errorf("no pane runs %s", p.Agent), true
			}
			pn.mu.Lock()
			as, _ := pn.agentLocked()
			pn.mu.Unlock()
			if as == nil {
				return nil, fmt.Errorf("no %s session in the pane", p.Agent), true
			}
			return proto.AgentSessionResult{Pane: pn.info.ID, Session: as.ID}, nil, true
		}
		as := &proto.AgentSession{Agent: p.Agent, ID: p.Session}
		if !canResumeAgentSession(as) {
			return nil, fmt.Errorf("no agent session %q of %q", p.Session, p.Agent), true
		}
		pn, away := d.agentPane(p.PID, p.Agent, p.Dir)
		if pn == nil {
			return nil, fmt.Errorf("no pane runs %s session %q", p.Agent, p.Session), true
		}
		pn.mu.Lock()
		old, _ := pn.agentLocked()
		pn.info.AgentSession = as
		pn.info.AgentSessionID = as.ID
		id := pn.info.ID
		pn.mu.Unlock()
		d.mu.Lock()
		sid := pn.sid
		// It runs again: no longer ended, nor archived.
		d.ended = slices.DeleteFunc(d.ended, func(e proto.EndedSession) bool { return e.AgentSession == *as })
		d.mu.Unlock()
		if old != nil && *old != *as {
			// The pane runs another conversation now: the old one ended.
			d.noteConversations()
		}
		d.changed()
		// The conversations store (upstream) hears of it too.
		d.noteConversations()
		return proto.AgentSessionResult{Pane: id, Session: sid, Away: away}, nil, true

	case "pane.processes":
		var p proto.ProcessesParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := processes(p)
		return res, err, true

	case "pane.dir":
		var p proto.PaneDirParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.paneDir(p)
		return res, err, true
	}
	return nil, nil, false
}

// wait waits for a pane's status to be one of p.Status.
func (d *Daemon) wait(c *controlConn, s *pane, p proto.WaitParams) (any, error) {
	want := func(info proto.Pane) bool {
		switch {
		case p.Exit:
			return info.CommandExit != nil || info.Status == proto.Exited
		case len(p.Status) == 0:
			return info.Status != proto.Working
		}
		return slices.Contains(p.Status, info.Status)
	}
	if p.Exit {
		s.mu.Lock()
		unmarked := s.info.CommandExit == nil && !s.awaiting && s.info.Status != proto.Exited
		s.mu.Unlock()
		if unmarked {
			return nil, errors.New("no command to wait for: the pane wasn't started with one, or its shell (cmd) can't tell when it ends")
		}
	}
	var timeout <-chan time.Time
	if p.Timeout > 0 {
		t := time.NewTimer(time.Duration(p.Timeout) * time.Millisecond)
		defer t.Stop()
		timeout = t.C
	}
	// An agent given a prompt takes a moment to start working: waiting
	// for it to stop right away would end at once. Give it a little time
	// to start.
	if len(p.Status) == 0 && !p.Exit {
		s.mu.Lock()
		ch, st, since := s.changed, s.info.Status, s.info.Since
		s.mu.Unlock()
		if st != proto.Working && time.Since(time.UnixMilli(since)) > time.Second {
			select {
			case <-ch:
			case <-time.After(1500 * time.Millisecond):
			case <-c.done:
				return nil, errors.New("canceled")
			}
		}
	}
	for {
		s.mu.Lock()
		info, ch, closed := s.info, s.changed, s.closed
		s.mu.Unlock()
		if closed {
			return info, errors.New("pane closed")
		}
		if want(info) {
			return info, nil
		}
		select {
		case <-ch:
		case <-timeout:
			return info, errors.New("timed out")
		case <-c.done:
			return nil, errors.New("canceled")
		case <-d.quit:
			return nil, errors.New("hylad exited")
		}
	}
}
