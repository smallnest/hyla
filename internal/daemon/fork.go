package daemon

import (
	agentreg "hyla/internal/agents"

	"hyla/internal/paths"
	"hyla/internal/timeline"

	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hyla/internal/proto"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var errOpenCodeLegacyCLI = errors.New("opencode cli lacks api subcommand")

// forkCommand returns the direct CLI argv that forks a's session in a new
// terminal pane, or nil when the agent is unsupported, the ID is invalid,
// or the agent requires a pre-fork step (opencode v2).
func forkCommand(a *proto.AgentSession) []string {
	if a == nil || !agentreg.ValidSessionID(a.ID) {
		return nil
	}
	switch a.Agent {
	case "claude":
		return []string{"claude", "--resume", a.ID, "--fork-session"}
	case "codex":
		return []string{"codex", "fork", a.ID}
	case "pi":
		return []string{"pi", "--fork", a.ID}
	case "pigo":
		return []string{"pigo", "--resume", a.ID, "--fork-session"}
	case "agy", "antigravity", "gemini", "qwen":
		return []string{"agy", "--resume", a.ID}
	}
	if meta, ok := agentreg.Provider(a.Agent); ok && len(meta.ForkArgv) > 0 {
		return fillArgv(meta.ForkArgv, a.ID)
	}
	return nil
}

// fillArgv replaces {session_id} and {id} in argv with id, or appends id when
// no token holds the place.
func fillArgv(argv []string, id string) []string {
	out := make([]string, 0, len(argv)+1)
	replaced := false
	for _, tok := range argv {
		if strings.Contains(tok, "{session_id}") || strings.Contains(tok, "{id}") {
			replaced = true
			tok = strings.ReplaceAll(tok, "{session_id}", id)
			tok = strings.ReplaceAll(tok, "{id}", id)
		}
		out = append(out, tok)
	}
	if !replaced {
		out = append(out, id)
	}
	return out
}

// agyConversationFromPath extracts an Antigravity CLI conversation ID from an
// open file path, returning its ID and priority (2 for presence lock, 1 for
// conversation SQLite DB).
func agyConversationFromPath(path string) (string, int) {
	p := filepath.ToSlash(path)
	if !strings.Contains(p, "/antigravity-cli/") {
		return "", 0
	}
	dir := filepath.Base(filepath.Dir(p))
	if dir == "presence" && strings.HasSuffix(p, ".lock") {
		id := strings.TrimSuffix(filepath.Base(p), ".lock")
		if agentreg.ValidSessionID(id) {
			return id, 2
		}
	}
	if dir == "conversations" && strings.HasSuffix(p, ".db") {
		id := strings.TrimSuffix(filepath.Base(p), ".db")
		if agentreg.ValidSessionID(id) {
			return id, 1
		}
	}
	return "", 0
}

func agyPromptReady(screen string) bool {
	if strings.Contains(screen, "Signing in...") || strings.Contains(screen, "Do you trust the contents") {
		return false
	}
	lines := strings.Split(screen, "\n")
	for i, line := range lines {
		if !strings.Contains(line, "────────") {
			continue
		}
		for j := i + 1; j < len(lines) && j <= i+3; j++ {
			if strings.TrimSpace(lines[j]) != ">" {
				continue
			}
			for k := j + 1; k < len(lines) && k <= j+3; k++ {
				if strings.Contains(lines[k], "────────") {
					return true
				}
			}
		}
	}
	return false
}

// agyFork tells an agent that forks by agy's /fork: agy itself, and the
// agents that run as agy, as gemini and qwen do.
func agyFork(agent string) bool {
	switch agent {
	case "agy", "antigravity", "gemini", "qwen":
		return true
	}
	return false
}

// startAgyFork sends `/fork` to a newly resumed Antigravity CLI pane once its
// prompt box is ready. Overridden in tests.
var startAgyFork = triggerAgyFork

func triggerAgyFork(pn *pane) {
	if pn == nil {
		return
	}
	go func() {
		deadline := time.Now().Add(20 * time.Second)
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for time.Now().Before(deadline) {
			<-ticker.C
			pn.mu.Lock()
			if pn.closed || pn.info.Status == proto.Exited {
				pn.mu.Unlock()
				return
			}
			agent := pn.info.Agent
			screen := pn.screen()
			proc := pn.proc
			pn.mu.Unlock()
			if proc == nil || !agyFork(agent) || !agyPromptReady(screen) {
				continue
			}
			time.Sleep(300 * time.Millisecond)
			pn.mu.Lock()
			if pn.closed || pn.info.Status == proto.Exited || pn.proc == nil {
				pn.mu.Unlock()
				return
			}
			proc = pn.proc
			pn.mu.Unlock()
			_, _ = proc.Write([]byte("/fork"))
			time.Sleep(150 * time.Millisecond)
			_, _ = proc.Write([]byte("\r"))
			return
		}
	}()
}

// runOpenCodeFork forks an OpenCode session via its background server API
// and returns the new child session ID. Overridden in tests.
var runOpenCodeFork = defaultOpenCodeFork

func findOpenCodeExe() (string, error) {
	if exe, err := exec.LookPath("opencode"); err == nil {
		return exe, nil
	}
	candidate := filepath.Join(paths.Home(), ".opencode", "bin", "opencode")
	if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
		return candidate, nil
	}
	return "", errors.New("opencode executable not found")
}

