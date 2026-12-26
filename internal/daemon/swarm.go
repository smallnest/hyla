package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	agentreg "hyla/internal/agents"
	"hyla/internal/git"
	"hyla/internal/proto"
)

var swarmMemberNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,23}$`)

type swarmRecord struct {
	proto.Swarm
	changed chan struct{}
}

func (r *swarmRecord) wakeLocked() {
	if r.changed != nil {
		close(r.changed)
	}
	r.changed = make(chan struct{})
}

func (d *Daemon) swarmsPath() string {
	return filepath.Join(d.dir, "swarms.json")
}

func (d *Daemon) swarmDir(id string) string {
	return filepath.Join(d.dir, "swarms", id)
}

func (d *Daemon) loadSwarms() {
	data, err := os.ReadFile(d.swarmsPath())
	if err != nil {
		return
	}
	var list []proto.Swarm
	if json.Unmarshal(data, &list) != nil {
		return
	}
	recs := make([]*swarmRecord, 0, len(list))
	for _, s := range list {
		recs = append(recs, &swarmRecord{
			Swarm:   s,
			changed: make(chan struct{}),
		})
	}
	d.mu.Lock()
	d.swarms = recs
	d.mu.Unlock()
}

func (d *Daemon) saveSwarms() {
	d.mu.Lock()
	out := make([]proto.Swarm, 0, len(d.swarms))
	for _, r := range d.swarms {
		out = append(out, cloneSwarm(r))
	}
	d.mu.Unlock()
	if data, err := json.MarshalIndent(out, "", "  "); err == nil {
		writeAtomic(d.swarmsPath(), data)
	}
}

func cloneSwarm(r *swarmRecord) proto.Swarm {
	cp := r.Swarm
	cp.Members = make([]proto.SwarmMember, len(r.Members))
	for i, m := range r.Members {
		m.Files = slices.Clone(m.Files)
		m.ClaimIDs = slices.Clone(m.ClaimIDs)
		m.Channels = slices.Clone(m.Channels)
		cp.Members[i] = m
	}
	cp.Messages = make([]proto.SwarmMessage, len(r.Messages))
	for i, msg := range r.Messages {
		msg.Mentions = slices.Clone(msg.Mentions)
		cp.Messages[i] = msg
	}
	if r.Stall != nil {
		st := *r.Stall
		st.PendingSeqs = slices.Clone(r.Stall.PendingSeqs)
		cp.Stall = &st
	}
	return cp
}

func validateSwarmMemberName(name string) error {
	if !swarmMemberNameRe.MatchString(name) {
		return fmt.Errorf("invalid swarm member name %q (use 1-24 lowercase letters, digits, '-' or '_')", name)
	}
	if name == "all" || name == proto.SwarmMemberCoordinator || strings.HasPrefix(name, proto.SwarmMemberCoordinator+"-") {
		return fmt.Errorf("swarm member name %q is reserved", name)
	}
	return nil
}

func normalizeSwarmWorkspace(ws string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(ws)) {
	case "", proto.SwarmWorkspaceInherit:
		return proto.SwarmWorkspaceInherit, nil
	case proto.SwarmWorkspaceWorktree, "share", "branch":
		return proto.SwarmWorkspaceWorktree, nil
	default:
		return "", fmt.Errorf("invalid swarm workspace %q (want inherit or worktree)", ws)
	}
}

func normalizeChannelName(ch string) string {
	ch = strings.ToLower(strings.TrimSpace(ch))
	ch = strings.TrimPrefix(ch, "#")
	if ch == "" || ch == "main" {
		return ""
	}
	return ch
}

func normalizeChannels(channels []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, ch := range channels {
		c := normalizeChannelName(ch)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

func normalizeSwarmFiles(files []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

func isRecognizedAgent(a string) bool {
	switch canonicalAgent(a) {
	case "claude", "codex", "agy", "opencode", "pi", "pigo":
		return true
	}
	return false
}

func agentPromptCommandWithModel(agent, model, prompt string) []string {
	agent = canonicalAgent(agent)
	model = strings.TrimSpace(model)
	if model == "" {
		return agentPromptCommand(agent, prompt)
	}
	switch agent {
	case "claude":
		return []string{"claude", "--model", model, prompt}
	case "codex":
		return []string{"codex", "-m", model, prompt}
	case "opencode":
		return []string{"opencode", "-m", model, "--prompt", prompt}
	case "pi":
		return []string{"pi", "--model", model, prompt}
	case "pigo":
		return []string{"pigo", "--model", model, "-p", prompt}
	case "agy":
		return []string{"agy", "--model", model, "-i", prompt}
	default:
		return []string{agent, prompt}
	}
}

func (d *Daemon) resolveSwarmLocked(swarmRef, sessionRef, paneRef string) *swarmRecord {
	if ref := strings.TrimSpace(swarmRef); ref != "" {
		for _, r := range d.swarms {
			if r.ID == ref {
				return r
			}
		}
		var match *swarmRecord
		for _, r := range d.swarms {
			if strings.HasPrefix(r.ID, ref) {
				if match != nil {
					match = nil
					break
				}
				match = r
			}
		}
		if match != nil {
			return match
		}
		for _, r := range d.swarms {
			if r.Title != "" && strings.EqualFold(r.Title, ref) {
				return r
			}
		}
		return nil
	}
	if pref := strings.TrimSpace(paneRef); pref != "" {
		for _, r := range d.swarms {
			if r.Status != proto.SwarmStatusActive {
				continue
			}
			if r.CoordinatorPane == pref {
				return r
			}
			for _, m := range r.Members {
				if m.PaneID == pref && m.State != "killed" {
					return r
				}
			}
		}
	}
	if sref := strings.TrimSpace(sessionRef); sref != "" {
		for _, r := range d.swarms {
			if r.Status == proto.SwarmStatusActive && r.SessionID == sref {
				return r
			}
		}
	}
	return nil
}

func findMemberIndex(members []proto.SwarmMember, name string) int {
	name = strings.ToLower(strings.TrimSpace(name))
	for i, m := range members {
		if strings.ToLower(m.Name) == name {
			return i
		}
	}
	return -1
}

func findMemberByPane(members []proto.SwarmMember, paneID string) int {
	if paneID == "" {
		return -1
	}
	for i, m := range members {
		if m.PaneID == paneID && m.State != "killed" {
			return i
		}
	}
	for i, m := range members {
		if m.PaneID == paneID {
			return i
		}
	}
	return -1
}

func (d *Daemon) resolveCoordinatorPaneLocked(sessionRef, paneRef string) (*pane, string, error) {
	var pn *pane
	if pref := strings.TrimSpace(paneRef); pref != "" {
		pn = d.findPaneLocked(pref)
		if pn == nil {
			if s := d.findSessionLocked(pref); s != nil {
				pn = focusedLocked(s)
			}
		}
		if pn == nil {
			return nil, "", fmt.Errorf("no pane or session %q", pref)
		}
		return pn, pn.sid, nil
	}
	if sref := strings.TrimSpace(sessionRef); sref != "" {
		s := d.findSessionLocked(sref)
		if s == nil {
			return nil, "", fmt.Errorf("no session %q", sref)
		}
		pn = focusedLocked(s)
		if pn == nil {
			return nil, "", fmt.Errorf("session %q has no panes", sref)
		}
		return pn, s.id, nil
	}
	return nil, "", errors.New("swarm: session or pane target is required (run inside Hyla or pass --pane)")
}

func (d *Daemon) refreshSwarmLocked(r *swarmRecord) {
	for i := range r.Members {
		m := &r.Members[i]
		if m.State == "killed" {
			continue
		}
		pn := d.panes[m.PaneID]
		if pn == nil {
			m.State = string(proto.Exited)
			continue
		}
		pn.mu.Lock()
		st := pn.info.Status
		if st == "" {
			st = proto.Idle
		}
		m.State = string(st)
		if pn.info.Agent != "" {
			m.Agent = pn.info.Agent
		}
		pn.mu.Unlock()
	}
	cp := cloneSwarm(r)
	r.Stall = detectSwarmStall(&cp)
}

func (d *Daemon) swarmInit(p proto.SwarmInitParams) (proto.Swarm, error) {
	d.mu.Lock()
	pn, sid, err := d.resolveCoordinatorPaneLocked(p.Session, p.Pane)
	if err != nil {
		d.mu.Unlock()
		return proto.Swarm{}, err
	}
	pn.mu.Lock()
	coordPaneID := pn.info.ID
	shown := pn.info.Shown()
	workDir := pn.info.WorkDir()
	coordAgent := pn.info.Agent
	if coordAgent == "" {
		coordAgent = pn.info.Process
	}
	status := pn.info.Status
	if status == "" {
		status = proto.Idle
	}
	pn.mu.Unlock()
	if shown {
		d.mu.Unlock()
		return proto.Swarm{}, fmt.Errorf("pane %s is not a terminal pane", coordPaneID)
	}

	if existing := d.resolveSwarmLocked("", sid, coordPaneID); existing != nil && existing.Status == proto.SwarmStatusActive {
		changed := false
		if t := strings.TrimSpace(p.Title); t != "" {
			existing.Title = t
			changed = true
		}
		if g := strings.TrimSpace(p.Goal); g != "" {
			existing.Goal = g
			changed = true
		}
		if role := strings.TrimSpace(p.Role); role != "" {
			if idx := findMemberIndex(existing.Members, proto.SwarmMemberCoordinator); idx >= 0 {
				existing.Members[idx].Role = role
				changed = true
			}
		}
		if changed {
			existing.UpdatedAt = time.Now().UnixMilli()
			existing.wakeLocked()
		}
		d.refreshSwarmLocked(existing)
		out := cloneSwarm(existing)
		d.mu.Unlock()
		if changed {
			d.saveSwarms()
			d.changed()
		}
		return out, nil
	}

	now := time.Now().UnixMilli()
	id := "sw_" + newID()
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = "swarm-" + id[3:min(len(id), 9)]
	}
	role := cmpOr(strings.TrimSpace(p.Role), "Coordinator")
	rec := &swarmRecord{
		Swarm: proto.Swarm{
			ID:               id,
			Title:            title,
			Goal:             strings.TrimSpace(p.Goal),
			Status:           proto.SwarmStatusActive,
			SessionID:        sid,
			CoordinatorPane:  coordPaneID,
			CoordinatorAgent: coordAgent,
			WorkDir:          workDir,
			CreatedAt:        now,
			UpdatedAt:        now,
			Members: []proto.SwarmMember{
				{
					Name:      proto.SwarmMemberCoordinator,
					Role:      role,
					Agent:     coordAgent,
					PaneID:    coordPaneID,
					SessionID: sid,
					Workspace: proto.SwarmWorkspaceInherit,
					WorkDir:   workDir,
					State:     string(status),
					StartedAt: now,
				},
			},
		},
		changed: make(chan struct{}),
	}
	d.swarms = slices.Insert(d.swarms, 0, rec)
	d.refreshSwarmLocked(rec)
	out := cloneSwarm(rec)
	d.mu.Unlock()

	d.saveSwarms()
	d.changed()
	return out, nil
}

type swarmSpawnSpec struct {
	name  string
	brief string
}

func buildSwarmSpawnSpecs(baseName, baseBrief string, count int, tasks []string) ([]swarmSpawnSpec, error) {
	baseName = strings.TrimSpace(baseName)
	baseBrief = strings.TrimSpace(baseBrief)
	if len(tasks) > 0 {
		specs := make([]swarmSpawnSpec, 0, len(tasks))
		for i, task := range tasks {
			task = strings.TrimSpace(task)
			name := fmt.Sprintf("%s-%d", baseName, i+1)
			if err := validateSwarmMemberName(name); err != nil {
				return nil, err
			}
			brief := task
			if baseBrief != "" {
				if task != "" {
					brief = baseBrief + "\n\nAssigned slice:\n" + task
				} else {
					brief = baseBrief
				}
			}
			specs = append(specs, swarmSpawnSpec{name: name, brief: brief})
		}
		return specs, nil
	}
	if count > 1 {
		specs := make([]swarmSpawnSpec, 0, count)
		for i := range count {
			name := fmt.Sprintf("%s-%d", baseName, i+1)
			if err := validateSwarmMemberName(name); err != nil {
				return nil, err
			}
			specs = append(specs, swarmSpawnSpec{name: name, brief: baseBrief})
		}
		return specs, nil
	}
	if err := validateSwarmMemberName(baseName); err != nil {
		return nil, err
	}
	return []swarmSpawnSpec{{name: baseName, brief: baseBrief}}, nil
}

func (d *Daemon) swarmAdd(p proto.SwarmAddParams) (proto.SwarmAddResult, error) {
	wsMode, err := normalizeSwarmWorkspace(p.Workspace)
	if err != nil {
		return proto.SwarmAddResult{}, err
	}
	specs, err := buildSwarmSpawnSpecs(p.Name, p.Brief, p.Count, p.Tasks)
	if err != nil {
		return proto.SwarmAddResult{}, err
	}

	// Ensure swarm exists (auto-init on first add when no explicit swarm ID was given).
	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	d.mu.Unlock()
	if sw == nil {
		if strings.TrimSpace(p.Swarm) != "" {
			return proto.SwarmAddResult{}, fmt.Errorf("no swarm %q", p.Swarm)
		}
		if _, err := d.swarmInit(proto.SwarmInitParams{
			Session: p.Session,
			Pane:    p.Pane,
		}); err != nil {
			return proto.SwarmAddResult{}, err
		}
	}

	d.mu.Lock()
	sw = d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.SwarmAddResult{}, errors.New("swarm: failed to locate active swarm")
	}
	if sw.Status != proto.SwarmStatusActive {
		st := sw.Status
		d.mu.Unlock()
		return proto.SwarmAddResult{}, fmt.Errorf("swarm %s is %s", sw.ID, st)
	}
	for _, spec := range specs {
		if findMemberIndex(sw.Members, spec.name) >= 0 {
			d.mu.Unlock()
			return proto.SwarmAddResult{}, fmt.Errorf("swarm member %q already exists", spec.name)
		}
	}

	// Resolve caller (addedBy).
	addedBy := strings.ToLower(strings.TrimSpace(p.AddedBy))
	if addedBy == "" {
		if idx := findMemberByPane(sw.Members, p.Pane); idx >= 0 {
			addedBy = sw.Members[idx].Name
		} else {
			addedBy = proto.SwarmMemberCoordinator
		}
	}

	swID := sw.ID
	swTitle := sw.Title
	swGoal := sw.Goal
	swSID := sw.SessionID
	swWorkDir := sw.WorkDir
	coordPaneID := sw.CoordinatorPane
	coordAgent := sw.CoordinatorAgent

	// Resolve fork source if requested.
	var forkMemberName, forkPaneID, forkSrcAgent string
	if forkRef := strings.ToLower(strings.TrimSpace(p.Fork)); forkRef != "" {
		fidx := findMemberIndex(sw.Members, forkRef)
		if fidx < 0 {
			d.mu.Unlock()
			return proto.SwarmAddResult{}, fmt.Errorf("swarm fork source %q not found", p.Fork)
		}
		fm := sw.Members[fidx]
		if fm.State == "killed" || d.panes[fm.PaneID] == nil {
			d.mu.Unlock()
			return proto.SwarmAddResult{}, fmt.Errorf("swarm fork source %q has no live pane", p.Fork)
		}
		forkMemberName = fm.Name
		forkPaneID = fm.PaneID
		if pn := d.panes[fm.PaneID]; pn != nil {
			pn.mu.Lock()
			forkSrcAgent = pn.info.Agent
			if forkSrcAgent == "" {
				forkSrcAgent = pn.info.Process
			}
			pn.mu.Unlock()
		}
	}

	// Choose default anchor pane and direction for clean tiling.
	anchorPaneID, defaultDir := d.swarmNextPlacementLocked(sw, p.Anchor, p.Direction)
	teammates := slices.Clone(sw.Members)
	d.mu.Unlock()

	if _, ok := d.findPaneExists(anchorPaneID); !ok {
		return proto.SwarmAddResult{}, fmt.Errorf("no anchor pane %q", anchorPaneID)
	}

	// Resolve agent binary/id.
	targetAgent := canonicalAgent(p.Agent)
	if targetAgent == "" {
		if forkSrcAgent != "" && isRecognizedAgent(forkSrcAgent) {
			targetAgent = canonicalAgent(forkSrcAgent)
		} else if isRecognizedAgent(coordAgent) {
			targetAgent = canonicalAgent(coordAgent)
		} else if installed := detectInstalledAgents(); len(installed) > 0 {
			targetAgent = installed[0]
		} else {
			targetAgent = "claude"
		}
	}
	role := strings.TrimSpace(p.Role)
	if role == "" {
		role = "Worker"
	}
	files := normalizeSwarmFiles(p.Files)
	channels := normalizeChannels(p.Channels)

	// Prepare optional cross-agent handoff summary when forking across different agents.
	var forkHandoffSection string
	sameAgentFork := false
	if forkPaneID != "" {
		wantNativeFork := len(p.Command) == 0 &&
			(p.Agent == "" || canonicalAgent(p.Agent) == canonicalAgent(forkSrcAgent)) &&
			agentreg.CanFork(canonicalAgent(forkSrcAgent))
		if wantNativeFork {
			sameAgentFork = true
		} else {
			forkHandoffSection = d.buildSwarmForkHandoff(swSID, forkPaneID, forkSrcAgent, swWorkDir)
		}
	}

	briefsDir := filepath.Join(d.swarmDir(swID), "briefs")
	if err := os.MkdirAll(briefsDir, 0o700); err != nil {
		return proto.SwarmAddResult{}, fmt.Errorf("swarm.add: create briefs dir: %w", err)
	}

	type spawnedItem struct {
		member proto.SwarmMember
	}
	var spawned []spawnedItem
	rollback := func() {
		for _, item := range spawned {
			for _, cid := range item.member.ClaimIDs {
				_ = d.claimRelease(cid)
			}
			if item.member.PaneID != "" {
				_ = d.removePane(item.member.PaneID)
			}
			if item.member.Worktree != "" && item.member.WorktreeMain != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				_ = git.RemoveWorktree(ctx, item.member.WorktreeMain, item.member.Worktree, item.member.Branch, item.member.WorktreeBase)
				cancel()
			}
		}
	}

	now := time.Now().UnixMilli()
	curAnchor := anchorPaneID
	curDir := defaultDir
	for i, spec := range specs {
		if i > 0 {
			if strings.TrimSpace(p.Direction) == "" {
				curDir = "down"
			}
		}
		workerDir := swWorkDir
		var wt *proto.Worktree
		if wsMode == proto.SwarmWorkspaceWorktree {
			branch := fmt.Sprintf("swarm/%s/%s", swID, spec.name)
			wt, err = d.addWorktree(swWorkDir, branch, cmpOr(strings.TrimSpace(p.Base), "HEAD"))
			if err != nil {
				rollback()
				return proto.SwarmAddResult{}, fmt.Errorf("swarm.add (%s): %w", spec.name, err)
			}
			workerDir = wt.Path
		}

		briefPath := filepath.Join(briefsDir, spec.name+".md")
		briefContent := buildSwarmWorkerBrief(swarmWorkerBriefInput{
			SwarmID:        swID,
			Title:          swTitle,
			Goal:           swGoal,
			Name:           spec.name,
			Role:           role,
			Agent:          targetAgent,
			AddedBy:        addedBy,
			CoordPane:      coordPaneID,
			CoordAgent:     coordAgent,
			Workspace:      wsMode,
			WorkDir:        workerDir,
			Branch:         wtBranch(wt),
			Files:          files,
			Channels:       channels,
			Teammates:      teammates,
			Brief:          spec.brief,
			HandoffSection: forkHandoffSection,
		})
		if err := writeAtomic(briefPath, []byte(briefContent)); err != nil {
			if wt != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				_ = git.RemoveWorktree(ctx, wt.Main, wt.Path, wt.Branch, wt.Base)
				cancel()
			}
			rollback()
			return proto.SwarmAddResult{}, fmt.Errorf("swarm.add (%s): write brief: %w", spec.name, err)
		}

		deliveryPrompt := fmt.Sprintf(
			"You are @%s (role: %s) in Hyla swarm %s (%s). Read your standalone brief at `%s` first. "+
				"Use `hyla swarm board --unread` to check updates, and report results with `hyla swarm post \"@%s ...\"`.",
			spec.name, role, swID, swTitle, briefPath, addedBy,
		)

		workerEnv := []string{
			"HYLA_SWARM=" + swID,
			"HYLA_SWARM_MEMBER=" + spec.name,
			"HYLA_SWARM_ROLE=" + role,
		}

		var newPaneID string
		var newSID string
		if sameAgentFork && i == 0 && wsMode == proto.SwarmWorkspaceInherit {
			ns, ferr := d.forkPane(proto.ForkParams{
				Pane:      forkPaneID,
				Direction: curDir,
				Cols:      p.Cols,
				Rows:      p.Rows,
			})
			if ferr != nil {
				rollback()
				return proto.SwarmAddResult{}, fmt.Errorf("swarm.add (%s) fork: %w", spec.name, ferr)
			}
			newPaneID = ns.Focus
			newSID = ns.ID
			if fpn := d.findPane(newPaneID); fpn != nil {
				fpn.write([]byte(deliveryPrompt))
				time.Sleep(120 * time.Millisecond)
				fpn.input([]byte{'\r'})
			}
		} else {
			cmd := slices.Clone(p.Command)
			if len(cmd) == 0 {
				cmd = agentPromptCommandWithModel(targetAgent, p.Model, deliveryPrompt)
			}
			ns, serr := d.split(proto.CreateParams{
				Split:     curAnchor,
				Direction: curDir,
				Dir:       workerDir,
				Command:   cmd,
				Env:       workerEnv,
				Cols:      p.Cols,
				Rows:      p.Rows,
			})
			if serr != nil {
				if wt != nil {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					_ = git.RemoveWorktree(ctx, wt.Main, wt.Path, wt.Branch, wt.Base)
					cancel()
				}
				rollback()
				return proto.SwarmAddResult{}, fmt.Errorf("swarm.add (%s): %w", spec.name, serr)
			}
			newPaneID = ns.Focus
			newSID = ns.ID
		}

		var claimIDs []string
		if wsMode == proto.SwarmWorkspaceInherit && len(files) > 0 {
			for _, pat := range files {
				claim, cerr := d.claimAdd(proto.PathClaimParams{
					Target:  newPaneID,
					Repo:    workerDir,
					Pattern: pat,
					Mode:    "warn",
					Reason:  fmt.Sprintf("swarm %s @%s (%s)", swID, spec.name, role),
				})
				if cerr == nil && claim.ID != "" {
					claimIDs = append(claimIDs, claim.ID)
				}
			}
		}

		member := proto.SwarmMember{
			Name:       spec.name,
			Role:       role,
			Agent:      targetAgent,
			Model:      strings.TrimSpace(p.Model),
			PaneID:     newPaneID,
			SessionID:  newSID,
			Workspace:  wsMode,
			WorkDir:    workerDir,
			Brief:      spec.brief,
			BriefFile:  briefPath,
			Files:      files,
			ClaimIDs:   claimIDs,
			Channels:   channels,
			AddedBy:    addedBy,
			ForkedFrom: forkMemberName,
			State:      string(proto.Idle),
			StartedAt:  now,
		}
		if wt != nil {
			member.Branch = wt.Branch
			member.Worktree = wt.Path
			member.WorktreeMain = wt.Main
			member.WorktreeBase = wt.Base
		}
		spawned = append(spawned, spawnedItem{member: member})
		teammates = append(teammates, member)
		curAnchor = newPaneID
	}

	d.mu.Lock()
	sw = d.resolveSwarmLocked(swID, "", "")
	if sw == nil {
		d.mu.Unlock()
		rollback()
		return proto.SwarmAddResult{}, fmt.Errorf("swarm %s disappeared", swID)
	}
	var addedMembers []proto.SwarmMember
	var briefMessages []proto.SwarmMessage
	fromRole, fromAgent, fromPane := "", "", ""
	if idx := findMemberIndex(sw.Members, addedBy); idx >= 0 {
		fromRole = sw.Members[idx].Role
		fromAgent = sw.Members[idx].Agent
		fromPane = sw.Members[idx].PaneID
	}
	for _, item := range spawned {
		sw.Members = append(sw.Members, item.member)
		addedMembers = append(addedMembers, item.member)
		sw.Seq++
		body := fmt.Sprintf("@%s [role: %s]", item.member.Name, item.member.Role)
		if item.member.Brief != "" {
			body += " " + item.member.Brief
		}
		msg := proto.SwarmMessage{
			Seq:       sw.Seq,
			From:      addedBy,
			FromRole:  fromRole,
			FromAgent: fromAgent,
			FromPane:  fromPane,
			Mentions:  extractSwarmMentions(body, sw.Members),
			Body:      body,
			Kind:      "brief",
			At:        time.Now().UnixMilli(),
		}
		sw.Messages = append(sw.Messages, msg)
		briefMessages = append(briefMessages, msg)
	}
	if idx := findMemberIndex(sw.Members, addedBy); idx >= 0 {
		sw.Members[idx].ReadSeq = max(sw.Members[idx].ReadSeq, sw.Seq)
	}
	sw.UpdatedAt = time.Now().UnixMilli()
	sw.wakeLocked()
	d.refreshSwarmLocked(sw)
	out := cloneSwarm(sw)
	d.mu.Unlock()

	d.saveSwarms()
	d.changed()
	return proto.SwarmAddResult{
		Swarm:    out,
		Added:    addedMembers,
		Messages: briefMessages,
	}, nil
}

