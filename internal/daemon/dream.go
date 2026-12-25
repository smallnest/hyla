package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"hyla/internal/git"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

func dreamCommand(agent, prompt string) []string {
	switch agent {
	case "claude", "pi", "pigo":
		return []string{agent, "-p", prompt}
	case "codex":
		return []string{agent, "exec", "--sandbox", "workspace-write", prompt}
	case "opencode":
		return []string{agent, "run", prompt}
	}
	return []string{agent, prompt}
}

type checkTail []byte

func (b *checkTail) Write(p []byte) (int, error) {
	const limit = 1500
	n := len(p)
	if n >= limit {
		*b = append((*b)[:0], p[n-limit:]...)
	} else {
		start := max(0, len(*b)+n-limit)
		*b = append((*b)[start:], p...)
	}
	return n, nil
}

func (d *Daemon) saveDream(run proto.FactoryRun) {
	dir := filepath.Join(d.dir, "dreams")
	data, err := json.Marshal(run)
	if err == nil {
		err = os.MkdirAll(dir, 0700)
	}
	if err == nil {
		err = writeAtomic(filepath.Join(dir, run.ID+".json"), data)
	}
	if err != nil {
		d.log.Printf("saving dream %s: %v", run.ID, err)
	}
}

// Only finished runs are archived. Restarting the daemon never starts another agent.
func (d *Daemon) loadDreams() {
	dir := filepath.Join(d.dir, "dreams")
	files, _ := os.ReadDir(dir)
	for _, file := range files {
		if filepath.Ext(file.Name()) != ".json" || !file.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		var run proto.FactoryRun
		if err == nil && json.Unmarshal(data, &run) == nil && run.Dream && run.ID+".json" == file.Name() && (run.Status == "done" || run.Status == "stopped") {
			d.factoryRuns = append(d.factoryRuns, &run)
		}
	}
	slices.SortFunc(d.factoryRuns, func(a, b *proto.FactoryRun) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
}

// dreamReplay starts another agent on a finished or running dream task: the
// same instruction in a fresh worktree, with the original experiment's
// record beside it in a file pane.
func (d *Daemon) dreamReplay(p proto.DreamReplayParams) (proto.DreamReplayResult, error) {
	id := strings.TrimSpace(p.Run)
	if id == "" {
		return proto.DreamReplayResult{}, errors.New("dream.replay: run id is required")
	}
	d.mu.Lock()
	var found *proto.FactoryRun
	for _, r := range d.factoryRuns {
		if r.Dream && (r.ID == id || strings.HasPrefix(r.ID, id)) {
			found = r
		}
	}
	var run proto.FactoryRun
	if found != nil {
		run = cloneFactoryRun(found)
	}
	d.mu.Unlock()
	if found == nil {
		return proto.DreamReplayResult{}, fmt.Errorf("no dream run %q", id)
	}
	if len(run.Tasks) == 0 {
		return proto.DreamReplayResult{}, fmt.Errorf("dream %s has no tasks", run.ID)
	}
	idx := 0
	if sel := strings.TrimSpace(p.Task); sel != "" {
		idx = -1
		for i, t := range run.Tasks {
			if t.ID == sel || t.Branch == sel || strconv.Itoa(i+1) == sel {
				idx = i
				break
			}
		}
		if idx < 0 {
			return proto.DreamReplayResult{}, fmt.Errorf("dream %s has no task %q", run.ID, sel)
		}
	}
	task := run.Tasks[idx]
	agent := strings.TrimSpace(p.Agent)
	if agent == "" {
		agent = run.Agent
	}
	if agent == "" {
		agent = "claude"
	}
	prompt := strings.TrimSpace(p.Prompt)
	if prompt == "" {
		prompt = task.Prompt
	}
	if prompt == "" {
		return proto.DreamReplayResult{}, errors.New("dream.replay: the task has no prompt; pass --prompt")
	}
	base := run.Base
	if base == "" {
		base = "HEAD"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	r, gerr := git.Open(ctx, run.Repo)
	cancel()
	short := strings.TrimPrefix(run.ID, "fac_")
	if len(short) > 6 {
		short = short[:6]
	}
	branch := fmt.Sprintf("dream-replay/%s-%d", short, idx+1)
	for n := 2; ; n++ {
		taken := gerr == nil && r.HasBranch(branch)
		if !taken && gerr == nil {
			if main := r.Main(); main != "" {
				if _, err := os.Stat(worktreePath(main, branch, settings.Load().WorktreeDir)); err == nil {
					taken = true
				}
			}
		}
		if !taken {
			break
		}
		branch = fmt.Sprintf("dream-replay/%s-%d-%d", short, idx+1, n)
	}
	name := "replay: " + task.Title
	sess, err := d.create(proto.CreateParams{
		Dir:      run.Repo,
		Worktree: branch,
		Base:     base,
		Name:     name,
		Command:  dreamCommand(agent, prompt),
	})
	if err != nil {
		return proto.DreamReplayResult{}, fmt.Errorf("dream.replay: %w", err)
	}
	res := proto.DreamReplayResult{
		Session:  sess,
		PaneID:   sess.Focus,
		Branch:   branch,
		Agent:    agent,
		Prompt:   prompt,
		Original: task,
	}
	if len(sess.Panes) > 0 {
		res.PaneID = sess.Panes[0].ID
	}
	if sess.Worktree != nil {
		res.Worktree = sess.Worktree.Path
	}
	briefDir := filepath.Join(d.dir, "dreams")
	if err := os.MkdirAll(briefDir, 0700); err != nil {
		return res, nil
	}
	briefPath := filepath.Join(briefDir, run.ID+"-replay-"+task.ID+".md")
	if err := writeAtomic(briefPath, []byte(dreamBrief(run, task, agent, res.Branch))); err != nil {
		return res, nil
	}
	split, serr := d.split(proto.CreateParams{
		Split: res.PaneID, Direction: "right", Ratio: 0.5, File: briefPath,
	})
	if serr == nil {
		res.Session = split
		res.BriefPath = briefPath
		res.BriefPane = split.Focus
	}
	return res, nil
}

// dreamBrief is the record of one dream task shown beside its replay.
func dreamBrief(run proto.FactoryRun, task proto.FactoryTask, agent, branch string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Dream experiment: %s\n\n", task.Title)
	fmt.Fprintf(&b, "- Run: %s (%s)\n", run.ID, run.Status)
	fmt.Fprintf(&b, "- Task: %s · %s\n", task.ID, task.Status)
	if task.Branch != "" {
		fmt.Fprintf(&b, "- Branch: %s\n", task.Branch)
	}
	if task.SessionID != "" {
		fmt.Fprintf(&b, "- Session: %s\n", task.SessionID)
	}
	if task.Worktree != "" {
		fmt.Fprintf(&b, "- Worktree: %s\n", task.Worktree)
	}
	if task.Error != "" {
		fmt.Fprintf(&b, "- Error: %s\n", task.Error)
	}
	if task.TripReason != "" {
		fmt.Fprintf(&b, "- Tripped: %s\n", task.TripReason)
	}
	fmt.Fprintf(&b, "- Replay: %s on branch %s\n\n", agent, branch)
	if task.Worktree != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if r, err := git.Open(ctx, task.Worktree); err == nil {
			if st, err := r.Status(ctx); err == nil {
				fmt.Fprintf(&b, "## Changes\n\n%d files, +%d −%d, %d commits ahead\n\n", st.Files, st.Added, st.Removed, st.Ahead)
			}
		}
		cancel()
	}
	fmt.Fprintf(&b, "## Prompt\n\n%s\n", task.Prompt)
	return b.String()
}
