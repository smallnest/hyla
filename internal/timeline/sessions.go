package timeline

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// AgentSessionInfo is a coding agent's session as the session pane lists
// it: its ID, title, working directory and when it last changed.
type AgentSessionInfo struct {
	ID      string
	Title   string
	Dir     string
	Updated int64 // unix ms
}

// maxAgentSessions bounds the sessions a pane lists: the newest.
const maxAgentSessions = 100

var sessionIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// AgentSessions lists the sessions an agent keeps, newest first, for the
// agents whose stores this package reads: Claude Code, Codex, OpenCode and
// Antigravity CLI. It returns nil for an agent it does not read.
func AgentSessions(agent string) []AgentSessionInfo {
	switch agent {
	case "claude":
		return claudeSessions()
	case "codex":
		return codexSessions()
	case "opencode":
		return openCodeSessions()
	case "pigo":
		return pigoSessions()
	case "agy", "antigravity":
		return agySessions()
	}
	return nil
}

// FindAgentSession returns the session an ID names, of the agent, whether
// or not it is among the list's newest.
func FindAgentSession(agent, id string) (AgentSessionInfo, bool) {
	if !sessionIDRe.MatchString(id) {
		return AgentSessionInfo{}, false
	}
	switch agent {
	case "claude":
		return findClaudeSession(id)
	case "codex":
		return findCodexSession(id)
	case "opencode":
		return findOpenCodeSession(id)
	case "pigo":
		return findPigoSession(id)
	case "agy", "antigravity":
		return findAgySession(id)
	}
	return AgentSessionInfo{}, false
}

// newestFirst bounds a list to its newest sessions.
func newestFirst(list []AgentSessionInfo) []AgentSessionInfo {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Updated > list[j].Updated })
	if len(list) > maxAgentSessions {
		list = list[:maxAgentSessions]
	}
	return list
}

func sessionFallbackTitle(title, preview, dir, id string) string {
	if t := titleLine(strings.TrimSpace(title)); t != "" {
		return t
	}
	if t := titleLine(strings.TrimSpace(preview)); t != "" {
		return t
	}
	if dir != "" {
		if base := filepath.Base(filepath.Clean(dir)); base != "" && base != "." && base != string(filepath.Separator) && base != "/" {
			return base
		}
	}
	return id
}

// readHead reads up to n bytes from the start of path.
func readHead(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, n))
}

// claudeSessions lists Claude Code's transcripts, one per file directly
// under a project directory.
func claudeSessions() []AgentSessionInfo {
	root := filepath.Join(claudeHome(), "projects")
	projects, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []AgentSessionInfo
	for _, pr := range projects {
		if !pr.IsDir() {
			continue
		}
		dir := filepath.Join(root, pr.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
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
			out = append(out, claudeSessionInfo(id, filepath.Join(dir, e.Name()), st.ModTime()))
		}
	}
	return newestFirst(out)
}

func findClaudeSession(id string) (AgentSessionInfo, bool) {
	matches, _ := filepath.Glob(filepath.Join(claudeHome(), "projects", "*", id+".jsonl"))
	var found AgentSessionInfo
	var newest time.Time
	ok := false
	for _, p := range matches {
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		if !ok || st.ModTime().After(newest) {
			found, newest, ok = claudeSessionInfo(id, p, st.ModTime()), st.ModTime(), true
		}
	}
	return found, ok
}

func claudeSessionInfo(id, path string, mod time.Time) AgentSessionInfo {
	info := AgentSessionInfo{ID: id, Updated: mod.UnixMilli()}
	info.Dir = claudeSessionDir(path)
	info.Title = ClaudeTitle(path)
	if info.Title == "" {
		info.Title = claudeFirstPrompt(path)
	}
	info.Title = sessionFallbackTitle(info.Title, "", info.Dir, id)
	return info
}

// claudeSessionDir is the directory a Claude Code transcript ran in, as
// its lines' cwd tells it.
func claudeSessionDir(path string) string {
	b, err := readHead(path, 512<<10)
	if err != nil {
		return ""
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		if !bytes.Contains(line, []byte(`"cwd"`)) {
			continue
		}
		var e struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(line, &e) == nil && e.Cwd != "" {
			return e.Cwd
		}
	}
	return ""
}

// claudeFirstPrompt is the user's first prompt in a transcript, for one
// that has no title.
func claudeFirstPrompt(path string) string {
	b, err := readHead(path, 512<<10)
	if err != nil {
		return ""
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 || !bytes.Contains(line, []byte(`"user"`)) {
			continue
		}
		var e struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			Message     struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &e) != nil || e.Type != "user" || e.IsSidechain {
			continue
		}
		text := claudeMessageText(e.Message.Content)
		text = strings.TrimSpace(text)
		if text == "" || strings.HasPrefix(text, "<") || strings.HasPrefix(text, "# AGENTS.md instructions") {
			continue
		}
		return titleLine(firstLine(text))
	}
	return ""
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