func (d *Daemon) findPaneExists(id string) (*pane, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.panes[id]
	return p, p != nil
}

func (d *Daemon) swarmNextPlacementLocked(sw *swarmRecord, anchorRef, explicitDir string) (anchorPaneID, dir string) {
	dir = strings.ToLower(strings.TrimSpace(explicitDir))
	if anchorRef = strings.TrimSpace(anchorRef); anchorRef != "" {
		if idx := findMemberIndex(sw.Members, anchorRef); idx >= 0 && d.panes[sw.Members[idx].PaneID] != nil {
			anchorPaneID = sw.Members[idx].PaneID
		} else if p := d.findPaneLocked(anchorRef); p != nil {
			anchorPaneID = p.info.ID
		}
	}
	if anchorPaneID == "" {
		// Split right beside coordinator for the first worker, then stack workers downward.
		var lastWorker string
		for i := len(sw.Members) - 1; i >= 0; i-- {
			m := sw.Members[i]
			if m.Name == proto.SwarmMemberCoordinator || m.State == "killed" {
				continue
			}
			if d.panes[m.PaneID] != nil {
				lastWorker = m.PaneID
				break
			}
		}
		if lastWorker != "" {
			anchorPaneID = lastWorker
			if dir == "" {
				dir = "down"
			}
		} else {
			anchorPaneID = sw.CoordinatorPane
			if dir == "" {
				dir = "right"
			}
		}
	}
	if dir == "" {
		dir = "right"
	}
	return anchorPaneID, dir
}

