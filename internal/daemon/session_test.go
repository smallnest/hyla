package daemon

import (
	"encoding/json"
	"fmt"
	"hyla/internal/proto"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// testPane is a pane with no program, whose output the test writes.
func testPane(t *testing.T) *pane {
	t.Helper()
	t.Setenv("HYLA_CONFIG", filepath.Join(t.TempDir(), "config"))
	d := &Daemon{changeCh: make(chan struct{}, 1), saveCh: make(chan struct{}, 1)}
	d.viewed.Store(new(string))
	s, err := newPane(d, "s", proto.Pane{ID: "p", Status: proto.Idle, Cols: 96, Rows: 28})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.term.Close() })
	return s
}

// show writes a program's redraw of the whole screen.
func (s *pane) show(text string) {
	s.output([]byte("\x1b[H\x1b[2J" + strings.ReplaceAll(strings.TrimRight(text, "\n"), "\n", "\r\n")))
}

func claudeScreen(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "detect", "testdata", "claude-"+name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (s *pane) status(now time.Time) proto.Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.look(now)
	return s.info.Status
}

// Claude Code at its prompt repaints its screen as the sidebar hides and
// the pane resizes, over and over: still idle. Its turn is work, and the
// prompt back is idle again.
func TestClaudeRedrawIsNoWork(t *testing.T) {
	s := testPane(t)
	s.info.Agent, s.info.Title = "claude", "✳ Claude Code"
	now := time.Now()
	idle := claudeScreen(t, "idle")
	s.show(idle)
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("at the prompt: %s", st)
	}
	for i := range 20 {
		s.resize(96-i, 28, 0, 0)
		s.show(idle)
		now = now.Add(16 * time.Millisecond)
		if st := s.status(now); st != proto.Idle {
			t.Fatalf("redraw %d after a resize: %s", i, st)
		}
	}
	s.show(claudeScreen(t, "working"))
	if st := s.status(now); st != proto.Working {
		t.Fatalf("in a turn: %s", st)
	}
	// Redraws of the turn, as a resize makes, are the same turn.
	s.resize(80, 28, 0, 0)
	s.show(claudeScreen(t, "working"))
	if st := s.status(now); st != proto.Working {
		t.Fatalf("in a turn, resized: %s", st)
	}
	s.show(idle)
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("after the turn: %s", st)
	}
	if !s.info.Unread {
		t.Error("a turn that ended unseen is not unread")
	}
	s.show(claudeScreen(t, "blocked"))
	if st := s.status(now); st != proto.Waiting {
		t.Fatalf("asking to run a command: %s", st)
	}
	// Keys that move in the dialog leave it asking.
	s.input(nil)
	if st := s.status(now); st != proto.Waiting {
		t.Fatalf("asking, after a key: %s", st)
	}
	s.show(idle)
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("back at the prompt: %s", st)
	}
}

// Claude Code at its prompt for a while notifies "waiting for your
// input": its screen, at the prompt, tells it is idle, not waiting. Its
// notification at a permission dialog words the wait. "hyla notify" from
// it needs the user all the same.
func TestAgentNotifyFollowsScreen(t *testing.T) {
	s := testPane(t)
	s.info.Agent = "claude"
	now := time.Now()
	s.show(claudeScreen(t, "idle"))
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("at the prompt: %s", st)
	}
	s.output([]byte("\x1b]9;Claude is waiting for your input\x07"))
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("notified at the prompt: %s", st)
	}
	s.output([]byte("\x07"))
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("bell at the prompt: %s", st)
	}
	s.show(claudeScreen(t, "blocked"))
	if st := s.status(now); st != proto.Waiting {
		t.Fatalf("asking to run a command: %s", st)
	}
	s.output([]byte("\x1b]9;Claude needs your permission to use Bash\x07"))
	if st := s.status(now); st != proto.Waiting || s.info.Message != "Claude needs your permission to use Bash" {
		t.Fatalf("notified while asking: %s %q", st, s.info.Message)
	}
	s.show(claudeScreen(t, "idle"))
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("back at the prompt: %s", st)
	}
	s.mu.Lock()
	s.flag("", "Need your API key to continue")
	s.mu.Unlock()
	if st := s.status(now); st != proto.Waiting || s.info.Message != "Need your API key to continue" {
		t.Fatalf("hyla notify: %s %q", st, s.info.Message)
	}
}

// A program's bell and notification tell nothing of its status: vim
// beeps at a wrong key, a build notifies it is done.
func TestProgramNotifyIsNoWait(t *testing.T) {
	s := testPane(t)
	s.fgPGID, s.shellPID = 2, 1
	now := time.Now()
	s.output([]byte("\x07\x1b]9;Build finished\x07\x1b]777;notify;make;Build finished\x07"))
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("after a bell and notifications: %s", st)
	}
}

