package agenthooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hyla/internal/client"
	"hyla/internal/proto"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// HookCmd is what an agent runs as its session starts (the hook `hyla
// skill setup` installs): it tells the agent that it runs in Hyla, in
// which session and pane, and tells hylad the agent's own session, to
// resume after a restart. It never fails the agent: outside Hyla, or on
// any trouble, it says nothing.
func HookCmd(args []string) error {
	agent := ""
	if len(args) > 0 {
		agent = args[0]
	}
	if agent == "context" && len(args) >= 3 {
		return contextCmd(args[1], args[2], len(args) > 3 && args[3] == "wait")
	}
	if agent == "plugin" && len(args) >= 4 {
		return nil // `hyla` dispatches plugin hooks: agenthooks cannot import cli
	}
	pane := os.Getenv("HYLA_PANE")
	var in struct {
		Event      string          `json:"hook_event_name"`
		EventType  string          `json:"event_type"` // Pigo names the event this way
		AgentID    string          `json:"agent_id"`   // set for Claude Code's subagents
		AgentType  string          `json:"agent_type"` // a subagent's kind, as Explore
		Prompt     string          `json:"agent_prompt"`
		TrPath     string          `json:"agent_transcript_path"` // a subagent's own record
		Session    string          `json:"session_id"`            // the agent's own
		Cwd        string          `json:"cwd"`
		ProjectDir string          `json:"project_dir"` // Pigo's name for the working directory
		Source     string          `json:"source"`      // "startup", "resume", "clear", "compact"
		ToolName   string          `json:"tool_name"`
		ToolInput  json.RawMessage `json:"tool_input"`
	}
	json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&in)
	if in.Event == "" {
		in.Event = in.EventType
	}
	if in.Cwd == "" {
		in.Cwd = in.ProjectDir
	}
	if in.Event == "PreToolUse" {
		return preToolUseHook(agent, pane, in.Cwd, in.ToolName, in.ToolInput)
	}
	if in.Event == "UserPromptSubmit" {
		return userPromptSubmitHook(pane, os.Getenv("HYLA_SESSION"))
	}
	// A subagent's start and its end: the agents the pane's agent gave its
	// work to, which the Subagents view lists.
	if in.Event == "SubagentStart" || in.Event == "SubagentStop" {
		return subagentHook(agent, in.Event, in.AgentID, in.AgentType, in.Prompt, in.TrPath, in.Session, in.Cwd)
	}
	if !shouldRunSessionStart(agent, pane, in.Event, in.AgentID, in.Session) {
		return nil
	}
	if t := os.Getenv("CODEX_THREAD_ID"); t != "" && in.Session != "" && t != in.Session {
		return nil // a Codex run by another agent in this pane, not the pane's
	}
	sid, away := os.Getenv("HYLA_SESSION"), false
	c, err := client.Connect(true)
	if err != nil {
		if pane == "" {
			return nil
		}
		c = nil
	} else {
		defer c.Close()
		if in.Session != "" {
			// hylad tells the pane: the environment may be that of
			// another, as when Codex's app server, which panes share,
			// runs the hook.
			var r proto.AgentSessionResult
			if c.Call("pane.agentSession", proto.AgentSessionParams{PID: os.Getpid(), Agent: agent, Session: in.Session, Dir: in.Cwd}, &r) != nil {
				return nil
			}
			pane, sid, away = r.Pane, r.Session, r.Away
		}
		if in.Source != "resume" && in.Source != "compact" {
			forgetAgentName(c, pane, sid)
		}
	}
	out, err := sessionStartOutput(agent, hookContext(c, pane, sid, away))
	if err != nil {
		return nil
	}
	_, err = os.Stdout.Write(append(out, '\n'))
	return err
}

// shouldRunSessionStart reports whether HookCmd should handle a SessionStart
// event. Codex's shared app-server --managed-daemon may run hooks without
// HYLA_PANE when started outside Hyla, so Codex events carrying a session_id
// still ask hylad to match them to a pane.
func shouldRunSessionStart(agent, pane, event, agentID, session string) bool {
	if event != "SessionStart" || agentID != "" {
		return false
	}
	if pane == "" && (agent != "codex" || session == "") {
		return false
	}
	return true
}

// sessionStartOutput is the SessionStart hook's JSON, in the shape the
// agent reads: Claude Code's hookSpecificOutput, or Pigo's top-level
// additionalContext.
func sessionStartOutput(agent, context string) ([]byte, error) {
	if agent == "pigo" {
		return json.Marshal(map[string]string{"additionalContext": context})
	}
	return json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":     "SessionStart",
		"additionalContext": context,
	}})
}