func (d *Daemon) buildSwarmForkHandoff(sid, paneID, srcAgent, workDir string) string {
	tl, _ := d.timelineOf(proto.TimelineParams{Session: sid, Pane: paneID})
	board, _ := d.contextList(proto.ContextListParams{Session: sid})
	gitSummary := collectHandoffGitSummary(workDir)
	return buildHandoffBrief(handoffBriefInput{
		SessionID:  sid,
		PaneID:     paneID,
		Source:     srcAgent,
		WorkDir:    workDir,
		GitSummary: gitSummary,
		Timeline:   tl.Turns,
		Board:      board.Entries,
		MaxTurns:   defaultHandoffTurns,
		MaxChars:   defaultHandoffMaxChars,
	})
}

func wtBranch(wt *proto.Worktree) string {
	if wt == nil {
		return ""
	}
	return wt.Branch
}

type swarmWorkerBriefInput struct {
	SwarmID        string
	Title          string
	Goal           string
	Name           string
	Role           string
	Agent          string
	AddedBy        string
	CoordPane      string
	CoordAgent     string
	Workspace      string
	WorkDir        string
	Branch         string
	Files          []string
	Channels       []string
	Teammates      []proto.SwarmMember
	Brief          string
	HandoffSection string
}

func buildSwarmWorkerBrief(in swarmWorkerBriefInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Hyla Swarm Worker Brief: @%s (%s)\n\n", in.Name, in.Role)
	fmt.Fprintf(&b, "- **Swarm**: `%s` — %s\n", in.SwarmID, in.Title)
	if in.Goal != "" {
		fmt.Fprintf(&b, "- **Goal**: %s\n", in.Goal)
	}
	fmt.Fprintf(&b, "- **Your Name**: `@%s`\n", in.Name)
	fmt.Fprintf(&b, "- **Role**: %s\n", in.Role)
	fmt.Fprintf(&b, "- **Agent**: `%s`\n", in.Agent)
	fmt.Fprintf(&b, "- **Added By**: `@%s`\n", in.AddedBy)
	fmt.Fprintf(&b, "- **Coordinator**: `%s` (pane `%s`)\n", cmpOr(in.CoordAgent, "agent"), in.CoordPane)
	fmt.Fprintf(&b, "- **Workspace**: `%s` (`%s`)\n", in.Workspace, in.WorkDir)
	if in.Branch != "" {
		fmt.Fprintf(&b, "- **Branch**: `%s`\n", in.Branch)
	}
	if len(in.Files) > 0 {
		fmt.Fprintf(&b, "- **Claimed Files**: %s\n", strings.Join(in.Files, ", "))
	}
	if len(in.Channels) > 0 {
		fmt.Fprintf(&b, "- **Channels**: %s\n", strings.Join(in.Channels, ", "))
	}
	if len(in.Teammates) > 0 {
		b.WriteString("\n## Teammates\n\n")
		for _, m := range in.Teammates {
			if m.State == "killed" {
				continue
			}
			fmt.Fprintf(&b, "- `@%s` — %s (`%s`, workspace `%s`)\n", m.Name, cmpOr(m.Role, "member"), cmpOr(m.Agent, "agent"), cmpOr(m.Workspace, "inherit"))
		}
	}
	b.WriteString("\n## Assignment\n\n")
	if strings.TrimSpace(in.Brief) != "" {
		b.WriteString(strings.TrimSpace(in.Brief))
		b.WriteString("\n")
	} else {
		b.WriteString("Stand by and check the swarm board for instructions.\n")
	}
	if strings.TrimSpace(in.HandoffSection) != "" {
		b.WriteString("\n## Forked Context Handoff\n\n")
		b.WriteString(strings.TrimSpace(in.HandoffSection))
		b.WriteString("\n")
	}
	b.WriteString("\n## How to Collaborate\n\n")
	fmt.Fprintf(&b, "- Read unread board messages: `hyla swarm board --unread`\n")
	fmt.Fprintf(&b, "- Report progress or results: `hyla swarm post \"@%s <summary>\"`\n", in.AddedBy)
	fmt.Fprintf(&b, "- Check roster & stall state: `hyla swarm status`\n")
	fmt.Fprintf(&b, "- Check shared session context: `hyla context ls`\n")
	return b.String()
}

