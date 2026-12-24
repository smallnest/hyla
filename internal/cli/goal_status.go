package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"hyla/internal/paths"
	"hyla/internal/processgroup"
)

func goalStatus(w io.Writer, root string, trustProject bool) error {
	goal, err := goalSkill(root, "codex", "goal")
	if err == nil {
		fmt.Fprintln(w, "/goal", goal)
	}
	setup, setupErr := goalSkill(root, "codex", "goal-workflow-setup")
	if setupErr == nil {
		fmt.Fprintln(w, "/goal-workflow-setup", setup)
	}
	contract := filepath.Join(root, "docs", "agents", "workflow.md")
	info, statErr := os.Stat(contract)
	switch {
	case errors.Is(statErr, os.ErrNotExist):
		fmt.Fprintln(w, "No docs/agents/workflow.md. Run hyla goal setup.")
	case statErr != nil:
		return statErr
	case !info.Mode().IsRegular() || info.Size() == 0:
		return fmt.Errorf("invalid workflow contract %s", contract)
	default:
		fmt.Fprintln(w, "Workflow contract", contract)
	}
	found, checkErr := goalCheckpoints(root)
	if checkErr != nil {
		return checkErr
	}
	if len(found) == 0 {
		fmt.Fprintln(w, "No checkpoints.")
		return errors.Join(err, setupErr)
	}
	for _, c := range found {
		fmt.Fprintf(w, "Checkpoint %s (%s)\n", c.file, c.skill)
	}
	if err != nil {
		return errors.Join(err, setupErr)
	}
	script := filepath.Join(filepath.Dir(goal), "scripts", "state.py")
	resolved, resolveErr := filepath.EvalSymlinks(script)
	if resolveErr != nil {
		return errors.Join(setupErr, fmt.Errorf("checkpoints unverified: %w", resolveErr))
	}
	if !trustProject && (paths.Within(script, root) || paths.Within(resolved, root)) {
		return errors.Join(setupErr, fmt.Errorf("checkpoints unverified; review %s and run hyla goal status --trust-project to execute it", resolved))
	}
	result := setupErr
	for _, c := range found {
		fmt.Fprintf(w, "%s status\n", c.file)
		if err := goalVerify(w, root, resolved, c.file); err != nil {
			result = errors.Join(result, fmt.Errorf("%s unverified: %w", c.file, err))
		}
	}
	return result
}

func goalVerify(w io.Writer, root, script, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-B", script, file, "--status")
	cmd.Dir = root
	processgroup.Configure(cmd)
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	data, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if exit, ok := err.(*exec.ExitError); ok {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return err
	}
	var state struct {
		Reconcile *string `json:"reconcile"`
		Verified  string  `json:"verified_tip"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("invalid checkpoint status: %w", err)
	}
	fmt.Fprintln(w, strings.TrimSpace(string(data)))
	if state.Reconcile != nil {
		return fmt.Errorf("reconcile required: %s", *state.Reconcile)
	}
	if state.Verified == "" {
		return errors.New("missing verified tip")
	}
	return nil
}