func preToolUseHook(agent, pane, cwd, toolName string, raw json.RawMessage) error {
	if agent == "pigo" && toolName != "write" && toolName != "edit" {
		return nil
	}
	targetPath := ExtractHookWritePath(toolName, raw)
	if targetPath == "" {
		return nil
	}
	c, err := client.Connect(true)
	if err != nil {
		return nil
	}
	defer c.Close()

	var res proto.PathClaimCheckResult
	if c.Call("claim.check", proto.PathClaimCheckParams{
		Pane: pane,
		Repo: cwd,
		Path: targetPath,
		Tool: toolName,
	}, &res) != nil {
		return nil
	}
	payload, ok := preToolUseDecisionFor(agent, res)
	if !ok {
		return nil
	}
	_, _ = os.Stdout.Write(append(payload, '\n'))
	return nil
}

// preToolUseDecisionFor is a tool-use decision in the shape the agent reads.
func preToolUseDecisionFor(agent string, res proto.PathClaimCheckResult) ([]byte, bool) {
	if agent == "pigo" {
		return pigoPreToolUseDecision(res)
	}
	return preToolUseDecision(res)
}

// pigoPreToolUseDecision is a PreToolUse decision in Pigo's hook output
// shape: a block with a reason, or additional context.
func pigoPreToolUseDecision(res proto.PathClaimCheckResult) ([]byte, bool) {
	if len(res.Conflicts) == 0 {
		return nil, false
	}
	msg := res.Message
	if msg == "" {
		msg = "path claimed by another active Hyla pane"
	}
	var out map[string]string
	if !res.Allowed {
		out = map[string]string{"decision": "block", "reason": "Hyla Path Claim conflict: " + msg}
	} else {
		out = map[string]string{"additionalContext": "Hyla Path Claim warning: " + msg}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, false
	}
	return b, true
}

func preToolUseDecision(res proto.PathClaimCheckResult) ([]byte, bool) {
	if len(res.Conflicts) == 0 {
		return nil, false
	}
	msg := res.Message
	if msg == "" {
		msg = "path claimed by another active Hyla pane"
	}
	hookOut := map[string]string{
		"hookEventName": "PreToolUse",
	}
	if !res.Allowed {
		hookOut["permissionDecision"] = "deny"
		hookOut["permissionDecisionReason"] = "Hyla Path Claim conflict: " + msg
	} else {
		hookOut["additionalContext"] = "Hyla Path Claim warning: " + msg
	}
	b, err := json.Marshal(map[string]any{"hookSpecificOutput": hookOut})
	if err != nil {
		return nil, false
	}
	return b, true
}

// subagentHook tells hylad of a subagent of the pane's agent: that it
// began, with what it was asked and where it keeps its own record, or that
// it ended. It never fails the agent: outside Hyla, or on any trouble, it
// says nothing.
func subagentHook(agent, event, id, kind, task, path, session, dir string) error {
	if agent != "claude" || id == "" {
		return nil
	}
	pane := os.Getenv("HYLA_PANE")
	c, err := client.Connect(true)
	if err != nil {
		return nil
	}
	defer c.Close()
	if pane == "" && session != "" {
		// The pane that runs the agent's session, as the hook at start
		// finds it.
		var r proto.AgentSessionResult
		if c.Call("pane.agentSession", proto.AgentSessionParams{PID: os.Getpid(), Agent: agent, Session: session, Dir: dir}, &r) != nil {
			return nil
		}
		pane = r.Pane
	}
	if pane == "" {
		return nil
	}
	op := "start"
	if event == "SubagentStop" {
		op = "stop"
	}
	c.Call("pane.subagent", proto.SubagentParams{
		ID: id, Pane: pane, Agent: agent, Session: session, PID: os.Getpid(), Dir: dir,
		Op: op, Type: kind, Task: OneLine(task, 120), Path: path,
	}, nil)
	return nil
}

// oneLine is text's first line, cut to n characters.

// forgetAgentName drops the name an agent gave session sid, as a new
// conversation starts in its first pane, the one the name came from: the
// session shows the pane's title again.
func forgetAgentName(c *client.Client, pane, sid string) {
	var st proto.State
	if c.Call("state", nil, &st) != nil {
		return
	}
	for _, s := range st.Sessions {
		if s.ID == sid && s.AgentNamed && len(s.Panes) > 0 && s.Panes[0].ID == pane {
			c.Call("rename", proto.RenameParams{ID: sid}, nil)
		}
	}
}