func (d *Daemon) swarmStatus(p proto.SwarmStatusParams) (proto.Swarm, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		return proto.Swarm{}, errors.New("no active swarm found")
	}
	d.refreshSwarmLocked(sw)
	return cloneSwarm(sw), nil
}

func (d *Daemon) swarmList(p proto.SwarmListParams) []proto.Swarm {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]proto.Swarm, 0, len(d.swarms))
	for _, r := range d.swarms {
		if !p.All && r.Status != proto.SwarmStatusActive {
			continue
		}
		if p.Session != "" && r.SessionID != p.Session {
			continue
		}
		d.refreshSwarmLocked(r)
		out = append(out, cloneSwarm(r))
	}
	return out
}

func (d *Daemon) swarmTitle(p proto.SwarmTitleParams) (proto.Swarm, error) {
	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.Swarm{}, errors.New("no active swarm found")
	}
	if t := strings.TrimSpace(p.Title); t != "" {
		sw.Title = t
	}
	if g := strings.TrimSpace(p.Goal); g != "" {
		sw.Goal = g
	}
	sw.UpdatedAt = time.Now().UnixMilli()
	sw.wakeLocked()
	d.refreshSwarmLocked(sw)
	out := cloneSwarm(sw)
	d.mu.Unlock()

	d.saveSwarms()
	d.changed()
	return out, nil
}

