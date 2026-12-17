package daemon

import (
	"strings"
	"testing"
	"time"

	"hyla/internal/proto"
	"hyla/internal/settings"
)

// A pane whose agent ended ends with it, when agent-exit-restart says so:
// the screen tells what ended, and a shell starts again in the pane.
func TestAgentExitRestartsThePane(t *testing.T) {
	d := agentExitDaemon(t, true)
	p := agentShellPane(t, d)

	endAgent(t, p, 130, true)

	for end := time.Now().Add(10 * time.Second); ; {
		text := p.readText(true, 0)
		if strings.Contains(text, "[Process exited with code 130]") && strings.Contains(text, "[Restarted]") {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the pane's screen, want the two lines:\n%s", text)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// The banner is drawn before the shell starts: wait for the shell.
	for end := time.Now().Add(10 * time.Second); ; {
		p.mu.Lock()
		running, st := p.proc != nil, p.info.Status
		p.mu.Unlock()
		if running {
			if st == proto.Exited {
				t.Errorf("the pane stayed exited")
			}
			return
		}
		if time.Now().After(end) {
			t.Fatal("no shell started again in the pane")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// An agent a shell started tells no status of its own: the pane says it
// ended, and no more.
func TestAgentExitWithoutAStatus(t *testing.T) {
	d := agentExitDaemon(t, true)
	p := agentShellPane(t, d)

	endAgent(t, p, 0, false)

	for end := time.Now().Add(10 * time.Second); ; {
		text := p.readText(true, 0)
		if strings.Contains(text, "[Restarted]") {
			if !strings.Contains(text, "[Process exited]") || strings.Contains(text, "with code") {
				t.Errorf("the screen tells a status it was not given:\n%s", text)
			}
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the pane's screen, want the two lines:\n%s", text)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Without the setting, an agent that ends leaves its shell, and the pane,
// as they were.
func TestAgentExitKeepsThePane(t *testing.T) {
	d := agentExitDaemon(t, false)
	p := agentShellPane(t, d)
	proc := p.proc

	for end := time.Now().Add(10 * time.Second); ; {
		p.mu.Lock()
		p.info.Process, p.info.Agent = "claude", "claude"
		p.mu.Unlock()
		p.tick(time.Now())
		p.mu.Lock()
		ended := p.info.Process == "" && p.info.Agent == ""
		p.mu.Unlock()
		if ended {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the pane never saw its agent go: %s", p.readText(false, 0))
		}
		time.Sleep(20 * time.Millisecond)
	}
	p.mu.Lock()
	again, same := p.restartOnExit, p.proc == proc
	p.mu.Unlock()
	if again || !same {
		t.Errorf("the pane ended with its agent: restart %v, same shell %v", again, same)
	}
	if text := p.readText(true, 0); strings.Contains(text, "[Process exited") {
		t.Errorf("the screen tells of an end:\n%s", text)
	}
}

// agentExitDaemon is a daemon whose shell is /bin/sh, with
// agent-exit-restart as the test wants it.
func agentExitDaemon(t *testing.T, restart bool) *Daemon {
	t.Helper()
	d := testDaemon(t)
	set := settings.Load()
	set.Shell = "/bin/sh"
	set.AgentExitRestart = restart
	if err := settings.Save(set); err != nil {
		t.Fatal(err)
	}
	settings.Reload()
	t.Cleanup(func() {
		set := settings.Load()
		set.AgentExitRestart = false
		settings.Save(set)
		settings.Reload()
	})
	return d
}

// agentShellPane is a session's pane, running its shell.
func agentShellPane(t *testing.T, d *Daemon) *pane {
	t.Helper()
	s, err := d.create(proto.CreateParams{})
	if err != nil {
		t.Fatal(err)
	}
	p := d.findPane(s.Panes[0].ID)
	if p == nil {
		t.Fatalf("no pane in %+v", s)
	}
	// The shell starts: the pane has a program of its own before the test
	// makes it an agent's.
	for end := time.Now().Add(10 * time.Second); ; {
		p.mu.Lock()
		running := p.proc != nil
		p.mu.Unlock()
		if running {
			return p
		}
		if time.Now().After(end) {
			t.Fatalf("no shell started in the pane")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// endAgent makes the pane as one whose agent just went, with the status a
// command of its own told, or none, and ticks until the pane ends with it.
func endAgent(t *testing.T, p *pane, code int, told bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; {
		p.mu.Lock()
		p.info.Process, p.info.Agent = "claude", "claude"
		if told {
			p.cmdExit, p.cmdExitAt = code, time.Now()
		}
		p.mu.Unlock()
		p.tick(time.Now())
		p.mu.Lock()
		again := p.restartOnExit
		p.mu.Unlock()
		if again {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the pane did not end with its agent:\n%s", p.readText(false, 0))
		}
		time.Sleep(20 * time.Millisecond)
	}
}
