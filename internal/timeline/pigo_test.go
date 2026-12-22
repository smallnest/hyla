package timeline

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// pigoSession builds a pigo v3 session file: a header and wrapped entries.
func pigoSession(lines ...string) []byte {
	return []byte(joined(lines))
}

// A pigo session is read as turns: the prompt begins one; thinking, text
// and tool calls fill it; a tool result ends its call; a task call is a
// subagent.
func TestPigoTimeline(t *testing.T) {
	data := pigoSession(
		`{"version":3,"id":"20261222-100000-000001","createdAt":"2026-11-16T10:00:00Z","updatedAt":"2026-11-16T10:00:14Z","model":"opus","cwd":"/repo"}`,
		`{"id":"e1","timestamp":"`+at(0)+`","message":{"role":"user","content":[{"type":"text","text":"Fix the login bug"}]}}`,
		`{"id":"e2","parentId":"e1","timestamp":"`+at(time.Second)+`","message":{"role":"assistant","model":"opus","content":[{"type":"thinking","thinking":"Look at the file first."},{"type":"text","text":"I will read it."}]}}`,
		`{"id":"e3","parentId":"e2","timestamp":"`+at(2*time.Second)+`","message":{"role":"assistant","content":[{"type":"toolCall","id":"t1","name":"read","arguments":{"path":"a.go"}}]}}`,
		`{"id":"e4","parentId":"e3","timestamp":"`+at(3*time.Second)+`","message":{"role":"toolResult","toolCallId":"t1","toolName":"read","content":[{"type":"text","text":"package a"}],"isError":false}}`,
		`{"id":"e5","parentId":"e4","timestamp":"`+at(4*time.Second)+`","message":{"role":"assistant","content":[{"type":"toolCall","id":"t2","name":"task","arguments":{"description":"Explore the tests","prompt":"Inspect them"}}]}}`,
		`{"id":"e6","parentId":"e5","timestamp":"`+at(9*time.Second)+`","message":{"role":"toolResult","toolCallId":"t2","toolName":"task","content":[{"type":"text","text":"done"}],"isError":false}}`,
		`{"id":"e7","parentId":"e6","timestamp":"`+at(10*time.Second)+`","message":{"role":"assistant","content":[{"type":"toolCall","id":"t3","name":"bash","arguments":{"command":"go test ./..."}}]}}`,
		`{"id":"e8","parentId":"e7","timestamp":"`+at(11*time.Second)+`","message":{"role":"toolResult","toolCallId":"t3","toolName":"bash","content":[{"type":"text","text":"FAIL"}],"isError":true}}`,
		`{"id":"e9","parentId":"e8","timestamp":"`+at(12*time.Second)+`","message":{"role":"assistant","content":[{"type":"text","text":"Done."}]}}`,
	)
	turns := Pigo(data, when, when.Add(20*time.Second))
	if len(turns) != 1 {
		t.Fatalf("%d turns, want 1: %+v", len(turns), turns)
	}
	turn := turns[0]
	if turn.Kind != Turn || turn.Title != "Fix the login bug" || turn.Start != ms(0) {
		t.Errorf("turn %+v", turn)
	}
	want := []struct {
		kind  Kind
		title string
		start time.Duration
		end   time.Duration
		state State
	}{
		{Think, "Look at the file first.", time.Second, 3 * time.Second, Done},
		{Text, "I will read it.", time.Second, 3 * time.Second, Done},
		{Tool, "read", 2 * time.Second, 3 * time.Second, Done},
		{Subagent, "Explore the tests", 4 * time.Second, 9 * time.Second, Done},
		{Tool, "bash", 10 * time.Second, 11 * time.Second, Failed},
		{Text, "Done.", 12 * time.Second, 20 * time.Second, Done},
	}
	if len(turn.Children) != len(want) {
		t.Fatalf("%d steps, want %d: %+v", len(turn.Children), len(want), turn.Children)
	}
	for i, w := range want {
		c := turn.Children[i]
		if c.Kind != w.kind || c.Title != w.title || c.Start != ms(w.start) || c.End != ms(w.end) || c.State != w.state {
			t.Errorf("step %d = %+v, want %+v", i, c, w)
		}
	}
	if d := turn.Children[3].Detail; d != "general-purpose" {
		t.Errorf("subagent detail %q", d)
	}
}

