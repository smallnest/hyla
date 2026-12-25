package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"hyla/internal/git"
	"hyla/internal/proto"
	"hyla/internal/timeline"
)

// checkpointByID returns a copy of a checkpoint. d.mu must not be held.
func (d *Daemon) checkpointByID(id string) (proto.Checkpoint, error) {
	d.mu.Lock()
	cp, err := d.findCheckpointLocked(id)
	var copyCP proto.Checkpoint
	if cp != nil {
		copyCP = *cp
	}
	d.mu.Unlock()
	if err != nil {
		return proto.Checkpoint{}, err
	}
	return copyCP, nil
}

// previousCheckpointLocked returns the checkpoint of the same pane recorded
// just before cp, if any. d.mu is held.
func (d *Daemon) previousCheckpointLocked(cp proto.Checkpoint) *proto.Checkpoint {
	var prev *proto.Checkpoint
	for _, c := range d.checkpoints {
		if c == nil || c.ID == cp.ID || c.Root != cp.Root || c.At >= cp.At {
			continue
		}
		if cp.PaneID != "" {
			if c.PaneID != cp.PaneID {
				continue
			}
		} else if cp.SessionID != "" && c.SessionID != cp.SessionID {
			continue
		}
		if prev == nil || c.At > prev.At {
			prev = c
		}
	}
	return prev
}

// deltaTrees returns the tree a checkpoint's changes started from and its
// own tree.
func (d *Daemon) deltaTrees(cp proto.Checkpoint, r git.Repo, ctx context.Context) (from, to string, err error) {
	d.mu.Lock()
	prev := d.previousCheckpointLocked(cp)
	d.mu.Unlock()
	from = ""
	if prev != nil {
		from = prev.Tree
	} else if from, err = r.EmptyTree(ctx); err != nil {
		return "", "", err
	}
	return from, cp.Tree, nil
}

// snapshotCheckpoint records a manual checkpoint of a working tree and
// returns its id.
func (d *Daemon) snapshotCheckpoint(ctx context.Context, r git.Repo, label string, like proto.Checkpoint) string {
	tree, err := r.Snapshot(ctx)
	if err != nil || tree == "" {
		return ""
	}
	cp := proto.Checkpoint{
		ID:        "cp_" + newID(),
		SessionID: like.SessionID,
		PaneID:    like.PaneID,
		Agent:     like.Agent,
		Root:      r.Root,
		Tree:      tree,
		Label:     label,
		Auto:      false,
		At:        time.Now().UnixMilli(),
	}
	d.mu.Lock()
	d.checkpoints = append(d.checkpoints, &cp)
	if len(d.checkpoints) > maxStoredCheckpoints {
		d.checkpoints = d.checkpoints[len(d.checkpoints)-maxStoredCheckpoints:]
	}
	d.mu.Unlock()
	return cp.ID
}

// targetRepo resolves a pane, session or directory to the git worktree it
// names.
func (d *Daemon) targetRepo(ctx context.Context, target string) (git.Repo, error) {
	dir := strings.TrimSpace(target)
	if pn := d.findPane(dir); pn != nil {
		pn.mu.Lock()
		dir = pn.info.WorkDir()
		pn.mu.Unlock()
	}
	if dir == "" {
		return git.Repo{}, errors.New("a pane, session or directory is required")
	}
	return git.Open(ctx, dir)
}

func checkpointCherryPick(d *Daemon, cp proto.Checkpoint, target string) (proto.CheckpointCherryPickResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if strings.TrimSpace(target) == "" {
		target = cp.Root
	}
	r, err := d.targetRepo(ctx, target)
	if err != nil {
		return proto.CheckpointCherryPickResult{}, fmt.Errorf("checkpoint.cherryPick: %w", err)
	}
	src, err := git.Open(ctx, cp.Root)
	if err != nil {
		return proto.CheckpointCherryPickResult{}, fmt.Errorf("checkpoint.cherryPick: %w", err)
	}
	from, to, err := d.deltaTrees(cp, src, ctx)
	if err != nil {
		return proto.CheckpointCherryPickResult{}, fmt.Errorf("checkpoint.cherryPick: %w", err)
	}
	patch, err := src.DiffTrees(ctx, from, to)
	if err != nil {
		return proto.CheckpointCherryPickResult{}, fmt.Errorf("checkpoint.cherryPick: %w", err)
	}
	if strings.TrimSpace(patch) == "" {
		return proto.CheckpointCherryPickResult{}, errors.New("checkpoint.cherryPick: the checkpoint has no changes")
	}
	before, err := r.Snapshot(ctx)
	if err != nil {
		return proto.CheckpointCherryPickResult{}, fmt.Errorf("checkpoint.cherryPick: %w", err)
	}
	var backup string
	if before != cp.Tree {
		backup = d.snapshotCheckpoint(ctx, r, "pre-cherry-pick safety backup", cp)
	}
	if err := r.ApplyPatch(ctx, patch); err != nil {
		return proto.CheckpointCherryPickResult{}, fmt.Errorf("checkpoint.cherryPick: %w", err)
	}
	d.changed()
	after, err := r.Snapshot(ctx)
	if err != nil {
		return proto.CheckpointCherryPickResult{}, fmt.Errorf("checkpoint.cherryPick: %w", err)
	}
	changes, _ := r.Changes(ctx, before, after)
	files := make([]string, 0, len(changes))
	for _, f := range changes {
		files = append(files, f.Path)
	}
	return proto.CheckpointCherryPickResult{
		Checkpoint:     cp,
		Root:           r.Root,
		Patch:          patch,
		Files:          files,
		SafetyBackupID: backup,
	}, nil
}

