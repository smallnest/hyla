package timeline

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PigoRead is how much of a pigo session file a timeline read parses: the
// end of it, which is the part the user looks at.
const PigoRead = ClaudeRead

// pigoHome is pigo's directory, as its PIGO_HOME names it.
func pigoHome() string {
	if d := os.Getenv("PIGO_HOME"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".pigo")
}

// pigoSessionsDir is where pigo stores its sessions: sessions/<id>.jsonl.
func pigoSessionsDir() string { return filepath.Join(pigoHome(), "sessions") }

// pigoSessionPath is the file of a pigo session, or "" for a bad ID.
func pigoSessionPath(id string) string {
	if !sessionIDRe.MatchString(id) {
		return ""
	}
	return filepath.Join(pigoSessionsDir(), id+".jsonl")
}

// pigoHeader is the first line of a pigo session file.
type pigoHeader struct {
	Version    int       `json:"version"`
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	Model      string    `json:"model"`
	Provider   string    `json:"provider"`
	Name       string    `json:"name"`
	Cwd        string    `json:"cwd"`
	ActiveLeaf *string   `json:"activeLeaf"`
}

// pigoMessage is one message of a pigo session, wrapped or bare (v1/v2).
type pigoMessage struct {
	Role         string          `json:"role"`
	Content      json.RawMessage `json:"content"`
	ToolCallID   string          `json:"toolCallId"`
	ToolName     string          `json:"toolName"`
	IsError      bool            `json:"isError"`
	Timestamp    int64           `json:"timestamp"`
	Model        string          `json:"model"`
	Summary      string          `json:"summary"`
	StopReason   string          `json:"stopReason"`
	ErrorMessage string          `json:"errorMessage"`
}

// pigoBlock is one content block of a pigo message.
type pigoBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// pigoLine is a parsed entry line: its tree metadata and its message.
type pigoLine struct {
	ID        string
	ParentID  string
	Timestamp string
	Message   json.RawMessage
	// v1/v2 lines are bare messages.
	bare bool
}

// Pigo reads a pigo session as a timeline: each prompt begins a turn,
// which the model's reasoning, words and tool calls fill; a tool result
// ends its call; a task call is a subagent. Only the branch ending at the
// session's active leaf is read, as pigo resumes it. now is the time a
// step still running has reached.
func Pigo(data []byte, start, now time.Time) []Step {
	header, lines := parsePigoLines(data)
	lines = pigoActiveBranch(header, lines)
	var turns []Step
	cur := -1
	type toolRef struct{ turn, child int }
	tools := map[string]toolRef{}
	var last int64 = start.UnixMilli() - 1
	nowMs := now.UnixMilli()
	at := func(l pigoLine, m pigoMessage) int64 {
		if t, ok := parseTime(l.Timestamp); ok {
			last = t
			return t
		}
		if m.Timestamp > 0 {
			last = m.Timestamp
			return m.Timestamp
		}
		last++
		return last
	}
	begin := func(title string, t int64) {
		turns = append(turns, Step{Kind: Turn, Title: title, Start: t, State: Running})
	}
	for _, l := range lines {
		var m pigoMessage
		if json.Unmarshal(l.Message, &m) != nil {
			continue
		}
		switch m.Role {
		case "user":
			text := strings.TrimSpace(claudeMessageText(m.Content))
			if text == "" {
				continue
			}
			t := at(l, m)
			if n := len(turns); n > 0 && turns[n-1].End == 0 {
				closeTurn(&turns[n-1], t)
			}
			begin(line(text, 120), t)
			turns[len(turns)-1].Full = text
			cur, tools = len(turns)-1, map[string]toolRef{}
		case "assistant":
			t := at(l, m)
			for _, part := range pigoParts(m.Content) {
				switch part.Type {
				case "thinking":
					if strings.TrimSpace(part.Thinking) == "" {
						continue
					}
					addStep(turns, cur, Step{Kind: Think, Title: line(part.Thinking, 80), Full: part.Thinking, Start: t, State: Running})
				case "text":
					if strings.TrimSpace(part.Text) == "" {
						continue
					}
					addStep(turns, cur, Step{Kind: Text, Title: line(part.Text, 80), Full: part.Text, Start: t, State: Running})
				case "toolCall":
					if part.Name == "" {
						continue
					}
					st := Step{Kind: Tool, Title: part.Name, Detail: short(part.Arguments, 200), Full: string(part.Arguments), Start: t, State: Running}
					st = pigoSubagentDetail(st, part.Name, part.Arguments)
					addStep(turns, cur, st)
					if part.ID != "" && cur >= 0 && cur < len(turns) {
						if k := len(turns[cur].Children); k > 0 {
							tools[part.ID] = toolRef{cur, k - 1}
						}
					}
				}
			}
		case "toolResult":
			t := at(l, m)
			if ref, ok := tools[m.ToolCallID]; ok && ref.turn >= 0 && ref.turn < len(turns) && ref.child >= 0 && ref.child < len(turns[ref.turn].Children) {
				st := &turns[ref.turn].Children[ref.child]
				st.End = t
				if m.IsError {
					st.State = Failed
				} else {
					st.State = Done
				}
				if st.Kind != Subagent {
					st.Detail = joinLines(st.Detail, resultText(m.Content))
					st.Full = joinLines(st.Full, resultFull(m.Content))
				}
				delete(tools, m.ToolCallID)
			}
			endStep(turns, cur, t)
		case "compaction":
			// A compaction checkpoint is not a step the user reads: it
			// stands in for history before it.
		}
	}
	for i := range turns {
		closeTurn(&turns[i], nowMs)
	}
	return order(turns)
}