// A program that is no agent works while its title turns as a spinner:
// a clock it draws, however long it ticks, is not work.
func TestProgramWorksByTitle(t *testing.T) {
	s := testPane(t)
	now := time.Now()
	for i := range 30 {
		s.output([]byte("\x1b[32;1H" + now.Format("05")))
		now = now.Add(time.Second)
		if st := s.status(now); st != proto.Idle {
			t.Fatalf("clock tick %d: %s", i, st)
		}
	}
	s.output([]byte("\x1b]0;⠋ building\x07"))
	if st := s.status(now); st != proto.Working {
		t.Fatalf("title turning: %s", st)
	}
	s.output([]byte("\x1b]0;done\x07"))
	if st := s.status(now); st != proto.Idle {
		t.Fatalf("title still: %s", st)
	}
}

// An agent's screen that stops showing work without showing its prompt is
// idle only once it has stayed so (idleHold).
func TestWorkingHeldBeforeIdle(t *testing.T) {
	s := testPane(t)
	s.info.Agent = "claude"
	now := time.Now()
	s.show(claudeScreen(t, "working"))
	if st := s.status(now); st != proto.Working {
		t.Fatalf("in a turn: %s", st)
	}
	s.show("⏺ Some answer")
	if st := s.status(now); st != proto.Working {
		t.Fatalf("between redraws: %s", st)
	}
	if st := s.status(now.Add(idleHold)); st != proto.Idle {
		t.Fatalf("after %s: %s", idleHold, st)
	}
}

// A restore resumes Claude Code's and Codex's sessions, and nothing a
// state file could slip in.
func TestResumeCommand(t *testing.T) {
	for _, c := range []struct {
		agent, id, want string
	}{
		{"claude", "13b997c3-f8b3-4b3e-bb8a-ca1b5d1b9787", "claude --resume 13b997c3-f8b3-4b3e-bb8a-ca1b5d1b9787"},
		{"codex", "019a2b3c-4d5e", "codex resume 019a2b3c-4d5e"},
		{"pi", "0f3c2a1b-8e9d", "pi --session 0f3c2a1b-8e9d"},
		{"pigo", "20261222-100000-000001", "pigo --resume 20261222-100000-000001"},
		{"opencode", "ses_ea7b9b964ffemfrVYxK9yw55Gz", "opencode --session ses_ea7b9b964ffemfrVYxK9yw55Gz"},
		{"dsh", "session-4be33028-388d", "dsh headless --session-id session-4be33028-388d"},
		{"claude", "x; rm -rf ~", ""},
		{"claude", "", ""},
		{"vim", "abc", ""},
	} {
		got := strings.Join(resumeCommand(&proto.AgentSession{Agent: c.agent, ID: c.id}), " ")
		if got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.agent, c.id, got, c.want)
		}
	}
	if resumeCommand(nil) != nil {
		t.Error("resumed nothing")
	}
}