func (d *Daemon) checkpointCherryPick(p proto.CheckpointCherryPickParams) (proto.CheckpointCherryPickResult, error) {
	cp, err := d.checkpointByID(p.ID)
	if err != nil {
		return proto.CheckpointCherryPickResult{}, err
	}
	return checkpointCherryPick(d, cp, p.Target)
}

func (d *Daemon) checkpointRebase(p proto.CheckpointRebaseParams) (proto.CheckpointRebaseResult, error) {
	to, err := d.checkpointByID(p.To)
	if err != nil {
		return proto.CheckpointRebaseResult{}, err
	}
	var from proto.Checkpoint
	if strings.TrimSpace(p.From) != "" {
		if from, err = d.checkpointByID(p.From); err != nil {
			return proto.CheckpointRebaseResult{}, err
		}
	} else {
		d.mu.Lock()
		prev := d.previousCheckpointLocked(to)
		d.mu.Unlock()
		if prev == nil {
			return proto.CheckpointRebaseResult{}, errors.New("checkpoint.rebase: no earlier checkpoint of the same pane; pass --from")
		}
		from = *prev
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	src, err := git.Open(ctx, to.Root)
	if err != nil {
		return proto.CheckpointRebaseResult{}, fmt.Errorf("checkpoint.rebase: %w", err)
	}
	patch, err := src.DiffTrees(ctx, from.Tree, to.Tree)
	if err != nil {
		return proto.CheckpointRebaseResult{}, fmt.Errorf("checkpoint.rebase: %w", err)
	}
	if strings.TrimSpace(patch) == "" {
		return proto.CheckpointRebaseResult{}, errors.New("checkpoint.rebase: the segment has no changes")
	}
	branch := strings.TrimSpace(p.Branch)
	if branch == "" {
		short := strings.TrimPrefix(to.ID, "cp_")
		if len(short) > 6 {
			short = short[:6]
		}
		branch = "rebase-" + short
	}
	sess, err := d.create(proto.CreateParams{
		Dir:      to.Root,
		Worktree: branch,
		Base:     strings.TrimSpace(p.Base),
		Name:     branch,
	})
	if err != nil {
		return proto.CheckpointRebaseResult{}, fmt.Errorf("checkpoint.rebase: %w", err)
	}
	cleanup := func() {
		_ = d.closeSession(proto.CloseParams{ID: sess.ID, RemoveWorktree: true, Force: true})
	}
	if sess.Worktree == nil || sess.Worktree.Path == "" {
		cleanup()
		return proto.CheckpointRebaseResult{}, errors.New("checkpoint.rebase: the new session has no worktree")
	}
	r, err := git.Open(ctx, sess.Worktree.Path)
	if err != nil {
		cleanup()
		return proto.CheckpointRebaseResult{}, fmt.Errorf("checkpoint.rebase: %w", err)
	}
	before, err := r.Snapshot(ctx)
	if err != nil {
		cleanup()
		return proto.CheckpointRebaseResult{}, fmt.Errorf("checkpoint.rebase: %w", err)
	}
	if err := r.ApplyPatch(ctx, patch); err != nil {
		cleanup()
		return proto.CheckpointRebaseResult{}, fmt.Errorf("checkpoint.rebase: %w", err)
	}
	after, err := r.Snapshot(ctx)
	if err != nil {
		cleanup()
		return proto.CheckpointRebaseResult{}, fmt.Errorf("checkpoint.rebase: %w", err)
	}
	changes, _ := r.Changes(ctx, before, after)
	files := make([]string, 0, len(changes))
	for _, f := range changes {
		files = append(files, f.Path)
	}
	return proto.CheckpointRebaseResult{
		Session: sess,
		From:    from,
		To:      to,
		Branch:  branch,
		Files:   files,
	}, nil
}

// checkTree runs check in a temporary checkout of the repository at tree.
// It reports whether the command exited 0, its exit code and the tail of
// its output.
func checkTree(ctx context.Context, repo, tree, check string, timeout time.Duration) (ok bool, exit int, out string) {
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "hyla-bisect-")
	if err != nil {
		return false, -1, err.Error()
	}
	defer os.RemoveAll(dir)
	gitBin := "git"
	if runtime.GOOS == "darwin" {
		if p, lerr := exec.LookPath("git"); lerr == nil {
			gitBin = p
		}
	}
	runGit := func(args ...string) error {
		cmd := exec.CommandContext(ctx, gitBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if b, gerr := cmd.CombinedOutput(); gerr != nil {
			return fmt.Errorf("git %s: %v: %s", args[0], gerr, strings.TrimSpace(string(b)))
		}
		return nil
	}
	if err := runGit("clone", "--shared", "--no-checkout", "--", repo, dir); err != nil {
		return false, -1, err.Error()
	}
	_ = runGit("remote", "remove", "origin")
	cmd := exec.CommandContext(ctx, gitBin, "read-tree", "--reset", "-u", tree)
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		return false, -1, fmt.Sprintf("read-tree: %v: %s", err, strings.TrimSpace(string(b)))
	}
	c := shellCmd(ctx, dir, check)
	output, err := c.CombinedOutput()
	out = tailString(output, 2048)
	if err == nil {
		return true, 0, out
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return false, ee.ExitCode(), out
	}
	if ctx.Err() != nil {
		return false, -1, "timed out: " + out
	}
	return false, -1, err.Error()
}