// parsePigoLines splits a session into its header and entry lines. Lines
// that are not JSON objects are skipped.
func parsePigoLines(data []byte) (*pigoHeader, []pigoLine) {
	var header *pigoHeader
	var lines []pigoLine
	first := true
	for _, raw := range bytes.Split(data, []byte("\n")) {
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 {
			continue
		}
		if first {
			first = false
			var h pigoHeader
			if json.Unmarshal(raw, &h) == nil && h.Version > 0 {
				header = &h
				continue
			}
		}
		var w struct {
			ID        string          `json:"id"`
			ParentID  string          `json:"parentId"`
			Timestamp string          `json:"timestamp"`
			Message   json.RawMessage `json:"message"`
		}
		if json.Unmarshal(raw, &w) == nil && len(w.Message) > 0 {
			lines = append(lines, pigoLine{ID: w.ID, ParentID: w.ParentID, Timestamp: w.Timestamp, Message: w.Message})
			continue
		}
		// v1/v2: a bare message line, with its own timestamp in ms.
		var probe struct {
			Role string `json:"role"`
		}
		if json.Unmarshal(raw, &probe) == nil && probe.Role != "" {
			lines = append(lines, pigoLine{Message: append(json.RawMessage(nil), raw...), bare: true})
		}
	}
	return header, lines
}

// pigoActiveBranch returns the entries on the branch from the root to the
// session's active leaf; older files without tree metadata keep their order.
func pigoActiveBranch(h *pigoHeader, lines []pigoLine) []pigoLine {
	if h == nil || h.Version < 3 {
		return lines
	}
	wrapped := len(lines) > 0
	for _, l := range lines {
		if l.bare || l.ID == "" {
			wrapped = false
			break
		}
	}
	if !wrapped {
		return lines
	}
	if len(lines) == 0 {
		return lines
	}
	byID := make(map[string]pigoLine, len(lines))
	for _, l := range lines {
		byID[l.ID] = l
	}
	leaf := lines[len(lines)-1].ID
	if h.ActiveLeaf != nil {
		leaf = *h.ActiveLeaf
		if leaf == "" {
			return nil
		}
	}
	if _, ok := byID[leaf]; !ok {
		return lines
	}
	var rev []pigoLine
	seen := map[string]bool{}
	for id := leaf; id != "" && !seen[id]; {
		l, ok := byID[id]
		if !ok {
			return lines
		}
		seen[id] = true
		rev = append(rev, l)
		id = l.ParentID
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// pigoParts reads a message's content blocks; a plain string counts as
// one text block.
func pigoParts(raw json.RawMessage) []pigoBlock {
	if len(raw) == 0 {
		return nil
	}
	var parts []pigoBlock
	if json.Unmarshal(raw, &parts) == nil {
		return parts
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return []pigoBlock{{Type: "text", Text: s}}
	}
	return nil
}

// pigoSubagentDetail marks pigo's task tool as a subagent and names it by
// its description, else a line of its prompt.
func pigoSubagentDetail(st Step, name string, args json.RawMessage) Step {
	if name != "task" {
		return st
	}
	st.Kind = Subagent
	st.Detail = "general-purpose"
	var in struct {
		Description string `json:"description"`
		Prompt      string `json:"prompt"`
	}
	if json.Unmarshal(args, &in) == nil {
		switch {
		case strings.TrimSpace(in.Description) != "":
			st.Title = in.Description
		case strings.TrimSpace(in.Prompt) != "":
			st.Title = line(in.Prompt, 80)
		}
	}
	if st.Title == "" {
		st.Title = "subagent"
	}
	return st
}

// PigoFile reads a pigo session as a timeline, the end of it that
// PigoRead bounds.
func PigoFile(path string, now time.Time) ([]Step, error) {
	b, err := readTail(path, PigoRead)
	if err != nil {
		return nil, err
	}
	start := now
	if st, err := os.Stat(path); err == nil {
		start = st.ModTime().Add(-time.Hour)
	}
	return Pigo(b, start, now), nil
}

// PigoModel is the model a pigo conversation last ran, from its session
// file: the last assistant message's model, else the header's.
func PigoModel(path string) string {
	model := ""
	if b, err := readHead(path, 64<<10); err == nil {
		first, _, _ := bytes.Cut(b, []byte("\n"))
		var h pigoHeader
		if json.Unmarshal(bytes.TrimSpace(first), &h) == nil {
			model = h.Model
		}
	}
	b, err := readTail(path, PigoRead)
	if err != nil {
		return model
	}
	_, lines := parsePigoLines(b)
	for _, l := range lines {
		var m pigoMessage
		if json.Unmarshal(l.Message, &m) == nil && m.Role == "assistant" && m.Model != "" {
			model = m.Model
		}
	}
	return model
}

// pigoSessionHeader reads the header of a session file.
func pigoSessionHeader(path string) (pigoHeader, error) {
	b, err := readHead(path, 64<<10)
	if err != nil {
		return pigoHeader{}, err
	}
	first, _, _ := bytes.Cut(b, []byte("\n"))
	var h pigoHeader
	if err := json.Unmarshal(bytes.TrimSpace(first), &h); err != nil {
		return pigoHeader{}, err
	}
	if h.Version == 0 {
		return pigoHeader{}, os.ErrInvalid
	}
	return h, nil
}

// pigoSessions lists pigo's sessions, newest first.
func pigoSessions() []AgentSessionInfo {
	root := pigoSessionsDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []AgentSessionInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".jsonl")
		if !sessionIDRe.MatchString(id) {
			continue
		}
		st, err := e.Info()
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		p := filepath.Join(root, e.Name())
		h, err := pigoSessionHeader(p)
		if err != nil {
			continue
		}
		out = append(out, pigoSessionInfo(id, p, h, st.ModTime()))
	}
	return newestFirst(out)
}