// Only the branch ending at the active leaf is read, as pigo resumes it.
func TestPigoActiveBranch(t *testing.T) {
	data := pigoSession(
		`{"version":3,"id":"s1","activeLeaf":"b2"}`,
		`{"id":"r","timestamp":"`+at(0)+`","message":{"role":"user","content":[{"type":"text","text":"Start"}]}}`,
		`{"id":"a1","parentId":"r","timestamp":"`+at(time.Second)+`","message":{"role":"assistant","content":[{"type":"text","text":"old branch"}]}}`,
		`{"id":"b1","parentId":"r","timestamp":"`+at(2*time.Second)+`","message":{"role":"assistant","content":[{"type":"text","text":"new branch"}]}}`,
		`{"id":"b2","parentId":"b1","timestamp":"`+at(3*time.Second)+`","message":{"role":"assistant","content":[{"type":"text","text":"newer"}]}}`,
	)
	turns := Pigo(data, when, when.Add(5*time.Second))
	if len(turns) != 1 {
		t.Fatalf("turns %+v", turns)
	}
	var texts []string
	for _, c := range turns[0].Children {
		texts = append(texts, c.Title)
	}
	if len(texts) != 2 || texts[0] != "new branch" || texts[1] != "newer" {
		t.Errorf("active branch steps = %v", texts)
	}
}

// Old v1/v2 bare-message sessions still read in order.
func TestPigoBareSession(t *testing.T) {
	data := pigoSession(
		`{"version":2,"id":"old","createdAt":"2026-11-16T10:00:00Z","cwd":"/repo"}`,
		`{"role":"user","content":[{"type":"text","text":"Hello"}],"timestamp":`+itoa64(ms(0))+`}`,
		`{"role":"assistant","content":[{"type":"text","text":"Hi."}],"timestamp":`+itoa64(ms(time.Second))+`}`,
	)
	turns := Pigo(data, when, when.Add(5*time.Second))
	if len(turns) != 1 || turns[0].Title != "Hello" || len(turns[0].Children) != 1 || turns[0].Children[0].Title != "Hi." {
		t.Errorf("turns %+v", turns)
	}
}

func TestPigoSessionsAndFind(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PIGO_HOME", home)
	dir := filepath.Join(home, "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	newer := old.Add(24 * time.Hour)
	write := func(id, body string, mod time.Time) string {
		t.Helper()
		p := filepath.Join(dir, id+".jsonl")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p1 := write("20261201-100000-000001",
		`{"version":3,"id":"20261201-100000-000001","updatedAt":"2026-12-01T10:00:00Z","cwd":"/tmp/proj"}`+"\n"+
			`{"id":"e1","timestamp":"2026-12-01T10:00:00Z","message":{"role":"user","content":[{"type":"text","text":"old prompt"}]}}`+"\n", old)
	p2 := write("20261202-100000-000002",
		`{"version":3,"id":"20261202-100000-000002","updatedAt":"2026-12-02T10:00:00Z","cwd":"/tmp/proj","name":"Named"}`+"\n"+
			`{"id":"e1","timestamp":"2026-12-02T10:00:00Z","message":{"role":"user","content":[{"type":"text","text":"new prompt"}]}}`+"\n"+
			`{"id":"e2","parentId":"e1","timestamp":"2026-12-02T10:00:01Z","message":{"role":"assistant","model":"deepseek-chat","content":[{"type":"text","text":"hi"}]}}`+"\n", newer)

	list := AgentSessions("pigo")
	if len(list) != 2 {
		t.Fatalf("pigo sessions = %+v, want 2", list)
	}
	if list[0].ID != "20261202-100000-000002" || list[0].Title != "Named" || list[0].Dir != "/tmp/proj" || list[0].Updated != newer.UnixMilli() {
		t.Errorf("newest = %+v", list[0])
	}
	if list[1].ID != "20261201-100000-000001" || list[1].Title != "old prompt" {
		t.Errorf("older = %+v", list[1])
	}
	if got, ok := FindAgentSession("pigo", "20261201-100000-000001"); !ok || got.Title != "old prompt" {
		t.Errorf("find = %+v, %v", got, ok)
	}
	if _, ok := FindAgentSession("pigo", "../escape"); ok {
		t.Error("found an invalid ID")
	}
	if got := Find("pigo", "20261202-100000-000002", ""); got != p2 {
		t.Errorf("find by id = %q, want %q", got, p2)
	}
	if got := Find("pigo", "", "/tmp/proj"); got != p2 {
		t.Errorf("find newest in dir = %q, want %q", got, p2)
	}
	if got := Find("pigo", "", "/tmp/other"); got != "" {
		t.Errorf("find in another dir = %q", got)
	}
	if agent, file := FindConv("20261201-100000-000001"); agent != "pigo" || file != p1 {
		t.Errorf("FindConv = %q, %q", agent, file)
	}
	if got := PigoModel(p2); got != "deepseek-chat" {
		t.Errorf("model = %q", got)
	}
}
