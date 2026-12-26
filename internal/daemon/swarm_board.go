package daemon

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"hyla/internal/proto"
)

var swarmMentionRe = regexp.MustCompile(`@([a-zA-Z0-9][a-zA-Z0-9_-]{0,31})`)

func extractSwarmMentions(body string, members []proto.SwarmMember) []string {
	known := make(map[string]string, len(members)+2)
	known["all"] = "all"
	known[proto.SwarmMemberCoordinator] = proto.SwarmMemberCoordinator
	for _, m := range members {
		known[strings.ToLower(m.Name)] = m.Name
	}
	matches := swarmMentionRe.FindAllStringSubmatch(body, -1)
	if len(matches) == 0 {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, match := range matches {
		key := strings.ToLower(match[1])
		canon, ok := known[key]
		if !ok || seen[canon] {
			continue
		}
		seen[canon] = true
		out = append(out, canon)
	}
	return out
}

func memberHasChannel(m *proto.SwarmMember, channel string) bool {
	if m == nil || channel == "" {
		return true
	}
	if m.Name == proto.SwarmMemberCoordinator {
		return true
	}
	return slices.Contains(m.Channels, channel)
}

func messageMentionsMember(msg proto.SwarmMessage, name string) bool {
	if name == "" {
		return false
	}
	for _, ment := range msg.Mentions {
		if strings.EqualFold(ment, "all") || strings.EqualFold(ment, name) {
			return true
		}
	}
	return false
}

func memberCanSeeChannel(m *proto.SwarmMember, msg proto.SwarmMessage, allChannels bool) bool {
	if allChannels || msg.Channel == "" {
		return true
	}
	if m == nil || m.Name == proto.SwarmMemberCoordinator {
		return true
	}
	if strings.EqualFold(msg.From, m.Name) {
		return true
	}
	if memberHasChannel(m, msg.Channel) {
		return true
	}
	return messageMentionsMember(msg, m.Name)
}

func (d *Daemon) swarmPost(p proto.SwarmPostParams) (proto.SwarmPostResult, error) {
	body := strings.TrimSpace(p.Body)
	if body == "" {
		return proto.SwarmPostResult{}, errors.New("swarm.post: message body is required")
	}
	to := strings.ToLower(strings.TrimSpace(p.To))
	if to != "" && !strings.HasPrefix(strings.ToLower(body), "@"+to) {
		body = "@" + to + " " + body
	}
	channel := normalizeChannelName(p.Channel)

	type wakeTarget struct {
		name string
		pane *pane
	}
	var toWake []wakeTarget

	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.SwarmPostResult{}, errors.New("no active swarm found")
	}
	from := strings.ToLower(strings.TrimSpace(p.From))
	if from == "" {
		if idx := findMemberByPane(sw.Members, p.Pane); idx >= 0 {
			from = sw.Members[idx].Name
		} else {
			from = proto.SwarmMemberCoordinator
		}
	}
	fromRole, fromAgent, fromPane := "", "", strings.TrimSpace(p.Pane)
	if idx := findMemberIndex(sw.Members, from); idx >= 0 {
		fromRole = sw.Members[idx].Role
		fromAgent = sw.Members[idx].Agent
		fromPane = sw.Members[idx].PaneID
	}
	now := time.Now().UnixMilli()
	sw.Seq++
	msg := proto.SwarmMessage{
		Seq:       sw.Seq,
		From:      from,
		FromRole:  fromRole,
		FromAgent: fromAgent,
		FromPane:  fromPane,
		Channel:   channel,
		Mentions:  extractSwarmMentions(body, sw.Members),
		Body:      body,
		Kind:      cmpOr(strings.TrimSpace(p.Kind), "post"),
		At:        now,
	}
	sw.Messages = append(sw.Messages, msg)
	if idx := findMemberIndex(sw.Members, from); idx >= 0 {
		sw.Members[idx].LastPostSeq = msg.Seq
		sw.Members[idx].LastPostAt = now
		sw.Members[idx].ReadSeq = max(sw.Members[idx].ReadSeq, msg.Seq)
	}
	sw.UpdatedAt = now
	sw.wakeLocked()
	swID := sw.ID

	if p.Wake {
		for _, m := range sw.Members {
			if m.Name == proto.SwarmMemberCoordinator || m.State == "killed" || strings.EqualFold(m.Name, from) {
				continue
			}
			if !messageMentionsMember(msg, m.Name) {
				continue
			}
			pn := d.panes[m.PaneID]
			if pn == nil {
				continue
			}
			pn.mu.Lock()
			canWake := pn.term != nil && pn.info.Status != proto.Working && pn.info.Status != proto.Exited && !pn.closed
			pn.mu.Unlock()
			if canWake {
				toWake = append(toWake, wakeTarget{name: m.Name, pane: pn})
			}
		}
	}
	d.mu.Unlock()

	d.saveSwarms()
	d.changed()

	var woken []string
	if len(toWake) > 0 {
		oneLine := strings.Join(strings.Fields(body), " ")
		if r := []rune(oneLine); len(r) > 120 {
			oneLine = string(r[:119]) + "…"
		}
		nudge := fmt.Sprintf("[swarm #%d from @%s] %s — check: hyla swarm board --unread", msg.Seq, msg.From, oneLine)
		for _, wt := range toWake {
			wt.pane.write([]byte(nudge))
			time.Sleep(80 * time.Millisecond)
			wt.pane.input([]byte{'\r'})
			woken = append(woken, wt.name)
		}
	}

	return proto.SwarmPostResult{
		SwarmID: swID,
		Message: msg,
		Woken:   woken,
	}, nil
}