func (d *Daemon) swarmKill(p proto.SwarmKillParams) (proto.SwarmKillResult, error) {
	targetName := strings.ToLower(strings.TrimSpace(p.Target))
	if targetName == "" {
		return proto.SwarmKillResult{}, errors.New("swarm.kill: target is required")
	}
	if targetName == proto.SwarmMemberCoordinator {
		return proto.SwarmKillResult{}, errors.New("swarm.kill: cannot kill coordinator")
	}

	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.SwarmKillResult{}, errors.New("no active swarm found")
	}
	swID := sw.ID

	caller := strings.ToLower(strings.TrimSpace(p.Caller))
	if caller == "" {
		if idx := findMemberByPane(sw.Members, p.Pane); idx >= 0 {
			caller = sw.Members[idx].Name
		} else {
			caller = proto.SwarmMemberCoordinator
		}
	}

	type killTarget struct {
		name         string
		paneID       string
		claimIDs     []string
		worktree     string
		worktreeMain string
		worktreeBase string
		branch       string
	}
	var targets []killTarget
	if targetName == "all" {
		for _, m := range sw.Members {
			if m.Name == proto.SwarmMemberCoordinator || m.State == "killed" {
				continue
			}
			if caller != proto.SwarmMemberCoordinator && !strings.EqualFold(m.AddedBy, caller) {
				continue
			}
			targets = append(targets, killTarget{
				name: m.Name, paneID: m.PaneID, claimIDs: slices.Clone(m.ClaimIDs),
				worktree: m.Worktree, worktreeMain: m.WorktreeMain, worktreeBase: m.WorktreeBase, branch: m.Branch,
			})
		}
	} else {
		idx := findMemberIndex(sw.Members, targetName)
		if idx < 0 {
			d.mu.Unlock()
			return proto.SwarmKillResult{}, fmt.Errorf("no swarm member %q", p.Target)
		}
		m := sw.Members[idx]
		if m.State == "killed" {
			d.refreshSwarmLocked(sw)
			out := cloneSwarm(sw)
			d.mu.Unlock()
			return proto.SwarmKillResult{Swarm: out}, nil
		}
		if caller != proto.SwarmMemberCoordinator && !strings.EqualFold(m.AddedBy, caller) {
			d.mu.Unlock()
			return proto.SwarmKillResult{}, fmt.Errorf("swarm.kill: @%s may only kill helpers it added", caller)
		}
		targets = append(targets, killTarget{
			name: m.Name, paneID: m.PaneID, claimIDs: slices.Clone(m.ClaimIDs),
			worktree: m.Worktree, worktreeMain: m.WorktreeMain, worktreeBase: m.WorktreeBase, branch: m.Branch,
		})
	}
	d.mu.Unlock()

	var killed []string
	var warnings []string
	for _, t := range targets {
		for _, cid := range t.claimIDs {
			_ = d.claimRelease(cid)
		}
		if t.paneID != "" {
			_ = d.removePane(t.paneID)
		}
		if p.RemoveWorktree && t.worktree != "" && t.worktreeMain != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			allowRemove := p.Force
			if !allowRemove {
				if r, err := git.Open(ctx, t.worktree); err == nil {
					if st, err := r.Status(ctx); err == nil && st.Files == 0 {
						allowRemove = true
					} else if err == nil && st.Files > 0 {
						warnings = append(warnings, fmt.Sprintf("@%s worktree kept (%d uncommitted files)", t.name, st.Files))
					}
				}
			}
			if allowRemove {
				if err := git.RemoveWorktree(ctx, t.worktreeMain, t.worktree, t.branch, t.worktreeBase); err != nil {
					warnings = append(warnings, fmt.Sprintf("@%s worktree removal failed: %v", t.name, err))
				}
			}
			cancel()
		}
		killed = append(killed, t.name)
	}

	now := time.Now().UnixMilli()
	d.mu.Lock()
	sw = d.resolveSwarmLocked(swID, "", "")
	if sw == nil {
		d.mu.Unlock()
		return proto.SwarmKillResult{}, fmt.Errorf("swarm %s disappeared", swID)
	}
	for _, name := range killed {
		if idx := findMemberIndex(sw.Members, name); idx >= 0 {
			sw.Members[idx].State = "killed"
			sw.Members[idx].KilledAt = now
			sw.Members[idx].ClaimIDs = nil
		}
	}
	if len(killed) > 0 {
		sw.Seq++
		body := fmt.Sprintf("killed %s", strings.Join(killed, ", "))
		if len(warnings) > 0 {
			body += " (" + strings.Join(warnings, "; ") + ")"
		}
		sw.Messages = append(sw.Messages, proto.SwarmMessage{
			Seq:  sw.Seq,
			From: caller,
			Body: body,
			Kind: "kill",
			At:   now,
		})
	}
	sw.UpdatedAt = now
	sw.wakeLocked()
	d.refreshSwarmLocked(sw)
	out := cloneSwarm(sw)
	d.mu.Unlock()

	d.saveSwarms()
	d.changed()
	return proto.SwarmKillResult{Swarm: out, Killed: killed}, nil
}

