package daemon

import (
	"hyla/internal/paths"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hyla/internal/git"
	"hyla/internal/processgroup"
	"hyla/internal/proto"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (d *Daemon) findFactoryRunLocked(ref string) *proto.FactoryRun {
	ref = strings.TrimSpace(ref)
	for _, r := range d.factoryRuns {
		if r.ID == ref {
			return r
		}
	}
	var match *proto.FactoryRun
	for _, r := range d.factoryRuns {
		if strings.HasPrefix(r.ID, ref) {
			if match != nil {
				return nil
			}
			match = r
		}
	}
	return match
}

func cloneFactoryRun(r *proto.FactoryRun) proto.FactoryRun {
	out := *r
	out.Tasks = append([]proto.FactoryTask(nil), r.Tasks...)
	return out
}

func defaultFetchIssue(ctx context.Context, repo string, issue int) (string, string, error) {
	cmd := exec.CommandContext(ctx, "gh", "issue", "view", strconv.Itoa(issue), "--json", "title,body")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", "", fmt.Errorf("gh issue view #%d: %v (%s)", issue, err, strings.TrimSpace(string(out)))
	}
	var payload struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return "", "", fmt.Errorf("decode gh issue #%d: %w", issue, err)
	}
	return strings.TrimSpace(payload.Title), strings.TrimSpace(payload.Body), nil
}

