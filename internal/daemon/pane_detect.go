package daemon

import (
	agentreg "hyla/internal/agents"
	"hyla/internal/detect"
	"hyla/internal/labels"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"path/filepath"
	"strings"
	"time"
)

// idleHold: an agent's screen that stops showing work, without showing
// its prompt either, is idle once it has stayed so this long: a turn's
// spinner line can go between two redraws.
const idleHold = 700 * time.Millisecond

func (s *pane) viewed() bool { return s.d.viewedID() == s.sid }

// setStatus changes the status, waking those waiting on it; s.mu is held.
func (s *pane) setStatus(st proto.Status) {
	prev := s.info.Status
	if prev == st {
		return
	}
	// An agent going to work from idle starts a turn, which a snapshot of
	// its worktree marks; one going on after the user answered it, from
	// waiting, goes on with its turn.
	if st == proto.Working && (prev == proto.Idle || prev == proto.Failed) && len(s.info.Agent) > 0 {
		go s.d.git.snapshot(s, s.info.WorkDir(), time.Now())
	}
	s.info.Status = st
	s.info.Since = time.Now().UnixMilli()
	// wake goes to the caller, after the lock, as the tick sends it: in a
	// tick, nothing under s.mu sends.
	s.d.git.poke(s.info.WorkDir())
	if prev == proto.Working && st == proto.Idle && len(s.info.Agent) > 0 {
		go s.d.autoContextSync(s.sid, s.info.ID, s.info.Agent, s.info.WorkDir())
	}
}

// wake wakes those waiting on the pane; s.mu is held.
func (s *pane) wake() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// tick follows the foreground program and the shell's directory, and ends
// work that went quiet. The changed it returns says that the pane's state
// changed: the caller sends it, after the lock is free.
func (s *pane) tick(now time.Time) (changed bool) {
	s.mu.Lock()
	var dir string
	// hangUp is the shell of a pane an agent's end ends: it goes after the
	// lock, and its pump's exit starts the shell that takes its place.
	var hangUp *ptyProc
	defer func() {
		// Nothing under the lock sends: a subscriber that is busy, or a
		// git follow that waits for its mutex, would hold every pane's.
		s.mu.Unlock()
		if hangUp != nil {
			// The shell goes, and what it started with it, as a terminal
			// that closes hangs up: the pump's exit then starts the shell
			// that takes its place.
			hangUp.Kill()
			hangUp.Close()
		}
		if changed {
			s.wake()
			s.d.git.poke(dir)
			s.d.changed()
		}
	}()
	defer func() {
		if changed {
			dir = s.info.WorkDir()
		}
	}()
	if s.closed || s.info.Status == proto.Exited || s.switchTo != nil {
		return false
	}
	if s.proc != nil {
		if noEcho := s.proc.NoEcho(); noEcho != s.info.NoEcho {
			s.info.NoEcho = noEcho
			changed = true
		}
	}
	if s.proc != nil { // a program runs: a browser's and a file's have none
		pg := s.proc.Foreground()
		s.fgPGID = pg
		proc, agent, runtime := "", "", ""

		if pg != 0 && pg != s.shellPID {
			proc = procName(pg)
			args := procArgs(pg)
			agent = detectAgent(proc, args)
			if proc == "node" || proc == "bun" || proc == "python" || proc == "python3" || proc == "deno" {
				// A script: name it by the script, as "codex", not "node".
				if len(args) > 1 {
					runtime = strings.TrimSuffix(proc, "3")
					proc = strings.TrimSuffix(filepath.Base(args[1]), filepath.Ext(args[1]))
				}
			}
			if agent != "" {
				proc = agent
			}
		}
		if proc == "" && s.info.Process != "" {
			// The program ended: its live reports go with it, and an agent's
			// session is no more to resume.
			// The program ended: its live reports go with it, the pane's
			// status from the screen after them.
			s.dropLive()
			s.statusByScreen = false
			s.progress = ""
			s.lastTitle = ""
			// Nor is a resume record, which only makes sense while its owner
			// runs; the shell's own survives, as a wrapper reports for it.
			if s.resume != nil && s.resume.PID != s.shellPID {
				s.resume = nil
			}
			// The conversations store hears of it, as the pane's agent ends.
			if s.info.AgentSession != nil {
				// This tick holds s.mu: locking it again here would stop
				// the daemon for good.
				s.d.noteEndedLocked(s)
			}
			if s.info.AgentSession != nil {
				s.info.AgentSession = nil
				s.info.AgentSessionID = ""
			}
			// An agent that went ends its pane, when the configuration says
			// so, as a shell that went does: the shell goes with it, and
			// the pump's exit starts the one that takes its place.
			if s.info.Agent != "" && settings.Load().AgentExitRestart {
				code, told := s.commandExit(now)
				s.processExited(code, told)
				s.restartOnExit = true
				hangUp = s.proc
			}
		}
		agentChanged := agent != s.info.Agent
		if proc != s.info.Process || agent != s.info.Agent || runtime != s.info.Runtime {
			if s.info.Agent != "" && agent != s.info.Agent {
				// Another agent starts from no progress; the first keeps what
				// it showed before it was told.
				s.progress = ""
			}
			s.info.Process, s.info.Agent, s.info.Runtime = proc, agent, runtime
			s.seen, s.looked = "", false
			changed = true
		}
		cwdTick := now.Sub(s.cwdAt) > 1500*time.Millisecond
		if cwdTick || proc == "" && s.info.ProcessDir != "" {
			s.cwdAt = now
			if dir := procCwd(s.shellPID); dir != "" && dir != s.info.Dir {
				s.info.Dir = dir
				changed = true
			}
			// The program's own, from its group's leader, as an agent's that
			// went into a worktree: the shell under it stays where it was.
			pdir := ""
			if proc != "" {
				pdir = procCwd(pg)
			}
			if pdir == s.info.Dir {
				pdir = ""
			}
			if pdir != s.info.ProcessDir {
				s.info.ProcessDir = pdir
				changed = true
			}
		}
		if (agent == "agy" || agent == "antigravity") && pg != 0 && pg != s.shellPID && (cwdTick || agentChanged) {
			if id := procAgyConversation(pg); id != "" && (s.info.AgentSession == nil || s.info.AgentSession.Agent != agent || s.info.AgentSession.ID != id) {
				s.info.AgentSession = &proto.AgentSession{Agent: agent, ID: id}
				s.info.AgentSessionID = id
				changed = true
			}
		}
		if agentChanged && agent != "" && s.info.AgentSession == nil {
			// An agent that starts without Hyla's hook is one that Hyla told
			// nothing: it installs the hook, so that the next one reports its
			// session, and the pane can fork it.
			s.ensureHook(agent)
		}
	}
	if s.look(now) {
		changed = true
	}
	return changed
}

