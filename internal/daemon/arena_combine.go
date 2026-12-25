package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"hyla/internal/git"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

// arenaCombine starts an agent in a new worktree of the arena's repository
// and asks it to synthesize one version from parts of the existing lanes.
func (d *Daemon) arenaCombine(p proto.ArenaCombineParams) (proto.ArenaCombineResult, error) {
	request := strings.TrimSpace(p.Request)
	if request == "" {
		return proto.ArenaCombineResult{}, errors.New("arena.combine: request is required")
	}
	d.mu.Lock()
	a := d.findArenaLocked(p.ID)
	var ar proto.Arena
	if a != nil {
		ar = cloneArena(a)
	}
	d.mu.Unlock()
	if a == nil {
		return proto.ArenaCombineResult{}, fmt.Errorf("no arena %q", p.ID)
	}
	if len(ar.Contestants) == 0 {
		return proto.ArenaCombineResult{}, errors.New("arena.combine: the arena has no lanes to combine")
	}
	agent := strings.TrimSpace(strings.ToLower(p.Agent))
	if agent == "" {
		agent = "claude"
	}
	// A fresh branch beside the lanes so it never collides with them.
	base := ar.Base
	if base == "" {
		base = "HEAD"
	}
	n := 1
	branch := fmt.Sprintf("arena/%s/combine", ar.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	r, gerr := git.Open(ctx, ar.Repo)
	cancel()
	for {
		taken := false
		for _, c := range ar.Contestants {
			if c.Branch == branch {
				taken = true
				break
			}
		}
		if !taken && gerr == nil {
			if r.HasBranch(branch) {
				taken = true
			} else if main := r.Main(); main != "" {
				if _, err := os.Stat(worktreePath(main, branch, settings.Load().WorktreeDir)); err == nil {
					taken = true
				}
			}
		}
		if !taken {
			break
		}
		n++
		branch = fmt.Sprintf("arena/%s/combine-%d", ar.ID, n)
	}
	var lanes strings.Builder
	for i, c := range ar.Contestants {
		fmt.Fprintf(&lanes, "- Lane %d: %s (session %s, branch %s, worktree %s): %d files, +%d -%d, %d commits",
			i+1, c.Agent, c.SessionID, c.Branch, c.Worktree, c.Files, c.Added, c.Removed, c.Commits)
		if c.CheckStatus != "" {
			fmt.Fprintf(&lanes, ", checks %s", c.CheckStatus)
		}
		lanes.WriteString("\n")
	}
	prompt := fmt.Sprintf(`Combine parts of %d existing implementations into one new version.
Repository: %s (base %s). You are working in a new worktree on branch %s.
Each lane has its own worktree; read them to learn their approaches, but edit only files in this worktree:
%s
The original task was: %s

The user wants: %s

Synthesize a single implementation that takes those parts, keeps the behaviour of the original task, and passes the project's tests. Do not commit or push.`,
		len(ar.Contestants), ar.Repo, base, branch, lanes.String(), ar.Prompt, request)
	sess, err := d.create(proto.CreateParams{
		Dir:      ar.Repo,
		Worktree: branch,
		Base:     base,
		Name:     fmt.Sprintf("combine:%s:%s", ar.ID, agent),
		Command:  agentPromptCommand(agent, prompt),
	})
	if err != nil {
		return proto.ArenaCombineResult{}, fmt.Errorf("arena.combine: %w", err)
	}
	paneID := sess.Focus
	wt := ""
	if len(sess.Panes) > 0 {
		paneID = sess.Panes[0].ID
	}
	if sess.Worktree != nil {
		wt = sess.Worktree.Path
	}
	return proto.ArenaCombineResult{
		Session:  sess,
		PaneID:   paneID,
		Branch:   branch,
		Worktree: wt,
		Agent:    agent,
		Prompt:   prompt,
	}, nil
}