func (d *Daemon) factoryStart(p proto.FactoryStartParams) (proto.FactoryRun, error) {
	if p.MaxMemoryMB < 0 || p.MaxMemoryMB > 1048576 || p.MaxCPUPercent < 0 || p.MaxCPUPercent > 10000 {
		return proto.FactoryRun{}, errors.New("factory.start: invalid memory or CPU cap")
	}
	if (p.MaxMemoryMB > 0 || p.MaxCPUPercent > 0) && d.processUsage == nil {
		if _, _, err := processTreeUsage(os.Getpid()); err != nil {
			return proto.FactoryRun{}, fmt.Errorf("factory.start: resource caps require compatible ps: %w", err)
		}
	}
	if len(p.Issues) == 0 && len(p.Tasks) == 0 {
		return proto.FactoryRun{}, errors.New("factory.start: at least one issue or task prompt is required")
	}

	repo := strings.TrimSpace(p.Repo)
	if repo == "" {
		repo = paths.Home()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := git.Open(ctx, repo)
	if err != nil {
		return proto.FactoryRun{}, fmt.Errorf("factory.start: %w", err)
	}
	if m := r.Main(); m != "" {
		repo = m
	} else {
		repo = r.Root
	}

	base := strings.TrimSpace(p.Base)
	if base == "" {
		if st, err := r.Status(ctx); err == nil && st.Branch != "" {
			base = st.Branch
		} else if def := r.DefaultBranch(); def != "" {
			base = def
		} else {
			base = "HEAD"
		}
	}

	agent := strings.TrimSpace(p.Agent)
	if p.Dream {
		if !marksExit(userShell()) {
			return proto.FactoryRun{}, errors.New("dream needs a shell that reports command exit codes, such as PowerShell or bash")
		}
		if len(p.Issues) > 0 || len(p.Tasks) > 6 || p.MaxParallel > 6 || p.MaxMinutes > 1440 || p.MaxDurationMs != 0 {
			return proto.FactoryRun{}, errors.New("invalid dream task or time limits")
		}
		p.AutoEnqueue, p.FeishuChat = false, ""
	} else {
		agent = strings.ToLower(agent)
	}
	if agent == "" {
		agent = "claude"
	}
	if p.MaxTokens < 0 || p.MaxCostUSD < 0 || ((p.MaxTokens > 0 || p.MaxCostUSD > 0) && (!p.Dream || agent != "claude")) {
		return proto.FactoryRun{}, errors.New("token and cost budgets require Claude Dream tasks")
	}
	if p.StartAt != 0 && (!p.Dream || p.StartAt > time.Now().Add(26*time.Hour).UnixMilli()) {
		return proto.FactoryRun{}, errors.New("invalid dream start time")
	}
	maxParallel := p.MaxParallel
	if maxParallel <= 0 {
		maxParallel = 2
	}
	maxMinutes := p.MaxMinutes
	if maxMinutes <= 0 && p.MaxDurationMs <= 0 {
		maxMinutes = 45
	}
	maxOutputKB := p.MaxOutputKB
	if maxOutputKB <= 0 {
		maxOutputKB = 4096
	}
	maxRepeatErrors := p.MaxRepeatErrors
	if maxRepeatErrors <= 0 {
		maxRepeatErrors = 5
	}

	fetchFn := defaultFetchIssue
	if d.fetchIssue != nil {
		fetchFn = d.fetchIssue
	}

	runID := "fac_" + newID()
	shortRun := strings.TrimPrefix(runID, "fac_")
	if len(shortRun) > 6 {
		shortRun = shortRun[:6]
	}

	var tasks []proto.FactoryTask
	for _, num := range p.Issues {
		title, body, err := fetchFn(ctx, repo, num)
		if err != nil {
			title = fmt.Sprintf("Issue #%d", num)
			body = fmt.Sprintf("Implement GitHub issue #%d in %s.", num, repo)
		}
		prompt := title
		if body != "" {
			prompt = fmt.Sprintf("Issue #%d: %s\n\n%s", num, title, body)
		}
		tasks = append(tasks, proto.FactoryTask{
			ID:     "ft_" + newID(),
			Issue:  num,
			Title:  title,
			Prompt: prompt,
			Branch: fmt.Sprintf("factory/%s-issue-%d", shortRun, num),
			Status: "queued",
		})
	}
	for i, raw := range p.Tasks {
		prompt := strings.TrimSpace(raw)
		if prompt == "" {
			continue
		}
		title := prompt
		if p.Dream {
			title, _, _ = strings.Cut(prompt, "\n")
		}
		if len(title) > 64 {
			title = title[:61] + "..."
		}
		tasks = append(tasks, proto.FactoryTask{
			ID:     "ft_" + newID(),
			Title:  title,
			Prompt: prompt,
			Branch: fmt.Sprintf("factory/%s-task-%d", shortRun, i+1),
			Status: "queued",
		})
	}
	if len(tasks) == 0 {
		return proto.FactoryRun{}, errors.New("factory.start: no valid tasks provided")
	}

	run := &proto.FactoryRun{
		Dream: p.Dream, StartAt: p.StartAt, MaxTokens: p.MaxTokens, MaxCostUSD: p.MaxCostUSD,
		ID:              runID,
		Repo:            repo,
		Base:            base,
		Agent:           agent,
		CheckCmd:        strings.TrimSpace(p.CheckCmd),
		FlowPath:        strings.TrimSpace(p.FlowPath),
		FeishuChat:      strings.TrimSpace(p.FeishuChat),
		BrowserPane:     strings.TrimSpace(p.BrowserPane),
		MaxParallel:     maxParallel,
		MaxMinutes:      maxMinutes,
		MaxOutputKB:     maxOutputKB,
		MaxRepeatErrors: maxRepeatErrors,
		MaxMemoryMB:     p.MaxMemoryMB,
		MaxCPUPercent:   p.MaxCPUPercent,
		AutoEnqueue:     p.AutoEnqueue,
		Status:          "running",
		CreatedAt:       time.Now().UnixMilli(),
		Tasks:           tasks,
	}

	if run.StartAt > time.Now().UnixMilli() {
		run.Status = "scheduled"
	}
	runCtx, runCancel := context.WithCancel(context.Background())
	d.mu.Lock()
	if d.factoryCancels == nil {
		d.factoryCancels = make(map[string]context.CancelFunc)
	}
	d.factoryCancels[runID] = runCancel
	d.factoryRuns = append(d.factoryRuns, run)
	snap := cloneFactoryRun(run)
	d.mu.Unlock()
	d.changed()

	maxDur := time.Duration(maxMinutes) * time.Minute
	if p.MaxDurationMs > 0 {
		maxDur = time.Duration(p.MaxDurationMs) * time.Millisecond
	}

	go d.executeFactoryRun(runCtx, run, maxDur)
	return snap, nil
}

func (d *Daemon) executeFactoryRun(ctx context.Context, run *proto.FactoryRun, maxDur time.Duration) {
	if run.StartAt > 0 {
		timer := time.NewTimer(time.Until(time.UnixMilli(run.StartAt)))
		defer timer.Stop()
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		d.mu.Lock()
		if run.Status == "scheduled" {
			run.Status = "running"
		}
		d.mu.Unlock()
		d.changed()
	}
	sem := make(chan struct{}, run.MaxParallel)
	var wg sync.WaitGroup

	for i := range run.Tasks {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				d.mu.Lock()
				if run.Tasks[idx].Status == "queued" {
					run.Tasks[idx].Status = "stopped"
					run.Tasks[idx].EndedAt = time.Now().UnixMilli()
				}
				d.mu.Unlock()
				d.changed()
				return
			}
			d.runFactoryTask(ctx, run, idx, maxDur)
		}()
	}

	wg.Wait()

	d.mu.Lock()
	if run.Status == "running" {
		if ctx.Err() != nil {
			run.Status = "stopped"
		} else {
			run.Status = "done"
		}
		run.EndedAt = time.Now().UnixMilli()
	}
	if d.factoryCancels != nil {
		delete(d.factoryCancels, run.ID)
	}
	feishuChat := run.FeishuChat
	var report proto.FactoryRun
	if run.Dream {
		report = cloneFactoryRun(run)
	}
	d.mu.Unlock()
	if report.Dream {
		d.saveDream(report)
	}
	d.changed()

	if feishuChat != "" {
		_, _ = d.factoryDigest(proto.FactoryDigestParams{ID: run.ID, FeishuChat: feishuChat})
	}
}