// An agent's hook tells of the pane whose shell runs it; one that runs
// under none, as in Codex's app server that panes share, tells of the
// pane that can only be the agent's, and of none when several could be.
func TestAgentPane(t *testing.T) {
	t.Setenv("HYLA_CONFIG", filepath.Join(t.TempDir(), "config"))
	d := &Daemon{changeCh: make(chan struct{}, 1), saveCh: make(chan struct{}, 1), panes: map[string]*pane{}}
	d.viewed.Store(new(string))
	add := func(id, agent, dir string, session bool) *pane {
		info := proto.Pane{ID: id, Agent: agent, Dir: dir, Status: proto.Idle, Cols: 80, Rows: 24}
		if session {
			info.AgentSession = &proto.AgentSession{Agent: agent, ID: "old-" + id}
		}
		p, err := newPane(d, "s", info)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { p.term.Close() })
		d.panes[id] = p
		return p
	}
	name := func(p *pane) string {
		if p == nil {
			return "none"
		}
		return p.info.ID
	}
	check := func(what string, pid int, dir, want string, wantAway bool) {
		t.Helper()
		p, away := d.agentPane(pid, "codex", dir)
		if name(p) != want || away != wantAway {
			t.Errorf("%s: %s away=%v, want %s away=%v", what, name(p), away, want, wantAway)
		}
	}

	a := add("a", "codex", "/repo", true)
	check("its only pane, telling a new session", 0, "", "a", true)
	check("single running pane does not match unrelated external dir", 0, "/external", "none", true)
	add("b", "codex", "/repo", false)
	check("its only pane yet to tell", 0, "", "b", true)
	check("single pending pane does not match unrelated external dir", 0, "/external", "none", true)
	add("c", "codex", "/other", false)
	check("of two yet to tell, the one in its dir", 0, "/other", "c", true)
	check("two yet to tell, in a dir neither is in", 0, "/worktree", "none", true)
	add("d", "claude", "/repo", false)
	check("two yet to tell, no dir", 0, "", "none", true)

	// Two running Codex panes that already have sessions: match by dir.
	d.panes["b"].mu.Lock()
	d.panes["b"].info.AgentSession = &proto.AgentSession{Agent: "codex", ID: "sess-b"}
	d.panes["b"].mu.Unlock()
	d.panes["c"].mu.Lock()
	d.panes["c"].info.AgentSession = &proto.AgentSession{Agent: "codex", ID: "sess-c"}
	d.panes["c"].mu.Unlock()
	check("two running codex panes with sessions match /other by dir", 0, "/other", "c", true)
	check("two running codex panes with sessions do not match ambiguous /repo", 0, "/repo", "none", true)
	d.panes["b"].mu.Lock()
	d.panes["b"].info.AgentSession = nil
	d.panes["b"].mu.Unlock()
	d.panes["c"].mu.Lock()
	d.panes["c"].info.AgentSession = nil
	d.panes["c"].mu.Unlock()

	// Run under a pane's shell: that pane, whatever the others.
	a.shellPID = os.Getppid()
	check("under a's shell", os.Getpid(), "", "a", false)

	// Under Codex's app server that panes share, which a's Codex started
	// under a's shell: not a, which has its session, but the one pane yet
	// to tell its own (hyla#237).
	if runtime.GOOS == "windows" {
		return
	}
	d.panes["c"].mu.Lock()
	d.panes["c"].info.Status = proto.Exited
	d.panes["c"].mu.Unlock()
	server := exec.Command("sh", "-c", "sleep 30; :", "codex", "app-server", "--listen", "unix://", "--managed-daemon")
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Process.Kill(); server.Wait() })
	// Its command line shows once it has exec'd, which Start may return
	// before.
	for i := 0; !sharedService(server.Process.Pid); i++ {
		if i == 5000 {
			t.Fatalf("the app server shows %q", procArgs(server.Process.Pid))
		}
		time.Sleep(time.Millisecond)
	}
	a.shellPID = os.Getpid()
	check("under the app server a's Codex started", server.Process.Pid, "", "b", true)
}

// TestAgentSessionAsk checks the question of which session a pane's agent
// runs: its own, as its hooks told, or none.
func TestAgentSessionAsk(t *testing.T) {
	t.Setenv("HYLA_CONFIG", filepath.Join(t.TempDir(), "config"))
	d := &Daemon{changeCh: make(chan struct{}, 1), saveCh: make(chan struct{}, 1), panes: map[string]*pane{}}
	d.viewed.Store(new(string))
	ask := func(id string) (proto.AgentSessionResult, error) {
		raw, _ := json.Marshal(proto.AgentSessionParams{PID: 0, Agent: "codex", Dir: "/repo"})
		v, err := d.call(nil, "pane.agentSession", raw)
		if err != nil {
			return proto.AgentSessionResult{}, err
		}
		return v.(proto.AgentSessionResult), nil
	}
	info := proto.Pane{ID: "a", Agent: "codex", Dir: "/repo", Status: proto.Idle, Cols: 80, Rows: 24}
	p, err := newPane(d, "s", info)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.term.Close() })
	d.panes["a"] = p
	if _, err := ask("a"); err == nil {
		t.Error("a pane yet to tell its session answered with one")
	}
	p.mu.Lock()
	p.info.AgentSession = &proto.AgentSession{Agent: "codex", ID: "abc"}
	p.mu.Unlock()
	r, err := ask("a")
	if err != nil {
		t.Fatal(err)
	}
	if r.Pane != "a" || r.Session != "abc" {
		t.Errorf("ask = %+v", r)
	}
}