// claudeMessageText is a message's content as text: a string, or the text
// parts of its blocks.
func claudeMessageText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		if p.Type != "text" || p.Text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(p.Text)
	}
	return b.String()
}

// codexIndex is a title and last update from Codex's thread index.
type codexIndex struct {
	title   string
	updated int64
}

// codexSessionIndex reads Codex's index of thread names, by thread ID.
func codexSessionIndex() map[string]codexIndex {
	out := map[string]codexIndex{}
	b, err := readHead(filepath.Join(codexHome(), "session_index.jsonl"), 8<<20)
	if err != nil {
		return out
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var e struct {
			ID        string `json:"id"`
			Thread    string `json:"thread_name"`
			UpdatedAt string `json:"updated_at"`
		}
		if json.Unmarshal(line, &e) != nil || e.ID == "" {
			continue
		}
		var at int64
		if t, err := time.Parse(time.RFC3339Nano, e.UpdatedAt); err == nil {
			at = t.UnixMilli()
		}
		out[e.ID] = codexIndex{title: titleLine(strings.TrimSpace(e.Thread)), updated: at}
	}
	return out
}

// codexSessions lists Codex's rollouts.
func codexSessions() []AgentSessionInfo {
	root := filepath.Join(codexHome(), "sessions")
	index := codexSessionIndex()
	var out []AgentSessionInfo
	for _, p := range codexFiles(root) {
		id, dir, started := codexMeta(p)
		if id == "" || !sessionIDRe.MatchString(id) {
			continue
		}
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		info := AgentSessionInfo{ID: id, Dir: dir}
		info.Updated = st.ModTime().UnixMilli()
		if started > info.Updated {
			info.Updated = started
		}
		title := ""
		if e, ok := index[id]; ok {
			title = e.title
			if e.updated > info.Updated {
				info.Updated = e.updated
			}
		}
		if title == "" {
			title = codexFirstPrompt(p)
		}
		info.Title = sessionFallbackTitle(title, "", dir, id)
		out = append(out, info)
	}
	return newestFirst(out)
}

// sameDir reports whether a and b refer to the same directory, resolving
// symlinks when both paths exist.
func sameDir(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	ea, errA := filepath.EvalSymlinks(ca)
	eb, errB := filepath.EvalSymlinks(cb)
	return errA == nil && errB == nil && ea == eb
}

// CodexLatestSessionID returns the session ID of the most recently modified
// Codex rollout whose cwd matches dir, or "" when none matches. Files are
// ordered by ModTime rather than filename timestamp because active sessions
// can span multiple days.
func CodexLatestSessionID(dir string) string {
	if dir == "" {
		return ""
	}
	root := filepath.Join(codexHome(), "sessions")
	type entry struct {
		path string
		mod  time.Time
	}
	files := codexFiles(root)
	entries := make([]entry, 0, len(files))
	for _, p := range files {
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		entries = append(entries, entry{path: p, mod: st.ModTime()})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].mod.After(entries[j].mod)
	})
	for _, e := range entries {
		id, cwd, _ := codexMeta(e.path)
		if id == "" || !sessionIDRe.MatchString(id) || cwd == "" {
			continue
		}
		if sameDir(cwd, dir) {
			return id
		}
	}
	return ""
}

func findCodexSession(id string) (AgentSessionInfo, bool) {
	root := filepath.Join(codexHome(), "sessions")
	p := codexByID(root, id)
	if p == "" {
		return AgentSessionInfo{}, false
	}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return AgentSessionInfo{}, false
	}
	_, dir, started := codexMeta(p)
	info := AgentSessionInfo{ID: id, Dir: dir, Updated: st.ModTime().UnixMilli()}
	if started > info.Updated {
		info.Updated = started
	}
	title := ""
	if e, ok := codexSessionIndex()[id]; ok {
		title = e.title
		if e.updated > info.Updated {
			info.Updated = e.updated
		}
	}
	if title == "" {
		title = codexFirstPrompt(p)
	}
	info.Title = sessionFallbackTitle(title, "", dir, id)
	return info, true
}

// codexMeta reads a rollout's session metadata: its ID, directory and the
// time it began, from its first line.
func codexMeta(path string) (id, dir string, started int64) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", 0
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadBytes('\n')
	if len(line) == 0 && err != nil {
		return "", "", 0
	}
	var e codexEntry
	if json.Unmarshal(bytes.TrimSpace(line), &e) != nil || e.Type != "session_meta" {
		return "", "", 0
	}
	var p struct {
		ID        string `json:"id"`
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
		Timestamp string `json:"timestamp"`
	}
	if json.Unmarshal(e.Payload, &p) != nil {
		return "", "", 0
	}
	id = p.ID
	if id == "" {
		id = p.SessionID
	}
	if id == "" {
		base := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		if len(base) >= 36 {
			id = base[len(base)-36:]
		}
	}
	if t, ok := parseTime(p.Timestamp); ok {
		started = t
	}
	return id, p.Cwd, started
}