func (d *Daemon) runFactoryTask(ctx context.Context, run *proto.FactoryRun, idx int, maxDur time.Duration) {
	d.mu.Lock()
	task := run.Tasks[idx]
	repo := run.Repo
	base := run.Base
	agent := run.Agent
	checkCmd := run.CheckCmd
	flowPath := run.FlowPath
	autoEnqueue := run.AutoEnqueue
	maxOutputKB := run.MaxOutputKB
	maxRepeatErrors := run.MaxRepeatErrors
	maxMemoryMB := run.MaxMemoryMB
	maxCPUPercent := run.MaxCPUPercent
	d.mu.Unlock()

	if ctx.Err() != nil {
		return
	}
	command := agentPromptCommand(agent, task.Prompt)
	if run.Dream {
		command = budgetCommand(run, task.Prompt)
	}
	started := time.Now()
	sess, err := d.create(proto.CreateParams{
		Dir:      repo,
		Base:     base,
		Worktree: task.Branch,
		Name:     task.Title,
		Command:  command,
	})
	if err != nil {
		d.mu.Lock()
		run.Tasks[idx].Status = "failed"
		run.Tasks[idx].Error = err.Error()
		run.Tasks[idx].StartedAt = started.UnixMilli()
		run.Tasks[idx].EndedAt = time.Now().UnixMilli()
		d.mu.Unlock()
		d.changed()
		return
	}

	var wtPath string
	if sess.Worktree != nil {
		wtPath = sess.Worktree.Path
	}
	d.mu.Lock()
	if run.Status == "stopped" {
		d.mu.Unlock()
		_ = d.closeSession(proto.CloseParams{ID: sess.ID})
		return
	}
	run.Tasks[idx].Status = "running"
	run.Tasks[idx].SessionID = sess.ID
	run.Tasks[idx].PaneID = sess.Pane.ID
	run.Tasks[idx].Worktree = wtPath
	run.Tasks[idx].StartedAt = started.UnixMilli()
	d.mu.Unlock()
	d.changed()

	tripReason, failure := d.monitorFactoryPane(ctx, started, sess.Pane.ID, maxDur, maxOutputKB, maxRepeatErrors, maxMemoryMB, maxCPUPercent, run, idx)
	if failure != nil {
		d.mu.Lock()
		if run.Tasks[idx].Status != "stopped" {
			run.Tasks[idx].Status = "failed"
			run.Tasks[idx].Error = failure.Error()
			run.Tasks[idx].EndedAt = time.Now().UnixMilli()
		}
		d.mu.Unlock()
		d.changed()
		return
	}
	if tripReason != "" {
		_ = d.closeSession(proto.CloseParams{ID: sess.ID})
		d.mu.Lock()
		if ctx.Err() != nil && tripReason == "stopped" {
			run.Tasks[idx].Status = "stopped"
		} else {
			run.Tasks[idx].Status = "tripped"
			run.Tasks[idx].TripReason = tripReason
		}
		run.Tasks[idx].EndedAt = time.Now().UnixMilli()
		d.mu.Unlock()
		d.changed()
		return
	}

	// Run optional acceptance check command in the task worktree.
	if checkCmd != "" && wtPath != "" {
		chkCtx, chkCancel := context.WithTimeout(ctx, 5*time.Minute)
		cmd := shellCmd(chkCtx, wtPath, checkCmd)
		processgroup.Configure(cmd)
		var tail checkTail
		cmd.Stdout, cmd.Stderr = &tail, &tail
		err := cmd.Run()
		chkCancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			d.mu.Lock()
			run.Tasks[idx].Status = "failed"
			run.Tasks[idx].Error = tailString(tail, 1500)
			if run.Tasks[idx].Error == "" {
				run.Tasks[idx].Error = err.Error()
			}
			run.Tasks[idx].EndedAt = time.Now().UnixMilli()
			d.mu.Unlock()
			d.changed()
			return
		}
	}

	var laneID string
	if autoEnqueue {
		lane, err := d.mqAdd(proto.MergeQueueAddParams{
			Target:   sess.ID,
			Repo:     repo,
			Branch:   task.Branch,
			Base:     base,
			CheckCmd: checkCmd,
			FlowPath: flowPath,
		})
		if err == nil {
			laneID = lane.ID
		}
	}

	d.mu.Lock()
	if ctx.Err() != nil || run.Tasks[idx].Status == "stopped" {
		d.mu.Unlock()
		return
	}
	run.Tasks[idx].Status = "verified"
	run.Tasks[idx].LaneID = laneID
	run.Tasks[idx].EndedAt = time.Now().UnixMilli()
	d.mu.Unlock()
	d.changed()
}