func TestEnded(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config")
	t.Setenv("HYLA_CONFIG", cfg)
	d := &Daemon{}
	a := &proto.AgentSession{Agent: "claude", ID: "a"}
	d.endedLocked(a, "/repo", "off", "", 1)
	if len(d.ended) != 0 {
		t.Fatalf("recorded with session history off: %+v", d.ended)
	}
	if err := os.WriteFile(cfg, []byte("session-history = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.endedLocked(a, "/repo", "one", "", 1)
	d.endedLocked(&proto.AgentSession{Agent: "codex", ID: "b"}, "/repo", "", "", 2)
	d.endedLocked(&proto.AgentSession{Agent: "claude", ID: "x; rm"}, "/repo", "", "", 3)
	d.endedLocked(nil, "/repo", "", "", 3)
	d.endedLocked(a, "/wt", "two", "", 4)
	d.endedLocked(&proto.AgentSession{Agent: "codex", ID: "b"}, "/repo", "", "Fix bug", 2)
	if len(d.ended) != 2 || d.ended[0].ID != "a" || d.ended[0].Dir != "/wt" || d.ended[0].Titled || d.ended[1].ID != "b" || d.ended[1].Name != "Fix bug" || !d.ended[1].Titled {
		t.Fatalf("ended %+v", d.ended)
	}
	if n, f := endedName(&session{name: "Fix bug", agentNamed: true}, "vim"); n != "" || f != "Fix bug" {
		t.Fatalf("an agent's name %q, %q", n, f)
	}
	d.ended[1].Archived = true
	for i := range endedCap + 5 {
		d.endedLocked(&proto.AgentSession{Agent: "claude", ID: fmt.Sprint("n", i)}, "/repo", "", "", int64(10+i))
	}
	if len(d.ended) != endedCap+1 || !d.ended[endedCap].Archived || d.ended[0].ID != fmt.Sprint("n", endedCap+4) {
		t.Fatalf("capped to %d, last %+v", len(d.ended), d.ended[len(d.ended)-1])
	}
}

// Invariant 1e07c35: an ended session can be resumed at most once under
// concurrent callers, and failed resume restores the entry without loss.
func TestInvariantEndedResumeAtMostOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake agent binary uses POSIX sh")
	}
	home := t.TempDir()
	binDir := t.TempDir()
	workDir := t.TempDir()
	t.Setenv("HYLA_HOME", home)
	t.Setenv("HYLA_CONFIG", filepath.Join(t.TempDir(), "config"))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	claudeBin := filepath.Join(binDir, "claude")
	if err := os.WriteFile(claudeBin, []byte("#!/bin/sh\nsleep 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	d := &Daemon{
		log:      log.New(io.Discard, "", 0),
		changeCh: make(chan struct{}, 1),
		saveCh:   make(chan struct{}, 1),
		panes:    map[string]*pane{},
	}
	d.viewed.Store(new(string))
	d.ended = []proto.EndedSession{
		{AgentSession: proto.AgentSession{Agent: "claude", ID: "conv-once"}, Dir: workDir, Name: "once"},
		{AgentSession: proto.AgentSession{Agent: "claude", ID: "conv-fail"}, Dir: filepath.Join(workDir, "missing"), Name: "fail"},
	}

	const callers = 2
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, callers)
	sessions := make([]proto.Session, callers)
	for i := range callers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			v, err := d.endedCall("ended.resume", "conv-once")
			errs[idx] = err
			if err == nil {
				sessions[idx] = v.(proto.Session)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	var okCount int
	var createdID string
	for i := range callers {
		if errs[i] == nil {
			okCount++
			createdID = sessions[i].ID
		}
	}
	if okCount != 1 {
		t.Fatalf("concurrent ended.resume succeeded %d times, want 1 (errs=%v)", okCount, errs)
	}
	t.Cleanup(func() {
		if createdID != "" {
			_ = d.removeSession(createdID)
		}
	})

	d.mu.Lock()
	hasOnce := slices.ContainsFunc(d.ended, func(e proto.EndedSession) bool { return e.ID == "conv-once" })
	d.mu.Unlock()
	if hasOnce {
		t.Fatal("conv-once still present in d.ended after successful resume")
	}

	// Failure path must restore the ended entry so history is not lost.
	if _, err := d.endedCall("ended.resume", "conv-fail"); err == nil {
		t.Fatal("expected ended.resume in missing dir to fail")
	}
	d.mu.Lock()
	hasFail := slices.ContainsFunc(d.ended, func(e proto.EndedSession) bool { return e.ID == "conv-fail" })
	d.mu.Unlock()
	if !hasFail {
		t.Fatal("conv-fail was dropped instead of restored on resume error")
	}
}

// Invariant cc15c7d: when SessionHistory is false, endedLocked never records
// ended sessions regardless of input metadata.
func TestInvariantSessionHistoryOffNeverRecords(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config")
	t.Setenv("HYLA_CONFIG", cfg)
	if err := os.WriteFile(cfg, []byte("session-history = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{}
	inputs := []struct {
		agent *proto.AgentSession
		dir   string
		name  string
		title string
		at    int64
	}{
		{&proto.AgentSession{Agent: "claude", ID: "sess-1"}, "/repo", "one", "", 1},
		{&proto.AgentSession{Agent: "codex", ID: "sess-2"}, "/repo", "", "Fix title", 2},
		{&proto.AgentSession{Agent: "opencode", ID: "sess-3"}, "/wt", "two", "Title", 3},
	}
	for _, in := range inputs {
		d.endedLocked(in.agent, in.dir, in.name, in.title, in.at)
		if len(d.ended) != 0 {
			t.Fatalf("SessionHistory=false recorded ended session %+v", d.ended)
		}
	}
}