func filterSwarmMessages(sw *proto.Swarm, caller *proto.SwarmMember, since int64, channel string, allChannels, mentionsOnly, unreadOnly bool, workerSender string, limit int) []proto.SwarmMessage {
	channel = normalizeChannelName(channel)
	callerName := ""
	if caller != nil {
		callerName = caller.Name
	}
	var out []proto.SwarmMessage
	for _, msg := range sw.Messages {
		if msg.Seq <= since {
			continue
		}
		if unreadOnly && callerName != "" && strings.EqualFold(msg.From, callerName) {
			continue
		}
		if channel != "" {
			if msg.Channel != channel {
				continue
			}
		} else if !memberCanSeeChannel(caller, msg, allChannels) {
			continue
		}
		if mentionsOnly && callerName != "" && !messageMentionsMember(msg, callerName) {
			continue
		}
		if workerSender != "" && !strings.EqualFold(msg.From, workerSender) {
			continue
		}
		out = append(out, msg)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

func (d *Daemon) swarmBoard(p proto.SwarmBoardParams) (proto.SwarmBoardResult, error) {
	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.SwarmBoardResult{}, errors.New("no active swarm found")
	}
	d.refreshSwarmLocked(sw)

	callerIdx := -1
	if name := strings.TrimSpace(p.Member); name != "" {
		callerIdx = findMemberIndex(sw.Members, name)
	} else if p.Pane != "" {
		callerIdx = findMemberByPane(sw.Members, p.Pane)
	}
	if callerIdx < 0 && p.Swarm != "" && p.Pane == "" {
		callerIdx = findMemberIndex(sw.Members, proto.SwarmMemberCoordinator)
	}
	var caller *proto.SwarmMember
	callerName := ""
	if callerIdx >= 0 {
		m := sw.Members[callerIdx]
		caller = &m
		callerName = m.Name
	}

	since := p.Since
	if p.UnreadOnly || since < 0 {
		if caller != nil {
			since = caller.ReadSeq
		} else {
			since = 0
		}
	}

	snap := cloneSwarm(sw)
	msgs := filterSwarmMessages(&snap, caller, since, p.Channel, p.AllChannels, p.MentionsOnly, p.UnreadOnly, "", p.Limit)

	dirty := false
	if !p.Peek && callerIdx >= 0 && sw.Seq > sw.Members[callerIdx].ReadSeq {
		sw.Members[callerIdx].ReadSeq = sw.Seq
		dirty = true
		d.refreshSwarmLocked(sw)
		snap = cloneSwarm(sw)
	}
	res := proto.SwarmBoardResult{
		SwarmID:  snap.ID,
		Title:    snap.Title,
		Status:   snap.Status,
		HeadSeq:  snap.Seq,
		Member:   callerName,
		Messages: msgs,
		Members:  snap.Members,
		Stall:    snap.Stall,
	}
	d.mu.Unlock()
	if dirty {
		d.saveSwarms()
	}
	return res, nil
}

func resolveSwarmCallerIdx(sw *proto.Swarm, memberName, paneID string) int {
	if name := strings.TrimSpace(memberName); name != "" {
		return findMemberIndex(sw.Members, name)
	}
	if paneID != "" {
		return findMemberByPane(sw.Members, paneID)
	}
	return findMemberIndex(sw.Members, proto.SwarmMemberCoordinator)
}

func isTerminalWorkerState(state string) bool {
	return state == string(proto.Exited) || state == string(proto.Failed) || state == "killed"
}

func allWorkersExited(members []proto.SwarmMember) bool {
	seenWorker := false
	for _, m := range members {
		if m.Name == proto.SwarmMemberCoordinator {
			continue
		}
		seenWorker = true
		if !isTerminalWorkerState(m.State) {
			return false
		}
	}
	return seenWorker
}

func (d *Daemon) swarmWait(c *controlConn, p proto.SwarmWaitParams) (proto.SwarmWaitResult, error) {
	var done <-chan struct{}
	if c != nil {
		done = c.done
	}
	var timeout <-chan time.Time
	if p.TimeoutMs > 0 {
		t := time.NewTimer(time.Duration(p.TimeoutMs) * time.Millisecond)
		defer t.Stop()
		timeout = t.C
	}
	tickInterval := 500 * time.Millisecond
	if p.WaitIdle {
		tickInterval = 200 * time.Millisecond
	}
	tk := time.NewTicker(tickInterval)
	defer tk.Stop()
	tick := tk.C

	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.SwarmWaitResult{}, errors.New("no active swarm found")
	}
	swID := sw.ID
	initCallerIdx := resolveSwarmCallerIdx(&sw.Swarm, p.Member, p.Pane)
	since := p.Since
	unreadOnly := false
	if since <= 0 {
		if initCallerIdx >= 0 {
			// Wait from caller's ReadSeq so posts arriving before wait starts
			// are never dropped (lost-wakeup race).
			since = sw.Members[initCallerIdx].ReadSeq
			unreadOnly = true
		} else {
			since = sw.Seq
		}
	}
	d.mu.Unlock()

	workerFilter := strings.ToLower(strings.TrimSpace(p.Worker))

	for {
		d.mu.Lock()
		sw = d.resolveSwarmLocked(swID, "", "")
		if sw == nil {
			d.mu.Unlock()
			return proto.SwarmWaitResult{}, fmt.Errorf("swarm %s disappeared", swID)
		}
		d.refreshSwarmLocked(sw)
		ch := sw.changed
		callerIdx := resolveSwarmCallerIdx(&sw.Swarm, p.Member, p.Pane)
		var caller *proto.SwarmMember
		if callerIdx >= 0 {
			m := sw.Members[callerIdx]
			caller = &m
		}
		snap := cloneSwarm(sw)
		msgs := filterSwarmMessages(&snap, caller, since, p.Channel, false, p.MentionsOnly, unreadOnly, workerFilter, 0)
		dirty := false
		if len(msgs) > 0 && callerIdx >= 0 && sw.Seq > sw.Members[callerIdx].ReadSeq {
			sw.Members[callerIdx].ReadSeq = sw.Seq
			dirty = true
			d.refreshSwarmLocked(sw)
			snap = cloneSwarm(sw)
		}
		d.mu.Unlock()

		if len(msgs) > 0 {
			if dirty {
				d.saveSwarms()
			}
			return proto.SwarmWaitResult{
				SwarmID:  snap.ID,
				HeadSeq:  snap.Seq,
				Reason:   "message",
				Messages: msgs,
				Members:  snap.Members,
				Stall:    snap.Stall,
			}, nil
		}
		if workerFilter != "" {
			if idx := findMemberIndex(snap.Members, workerFilter); idx >= 0 {
				st := snap.Members[idx].State
				if isTerminalWorkerState(st) {
					return proto.SwarmWaitResult{
						SwarmID: snap.ID,
						HeadSeq: snap.Seq,
						Reason:  st,
						Members: snap.Members,
						Stall:   snap.Stall,
					}, nil
				}
				if p.WaitIdle && st != string(proto.Working) {
					return proto.SwarmWaitResult{
						SwarmID: snap.ID,
						HeadSeq: snap.Seq,
						Reason:  st,
						Members: snap.Members,
						Stall:   snap.Stall,
					}, nil
				}
			}
		} else {
			if allWorkersExited(snap.Members) {
				return proto.SwarmWaitResult{
					SwarmID: snap.ID,
					HeadSeq: snap.Seq,
					Reason:  "workers_exited",
					Members: snap.Members,
					Stall:   snap.Stall,
				}, nil
			}
			if p.WaitIdle && allWorkersNotWorking(snap.Members) {
				return proto.SwarmWaitResult{
					SwarmID: snap.ID,
					HeadSeq: snap.Seq,
					Reason:  "idle",
					Members: snap.Members,
					Stall:   snap.Stall,
				}, nil
			}
		}
		if snap.Status != proto.SwarmStatusActive {
			return proto.SwarmWaitResult{
				SwarmID: snap.ID,
				HeadSeq: snap.Seq,
				Reason:  snap.Status,
				Members: snap.Members,
				Stall:   snap.Stall,
			}, nil
		}

		select {
		case <-ch:
		case <-tick:
		case <-timeout:
			return proto.SwarmWaitResult{
				SwarmID:  snap.ID,
				HeadSeq:  snap.Seq,
				Reason:   "timeout",
				Members:  snap.Members,
				Stall:    snap.Stall,
				TimedOut: true,
			}, nil
		case <-done:
			return proto.SwarmWaitResult{}, errors.New("canceled")
		case <-d.quit:
			return proto.SwarmWaitResult{}, errors.New("hylad exited")
		}
	}
}