func (d *Daemon) swarmDone(p proto.SwarmDoneParams) (proto.Swarm, error) {
	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.Swarm{}, errors.New("no active swarm found")
	}
	swID := sw.ID
	d.mu.Unlock()

	if !p.KeepPanes {
		if _, err := d.swarmKill(proto.SwarmKillParams{
			Swarm:          swID,
			Caller:         proto.SwarmMemberCoordinator,
			Target:         "all",
			RemoveWorktree: p.RemoveWorktrees,
			Force:          p.Force,
		}); err != nil {
			return proto.Swarm{}, err
		}
	}

	now := time.Now().UnixMilli()
	d.mu.Lock()
	sw = d.resolveSwarmLocked(swID, "", "")
	if sw == nil {
		d.mu.Unlock()
		return proto.Swarm{}, fmt.Errorf("swarm %s disappeared", swID)
	}
	sw.Status = proto.SwarmStatusDone
	sw.EndedAt = now
	sw.UpdatedAt = now
	summary := strings.TrimSpace(p.Summary)
	if summary == "" {
		summary = "swarm finished"
	}
	sw.Seq++
	sw.Messages = append(sw.Messages, proto.SwarmMessage{
		Seq:  sw.Seq,
		From: proto.SwarmMemberCoordinator,
		Body: "[done] " + summary,
		Kind: "done",
		At:   now,
	})
	sw.wakeLocked()
	d.refreshSwarmLocked(sw)
	out := cloneSwarm(sw)
	d.mu.Unlock()

	d.saveSwarms()
	d.changed()
	return out, nil
}