// contextCmd prints what to tell the agent of an agent's session, for an
// agent whose commands run away from its pane, as OpenCode's do in its
// service: nothing when no pane runs that session. wait gives a pane that
// runs the agent a moment to tell its session.
func contextCmd(agent, session string, wait bool) error {
	c, err := client.Connect(true)
	if err != nil {
		return nil
	}
	defer c.Close()
	for deadline := time.Now().Add(1500 * time.Millisecond); ; time.Sleep(150 * time.Millisecond) {
		var st proto.State
		if c.Call("state", nil, &st) != nil {
			return nil
		}
		pending := false
		for _, s := range st.Sessions {
			for _, p := range s.Panes {
				if a := p.AgentSession; a != nil && a.Agent == agent && a.ID == session {
					fmt.Println(hookContext(c, p.ID, s.ID, true))
					return nil
				}
				pending = pending || p.Agent == agent && (p.AgentSession == nil || p.AgentSession.ID != session)
			}
		}
		if !wait || !pending || time.Now().After(deadline) {
			return nil
		}
	}
}

// hookContext is what the hook tells an agent in pane, of session sid;
// c is hylad, nil when it is unreachable. away tells an agent whose
// commands don't run in its pane, and don't have its variables.
func hookContext(c *client.Client, pane, sid string, away bool) string {
	var b strings.Builder
	if away {
		fmt.Fprintf(&b, "You are running in Hyla, a terminal for coding agents: session %s, pane %s. "+
			"The `hyla` command (see the hyla skill) runs things beside you, such as a dev server, tests or another agent. "+
			"Your commands don't run in your pane and don't have its $HYLA_SESSION and $HYLA_PANE: give hyla your pane as the target, "+
			"as in `hyla split %s --down -- npm run dev`.", sid, pane, pane)
	} else {
		fmt.Fprintf(&b, "You are running in Hyla, a terminal for coding agents: session %s, pane %s ($HYLA_SESSION and $HYLA_PANE). "+
			"The `hyla` command (see the hyla skill) runs things beside you, such as a dev server, tests or another agent, "+
			"and tells the user what you are doing.", sid, pane)
	}
	if c == nil {
		return b.String()
	}
	var st proto.State
	if c.Call("state", nil, &st) != nil {
		return b.String()
	}
	for _, s := range st.Sessions {
		if s.ID != sid || len(s.Panes) == 0 {
			continue
		}
		switch {
		case s.AgentNamed:
			fmt.Fprintf(&b, " This conversation named the session %q: leave its name alone.", s.Name)
		case s.Name != "":
			fmt.Fprintf(&b, " The user knows this session as %q: leave its name alone.", s.Name)
		}
	}
	if sid != "" {
		var delta proto.ContextDeltaResult
		if c.Call("context.delta", proto.ContextDeltaParams{Session: sid, Pane: pane}, &delta) == nil {
			if ctxBlock := FormatContextDelta(delta); ctxBlock != "" {
				b.WriteByte('\n')
				b.WriteString(ctxBlock)
			}
		}
		var swarm proto.SwarmBoardResult
		if c.Call("swarm.board", proto.SwarmBoardParams{Session: sid, Pane: pane, UnreadOnly: true}, &swarm) == nil {
			if swBlock := FormatSwarmContext(swarm, true); swBlock != "" {
				b.WriteByte('\n')
				b.WriteString(swBlock)
			}
		}
	}
	return b.String()
}

func userPromptSubmitHook(pane, sid string) error {
	if pane == "" && sid == "" {
		return nil
	}
	c, err := client.Connect(true)
	if err != nil {
		return nil
	}
	defer c.Close()

	var delta proto.ContextDeltaResult
	if sid != "" {
		_ = c.Call("context.delta", proto.ContextDeltaParams{Session: sid, Pane: pane}, &delta)
	}
	var swarm proto.SwarmBoardResult
	_ = c.Call("swarm.board", proto.SwarmBoardParams{Session: sid, Pane: pane, UnreadOnly: true}, &swarm)
	out, ok := userPromptSubmitCombinedOutput(delta, swarm)
	if !ok {
		return nil
	}
	_, err = os.Stdout.Write(append(out, '\n'))
	return err
}

func userPromptSubmitOutput(delta proto.ContextDeltaResult) ([]byte, bool) {
	return userPromptSubmitCombinedOutput(delta, proto.SwarmBoardResult{})
}