// codexFirstPrompt is the user's first prompt in a rollout, for one that
// has no title.
func codexFirstPrompt(path string) string {
	b, err := readHead(path, 1<<20)
	if err != nil {
		return ""
	}
	for _, l := range bytes.Split(b, []byte("\n")) {
		if len(bytes.TrimSpace(l)) == 0 {
			continue
		}
		var e codexEntry
		if json.Unmarshal(l, &e) != nil || e.Type != "response_item" {
			continue
		}
		var p codexPayload
		if json.Unmarshal(e.Payload, &p) != nil || p.Type != "message" || p.Role != "user" {
			continue
		}
		text := strings.TrimSpace(codexTextOf(p.Content))
		if text == "" || codexContext(text) {
			continue
		}
		return titleLine(firstLine(text))
	}
	return ""
}

// openCodeSessions lists OpenCode's top-level sessions.
func openCodeSessions() []AgentSessionInfo {
	path := openCodeDB()
	if path == "" {
		return nil
	}
	db, err := openStore(path)
	if err != nil {
		return nil
	}
	defer db.Close()
	v2, err := openCodeV2(db)
	if err != nil {
		return nil
	}
	table := "session"
	if v2 {
		table = "session_v2"
	}
	rows, err := db.Query(`select id, coalesce(title, ''), coalesce(directory, ''), time_updated, coalesce(parent_id, '')
		from ` + table + ` order by time_updated desc limit 400`)
	if err != nil {
		rows, err = db.Query(`select id, '', coalesce(directory, ''), time_updated, coalesce(parent_id, '')
			from ` + table + ` order by time_updated desc limit 400`)
	}
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []AgentSessionInfo
	for rows.Next() {
		var id, title, dir, parent string
		var updated int64
		if rows.Scan(&id, &title, &dir, &updated, &parent) != nil {
			continue
		}
		if parent != "" || !sessionIDRe.MatchString(id) {
			continue
		}
		out = append(out, AgentSessionInfo{
			ID: id, Title: sessionFallbackTitle(title, "", dir, id), Dir: dir, Updated: updated,
		})
		if len(out) >= maxAgentSessions {
			break
		}
	}
	return out
}

// OpenCodeLatestSessionID returns the ID of the most recently updated
// top-level OpenCode session whose directory matches dir, or "" when none
// matches.
func OpenCodeLatestSessionID(dir string) string {
	if dir == "" {
		return ""
	}
	path := openCodeDB()
	if path == "" {
		return ""
	}
	db, err := openStore(path)
	if err != nil {
		return ""
	}
	defer db.Close()
	v2, err := openCodeV2(db)
	if err != nil {
		return ""
	}
	table := "session"
	if v2 {
		table = "session_v2"
	}
	rows, err := db.Query(`select id, coalesce(directory, '') from ` + table + ` where parent_id is null order by time_updated desc limit 400`)
	if err != nil {
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var id, rowDir string
		if rows.Scan(&id, &rowDir) != nil {
			continue
		}
		if sessionIDRe.MatchString(id) && rowDir != "" && sameDir(rowDir, dir) {
			return id
		}
	}
	return ""
}

func piSessionsDir() string {
	if d := os.Getenv("PI_CODING_AGENT_SESSION_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("PI_CODING_AGENT_DIR"); d != "" {
		return filepath.Join(d, "sessions")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".pi", "agent", "sessions")
}

// PiLatestSessionID returns the ID of the most recently modified Pi session
// JSONL whose cwd matches dir, or "" when none matches.
func PiLatestSessionID(dir string) string {
	if dir == "" {
		return ""
	}
	root := piSessionsDir()
	type entry struct {
		path string
		mod  time.Time
	}
	var entries []entry
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		entries = append(entries, entry{path: p, mod: info.ModTime()})
		return nil
	})
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].mod.After(entries[j].mod)
	})
	for _, e := range entries {
		f, err := os.Open(e.path)
		if err != nil {
			continue
		}
		line, err := bufio.NewReader(f).ReadBytes('\n')
		f.Close()
		if len(line) == 0 && err != nil {
			continue
		}
		var header struct {
			Type string `json:"type"`
			ID   string `json:"id"`
			Cwd  string `json:"cwd"`
		}
		if json.Unmarshal(bytes.TrimSpace(line), &header) != nil {
			continue
		}
		if header.Type == "session" && sessionIDRe.MatchString(header.ID) && header.Cwd != "" && sameDir(header.Cwd, dir) {
			return header.ID
		}
	}
	return ""
}