func (d *Daemon) swarmClose(p proto.SwarmCloseParams) (proto.Swarm, error) {
	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.Swarm{}, errors.New("no active swarm found")
	}
	swID := sw.ID
	overviewPane := sw.OverviewPane
	d.mu.Unlock()

	_, _ = d.swarmKill(proto.SwarmKillParams{
		Swarm:          swID,
		Caller:         proto.SwarmMemberCoordinator,
		Target:         "all",
		RemoveWorktree: p.RemoveWorktrees,
		Force:          p.Force,
	})
	if overviewPane != "" {
		_ = d.removePane(overviewPane)
	}

	now := time.Now().UnixMilli()
	d.mu.Lock()
	sw = d.resolveSwarmLocked(swID, "", "")
	if sw == nil {
		d.mu.Unlock()
		return proto.Swarm{}, fmt.Errorf("swarm %s disappeared", swID)
	}
	sw.Status = proto.SwarmStatusClosed
	sw.OverviewPane = ""
	sw.EndedAt = now
	sw.UpdatedAt = now
	sw.wakeLocked()
	d.refreshSwarmLocked(sw)
	out := cloneSwarm(sw)
	d.mu.Unlock()

	d.saveSwarms()
	d.changed()
	return out, nil
}

func (d *Daemon) swarmOverview(p proto.SwarmOverviewParams) (proto.SwarmOverviewResult, error) {
	d.mu.Lock()
	sw := d.resolveSwarmLocked(p.Swarm, p.Session, p.Pane)
	if sw == nil {
		d.mu.Unlock()
		return proto.SwarmOverviewResult{}, errors.New("no active swarm found")
	}
	d.refreshSwarmLocked(sw)
	snap := cloneSwarm(sw)
	existingOverviewPane := sw.OverviewPane
	overviewLive := existingOverviewPane != "" && d.panes[existingOverviewPane] != nil
	coordPane := sw.CoordinatorPane
	d.mu.Unlock()

	md := buildSwarmOverviewMarkdown(snap)
	overviewDir := d.swarmDir(snap.ID)
	if err := os.MkdirAll(overviewDir, 0o700); err != nil {
		return proto.SwarmOverviewResult{}, err
	}
	overviewPath := filepath.Join(overviewDir, "overview.md")
	if err := writeAtomic(overviewPath, []byte(md)); err != nil {
		return proto.SwarmOverviewResult{}, err
	}

	res := proto.SwarmOverviewResult{
		SwarmID:   snap.ID,
		Markdown:  md,
		File:      overviewPath,
		SessionID: snap.SessionID,
	}
	if p.OpenPane {
		if overviewLive {
			res.PaneID = existingOverviewPane
		} else {
			ns, err := d.split(proto.CreateParams{
				Split:     coordPane,
				Direction: "right",
				File:      overviewPath,
			})
			if err != nil {
				return proto.SwarmOverviewResult{}, err
			}
			res.PaneID = ns.Focus
			res.SessionID = ns.ID
		}
	}

	d.mu.Lock()
	if sw = d.resolveSwarmLocked(snap.ID, "", ""); sw != nil {
		sw.OverviewFile = overviewPath
		if res.PaneID != "" {
			sw.OverviewPane = res.PaneID
		}
	}
	d.mu.Unlock()
	d.saveSwarms()
	return res, nil
}