func (d *Daemon) monitorFactoryPane(ctx context.Context, started time.Time, paneID string, maxDur time.Duration, maxOutputKB, maxRepeatErrors, maxMemoryMB, maxCPUPercent int, run *proto.FactoryRun, idx int) (string, error) {
	poll := 250 * time.Millisecond
	if maxDur > 0 && maxDur < 2*time.Second {
		poll = 40 * time.Millisecond
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	cpuHigh := 0

	for {
		select {
		case <-ctx.Done():
			return "stopped", nil
		case <-ticker.C:
		}

		pn := d.findPane(paneID)
		if pn == nil {
			return "", errors.New("agent pane disappeared")
		}

		var histBytes int
		var history []byte
		pn.mu.Lock()
		closed, exit := pn.closed || pn.info.Status == proto.Exited, pn.info.CommandExit
		if pn.term != nil {
			history = pn.term.History()
			histBytes = len(history)
		}
		pn.mu.Unlock()

		if run.MaxTokens > 0 || run.MaxCostUSD > 0 {
			if reason := d.checkDreamBudget(run, idx, history, exit != nil && *exit == 0); reason != "" {
				return reason, nil
			}
		}
		if exit != nil {
			if *exit != 0 {
				return "", fmt.Errorf("agent exited with status %d", *exit)
			}
			return "", nil
		}
		if closed {
			return "", errors.New("pane closed before agent reported an exit status")
		}

		if maxDur > 0 && time.Since(started) > maxDur {
			return fmt.Sprintf("wall-clock limit exceeded (%s)", maxDur.Round(time.Millisecond)), nil
		}
		if maxOutputKB > 0 && histBytes > maxOutputKB*1024 {
			return fmt.Sprintf("output runaway (%d KB > %d KB)", histBytes/1024, maxOutputKB), nil
		}
		if maxRepeatErrors > 0 {
			text := pn.readText(true, 100)
			if dup := repeatedErrorLine(text, maxRepeatErrors); dup != "" {
				return fmt.Sprintf("repeated error loop (%dx): %s", maxRepeatErrors, dup), nil
			}
		}
		if maxMemoryMB > 0 || maxCPUPercent > 0 {
			pn.mu.Lock()
			pid := pn.shellPID
			if pid == 0 && pn.proc != nil {
				pid = pn.proc.PID()
			}
			pn.mu.Unlock()
			rssMB, cpu, err := d.usageOf(pid)
			if err != nil {
				return fmt.Sprintf("resource sampling failed: %v", err), nil
			}
			if maxMemoryMB > 0 && rssMB > float64(maxMemoryMB) {
				return fmt.Sprintf("memory cap exceeded (%.0f MB > %d MB)", rssMB, maxMemoryMB), nil
			}
			if maxCPUPercent > 0 && cpu > float64(maxCPUPercent) {
				cpuHigh++
				if cpuHigh >= 4 {
					return fmt.Sprintf("CPU cap exceeded (%.0f%% > %d%%)", cpu, maxCPUPercent), nil
				}
			} else {
				cpuHigh = 0
			}
		}
	}
}

func repeatedErrorLine(text string, threshold int) string {
	if threshold <= 1 {
		return ""
	}
	counts := make(map[string]int)
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if len(line) < 6 {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "error:") || strings.Contains(low, "fatal:") ||
			strings.Contains(low, "panic:") || strings.Contains(low, "fail\t") ||
			strings.HasPrefix(low, "fail:") {
			counts[line]++
			if counts[line] >= threshold {
				if len(line) > 120 {
					line = line[:117] + "..."
				}
				return line
			}
		}
	}
	return ""
}