func findPigoSession(id string) (AgentSessionInfo, bool) {
	p := pigoSessionPath(id)
	if p == "" {
		return AgentSessionInfo{}, false
	}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return AgentSessionInfo{}, false
	}
	h, err := pigoSessionHeader(p)
	if err != nil {
		return AgentSessionInfo{}, false
	}
	return pigoSessionInfo(id, p, h, st.ModTime()), true
}

func pigoSessionInfo(id, path string, h pigoHeader, mod time.Time) AgentSessionInfo {
	info := AgentSessionInfo{ID: id, Dir: h.Cwd}
	switch {
	case !h.UpdatedAt.IsZero():
		info.Updated = h.UpdatedAt.UnixMilli()
	case !h.CreatedAt.IsZero():
		info.Updated = h.CreatedAt.UnixMilli()
	default:
		info.Updated = mod.UnixMilli()
	}
	title := h.Name
	if title == "" {
		title = pigoFirstPrompt(path)
	}
	info.Title = sessionFallbackTitle(title, "", info.Dir, id)
	return info
}

// pigoFirstPrompt is the user's first prompt in a session file, for one
// that has no name.
func pigoFirstPrompt(path string) string {
	b, err := readHead(path, 512<<10)
	if err != nil {
		return ""
	}
	_, lines := parsePigoLines(b)
	for _, l := range lines {
		var m pigoMessage
		if json.Unmarshal(l.Message, &m) != nil || m.Role != "user" {
			continue
		}
		text := strings.TrimSpace(claudeMessageText(m.Content))
		if text == "" {
			continue
		}
		return titleLine(firstLine(text))
	}
	return ""
}

// pigoTranscript is the file of a pigo conversation: the ID's, else the
// newest session that ran in dir.
func pigoTranscript(conv, dir string) string {
	if conv != "" {
		if p := pigoSessionPath(conv); p != "" {
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				return p
			}
		}
	}
	if dir == "" {
		return ""
	}
	want := filepath.Clean(dir)
	entries, err := os.ReadDir(pigoSessionsDir())
	if err != nil {
		return ""
	}
	best, bestTime := "", time.Time{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".jsonl")
		if !sessionIDRe.MatchString(id) {
			continue
		}
		p := filepath.Join(pigoSessionsDir(), e.Name())
		st, err := e.Info()
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		h, err := pigoSessionHeader(p)
		if err != nil || h.Cwd == "" || filepath.Clean(h.Cwd) != want {
			continue
		}
		at := h.UpdatedAt
		if at.IsZero() {
			at = st.ModTime()
		}
		if best == "" || at.After(bestTime) {
			best, bestTime = p, at
		}
	}
	return best
}
