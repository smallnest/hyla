package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"hyla/internal/client"
	"hyla/internal/git"
	"hyla/internal/proto"
)

// The bundle carries HEAD's history. Separate binary patches preserve the
// distinction between staged changes and edits made since staging.
type travelContext struct {
	Revision string
	Branch   string
	Task     string
	Timeline proto.Timeline
}

func travelGit(dir string, input []byte, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, stderr.String())
	}
	return out, nil
}

func packWork(dir, dest string, meta travelContext) error {
	ctx := context.Background()
	r, err := git.Open(ctx, dir)
	if err != nil {
		return err
	}
	dest, err = filepath.Abs(dest)
	if err != nil {
		return err
	}
	root := r.Root
	if rel, e := filepath.Rel(root, dest); e == nil && filepath.IsLocal(rel) {
		return fmt.Errorf("choose a destination outside the repository")
	}
	head, err := travelGit(root, nil, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	meta.Revision = strings.TrimSpace(string(head))
	branch, err := travelGit(root, nil, "branch", "--show-current")
	if err != nil {
		return err
	}
	meta.Branch = strings.TrimSpace(string(branch))
	index, err := travelGit(root, nil, "write-tree")
	if err != nil {
		return err
	}
	tree, err := r.Snapshot(ctx)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dest, 0700); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(dest)
		}
	}()
	if _, err = travelGit(root, nil, "bundle", "create", filepath.Join(dest, "head.bundle"), "HEAD"); err != nil {
		return err
	}
	prev := meta.Revision
	for i, next := range []string{strings.TrimSpace(string(index)), tree} {
		patch, e := travelGit(root, nil, "diff", "--binary", "--no-ext-diff", "--no-textconv", "--no-renames", prev, next, "--")
		if e != nil {
			return e
		}
		if err = os.WriteFile(filepath.Join(dest, []string{"index.patch", "work.patch"}[i]), patch, 0600); err != nil {
			return err
		}
		prev = next
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dest, "context.json"), b, 0600); err != nil {
		return err
	}
	complete = true
	return nil
}

func unpackWork(src, dir string) error {
	src, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(src, "context.json"))
	if err != nil {
		return err
	}
	var meta travelContext
	if err = json.Unmarshal(b, &meta); err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(dir)
		}
	}()
	if _, err = travelGit(dir, nil, "clone", "--no-local", "--", filepath.Join(src, "head.bundle"), "."); err != nil {
		return err
	}
	head, err := travelGit(dir, nil, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(head)) != meta.Revision {
		return fmt.Errorf("bundle and task have different revisions")
	}
	if meta.Branch != "" {
		if _, err = travelGit(dir, nil, "switch", "-c", meta.Branch); err != nil {
			return err
		}
	}
	for i, name := range []string{"index.patch", "work.patch"} {
		patch, e := os.ReadFile(filepath.Join(src, name))
		if e != nil {
			return e
		}
		if len(patch) == 0 {
			continue
		}
		args := []string{"apply", "--binary", "--whitespace=nowarn"}
		if i == 0 {
			args = append(args, "--index")
		}
		if _, err = travelGit(dir, patch, args...); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(dir, ".git", "hyla-context.json"), b, 0600); err != nil {
		return err
	}
	complete = true
	return nil
}

func startContextAgent(c *client.Client, dir, agent, prompt string) error {
	argv := []string{agent}
	switch agent {
	case "claude", "codex", "pi":
	case "opencode":
		argv = append(argv, "--prompt")
	case "agy":
		argv = append(argv, "-i")
	case "pigo":
		argv = append(argv, "-p")
	default:
		return usageErr("choose claude, codex, pi, pigo, agy or opencode")
	}
	var s proto.Session
	if err := c.Call("create", proto.CreateParams{Dir: dir, Command: append(argv, prompt)}, &s); err != nil {
		return err
	}
	fmt.Println("session", s.ID)
	return nil
}

func wormholeCmd(c *client.Client, st proto.State, args []string) error {
	f, err := parse(args, map[string]string{"repo": "repo", "from": "from", "task": "task", "agent": "agent"}, nil)
	if err != nil {
		return err
	}
	if len(f.pos) == 2 && f.pos[0] == "pack" {
		dir := f.vals["repo"]
		meta := travelContext{Task: f.vals["task"]}
		if from := f.vals["from"]; from != "" {
			t, e := find(st, from)
			if e != nil {
				return e
			}
			pn := t.s.FocusPane()
			if t.pane != "" {
				pn = t.s.PaneByID(t.pane)
			}
			if pn == nil {
				return usageErr("choose a source pane")
			}
			if dir == "" {
				dir = pn.Dir
			}
			if err = c.Call("timeline.get", proto.TimelineParams{Session: t.s.ID, Pane: pn.ID}, &meta.Timeline); err != nil {
				return err
			}
			for i := range meta.Timeline.Turns {
				meta.Timeline.Turns[i].Children = nil
			}
		}
		if dir == "" {
			dir = "."
		}
		if err = packWork(dir, f.pos[1], meta); err != nil {
			return err
		}
		fmt.Println("Private package including history and non-ignored files. Inspect before transferring:", f.pos[1])
		return nil
	}
	if len(f.pos) == 3 && f.pos[0] == "open" {
		dir, e := filepath.Abs(f.pos[2])
		if e != nil {
			return e
		}
		if err = unpackWork(f.pos[1], dir); err != nil {
			return err
		}
		fmt.Println(dir)
		if agent := f.vals["agent"]; agent != "" {
			return startContextAgent(c, dir, agent, "Review .git/hyla-context.json as historical context. Continue the user's task from the restored changes.")
		}
		return nil
	}
	return usageErr("hyla wormhole pack <package> [--repo dir] [--from pane] [--task text] | open <package> <new-dir> [--agent name]")
}
