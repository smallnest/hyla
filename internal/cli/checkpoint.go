package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"hyla/internal/client"
	"hyla/internal/proto"
)

func checkpointCmd(c *client.Client, st proto.State, args []string) error {
	if len(args) == 0 {
		return usageErr("hyla checkpoint <ls|create|restore|fork|cherry-pick|rebase|bisect|replay|blame> [args…]")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "ls", "list":
		f, err := parse(rest, map[string]string{"target": "target", "limit": "limit"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		target := f.vals["target"]
		if target == "" && len(f.pos) > 0 {
			target = f.pos[0]
		}
		limit, _ := strconv.Atoi(f.vals["limit"])
		var cps []proto.Checkpoint
		if err := c.Call("checkpoint.list", proto.CheckpointListParams{Target: target, Limit: limit}, &cps); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(cps)
		}
		if len(cps) == 0 {
			fmt.Println("no checkpoints recorded")
			return nil
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tKIND\tTREE\tTIME\tLABEL")
		for _, cp := range cps {
			kind := "manual"
			if cp.Auto {
				kind = "auto"
			}
			shortTree := cp.Tree
			if len(shortTree) > 8 {
				shortTree = shortTree[:8]
			}
			label := cp.Label
			if label == "" {
				label = cp.Root
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", cp.ID, kind, shortTree, time.UnixMilli(cp.At).Format("15:04:05"), label)
		}
		return w.Flush()

	case "create", "save":
		f, err := parse(rest, map[string]string{"target": "target", "label": "label"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		target := f.vals["target"]
		if target == "" && len(f.pos) > 0 {
			target = f.pos[0]
		}
		if target == "" {
			target = current()
		}
		if target == "" {
			if t, err := findOrCurrent(st, nil); err == nil {
				target = t.ref()
			} else if wd, werr := os.Getwd(); werr == nil {
				target = wd
			}
		}
		var cp proto.Checkpoint
		if err := c.Call("checkpoint.create", proto.CheckpointCreateParams{Target: target, Label: f.vals["label"]}, &cp); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(cp)
		}
		fmt.Printf("%s\t%s\t%s\n", cp.ID, cp.Tree[:min(8, len(cp.Tree))], cp.Root)
		return nil

	case "restore":
		f, err := parse(rest, nil, map[string]string{"force": "force", "json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla checkpoint restore <checkpoint-id>")
		}
		var res proto.CheckpointRestoreResult
		if err := c.Call("checkpoint.restore", proto.CheckpointRestoreParams{ID: f.pos[0], Force: f.set["force"]}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("restored %s (safety backup: %s)\n", res.Restored.ID, res.SafetyBackupID)
		return nil

	case "fork":
		f, err := parse(rest, map[string]string{"branch": "branch"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla checkpoint fork <checkpoint-id> [--branch name]")
		}
		var res proto.CheckpointForkResult
		if err := c.Call("checkpoint.fork", proto.CheckpointForkParams{ID: f.pos[0], Branch: f.vals["branch"]}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("forked session %s on branch %s\n", res.Session.ID, res.Branch)
		return nil

	case "cherry-pick", "cherrypick":
		f, err := parse(rest, map[string]string{"target": "target"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla checkpoint cherry-pick <id> [--target pane|dir]")
		}
		var res proto.CheckpointCherryPickResult
		if err := c.Call("checkpoint.cherryPick", proto.CheckpointCherryPickParams{ID: f.pos[0], Target: absDirIfExists(f.vals["target"])}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("cherry-picked %s into %s (%d files)\n", res.Checkpoint.ID, res.Root, len(res.Files))
		for _, file := range res.Files {
			fmt.Printf("  %s\n", file)
		}
		if res.SafetyBackupID != "" {
			fmt.Printf("safety backup: %s\n", res.SafetyBackupID)
		}
		return nil

	case "rebase":
		f, err := parse(rest, map[string]string{"from": "from", "base": "base", "branch": "branch"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla checkpoint rebase <to-id> [--from id] [--base branch|commit] [--branch name]")
		}
		var res proto.CheckpointRebaseResult
		if err := c.Call("checkpoint.rebase", proto.CheckpointRebaseParams{
			From: f.vals["from"], To: f.pos[0], Base: f.vals["base"], Branch: f.vals["branch"],
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("replayed %s..%s on %s as session %s on branch %s (%d files)\n", res.From.ID, res.To.ID, res.Session.WorkDir(), res.Session.ID, res.Branch, len(res.Files))
		return nil

	case "bisect":
		f, err := parse(rest, map[string]string{"target": "target", "from": "from", "to": "to", "cmd": "cmd", "timeout": "timeout"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		timeoutMs := 0
		if v, ok := f.vals["timeout"]; ok {
			d, err := time.ParseDuration(v)
			if err != nil || d <= 0 {
				return usageErr("invalid --timeout %q", v)
			}
			timeoutMs = int(d.Milliseconds())
		}
		cmdStr := f.vals["cmd"]
		if cmdStr == "" && len(f.pos) > 0 {
			cmdStr = strings.Join(f.pos, " ")
		}
		target := f.vals["target"]
		if target == "" {
			if wd, err := os.Getwd(); err == nil {
				target = wd
			}
		}
		var res proto.CheckpointBisectResult
		if err := c.Call("checkpoint.bisect", proto.CheckpointBisectParams{
			Target: absDirIfExists(target), From: f.vals["from"], To: f.vals["to"], Check: cmdStr, TimeoutMs: timeoutMs,
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		for _, st := range res.Steps {
			verdict := "bad"
			if st.OK {
				verdict = "good"
			}
			fmt.Printf("%s  %s  exit %d\n", st.Checkpoint.ID, verdict, st.ExitCode)
		}
		switch {
		case res.AllGood:
			fmt.Printf("all %d checkpoints pass\n", res.Total)
		case res.AllBad:
			fmt.Printf("the oldest checkpoint %s already fails (%s)\n", res.FirstBad.ID, res.FirstBad.Label)
		case res.FirstBad != nil:
			fmt.Printf("first bad: %s", res.FirstBad.ID)
			if res.FirstBad.Label != "" {
				fmt.Printf(" (%s)", res.FirstBad.Label)
			}
			fmt.Printf("; last good: %s\n", res.LastGood.ID)
		}
		return nil

	case "replay":
		f, err := parse(rest, map[string]string{"agent": "agent", "prompt": "prompt", "branch": "branch"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla checkpoint replay <id> [--agent claude|codex] [--prompt text] [--branch name]")
		}
		var res proto.CheckpointReplayResult
		if err := c.Call("checkpoint.replay", proto.CheckpointReplayParams{
			ID: f.pos[0], Agent: f.vals["agent"], Prompt: f.vals["prompt"], Branch: f.vals["branch"],
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("replaying %s with %s as session %s on branch %s\n", res.Checkpoint.ID, res.Agent, res.Session.ID, res.Branch)
		if len(res.Session.Panes) > 0 {
			fmt.Printf("pane %s\n", res.Session.Panes[0].ID)
		}
		fmt.Printf("prompt: %s\n", res.Prompt)
		return nil

	case "blame":
		f, err := parse(rest, map[string]string{"line": "line", "target": "target"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla checkpoint blame <file>[:line] [--line N] [--target pane|dir]")
		}
		file, lineStr := f.pos[0], f.vals["line"]
		if i := strings.LastIndex(file, ":"); i > 0 {
			if _, err := strconv.Atoi(file[i+1:]); err == nil {
				file, lineStr = file[:i], file[i+1:]
			}
		}
		line, err := strconv.Atoi(lineStr)
		if err != nil || line < 1 {
			return usageErr("checkpoint blame needs a line number: <file>:<line> or --line N")
		}
		target := f.vals["target"]
		if target == "" {
			wd, err := os.Getwd()
			if err != nil {
				return err
			}
			target = wd
		}
		abs, err := filepath.Abs(file)
		if err != nil {
			return err
		}
		var res proto.CheckpointBlameResult
		if err := c.Call("checkpoint.blame", proto.CheckpointBlameParams{Target: absDirIfExists(target), Path: abs, Line: line}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("%s:%d  %s\n", res.Path, res.Line, res.Text)
		if res.Checkpoint == nil {
			fmt.Println("no checkpoint recorded this line; it may be uncommitted or older than the first checkpoint")
			return nil
		}
		fmt.Printf("checkpoint: %s  %s\n", res.Checkpoint.ID, res.Decision)
		if res.SessionID != "" {
			fmt.Printf("session:    %s  pane %s  agent %s", res.SessionID, res.PaneID, res.Agent)
			if res.AgentSessionID != "" {
				fmt.Printf(" (%s)", res.AgentSessionID)
			}
			fmt.Println()
		}
		if res.Instruction != "" {
			fmt.Printf("instruction: %s\n", res.Instruction)
		}
		return nil

	default:
		return usageErr("unknown checkpoint command %q", sub)
	}
}

// absDirIfExists makes a path absolute when it names an existing directory,
// and leaves pane and session references as they are.
func absDirIfExists(s string) string {
	if s == "" {
		return ""
	}
	if st, err := os.Stat(s); err == nil && st.IsDir() {
		if abs, err := filepath.Abs(s); err == nil {
			return abs
		}
	}
	return s
}

func ruleCmd(c *client.Client, _ proto.State, args []string) error {
	if len(args) == 0 {
		return usageErr("hyla rule add <reason> [--dir path] [--file relpath] [--dest agents|hyla]")
	}
	sub, rest := args[0], args[1:]
	if sub != "add" {
		return usageErr("unknown rule command %q", sub)
	}
	f, err := parse(rest,
		map[string]string{"dir": "dir", "target": "target", "file": "file", "snippet": "snippet", "dest": "dest"},
		map[string]string{"json": "json"})
	if err != nil {
		return err
	}
	reason := strings.TrimSpace(strings.Join(f.pos, " "))
	if reason == "" {
		return usageErr("hyla rule add <reason>")
	}
	dir := f.vals["dir"]
	if dir == "" && f.vals["target"] == "" {
		dir, _ = os.Getwd()
	}
	var res proto.RuleAddResult
	if err := c.Call("rule.add", proto.RuleAddParams{
		Target:  f.vals["target"],
		Dir:     dir,
		File:    f.vals["file"],
		Reason:  reason,
		Snippet: f.vals["snippet"],
		Dest:    f.vals["dest"],
	}, &res); err != nil {
		return err
	}
	if f.set["json"] {
		return printJSON(res)
	}
	if res.Added {
		fmt.Printf("added rule to %s: %s\n", res.Path, res.Content)
	} else {
		fmt.Printf("rule already present in %s\n", res.Path)
	}
	return nil
}