func isOpenCodeLegacyOutput(combined string) bool {
	lower := strings.ToLower(combined)
	if strings.Contains(lower, "unknown command") || strings.Contains(lower, "unknown subcommand") || strings.Contains(lower, "unexpected argument") {
		return true
	}
	// OpenCode 1.x uses yargs, which prints top-level help and exits 1 when
	// given an unknown subcommand like "api", without an "unknown command" line.
	return strings.Contains(lower, "commands:") &&
		strings.Contains(lower, "options:") &&
		strings.Contains(lower, "--fork") &&
		!strings.Contains(lower, "opencode api")
}

func defaultOpenCodeFork(ctx context.Context, id, dir string) (string, error) {
	exe, err := findOpenCodeExe()
	if err != nil {
		return "", err
	}
	// OpenCode v2 requires a JSON object body (empty object forks full history).
	cmd := exec.CommandContext(ctx, exe, "api", "session.fork", "--param", "sessionID="+id, "--data", "{}")
	if dir != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		combined := strings.TrimSpace(stderr.String() + "\n" + stdout.String())
		if isOpenCodeLegacyOutput(combined) {
			return "", errOpenCodeLegacyCLI
		}
		if msg := extractJSONErrorMessage(stdout.Bytes(), stderr.Bytes()); msg != "" {
			return "", fmt.Errorf("opencode fork failed: %s", msg)
		}
		if combined != "" {
			return "", fmt.Errorf("opencode fork failed: %s", combined)
		}
		return "", fmt.Errorf("opencode fork failed: %w", err)
	}
	var payload struct {
		ID   string `json:"id"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &payload); err != nil {
		return "", fmt.Errorf("opencode fork returned invalid JSON: %w", err)
	}
	newID := payload.Data.ID
	if newID == "" {
		newID = payload.ID
	}
	if !agentreg.ValidSessionID(newID) {
		return "", fmt.Errorf("opencode fork returned invalid session id %q", newID)
	}
	return newID, nil
}

func extractJSONErrorMessage(sources ...[]byte) string {
	for _, src := range sources {
		trimmed := bytes.TrimSpace(src)
		if len(trimmed) == 0 {
			continue
		}
		var obj struct {
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		if json.Unmarshal(trimmed, &obj) == nil {
			if obj.Message != "" {
				return obj.Message
			}
			if obj.Error != "" {
				return obj.Error
			}
		}
	}
	return ""
}

// resolveForkCommand resolves the command argv that opens a forked copy of
// the agent session in a new pane.
func resolveForkCommand(ctx context.Context, a *proto.AgentSession, dir string) ([]string, error) {
	// agy's conversations are the IDs Hyla reads from its files, not
	// ones a hook reported: they need no check.
	ident := a != nil && (a.Agent == "agy" || a.Agent == "antigravity" ||
		agentreg.ValidSessionID(a.ID))
	if a == nil || !ident || !agentreg.CanFork(a.Agent) {
		return nil, errors.New("agent session is not forkable")
	}
	if a.Agent == "opencode" {
		newID, err := runOpenCodeFork(ctx, a.ID, dir)
		if errors.Is(err, errOpenCodeLegacyCLI) {
			return []string{"opencode", "--session", a.ID, "--fork"}, nil
		}
		if err != nil {
			return nil, err
		}
		return []string{"opencode", "--session", newID}, nil
	}
	cmd := forkCommand(a)
	if len(cmd) == 0 {
		return nil, fmt.Errorf("agent %s does not support session fork", a.Agent)
	}
	return cmd, nil
}

// codexLatestSession finds the latest Codex rollout ID for a directory when
// a Codex pane has no hook-reported AgentSession. Overridden in tests.
var codexLatestSession = timeline.CodexLatestSessionID

// openCodeLatestSession finds the latest OpenCode session ID for a directory
// when an OpenCode pane has no hook-reported AgentSession. Overridden in tests.
var openCodeLatestSession = timeline.OpenCodeLatestSessionID

// piLatestSession finds the latest Pi session ID for a directory when a Pi
// pane has no hook-reported AgentSession. Overridden in tests.
var piLatestSession = timeline.PiLatestSessionID

// forkPane forks the pane's active agent session into a new split pane.
func (d *Daemon) forkPane(p proto.ForkParams) (proto.Session, error) {
	d.mu.Lock()
	at := d.findPaneLocked(p.Pane)
	if at == nil {
		if s := d.findSessionLocked(p.Pane); s != nil {
			at = focusedLocked(s)
		}
	}
	if at == nil {
		d.mu.Unlock()
		return proto.Session{}, fmt.Errorf("no session or pane %q", p.Pane)
	}
	at.mu.Lock()
	atID := at.info.ID
	workDir := at.info.WorkDir()
	agent := at.info.Agent
	canFork := at.info.CanForkSession()
	var as proto.AgentSession
	hasSession := at.info.AgentSession != nil
	if hasSession {
		as = *at.info.AgentSession
	}
	at.mu.Unlock()
	d.mu.Unlock()

	if !canFork {
		return proto.Session{}, fmt.Errorf("pane %s has no forkable agent session", atID)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var cmd []string
	var err error
	if hasSession {
		cmd, err = resolveForkCommand(ctx, &as, workDir)
		if err != nil {
			return proto.Session{}, err
		}
	} else {
		switch agent {
		case "codex":
			if id := codexLatestSession(workDir); agentreg.ValidSessionID(id) {
				cmd = []string{"codex", "fork", id}
			} else {
				cmd = []string{"codex", "fork", "--last"}
			}
		case "claude":
			cmd = []string{"claude", "--continue", "--fork-session"}
		case "pigo":
			cmd = []string{"pigo", "--continue", "--fork-session"}
		case "opencode":
			id := openCodeLatestSession(workDir)
			if !agentreg.ValidSessionID(id) {
				return proto.Session{}, fmt.Errorf("pane %s has no forkable agent session", atID)
			}
			cmd, err = resolveForkCommand(ctx, &proto.AgentSession{Agent: "opencode", ID: id}, workDir)
			if err != nil {
				return proto.Session{}, err
			}
		case "pi":
			id := piLatestSession(workDir)
			if !agentreg.ValidSessionID(id) {
				return proto.Session{}, fmt.Errorf("pane %s has no forkable agent session", atID)
			}
			cmd = []string{"pi", "--fork", id}
		case "agy", "antigravity":
			cmd = []string{"agy", "--continue"}
		default:
			return proto.Session{}, fmt.Errorf("pane %s has no forkable agent session", atID)
		}
	}

	direction := p.Direction
	if direction == "" {
		direction = "right"
	}
	ns, err := d.split(proto.CreateParams{
		Split:     atID,
		Direction: direction,
		Dir:       workDir,
		Command:   cmd,
		Cols:      p.Cols,
		Rows:      p.Rows,
	})
	if err != nil {
		return ns, err
	}
	// agy branches a resumed session by its /fork, whatever runs as agy,
	// such as gemini and qwen.
	forkAgent := agent
	if hasSession {
		forkAgent = as.Agent
	}
	if agyFork(forkAgent) {
		if forked := d.findPane(ns.Focus); forked != nil {
			startAgyFork(forked)
		}
	}
	return ns, nil
}
