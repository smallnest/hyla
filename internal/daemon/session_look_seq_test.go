package daemon

import (
	"strings"
	"testing"
	"time"

	"hyla/internal/detect"
	"hyla/internal/proto"
)

// A shell that takes an agent's place in a pane must not keep the agent's
// verdict. The agent works, so the pane works; the shell then shows its
// prompt, which says nothing of the work: the pane is idle, not working
// for a program that has gone. s.look alone, which reads the screen, is
// the one that tells it when the program changed.
func TestProgramLeavingAgentEndsItsStatus(t *testing.T) {
	if err := detect.Load(); err != nil {
		t.Fatal(err)
	}
	s := testPane(t)
	now := time.Now()
	s.info.Agent, s.info.Title, s.info.Process = "claude", "✳ Claude Code", "claude"
	s.show(claudeScreen(t, "working"))
	s.mu.Lock()
	s.look(now)
	s.mu.Unlock()
	if s.info.Status != proto.Working {
		t.Fatalf("a working screen: %s", s.info.Status)
	}
	// The agent exits and the shell shows its prompt again.
	s.info.Agent, s.info.Process, s.info.Title = "", "zsh", "zsh"
	s.show("~/ai/hyla $ ")
	s.looked = false // what the agent's next output would make it
	s.mu.Lock()
	s.look(now.Add(time.Second))
	st := s.info.Status // read under the lock that look writes it under
	s.mu.Unlock()
	if st != proto.Idle {
		t.Fatalf("a shell took the agent's place: %s, want idle", st)
	}
}

// A program that reports its own status with the Program Status Protocol
// keeps it while it changes the screen: its output is not a screen for the
// detector to judge. The screen may show an agent's, as a harness's does.
func TestDeclaredStatusSurvivesScreenChanges(t *testing.T) {
	if err := detect.Load(); err != nil {
		t.Fatal(err)
	}
	s := testPane(t)
	now := time.Now()
	s.info.Agent, s.info.Title, s.info.Process = "claude", "✳ Claude Code", "claude"
	s.show(claudeScreen(t, "working"))
	s.mu.Lock()
	s.applyReport(proto.Record{ID: "build/test", State: "working", Msg: "run tests"})
	s.mu.Unlock()
	s.mu.Lock()
	s.look(now)
	s.mu.Unlock()
	// The program writes again, and what it writes changes the screen.
	s.show(claudeScreen(t, "blocked"))
	s.looked = false
	s.mu.Lock()
	s.look(now.Add(time.Second))
	st := s.info.Status
	s.mu.Unlock()
	if st != proto.Working {
		t.Fatalf("a declared working status changed to %s", st)
	}
	if !strings.Contains(s.info.Message, "run tests") {
		t.Fatalf("the declared message is gone: %q", s.info.Message)
	}
}

// A tick that changes the pane tells the daemon, after the lock: the tick
// loop sends it no longer, and a change only the tick saw would go unread
// by the clients and the pocket watch. The shell's prompt shows no agent,
// and its program is gone.
func TestTickChangeReachesTheDaemon(t *testing.T) {
	s := testPane(t)
	s.d.pocketWatch = map[*PocketWatch]struct{}{}
	s.d.changeCh = make(chan struct{}, 1)
	w := s.d.PocketWatch()
	go s.d.broadcastLoop()
	t.Cleanup(w.Close)
	s.mu.Lock()
	s.proc = &ptyProc{code: -1}
	s.info.Agent, s.info.Process = "gone", "gone"
	s.mu.Unlock()
	if !s.tick(time.Now()) {
		t.Fatal("the tick saw no change")
	}
	s.mu.Lock()
	proc := s.info.Process
	s.mu.Unlock()
	if proc != "" {
		t.Fatalf("the probe program is still there: %q", proc)
	}
	select {
	case <-w.C:
	case <-time.After(time.Second):
		t.Fatal("the daemon heard nothing of the tick's change")
	}
}