func allWorkersNotWorking(members []proto.SwarmMember) bool {
	seenLive := false
	for _, m := range members {
		if m.Name == proto.SwarmMemberCoordinator || m.State == "killed" {
			continue
		}
		seenLive = true
		if m.State == string(proto.Working) {
			return false
		}
	}
	return seenLive
}

// detectSwarmStall checks whether an active swarm has stalled, following
// Antigravity's swarm_monitor priority order.
func detectSwarmStall(sw *proto.Swarm) *proto.SwarmStall {
	if sw == nil || sw.Status != proto.SwarmStatusActive {
		return nil
	}
	liveWorkers := 0
	for _, m := range sw.Members {
		if m.State == "killed" {
			continue
		}
		if m.State == string(proto.Working) {
			return nil
		}
		if m.Name != proto.SwarmMemberCoordinator {
			liveWorkers++
		}
	}
	if liveWorkers == 0 {
		return nil
	}

	// 1. Unread posts for coordinator from other members.
	if idx := findMemberIndex(sw.Members, proto.SwarmMemberCoordinator); idx >= 0 {
		coord := sw.Members[idx]
		var unread []int64
		for _, msg := range sw.Messages {
			if msg.Seq > coord.ReadSeq && !strings.EqualFold(msg.From, proto.SwarmMemberCoordinator) {
				unread = append(unread, msg.Seq)
			}
		}
		if len(unread) > 0 {
			return &proto.SwarmStall{
				Stalled:     true,
				Kind:        "unread_coordinator",
				Target:      proto.SwarmMemberCoordinator,
				Reason:      fmt.Sprintf("coordinator has %d unread board post(s)", len(unread)),
				PendingSeqs: unread,
			}
		}
	}

	// 2. Live worker with an unanswered @mention after its last post.
	for _, m := range sw.Members {
		if m.Name == proto.SwarmMemberCoordinator || m.State == "killed" {
			continue
		}
		if m.State == string(proto.Exited) || m.State == string(proto.Failed) {
			continue
		}
		var pending []int64
		for _, msg := range sw.Messages {
			if msg.Seq <= m.LastPostSeq || strings.EqualFold(msg.From, m.Name) {
				continue
			}
			if messageMentionsMember(msg, m.Name) {
				pending = append(pending, msg.Seq)
			}
		}
		if len(pending) > 0 {
			return &proto.SwarmStall{
				Stalled:     true,
				Kind:        "unanswered_mention",
				Target:      m.Name,
				Reason:      fmt.Sprintf("@%s has %d unanswered mention(s)", m.Name, len(pending)),
				PendingSeqs: pending,
			}
		}
	}

	// 3. Exited or errored worker that never reported since its last brief.
	for _, m := range sw.Members {
		if m.Name == proto.SwarmMemberCoordinator || m.State == "killed" {
			continue
		}
		if m.State != string(proto.Exited) && m.State != string(proto.Failed) {
			continue
		}
		var lastBriefSeq int64
		for _, msg := range sw.Messages {
			if msg.Kind == "brief" && messageMentionsMember(msg, m.Name) {
				lastBriefSeq = msg.Seq
			}
		}
		if m.LastPostSeq == 0 || m.LastPostSeq < lastBriefSeq {
			return &proto.SwarmStall{
				Stalled: true,
				Kind:    "exited_silent",
				Target:  proto.SwarmMemberCoordinator,
				Reason:  fmt.Sprintf("@%s is %s without posting a result", m.Name, m.State),
			}
		}
	}

	// 4. All live members are idle/waiting with no unread posts.
	return &proto.SwarmStall{
		Stalled: true,
		Kind:    "all_idle",
		Target:  proto.SwarmMemberCoordinator,
		Reason:  "all live swarm members are idle with no pending posts",
	}
}