func buildSwarmOverviewMarkdown(sw proto.Swarm) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Swarm: %s\n\n", cmpOr(sw.Title, sw.ID))
	fmt.Fprintf(&b, "- **ID**: `%s`\n", sw.ID)
	fmt.Fprintf(&b, "- **Status**: `%s`\n", sw.Status)
	if sw.Goal != "" {
		fmt.Fprintf(&b, "- **Goal**: %s\n", sw.Goal)
	}
	fmt.Fprintf(&b, "- **Coordinator**: `%s` (pane `%s`)\n", cmpOr(sw.CoordinatorAgent, "agent"), sw.CoordinatorPane)
	fmt.Fprintf(&b, "- **Board Head**: `#%d`\n", sw.Seq)
	if sw.Stall != nil && sw.Stall.Stalled {
		fmt.Fprintf(&b, "\n> **Stall detected (`%s`)**: %s (target: `@%s`)\n", sw.Stall.Kind, sw.Stall.Reason, sw.Stall.Target)
	}
	b.WriteString("\n## Roster\n\n")
	b.WriteString("| Name | Role | Agent | Pane | Workspace | Branch | State | Read | Last Post |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, m := range sw.Members {
		last := "—"
		if m.LastPostSeq > 0 {
			last = fmt.Sprintf("#%d", m.LastPostSeq)
		}
		branch := cmpOr(m.Branch, "—")
		fmt.Fprintf(&b, "| `@%s` | %s | %s | `%s` | %s | %s | %s | #%d | %s |\n",
			m.Name, cmpOr(m.Role, "—"), cmpOr(m.Agent, "—"), m.PaneID,
			cmpOr(m.Workspace, "inherit"), branch, m.State, m.ReadSeq, last)
	}
	if len(sw.Messages) > 0 {
		b.WriteString("\n## Recent Board\n\n")
		start := max(0, len(sw.Messages)-30)
		for _, msg := range sw.Messages[start:] {
			ch := ""
			if msg.Channel != "" {
				ch = " [#" + msg.Channel + "]"
			}
			fmt.Fprintf(&b, "- **#%d**%s `@%s`: %s\n", msg.Seq, ch, msg.From, strings.ReplaceAll(msg.Body, "\n", " "))
		}
	}
	return b.String()
}

func (d *Daemon) onSwarmPaneClosed(paneID string) {
	if paneID == "" {
		return
	}
	now := time.Now().UnixMilli()
	dirty := false
	d.mu.Lock()
	for _, r := range d.swarms {
		if r.Status != proto.SwarmStatusActive {
			continue
		}
		if r.OverviewPane == paneID {
			r.OverviewPane = ""
			dirty = true
		}
		if r.CoordinatorPane == paneID {
			r.Status = proto.SwarmStatusClosed
			r.EndedAt = now
			r.UpdatedAt = now
			r.wakeLocked()
			dirty = true
			continue
		}
		for i := range r.Members {
			if r.Members[i].PaneID == paneID && r.Members[i].State != "killed" {
				r.Members[i].State = string(proto.Exited)
				r.UpdatedAt = now
				r.wakeLocked()
				dirty = true
			}
		}
	}
	d.mu.Unlock()
	if dirty {
		d.saveSwarms()
	}
}

func (d *Daemon) onSwarmSessionClosed(sid string) {
	if sid == "" {
		return
	}
	now := time.Now().UnixMilli()
	dirty := false
	d.mu.Lock()
	for _, r := range d.swarms {
		if r.Status == proto.SwarmStatusActive && r.SessionID == sid {
			r.Status = proto.SwarmStatusClosed
			r.EndedAt = now
			r.UpdatedAt = now
			r.wakeLocked()
			dirty = true
		}
	}
	d.mu.Unlock()
	if dirty {
		d.saveSwarms()
	}
}