func (d *Daemon) factoryList() []proto.FactoryRun {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]proto.FactoryRun, 0, len(d.factoryRuns))
	for _, r := range d.factoryRuns {
		out = append(out, cloneFactoryRun(r))
	}
	return out
}

func (d *Daemon) factoryStatus(id string) (proto.FactoryRun, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.findFactoryRunLocked(id)
	if r == nil {
		return proto.FactoryRun{}, fmt.Errorf("no factory run %q", id)
	}
	return cloneFactoryRun(r), nil
}

func (d *Daemon) factoryStop(id string) error {
	d.mu.Lock()
	r := d.findFactoryRunLocked(id)
	if r == nil {
		d.mu.Unlock()
		return fmt.Errorf("no factory run %q", id)
	}
	var cancel context.CancelFunc
	if d.factoryCancels != nil {
		cancel = d.factoryCancels[r.ID]
	}
	r.Status = "stopped"
	r.EndedAt = time.Now().UnixMilli()
	for i := range r.Tasks {
		if r.Tasks[i].Status == "queued" || r.Tasks[i].Status == "running" {
			r.Tasks[i].Status = "stopped"
			r.Tasks[i].EndedAt = r.EndedAt
		}
	}
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	d.changed()
	return nil
}

func (d *Daemon) factoryDigest(p proto.FactoryDigestParams) (proto.FactoryDigestResult, error) {
	d.mu.Lock()
	r := d.findFactoryRunLocked(p.ID)
	if r == nil {
		d.mu.Unlock()
		return proto.FactoryDigestResult{}, fmt.Errorf("no factory run %q", p.ID)
	}
	snap := cloneFactoryRun(r)
	d.mu.Unlock()

	var verified, failed, tripped, running, stopped int
	for _, t := range snap.Tasks {
		switch t.Status {
		case "verified":
			verified++
		case "failed":
			failed++
		case "tripped":
			tripped++
		case "running", "queued":
			running++
		case "stopped":
			stopped++
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "## Hyla Factory Morning Digest (%s)\n", snap.ID)
	fmt.Fprintf(&b, "- Repo: `%s` (base `%s`, agent `%s`, status `%s`)\n", snap.Repo, snap.Base, snap.Agent, snap.Status)
	fmt.Fprintf(&b, "- Summary: **%d verified**, %d failed, %d circuit-breaker tripped, %d stopped, %d pending\n\n",
		verified, failed, tripped, stopped, running)
	for _, t := range snap.Tasks {
		extra := ""
		if t.LaneID != "" {
			extra = fmt.Sprintf(" -> MQ `%s`", t.LaneID)
		} else if t.TripReason != "" {
			extra = fmt.Sprintf(" (tripped: %s)", t.TripReason)
		} else if t.Error != "" {
			extra = fmt.Sprintf(" (error: %s)", strings.SplitN(t.Error, "\n", 2)[0])
		}
		fmt.Fprintf(&b, "- [%s] `%s` (%s)%s\n", t.Status, t.Title, t.Branch, extra)
	}
	md := b.String()

	sent := false
	chatID := strings.TrimSpace(p.FeishuChat)
	if chatID == "" {
		chatID = snap.FeishuChat
	}
	if chatID != "" {
		if bot := d.feishuBot(); bot != nil {
			title := fmt.Sprintf("Hyla Factory Digest: %d/%d verified", verified, len(snap.Tasks))
			if _, err := bot.SendApprovalCard(chatID, title, md, snap.ID, ""); err == nil {
				sent = true
			}
		}
	}
	return proto.FactoryDigestResult{
		RunID:    snap.ID,
		Markdown: md,
		Sent:     sent,
	}, nil
}
