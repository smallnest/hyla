package cli

import (
	"encoding/json"
	"os"
	"strings"

	"hyla/internal/agenthooks"
	"hyla/internal/client"
	"hyla/internal/proto"
)

// hookCmd is what an agent runs as its session starts.
func hookCmd(args []string) error { return agenthooks.HookCmd(args) }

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
	if c.Call("context.delta", proto.ContextDeltaParams{Session: sid, Pane: pane}, &delta) != nil {
		return nil
	}
	payload, ok := userPromptSubmitOutput(delta)
	if !ok {
		return nil
	}
	_, _ = os.Stdout.Write(append(payload, '\n'))
	return nil
}

func userPromptSubmitOutput(delta proto.ContextDeltaResult) ([]byte, bool) {
	block := formatContextDelta(delta)
	if block == "" {
		return nil, false
	}
	b, err := json.Marshal(map[string]any{
		"hookSpecificOutput": map[string]string{
			"hookEventName":     "UserPromptSubmit",
			"additionalContext": block,
		},
	})
	if err != nil {
		return nil, false
	}
	return b, true
}

func extractHookWritePath(toolName string, raw json.RawMessage) string {
	low := strings.ToLower(strings.TrimSpace(toolName))
	switch low {
	case "read", "read_file", "glob", "grep", "ls", "list_dir", "view", "view_file", "search":
		return ""
	}
	if len(raw) == 0 {
		return ""
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return ""
	}
	isWriteTool := false
	switch low {
	case "write", "edit", "multiedit", "notebookedit", "write_file", "edit_file", "replace_file_content", "multi_replace_file_content", "apply_patch", "patch":
		isWriteTool = true
	}
	for _, k := range []string{"file_path", "target_file", "notebook_path", "path", "filename"} {
		if v, ok := fields[k].(string); ok && strings.TrimSpace(v) != "" {
			if isWriteTool || low == "" || k != "filename" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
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

// oneLine is text's first line, cut to n characters.
func oneLine(text string, n int) string {
	text = strings.TrimSpace(text)
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		text = text[:i]
	}
	r := []rune(text)
	if len(r) <= n {
		return text
	}
	return strings.TrimSpace(string(r[:n])) + "…"
}