func (d *Daemon) checkpointBisect(p proto.CheckpointBisectParams) (proto.CheckpointBisectResult, error) {
	check := strings.TrimSpace(p.Check)
	if check == "" {
		return proto.CheckpointBisectResult{}, errors.New("checkpoint.bisect: a check command is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	r, err := d.targetRepo(ctx, p.Target)
	cancel()
	if err != nil {
		return proto.CheckpointBisectResult{}, fmt.Errorf("checkpoint.bisect: %w", err)
	}
	root := canonicalRepoRoot(r.Root)
	d.mu.Lock()
	var cps []proto.Checkpoint
	for _, cp := range d.checkpoints {
		if cp != nil && canonicalRepoRoot(cp.Root) == root {
			cps = append(cps, *cp)
		}
	}
	d.mu.Unlock()
	slices.SortStableFunc(cps, func(a, b proto.Checkpoint) int {
		switch {
		case a.At < b.At:
			return -1
		case a.At > b.At:
			return 1
		}
		return 0
	})
	start, end := 0, len(cps)-1
	if p.From != "" {
		from, err := d.checkpointByID(p.From)
		if err != nil {
			return proto.CheckpointBisectResult{}, err
		}
		start = slices.IndexFunc(cps, func(c proto.Checkpoint) bool { return c.ID == from.ID })
		if start < 0 {
			return proto.CheckpointBisectResult{}, fmt.Errorf("checkpoint.bisect: %s is not a checkpoint of %s", from.ID, root)
		}
	}
	if p.To != "" {
		to, err := d.checkpointByID(p.To)
		if err != nil {
			return proto.CheckpointBisectResult{}, err
		}
		end = slices.IndexFunc(cps, func(c proto.Checkpoint) bool { return c.ID == to.ID })
		if end < 0 {
			return proto.CheckpointBisectResult{}, fmt.Errorf("checkpoint.bisect: %s is not a checkpoint of %s", to.ID, root)
		}
	}
	if start > end {
		start, end = end, start
	}
	cps = cps[start : end+1]
	res := proto.CheckpointBisectResult{Total: len(cps)}
	if len(cps) == 0 {
		return res, errors.New("checkpoint.bisect: no checkpoints for this repository")
	}
	timeout := time.Duration(p.TimeoutMs) * time.Millisecond
	test := func(i int) bool {
		ok, code, out := checkTree(context.Background(), r.Root, cps[i].Tree, check, timeout)
		res.Steps = append(res.Steps, proto.CheckpointBisectStep{Checkpoint: cps[i], OK: ok, ExitCode: code, Output: out})
		return ok
	}
	// The newest must be bad for a bisect to find anything.
	if test(len(cps) - 1) {
		res.AllGood = true
		return res, nil
	}
	if len(cps) == 1 || !test(0) {
		res.FirstBad = &cps[0]
		res.AllBad = true
		return res, nil
	}
	lo, hi := 0, len(cps)-1
	for hi-lo > 1 {
		mid := lo + (hi-lo)/2
		if test(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	res.LastGood = &cps[lo]
	res.FirstBad = &cps[hi]
	return res, nil
}

// checkpointTurns reads the timeline turns of a checkpoint's agent session.
func checkpointTurns(cp proto.Checkpoint) []timeline.Step {
	agent, conv, dir := cp.Agent, cp.AgentSessionID, cp.Root
	if agent == "" && conv != "" {
		agent, _ = timeline.FindConv(conv)
	}
	file := timeline.Find(agent, conv, dir)
	if file == "" {
		return nil
	}
	now := time.Now()
	var steps []timeline.Step
	var err error
	switch agent {
	case "dsh":
		steps, err = timeline.DSHFile(file, now)
	case "codex":
		steps, err = timeline.CodexFile(file, now)
	case "opencode":
		steps, err = timeline.OpenCode(file, conv, dir, now)
	case "pigo":
		steps, err = timeline.PigoFile(file, now)
	case "agy", "antigravity":
		steps, err = timeline.AgyFile(file, now)
	case "claude":
		steps, err = timeline.ClaudeFile(file, now)
	default:
		return nil
	}
	if err != nil {
		return nil
	}
	var turns []timeline.Step
	for _, s := range steps {
		if s.Kind == timeline.Turn && s.Start > 0 {
			turns = append(turns, s)
		}
	}
	slices.SortStableFunc(turns, func(a, b timeline.Step) int {
		switch {
		case a.Start < b.Start:
			return -1
		case a.Start > b.Start:
			return 1
		}
		return 0
	})
	return turns
}

func turnText(t timeline.Step) string {
	if s := strings.TrimSpace(t.Full); s != "" {
		return s
	}
	return strings.TrimSpace(t.Title)
}

// instructionNear returns the instruction of the turn started closest to at,
// within two minutes, else the latest turn that started before at.
func instructionNear(turns []timeline.Step, at int64) (string, int64) {
	const window = 2 * 60 * 1000
	best := -1
	var bestDiff int64 = window + 1
	for i, t := range turns {
		d := t.Start - at
		if d < 0 {
			d = -d
		}
		if d <= window && d < bestDiff {
			best, bestDiff = i, d
		}
	}
	if best >= 0 {
		return turnText(turns[best]), turns[best].Start
	}
	for i := len(turns) - 1; i >= 0; i-- {
		if turns[i].Start <= at {
			return turnText(turns[i]), turns[i].Start
		}
	}
	return "", 0
}

// instructionBetween returns the instruction of the turn running during
// (lo, hi]: the latest turn that started at or before the midpoint.
func instructionBetween(turns []timeline.Step, lo, hi int64) (string, int64) {
	mid := lo + (hi-lo)/2
	text, start := "", int64(0)
	for _, t := range turns {
		if t.Start <= mid {
			text, start = turnText(t), t.Start
		}
	}
	if text == "" {
		return instructionNear(turns, hi)
	}
	return text, start
}

func (d *Daemon) checkpointReplay(p proto.CheckpointReplayParams) (proto.CheckpointReplayResult, error) {
	cp, err := d.checkpointByID(p.ID)
	if err != nil {
		return proto.CheckpointReplayResult{}, err
	}
	agent := strings.TrimSpace(p.Agent)
	if agent == "" {
		agent = cp.Agent
	}
	if agent == "" {
		return proto.CheckpointReplayResult{}, errors.New("checkpoint.replay: --agent is required (the checkpoint names no agent)")
	}
	prompt := strings.TrimSpace(p.Prompt)
	if prompt == "" {
		prompt, _ = instructionNear(checkpointTurns(cp), cp.At)
	}
	if prompt == "" {
		return proto.CheckpointReplayResult{}, errors.New("checkpoint.replay: no instruction is recorded for this checkpoint; pass --prompt")
	}
	branch := strings.TrimSpace(p.Branch)
	if branch == "" {
		short := strings.TrimPrefix(cp.ID, "cp_")
		if len(short) > 6 {
			short = short[:6]
		}
		branch = "replay-" + short
	}
	sess, err := d.create(proto.CreateParams{
		Dir:         cp.Root,
		Worktree:    branch,
		Base:        "HEAD",
		Name:        "replay:" + agent,
		RestoreTree: cp.Tree,
		Command:     agentPromptCommand(agent, prompt),
	})
	if err != nil {
		return proto.CheckpointReplayResult{}, fmt.Errorf("checkpoint.replay: %w", err)
	}
	return proto.CheckpointReplayResult{
		Session:    sess,
		Checkpoint: cp,
		Branch:     branch,
		Agent:      agent,
		Prompt:     prompt,
	}, nil
}

func (d *Daemon) checkpointBlame(p proto.CheckpointBlameParams) (proto.CheckpointBlameResult, error) {
	res := proto.CheckpointBlameResult{Path: p.Path, Line: p.Line}
	if p.Line < 1 {
		return res, errors.New("checkpoint.blame: line must be 1 or greater")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := d.targetRepo(ctx, p.Target)
	if err != nil {
		return res, fmt.Errorf("checkpoint.blame: %w", err)
	}
	path := strings.TrimSpace(p.Path)
	if filepath.IsAbs(path) {
		rel, ok := relToRoot(r.Root, path)
		if !ok {
			return res, fmt.Errorf("checkpoint.blame: %s is outside %s", path, r.Root)
		}
		path = rel
	}
	path = filepath.ToSlash(filepath.Clean(path))
	res.Path = path
	cur, err := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(path)))
	missing := os.IsNotExist(err)
	if err != nil && !missing {
		return res, fmt.Errorf("checkpoint.blame: %w", err)
	}
	curLines := splitLines(string(cur))
	if !missing && p.Line > len(curLines) {
		return res, fmt.Errorf("checkpoint.blame: %s has %d lines", path, len(curLines))
	}
	text := ""
	if !missing {
		text = curLines[p.Line-1]
	}
	res.Text = text
	root := canonicalRepoRoot(r.Root)
	d.mu.Lock()
	var cps []proto.Checkpoint
	for _, cp := range d.checkpoints {
		if cp != nil && canonicalRepoRoot(cp.Root) == root {
			cps = append(cps, *cp)
		}
	}
	d.mu.Unlock()
	slices.SortStableFunc(cps, func(a, b proto.Checkpoint) int {
		switch {
		case a.At < b.At:
			return -1
		case a.At > b.At:
			return 1
		}
		return 0
	})
	lineAt := func(cp proto.Checkpoint) (string, bool) {
		blob, ok := r.Blob(ctx, cp.Tree, path)
		if !ok {
			return "", false
		}
		lines := splitLines(string(blob))
		if p.Line > len(lines) {
			return "", false
		}
		return lines[p.Line-1], true
	}
	// Find the earliest checkpoint of the trailing run whose line equals the
	// current line: that checkpoint's tree is the first with this line.
	runStart := -1
	for i, cp := range cps {
		line, ok := lineAt(cp)
		if ok && line == text && text != "" {
			if runStart < 0 {
				runStart = i
			}
		} else {
			runStart = -1
		}
	}
	if runStart < 0 || missing {
		return res, nil
	}
	cp := cps[runStart]
	res.Checkpoint = &cp
	res.SessionID, res.PaneID, res.Agent, res.AgentSessionID = cp.SessionID, cp.PaneID, cp.Agent, cp.AgentSessionID
	if cp.Label != "" {
		res.Decision = cp.Label
	} else if cp.Auto {
		res.Decision = "auto checkpoint after turn"
	}
	turns := checkpointTurns(cp)
	if runStart > 0 {
		res.Instruction, res.InstructionAt = instructionBetween(turns, cps[runStart-1].At, cp.At)
	} else {
		res.Instruction, res.InstructionAt = instructionNear(turns, cp.At)
	}
	return res, nil
}

// relToRoot returns path relative to root, trying the resolved form of each
// so that a symlinked temporary directory matches the git top level.
func relToRoot(root, path string) (string, bool) {
	roots, paths := []string{root}, []string{path}
	if e, err := filepath.EvalSymlinks(root); err == nil && e != root {
		roots = append(roots, e)
	}
	if e, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		paths = append(paths, filepath.Join(e, filepath.Base(path)))
	}
	for _, rt := range roots {
		for _, p := range paths {
			if rel, err := filepath.Rel(rt, p); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				return rel, true
			}
		}
	}
	return "", false
}

func splitLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