// ensureHook installs the agent's hook, in the background, once a pane
// sees it start without its session: an agent left with a hook it has
// outdated tells nothing either.
func (s *pane) ensureHook(agent string) {
	switch agent {
	case "claude", "codex", "pi", "pigo", "opencode":
	default:
		return
	}
	s.d.mu.Lock()
	if s.d.hooksTried[agent] {
		s.d.mu.Unlock()
		return
	}
	s.d.hooksTried[agent] = true
	s.d.mu.Unlock()
	workDir := s.info.WorkDir()
	d := s.d
	go func() {
		// The tests install nothing: a hook there would write to the
		// user's own agent settings.
		if d.hooksInstall != nil {
			d.hooksInstall(agent)
		}
		d.git.poke(workDir)
	}()
}

// look sets the status from what the screen shows, when it may have
// changed: an agent's from its rules (package detect), any other
// program's from its title, which turns as a spinner while it works. Only
// a change of what shows changes the status, so that a redraw changes
// nothing, as one after a resize; s.mu is held.
func (s *pane) look(now time.Time) bool {
	if s.declared() {
		// What the program declares stands; once it ends, the screen
		// tells again.
		s.seen = ""
		return false
	}
	if s.looked && s.idleFrom.IsZero() || s.info.Status == proto.Exited {
		return false
	}
	if p := s.info.Process; p != s.lookedProcess {
		// Another program is in the pane: what the last one showed says
		// nothing of this one. A shell that took the agent's place then
		// tells nothing, and the pane is idle, not still working. What
		// detect finds for the program before it may be its own, from the
		// last read: only a program that tells by its screen, an agent, is
		// read anew.
		if !detect.Known(s.info.Agent) {
			s.looked, s.seen, s.idleFrom = false, "", time.Time{}
			if prev := s.info.Status; prev == proto.Working || prev == proto.Waiting || s.statusByScreen {
				s.setStatus(proto.Idle)
				s.info.Message = ""
			}
		}
		s.lookedProcess = p
	}
	s.looked = true
	st, visible := detect.Idle, true
	if detect.Known(s.info.Agent) {
		r := detect.Detect(s.info.Agent, detect.Input{Screen: s.screen(), Title: s.info.Title, Progress: s.progress})
		if r.Skip {
			return false
		}
		st, visible = r.State, r.Visible
	} else if meta, ok := agentreg.Provider(s.info.Agent); ok && meta.PluginID != "" && s.d != nil {
		// Delegate dynamic screen classification asynchronously outside s.mu.
		s.d.pluginDetectAsync(s, s.info.Agent, s.screen(), s.info.Title, s.progress, s.info.Process, s.info.WorkDir())
		return false
	} else if labels.TitleBusy(s.info.Title) {
		st = detect.Working
	}
	if st == s.seen {
		s.idleFrom = time.Time{}
		return false
	}
	if st == detect.Idle && !visible && s.info.Status == proto.Working {
		if s.idleFrom.IsZero() {
			s.idleFrom = now
		}
		if now.Sub(s.idleFrom) < idleHold {
			return false
		}
	}
	s.idleFrom = time.Time{}
	s.seen = st
	before := s.info.Status
	s.statusByScreen = true
	switch st {
	case detect.Working:
		s.setStatus(proto.Working)
		s.info.Message = ""
	case detect.Blocked:
		s.needsUser("")
	default:
		if before == proto.Working || before == proto.Waiting {
			s.setStatus(proto.Idle)
			s.info.Message = ""
			if before == proto.Working && !s.viewed() {
				s.info.Unread = true
			}
		}
	}
	return s.info.Status != before
}

// screen returns the text of the screen: the last rows of the terminal's
// text; s.mu is held.
func (s *pane) screen() string {
	if s.term == nil {
		return ""
	}
	text := strings.TrimRight(s.term.Text(), "\n")
	lines := strings.Split(text, "\n")
	return strings.Join(lines[max(0, len(lines)-s.info.Rows):], "\n") + "\n"
}