func findOpenCodeSession(id string) (AgentSessionInfo, bool) {
	path := openCodeDB()
	if path == "" {
		return AgentSessionInfo{}, false
	}
	db, err := openStore(path)
	if err != nil {
		return AgentSessionInfo{}, false
	}
	defer db.Close()
	v2, err := openCodeV2(db)
	if err != nil {
		return AgentSessionInfo{}, false
	}
	table := "session"
	if v2 {
		table = "session_v2"
	}
	var title, dir string
	var updated int64
	err = db.QueryRow(`select coalesce(title, ''), coalesce(directory, ''), time_updated from `+table+` where id = ?`, id).Scan(&title, &dir, &updated)
	if err != nil {
		err = db.QueryRow(`select coalesce(directory, ''), time_updated from `+table+` where id = ?`, id).Scan(&dir, &updated)
		title = ""
	}
	if err != nil {
		return AgentSessionInfo{}, false
	}
	return AgentSessionInfo{ID: id, Title: sessionFallbackTitle(title, "", dir, id), Dir: dir, Updated: updated}, true
}

// agyColumns is a column of Antigravity CLI's conversation summaries.
type agySessionRow struct {
	id      string
	title   string
	preview string
	uri     string
	updated string
}

// agyRows reads Antigravity CLI's root conversations, newest first.
func agyRows(root string) ([]agySessionRow, bool) {
	dbFile := filepath.Join(root, "conversation_summaries.db")
	st, err := os.Stat(dbFile)
	if err != nil || st.IsDir() {
		return nil, false
	}
	db, err := openStore(dbFile)
	if err != nil {
		return nil, false
	}
	defer db.Close()
	rows, err := db.Query(`select conversation_id, coalesce(title, ''), coalesce(preview, ''),
		coalesce(workspace_uris, ''), CAST(last_modified_time AS TEXT)
		from conversation_summaries
		where coalesce(parent_conversation_id, '') = ''
		order by last_modified_time desc`)
	full := true
	if err != nil {
		full = false
		rows, err = db.Query(`select conversation_id, coalesce(workspace_uris, ''), CAST(last_modified_time AS TEXT)
			from conversation_summaries
			where coalesce(parent_conversation_id, '') = ''
			order by last_modified_time desc`)
	}
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var out []agySessionRow
	for rows.Next() {
		var r agySessionRow
		if full {
			if rows.Scan(&r.id, &r.title, &r.preview, &r.uri, &r.updated) != nil {
				continue
			}
		} else {
			if rows.Scan(&r.id, &r.uri, &r.updated) != nil {
				continue
			}
		}
		if !sessionIDRe.MatchString(r.id) {
			continue
		}
		out = append(out, r)
		if len(out) >= maxAgentSessions {
			break
		}
	}
	return out, true
}

func agySessions() []AgentSessionInfo {
	root := agyHome()
	rows, ok := agyRows(root)
	if !ok {
		return nil
	}
	var out []AgentSessionInfo
	for _, r := range rows {
		if agyTranscriptPath(root, r.id) == "" {
			continue
		}
		dir := agyWorkspaceDir(r.uri)
		out = append(out, AgentSessionInfo{
			ID:      r.id,
			Title:   sessionFallbackTitle(r.title, r.preview, dir, r.id),
			Dir:     dir,
			Updated: agyTimeMillis(r.updated),
		})
	}
	return out
}

func findAgySession(id string) (AgentSessionInfo, bool) {
	root := agyHome()
	if agyTranscriptPath(root, id) == "" {
		return AgentSessionInfo{}, false
	}
	rows, ok := agyRows(root)
	if !ok {
		return AgentSessionInfo{}, false
	}
	for _, r := range rows {
		if r.id != id {
			continue
		}
		dir := agyWorkspaceDir(r.uri)
		return AgentSessionInfo{
			ID:      r.id,
			Title:   sessionFallbackTitle(r.title, r.preview, dir, r.id),
			Dir:     dir,
			Updated: agyTimeMillis(r.updated),
		}, true
	}
	return AgentSessionInfo{}, false
}

// agyWorkspaceDir is the first directory of a conversation's workspace
// URIs.
func agyWorkspaceDir(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var uris []string
	if json.Unmarshal([]byte(raw), &uris) != nil {
		uris = []string{raw}
	}
	for _, u := range uris {
		if p := agyURIPath(u); p != "" {
			return p
		}
	}
	return ""
}

func agyURIPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return ""
	}
	p := u.Path
	if len(p) >= 3 && p[0] == '/' && ((p[1] >= 'A' && p[1] <= 'Z') || (p[1] >= 'a' && p[1] <= 'z')) && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// agyTimeMillis parses an Antigravity CLI summary's timestamp.
func agyTimeMillis(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	for _, layout := range []string{
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		time.RFC3339Nano,
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}
