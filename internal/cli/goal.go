package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"hyla/internal/git"
	"hyla/internal/paths"
)

const goalUsage = "hyla goal <install|status|setup|plan|execute|resume> [--agent codex|claude] [--dry-run] [goal…]"

func goalCmd(args []string) error {
	if len(args) == 0 {
		return usageErr(goalUsage)
	}
	mode := args[0]
	switch mode {
	case "install":
		if len(args) != 1 {
			return usageErr("hyla goal %s", mode)
		}
	case "status", "setup", "plan", "execute", "resume":
	default:
		return usageErr(goalUsage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	repo, err := git.Open(ctx, ".")
	if err != nil {
		return fmt.Errorf("goal requires a git checkout: %w", err)
	}
	if mode == "install" {
		cmd := exec.Command("npx", "skills", "add", "smallnest/goal-workflow")
		cmd.Dir = repo.Root
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run()
	}
	if mode == "status" {
		if len(args) > 2 || len(args) == 2 && args[1] != "--trust-project" {
			return usageErr("hyla goal status [--trust-project]")
		}
		return goalStatus(os.Stdout, repo.Root, len(args) == 2)
	}
	f, err := parse(args[1:], map[string]string{"agent": "agent", "runner": "runner"}, map[string]string{"dry-run": "dry-run"})
	if err != nil {
		return err
	}
	session, err := goalSession(repo.Root, mode, f)
	if err != nil {
		return err
	}
	if f.set["dry-run"] {
		return printJSON(session)
	}
	return run(session)
}

func goalSkill(root, agent, name string) (string, error) {
	dirs := []string{".agents", ".codex", ".claude"}
	if agent == "claude" {
		dirs = []string{".claude", ".agents", ".codex"}
	}
	var locations []string
	for _, d := range dirs {
		locations = append(locations, filepath.Join(root, d))
	}
	for _, d := range dirs {
		if d == ".claude" && os.Getenv("CLAUDE_CONFIG_DIR") != "" {
			locations = append(locations, os.Getenv("CLAUDE_CONFIG_DIR"))
		}
		if d == ".codex" && os.Getenv("CODEX_HOME") != "" {
			locations = append(locations, os.Getenv("CODEX_HOME"))
		}
		if home := paths.Home(); home != "" {
			locations = append(locations, filepath.Join(home, d))
		}
	}
	for _, dir := range locations {
		p := filepath.Join(dir, "skills", name, "SKILL.md")
		info, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return "", fmt.Errorf("invalid skill file %s", p)
		}
		return filepath.Abs(p)
	}
	return "", fmt.Errorf("missing /%s skill; run hyla goal install", name)
}

type goalCheckpoint struct {
	runner, skill, file string
}

func goalCheckpoints(root string) ([]goalCheckpoint, error) {
	var found []goalCheckpoint
	for _, c := range []goalCheckpoint{{"loop", "loop-it", ".loop-state.json"}, {"graph", "graph", ".graph_state"}} {
		info, err := os.Stat(filepath.Join(root, c.file))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("expected checkpoint file %s", c.file)
		}
		found = append(found, c)
	}
	return found, nil
}

func goalSession(root, mode string, f *flags) ([]string, error) {
	agent, ok := f.vals["agent"]
	if !ok {
		agent = "codex"
	}
	if agent != "claude" && agent != "codex" {
		return nil, usageErr("--agent must be claude or codex")
	}
	goal := strings.TrimSpace(strings.Join(append(f.pos, f.rest...), " "))
	if (mode == "plan" || mode == "execute") && goal == "" {
		return nil, usageErr("hyla goal %s requires a goal", mode)
	}
	runner, explicit := f.vals["runner"]
	if explicit && (mode != "resume" || runner != "graph" && runner != "loop") {
		return nil, usageErr("use --runner loop|graph only with resume")
	}
	name, route := "goal", "/goal --"+mode
	if mode == "setup" {
		name, route = "goal-workflow-setup", "/goal-workflow-setup"
	}
	skill, err := goalSkill(root, agent, name)
	if err != nil {
		return nil, err
	}
	prompt := fmt.Sprintf("Read %q and follow %s in this repository. Read the selected downstream SKILL.md before using it. If a required skill is missing, name it and stop.", skill, route)
	switch mode {
	case "setup":
		prompt += " Preview the contract and wait for confirmation before writing."
	case "plan":
		prompt += " Plan only. Keep drafts in chat. Do not change files."
	case "resume":
		found, err := goalCheckpoints(root)
		if err != nil {
			return nil, err
		}
		if len(found) > 1 && !explicit {
			return nil, usageErr("both checkpoints exist; choose --runner loop or --runner graph")
		}
		var chosen goalCheckpoint
		for _, c := range found {
			if !explicit || c.runner == runner {
				chosen = c
			}
		}
		if chosen.file == "" {
			return nil, errors.New("no matching checkpoint to resume")
		}
		file, err := goalSkill(root, agent, chosen.skill)
		if err != nil {
			return nil, err
		}
		prompt += fmt.Sprintf(" The user selected /%s (%q). Validate and reconcile %s before resuming that run only.", chosen.skill, file, chosen.file)
	}
	prompt += " Preserve approval and review gates. No implicit permission to publish issues, push, open PRs, merge, close issues, release or deploy."
	if goal != "" {
		prompt += "\nUser goal:\n" + goal
	}
	return []string{"new", "--dir", root, "--name", "goal-" + mode, "--", agent, prompt}, nil
}
