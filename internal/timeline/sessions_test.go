package timeline

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAgentSessionsClaude(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	dir := filepath.Join(home, "projects", "-tmp-proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	newer := old.Add(24 * time.Hour)
	write := func(name, body string, mod time.Time) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	write("11111111-1111-1111-1111-111111111111.jsonl",
		`{"type":"user","cwd":"/tmp/proj","message":{"content":"old prompt"}}`+"\n"+
			`{"type":"ai-title","aiTitle":"Old Title"}`+"\n", old)
	write("22222222-2222-2222-2222-222222222222.jsonl",
		`{"type":"user","cwd":"/tmp/proj","message":{"content":"new prompt"}}`+"\n", newer)
	// A nested subagent transcript is not a session of its own.
	if err := os.MkdirAll(filepath.Join(dir, "11111111-1111-1111-1111-111111111111"), 0o755); err != nil {
		t.Fatal(err)
	}

	list := AgentSessions("claude")
	if len(list) != 2 {
		t.Fatalf("claude sessions = %+v, want 2", list)
	}
	if list[0].ID != "22222222-2222-2222-2222-222222222222" || list[0].Title != "new prompt" || list[0].Dir != "/tmp/proj" || list[0].Updated != newer.UnixMilli() {
		t.Errorf("newest = %+v", list[0])
	}
	if list[1].ID != "11111111-1111-1111-1111-111111111111" || list[1].Title != "Old Title" {
		t.Errorf("older = %+v", list[1])
	}
	if got, ok := FindAgentSession("claude", "11111111-1111-1111-1111-111111111111"); !ok || got.Title != "Old Title" {
		t.Errorf("find = %+v, %v", got, ok)
	}
	if _, ok := FindAgentSession("claude", "../escape"); ok {
		t.Error("found an invalid ID")
	}
}

func TestAgentSessionsCodex(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	dir := filepath.Join(home, "sessions", "2026", "12", "15")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	id1 := "01a27794-d4e6-7c80-b4d1-b931e87d5bcc"
	id2 := "01a27489-f2b0-7451-8cd7-1950be460cab"
	write := func(id, cwd, prompt, ts string, mod time.Time) string {
		t.Helper()
		p := filepath.Join(dir, "rollout-2026-12-15T10-42-52-"+id+".jsonl")
		body := `{"timestamp":"` + ts + `","type":"session_meta","payload":{"id":"` + id + `","cwd":"` + cwd + `","timestamp":"` + ts + `"}}` + "\n" +
			`{"timestamp":"` + ts + `","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"` + prompt + `"}]}}` + "\n"
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	now := old.Add(48 * time.Hour)
	write(id1, "/tmp/one", "first prompt", "2026-12-01T10:00:00Z", old)
	write(id2, "/tmp/two", "second prompt", "2026-12-03T10:00:00Z", now)
	index := `{"id":"` + id1 + `","thread_name":"Named Thread","updated_at":"2026-12-01T11:00:00Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(home, "session_index.jsonl"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}

	list := AgentSessions("codex")
	if len(list) != 2 {
		t.Fatalf("codex sessions = %+v, want 2", list)
	}
	if list[0].ID != id2 || list[0].Title != "second prompt" || list[0].Dir != "/tmp/two" {
		t.Errorf("newest = %+v", list[0])
	}
	if list[1].ID != id1 || list[1].Title != "Named Thread" || list[1].Dir != "/tmp/one" {
		t.Errorf("older = %+v", list[1])
	}
	if got, ok := FindAgentSession("codex", id1); !ok || got.Title != "Named Thread" {
		t.Errorf("find = %+v, %v", got, ok)
	}
}

func TestAgentSessionsOpenCode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OPENCODE_DATA_DIR", home)
	db, err := sql.Open("sqlite", filepath.Join(home, "opencode.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`create table session_v2 (id text primary key, title text, directory text, parent_id text, time_updated integer)`,
		`create table session_message (id text primary key)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		`insert into session_v2 values ('ses_a', 'Fix login', '/tmp/app', null, 200)`,
		`insert into session_v2 values ('ses_b', '', '/tmp/b', null, 100)`,
		// A subtask's session is not one of its own.
		`insert into session_v2 values ('ses_c', 'Child', '/tmp/app', 'ses_a', 300)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	list := AgentSessions("opencode")
	if len(list) != 2 {
		t.Fatalf("opencode sessions = %+v, want 2", list)
	}
	if list[0].ID != "ses_a" || list[0].Title != "Fix login" || list[0].Dir != "/tmp/app" || list[0].Updated != 200 {
		t.Errorf("newest = %+v", list[0])
	}
	if list[1].ID != "ses_b" || list[1].Title != "b" {
		t.Errorf("older = %+v", list[1])
	}
	if got, ok := FindAgentSession("opencode", "ses_a"); !ok || got.Title != "Fix login" {
		t.Errorf("find = %+v, %v", got, ok)
	}
}

func TestAgentSessionsAgy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGY_DATA_DIR", home)
	id1 := "2bce9384-c02a-4dcf-a352-42a0ab61d97e"
	id2 := "fb4dc42e-8189-4034-a85d-dec70ad64779"
	idMissing := "00000000-0000-0000-0000-000000000000"
	idChild := "7c408f63-c7c6-4164-b281-730dc2120adb"
	db, err := sql.Open("sqlite", filepath.Join(home, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE conversation_summaries (
		conversation_id text primary key, title text NOT NULL DEFAULT '', preview text NOT NULL DEFAULT '',
		last_modified_time datetime NOT NULL, workspace_uris text NOT NULL,
		parent_conversation_id text NOT NULL DEFAULT '')`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`insert into conversation_summaries values ('` + id1 + `', 'Property-Based Testing', '', '2026-12-17 03:48:16.530551+00:00', '["file:///tmp/proj"]', '')`,
		`insert into conversation_summaries values ('` + id2 + `', '', 'second preview', '2026-12-15 01:00:00+00:00', '["file:///tmp/two"]', '')`,
		`insert into conversation_summaries values ('` + idMissing + `', 'Gone', '', '2026-12-18 01:00:00+00:00', '["file:///tmp/proj"]', '')`,
		`insert into conversation_summaries values ('` + idChild + `', 'Child', '', '2026-12-18 02:00:00+00:00', '["file:///tmp/proj"]', '` + id1 + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{id1, id2, idChild} {
		p := filepath.Join(home, "brain", id, ".system_generated", "logs")
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "transcript.jsonl"), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	list := AgentSessions("agy")
	if len(list) != 2 {
		t.Fatalf("agy sessions = %+v, want 2", list)
	}
	if list[0].ID != id1 || list[0].Title != "Property-Based Testing" || list[0].Dir != "/tmp/proj" {
		t.Errorf("newest = %+v", list[0])
	}
	if want := time.Date(2026, 12, 17, 3, 48, 16, 530551000, time.UTC).UnixMilli(); list[0].Updated != want {
		t.Errorf("updated = %d, want %d", list[0].Updated, want)
	}
	if list[1].ID != id2 || list[1].Title != "second preview" || list[1].Dir != "/tmp/two" {
		t.Errorf("older = %+v", list[1])
	}
	if got, ok := FindAgentSession("antigravity", id1); !ok || got.Title != "Property-Based Testing" {
		t.Errorf("find = %+v, %v", got, ok)
	}
	if _, ok := FindAgentSession("agy", idMissing); ok {
		t.Error("found a session with no transcript")
	}
}

func TestAgentSessionsUnknownAgent(t *testing.T) {
	if got := AgentSessions("pi"); got != nil {
		t.Errorf("AgentSessions(pi) = %+v", got)
	}
	if _, ok := FindAgentSession("pi", "x"); ok {
		t.Error("found a session of an unknown agent")
	}
}

func TestCodexLatestSessionID(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	targetDir := t.TempDir()
	otherDir := t.TempDir()

	write := func(rel, id, cwd string, mod time.Time) {
		t.Helper()
		p := filepath.Join(home, "sessions", rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		line := `{"timestamp":"2026-12-24T10:00:00Z","type":"session_meta","payload":{"id":"` + id + `","cwd":"` + cwd + `"}}` + "\n"
		if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}

	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	// Older filename date, but most recently modified for targetDir.
	write("2026/12/24/rollout-2026-12-24T10-00-00-sess-active.jsonl", "sess-active", targetDir, base.Add(3*time.Hour))
	// Newer filename date for targetDir, but older ModTime.
	write("2026/12/25/rollout-2026-12-25T09-00-00-sess-stale.jsonl", "sess-stale", targetDir, base.Add(1*time.Hour))
	// Even newer ModTime, but for a different cwd.
	write("2026/12/25/rollout-2026-12-25T12-00-00-sess-other.jsonl", "sess-other", otherDir, base.Add(5*time.Hour))

	if got := CodexLatestSessionID(targetDir); got != "sess-active" {
		t.Fatalf("CodexLatestSessionID(%q) = %q, want sess-active", targetDir, got)
	}
	if got := CodexLatestSessionID(t.TempDir()); got != "" {
		t.Fatalf("expected empty ID for unmatched dir, got %q", got)
	}
}

func TestOpenCodeLatestSessionID(t *testing.T) {
	t.Run("legacy session table", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("OPENCODE_DATA_DIR", home)
		targetDir := t.TempDir()
		otherDir := t.TempDir()

		db, err := sql.Open("sqlite", filepath.Join(home, "opencode.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		_, err = db.Exec(`create table session (id text primary key, parent_id text, title text, directory text, time_updated integer)`)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range []struct {
			id      string
			parent  any
			title   string
			dir     string
			updated int64
		}{
			{"ses_old", nil, "Old", targetDir, 1000},
			{"ses_new", nil, "New", targetDir, 2000},
			{"ses_sub", "ses_new", "Sub", targetDir, 3000},
			{"ses_other", nil, "Other", otherDir, 4000},
		} {
			if _, err := db.Exec(`insert into session values (?, ?, ?, ?, ?)`, row.id, row.parent, row.title, row.dir, row.updated); err != nil {
				t.Fatal(err)
			}
		}
		if got := OpenCodeLatestSessionID(targetDir); got != "ses_new" {
			t.Fatalf("OpenCodeLatestSessionID(%q) = %q, want ses_new", targetDir, got)
		}
		if got := OpenCodeLatestSessionID(t.TempDir()); got != "" {
			t.Fatalf("expected empty ID for unmatched dir, got %q", got)
		}
	})

	t.Run("v2 session_v2 table", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("OPENCODE_DATA_DIR", home)
		targetDir := t.TempDir()
		otherDir := t.TempDir()

		db, err := sql.Open("sqlite", filepath.Join(home, "opencode.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		_, err = db.Exec(`create table session_message (id text primary key); create table session_v2 (id text primary key, parent_id text, title text, directory text, time_updated integer)`)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range []struct {
			id      string
			parent  any
			title   string
			dir     string
			updated int64
		}{
			{"ses_v2_old", nil, "Old", targetDir, 1000},
			{"ses_v2_new", nil, "New", targetDir, 2500},
			{"ses_v2_sub", "ses_v2_new", "Sub", targetDir, 3500},
			{"ses_v2_other", nil, "Other", otherDir, 4500},
		} {
			if _, err := db.Exec(`insert into session_v2 values (?, ?, ?, ?, ?)`, row.id, row.parent, row.title, row.dir, row.updated); err != nil {
				t.Fatal(err)
			}
		}
		if got := OpenCodeLatestSessionID(targetDir); got != "ses_v2_new" {
			t.Fatalf("OpenCodeLatestSessionID(%q) = %q, want ses_v2_new", targetDir, got)
		}
		if got := OpenCodeLatestSessionID(t.TempDir()); got != "" {
			t.Fatalf("expected empty ID for unmatched dir, got %q", got)
		}
	})
}

func TestPiLatestSessionID(t *testing.T) {
	write := func(root, rel, header string, mod time.Time) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(header+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}

	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	t.Run("PI_CODING_AGENT_SESSION_DIR", func(t *testing.T) {
		sessionDir := t.TempDir()
		t.Setenv("PI_CODING_AGENT_SESSION_DIR", sessionDir)
		t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())
		targetDir := t.TempDir()
		otherDir := t.TempDir()

		write(sessionDir, "proj/older.jsonl", `{"type":"session","version":3,"id":"pi-old","cwd":"`+targetDir+`"}`, base.Add(1*time.Hour))
		write(sessionDir, "proj/newer.jsonl", `{"type":"session","version":3,"id":"pi-new","cwd":"`+targetDir+`"}`, base.Add(3*time.Hour))
		write(sessionDir, "proj/nonsession.jsonl", `{"type":"message","id":"pi-msg","cwd":"`+targetDir+`"}`, base.Add(4*time.Hour))
		write(sessionDir, "other/other.jsonl", `{"type":"session","version":3,"id":"pi-other","cwd":"`+otherDir+`"}`, base.Add(5*time.Hour))

		if got := PiLatestSessionID(targetDir); got != "pi-new" {
			t.Fatalf("PiLatestSessionID(%q) = %q, want pi-new", targetDir, got)
		}
		if got := PiLatestSessionID(t.TempDir()); got != "" {
			t.Fatalf("expected empty ID for unmatched dir, got %q", got)
		}
	})

	t.Run("PI_CODING_AGENT_DIR", func(t *testing.T) {
		agentDir := t.TempDir()
		t.Setenv("PI_CODING_AGENT_SESSION_DIR", "")
		t.Setenv("PI_CODING_AGENT_DIR", agentDir)
		targetDir := t.TempDir()

		write(filepath.Join(agentDir, "sessions"), "proj/s1.jsonl", `{"type":"session","version":3,"id":"pi-agent-dir","cwd":"`+targetDir+`"}`, base)

		if got := PiLatestSessionID(targetDir); got != "pi-agent-dir" {
			t.Fatalf("PiLatestSessionID(%q) = %q, want pi-agent-dir", targetDir, got)
		}
	})
}