func userPromptSubmitCombinedOutput(delta proto.ContextDeltaResult, swarm proto.SwarmBoardResult) ([]byte, bool) {
	var parts []string
	if block := FormatContextDelta(delta); block != "" {
		parts = append(parts, block)
	}
	if block := FormatSwarmDelta(swarm); block != "" {
		parts = append(parts, block)
	}
	if len(parts) == 0 {
		return nil, false
	}
	b, err := json.Marshal(map[string]any{
		"hookSpecificOutput": map[string]string{
			"hookEventName":     "UserPromptSubmit",
			"additionalContext": strings.Join(parts, "\n"),
		},
	})
	if err != nil {
		return nil, false
	}
	return b, true
}

// object is a JSON object that keeps its keys' order, so that editing a
// settings file leaves the rest of it as it was.
type object []member

type member struct {
	Key string
	Val json.RawMessage
}

func parseObject(b []byte) (object, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return object{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	var o object
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		o = o.set(t.(string), v)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("more than one JSON value")
	}
	return o, nil
}

func (o *object) UnmarshalJSON(b []byte) error {
	p, err := parseObject(b)
	*o = p
	return err
}

func (o object) get(key string) json.RawMessage {
	for _, m := range o {
		if m.Key == key {
			return m.Val
		}
	}
	return nil
}

func (o object) set(key string, v json.RawMessage) object {
	for i, m := range o {
		if m.Key == key {
			o[i].Val = v
			return o
		}
	}
	return append(o, member{key, v})
}

func (o object) del(key string) object {
	return slices.DeleteFunc(o, func(m member) bool { return m.Key == key })
}

func (o object) marshal() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(marshal(m.Key))
		b.WriteByte(':')
		b.Write(m.Val)
	}
	b.WriteByte('}')
	return b.Bytes()
}

func (o object) MarshalJSON() ([]byte, error) { return o.marshal(), nil }

func marshal(v any) json.RawMessage {
	var b bytes.Buffer
	_ = json.NewEncoder(&b).Encode(v)
	return bytes.TrimSpace(b.Bytes())
}

// writeFileAtomic replaces a file whole, keeping its mode.
func writeFileAtomic(path string, b []byte) error {
	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func FormatContextDelta(delta proto.ContextDeltaResult) string {
	if len(delta.Entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<hyla-session-context>\n")
	b.WriteString("Shared updates from sibling panes in this Hyla session:\n")
	for _, e := range delta.Entries {
		author := e.AuthorAgent
		if author == "" {
			author = e.AuthorPane
		}
		if author != "" {
			fmt.Fprintf(&b, "- [%s | %s] %s", e.Key, author, e.Content)
		} else {
			fmt.Fprintf(&b, "- [%s] %s", e.Key, e.Content)
		}
		if len(e.Files) > 0 {
			fmt.Fprintf(&b, " (files: %s)", strings.Join(e.Files, ", "))
		}
		b.WriteByte('\n')
	}
	b.WriteString("</hyla-session-context>")
	return b.String()
}

// FormatSwarmDelta formats unread swarm board updates for incremental injection.
func FormatSwarmDelta(res proto.SwarmBoardResult) string {
	if res.SwarmID == "" || len(res.Messages) == 0 {
		return ""
	}
	return FormatSwarmContext(res, false)
}

// FormatSwarmContext formats swarm membership and unread board posts.
func FormatSwarmContext(res proto.SwarmBoardResult, includeRoster bool) string {
	if res.SwarmID == "" {
		return ""
	}
	if !includeRoster && len(res.Messages) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<hyla-swarm id=%q", res.SwarmID)
	if res.Title != "" {
		fmt.Fprintf(&b, " title=%q", res.Title)
	}
	if res.Member != "" {
		fmt.Fprintf(&b, " member=%q", res.Member)
	}
	b.WriteString(">\n")
	if includeRoster && len(res.Members) > 0 {
		b.WriteString("Swarm roster:\n")
		for _, m := range res.Members {
			if m.State == "killed" {
				continue
			}
			fmt.Fprintf(&b, "- @%s (%s, %s, %s)\n", m.Name, cmpSwarmOr(m.Role, "member"), cmpSwarmOr(m.Agent, "agent"), m.State)
		}
	}
	if len(res.Messages) > 0 {
		b.WriteString("Unread swarm board messages:\n")
		for _, msg := range res.Messages {
			ch := ""
			if msg.Channel != "" {
				ch = " [#" + msg.Channel + "]"
			}
			fmt.Fprintf(&b, "- #%d%s @%s: %s\n", msg.Seq, ch, msg.From, msg.Body)
		}
	}
	b.WriteString("</hyla-swarm>")
	return b.String()
}

func cmpSwarmOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
