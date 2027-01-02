package daemon

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"

	"hyla/internal/detect"
	"hyla/internal/labels"
	"hyla/internal/paths"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

// pane is a shell the daemon keeps running in a pseudo-terminal, with a
// terminal emulator of its own (libghostty-vt, headless) that keeps its
// screen and scrollback for the clients that attach later; or a browser
// (info.URL), which the app shows: it has neither, only its place in its
// session and the page the app last told.
type pane struct {
	d   *Daemon
	sid string // the session's it belongs to

	// mu guards the fields below, and orders the output the emulator and
	// the clients get with clients attaching. The emulator's callbacks
	// (OnTitle, OnNotify) run within Feed, with mu held.
	mu   sync.Mutex
	info proto.Pane
	// cellW and cellH are the size of a cell in pixels on the client
	// that last resized the pane, 0 until one did.
	cellW, cellH int
	proc         *ptyProc
	term         *terminal.Terminal
	clients      map[*attachment]struct{}
	// claimer is the client the user claimed the pane in last (claim), nil
	// once it detached; stamp orders the clients' asks and claims.
	claimer  *attachment
	stamp    uint64
	shellPID int
	fgPGID   int
	cwdAt    time.Time

	dirty bool // output since the history on disk
	// seen is what the screen showed when the status last came from it,
	// which a status of other origin (a notification, the user's input)
	// then stands against until the screen shows something else; looked
	// tells that the screen was read since it last changed; idleFrom
	// holds back working going idle (idleHold). lookedProcess is the
	// program the screen was last read under: another one in the pane
	// makes what the last showed no verdict on it; statusByScreen tells
	// that the status is a screen's still, not another source's since.
	seen           detect.State
	looked         bool
	lookedProcess  string
	statusByScreen bool
	idleFrom       time.Time
	// osc finds OSC 7501, 133 and 9;4 in the output; records are the
	// programs' status reports (OSC 7501), by id, and reported tells that
	// one came; progress is the last OSC 9;4 after "9;", as "4;1;40",
	// which only agents' rules read; sawReport tells that an OSC 7501
	// report came since the last full reset, which stops the OSC 9;4
	// mapping until then.
	osc       oscScanner
	records   map[string]proto.Record
	reported  bool
	sawReport bool
	progress  string
	lastTitle string
	// resumeToken signs the pane's OSC 7577 reports; resume is the last
	// accepted resume command, whose owner is its pid, and resumeTimes
	// the last time each owner reported. A full reset leaves them alone.
	resumeToken string
	resume      *resumeRecord
	resumeTimes map[int]int64
	// awaiting tells that the command the pane started with runs, whose
	// end its shell will tell (OSC 133;D, see shellArgs). cmdExit and
	// cmdExitAt are that command's status and when it told it, which an
	// agent's end reads as its own while it is fresh.
	awaiting  bool
	cmdExit   int
	cmdExitAt time.Time
	// restartOnExit tells that the shell restarts when it goes: the agent
	// that ran ended, with agent-exit-restart on, and its pane ends as a
	// shell's does.
	restartOnExit bool
	// switchTo is the session a pane's agent switches to: its shell is
	// being hung up, and the next starts with its command.
	switchTo *switchSession
	closed   bool
	// silentEnd tells close not to note the pane as an ended conversation:
	// a profile load closes sessions it replaces, or discards a failed load.
	silentEnd bool
	// closeWaits makes close wait for the shell to end before returning, as
	// a profile load does before starting the profile's sessions.
	closeWaits bool
	changed    chan struct{} // closed and replaced on every status change
	// framing tells that frames for the clients are due, after output.
	framing bool
	// pocket is the stream HylaPocket reads this pane through, the one
	// client of it; pocketAway is closed when another client takes the
	// pane, which ends that stream (pocket.go).
	pocket     *PocketStream
	pocketAway chan struct{}
	// bg is the command the session runs without a terminal (background.go).
	bg *background
	// subs are the subagents the pane's agent gave its work to, by their
	// ids, as its hook tells them (subagents.go).
	subs          map[string]proto.Subagent
	detectPending bool
}

// headless connects the daemon's emulator to the program: it reads
// nothing (the daemon feeds it), and writes the emulator's answers to the
// program's queries. It is the session's only emulator: clients show its
// frames (terminal.Mirror), and answer nothing but the clipboard's reads it
// forwards them.
type headless struct {
	s      *pane
	closed chan struct{}
	once   sync.Once
}

func (h *headless) Read([]byte) (int, error) {
	<-h.closed
	return 0, io.EOF
}

func (h *headless) Write(p []byte) (int, error) {
	h.s.mu.Lock()
	proc := h.s.proc
	h.s.mu.Unlock()
	if proc != nil {
		proc.Write(p)
	}
	return len(p), nil
}

func (h *headless) Close() error {
	h.once.Do(func() { close(h.closed) })
	return nil
}

func newPane(d *Daemon, sid string, info proto.Pane) (*pane, error) {
	s := &pane{d: d, sid: sid, info: info, clients: map[*attachment]struct{}{}, changed: make(chan struct{})}
	s.info.Progress = -1
	// A browser's pane and a file's have no terminal of their own.
	if s.info.Shown() {
		return s, nil
	}
	if s.info.Cols <= 0 || s.info.Rows <= 0 {
		s.info.Cols, s.info.Rows = 120, 36
	}
	term, err := terminal.New(terminal.Options{
		Conn:       &headless{s: s, closed: make(chan struct{})},
		Scrollback: settings.Load().ScrollbackBytes(),
		// Programs' reads of the clipboard go on to the clients, whose
		// terminals answer them, asking the user as they would.
		ClipboardRead: terminal.ClipboardForward,
		OnTitle:       s.onTitle,
		OnNotify:      s.onNotify,
	})
	if err != nil {
		return nil, err
	}
	term.Resize(s.info.Cols, s.info.Rows)
	term.UseTheme(d.theme.Load())
	s.term = term
	// One token for this terminal, new with it, and no other pane shares
	// it (OSC 7577).
	s.resumeToken = newResumeToken()
	return s, nil
}

// start starts the shell, running command first when set. A command that
// came as one line, as `hyla new -- "npm run dev"` gives it, is run as
// the shell parses it.
func (s *pane) start(command []string, env []string) error {
	return s.startFor(command, env, true)
}

// startArgv starts the shell as start does, but each element of command
// reaches the program as one argument, never as shell source: a resume
// command that reported its own argv (OSC 7577).
func (s *pane) startArgv(command []string, env []string) error {
	return s.startFor(command, env, false)
}

func (s *pane) startFor(command []string, env []string, line bool) error {
	shell := userShell()
	name := shellName(shell)
	bin := s.d.binFirst()
	args := shellArgsFor(shell, bin, command, line)
	if bin != "" && name == "zsh" {
		env = append(env[:len(env):len(env)], zshEnv(bin)...)
	}
	// A program reports how to resume itself only with the token, and
	// only this terminal's (OSC 7577).
	if s.resumeToken != "" {
		env = append(env[:len(env):len(env)], resumeTokenEnv+"="+s.resumeToken)
	}
	dir := s.info.Dir
	if st, err := os.Stat(dir); dir == "" || err != nil || !st.IsDir() {
		dir = paths.Home()
	}
	proc, err := startPTY(ptyOptions{
		Path: shell, Args: args, Dir: dir,
		Env:  s.d.environment(s.sid, s.info.ID, shell, env),
		Cols: s.info.Cols, Rows: s.info.Rows,
		// The pane's terminal answers the console's question of where
		// its cursor is: under a restored pane's history.
		InheritCursor: true,
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.proc = proc
	s.shellPID = proc.PID()
	s.info.PID = s.shellPID
	s.info.Dir = dir
	s.info.Shell = name
	s.info.CommandExit = nil
	s.info.NoEcho = false
	s.awaiting = len(command) > 0 && marksExit(shell)
	s.mu.Unlock()
	go s.pump(proc)
	return nil
}

// pump reads the program's output until it ends.
func (s *pane) pump(proc *ptyProc) {
	buf := make([]byte, 64<<10)
	for {
		n, err := proc.Read(buf)
		if n > 0 {
			s.output(buf[:n])
		}
		if err != nil {
			break
		}
	}
	select {
	case <-proc.exited:
	case <-time.After(time.Second):
		proc.Kill()
		<-proc.exited
	}
	s.exited(proc)
}

func (s *pane) output(p []byte) {
	now := time.Now()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	before := s.info.Status
	if s.term == nil {
		// A browser's pane and a file's have no cells to feed.
		s.mu.Unlock()
		return
	}
	s.osc.scan(p, s.handleOSC, s.fullReset)
	s.term.Feed(p)
	s.dirty = true
	s.info.Activity = now.UnixMilli()
	s.looked = false
	s.frameSoon()
	changed := s.info.Status != before
	s.mu.Unlock()
	if changed {
		s.d.changed()
	}
}

func (s *pane) onTitle(title string) {
	// s.mu is held (see session.mu).
	if s.info.Title != title {
		s.info.Title = title
		if t := labels.ProgramTitle(title); t != "" {
			s.lastTitle = t
		}
		s.looked = false
		s.d.changed()
	}
}

// onNotify takes a program's desktop notification (OSC 9, 777, 99),
// which tells nothing of its status: a program that needs the user says
// so with "hyla report blocked" or "hyla notify". An agent's screen tells
// whether it waits, and its notification only words the wait, as Claude
// Code's "needs your permission"; its "waiting for your input", a while
// after a turn, is dropped. Any other program's goes on to the app as it
// is. s.mu is held.
func (s *pane) onNotify(title, body string) {
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	if body == "" {
		title, body = "", title
	}
	if body == "" {
		return
	}
	if detect.Known(s.info.Agent) {
		if s.info.Status == proto.Waiting {
			s.info.Message = body
			s.d.changed()
		}
		return
	}
	go s.d.notice(proto.Notice{Session: s.sid, Pane: s.info.ID, Title: title, Body: body})
}

// flag marks the pane as needing the user, as "hyla notify" asks; s.mu
// is held.
func (s *pane) flag(title, body string) {
	msg := strings.TrimSpace(body)
	if msg == "" {
		msg = strings.TrimSpace(title)
	}
	s.needsUser(msg)
}

// needsUser marks the session waiting for the user; s.mu is held.
func (s *pane) needsUser(msg string) {
	if s.info.Status == proto.Exited || s.declared() {
		return
	}
	s.setStatus(proto.Waiting)
	if msg != "" {
		s.info.Message = msg
	}
	if !s.viewed() {
		s.info.Unread = true
	}
	s.d.changed()
}

// exited ends the session as its shell exits: a shell the user exited
// closes it, as a terminal's tab closes; one that failed stays, with its
// output, until the user closes or restarts it. A shell that goes because
// its agent ended (restartOnExit) starts the next one at once.
func (s *pane) exited(proc *ptyProc) {
	s.mu.Lock()
	if s.closed || s.proc != proc {
		s.mu.Unlock()
		return
	}
	code := proc.code
	s.proc = nil
	s.dropLive()
	// What ran here is gone, so there is nothing to resume. A pane the
	// daemon closed keeps its record: the terminal ended, not the user.
	s.resume = nil
	s.info.ExitCode = code
	s.info.Process, s.info.Agent, s.info.Runtime, s.info.PID = "", "", "", 0
	if sw := s.switchTo; sw != nil {
		s.info.ExitCode = 0
		s.info.Status, s.info.Since = proto.Idle, time.Now().UnixMilli()
		s.info.Unread, s.info.Message, s.info.Kind, s.info.Progress = false, "", "", -1
		id := s.info.ID
		s.switchTo = nil
		s.mu.Unlock()
		err := s.startArgv(sw.argv, nil)
		s.mu.Lock()
		if err != nil {
			s.d.log.Printf("switching the session of pane %s: %v", id, err)
			s.info.Status, s.info.Unread = proto.Failed, true
			s.info.Message = err.Error()
			s.info.Process, s.info.Agent = "", ""
		} else {
			s.info.Agent, s.info.Process = sw.agent, sw.agent
		}
		s.mu.Unlock()
		s.d.changed()
		return
	}
	again := s.restartOnExit
	s.restartOnExit = false
	if code == 0 && !again {
		s.mu.Unlock()
		s.d.removePane(s.info.ID)
		return
	}
	if !again {
		s.processExited(code, true)
		s.setStatus(proto.Exited)
		if !s.viewed() {
			s.info.Unread = true
		}
	}
	s.mu.Unlock()
	s.d.changed()
	if again {
		// The agent's end said so already: a shell starts where its own
		// went, as a restarted pane's does.
		if err := s.restart(); err != nil {
			s.d.log.Printf("restarting the pane %s after its agent: %v", s.info.ID, err)
		}
	}
}

// processExited tells the screen that a program ended, with its status
// when one told it.
func (s *pane) processExited(code int, told bool) {
	line := "[Process exited]"
	if told {
		line = fmt.Sprintf("[Process exited with code %d]", code)
	}
	if s.term != nil {
		s.term.Feed([]byte("\r\n\x1b[0;2m" + line + "\x1b[0m"))
		s.frame()
	}
}

// restart starts a shell again in a session that exited.
func (s *pane) restart() error {
	s.mu.Lock()
	if s.proc != nil || s.term == nil {
		s.mu.Unlock()
		return fmt.Errorf("session %s is running", s.info.ID)
	}
	banner := "\r\n\x1b[0;2m[Restarted]\x1b[0m\r\n"
	s.term.Feed([]byte(banner))
	s.frame()
	s.setStatus(proto.Idle)
	s.info.Unread, s.info.Message, s.info.ExitCode = false, "", 0
	s.mu.Unlock()
	if err := s.start(nil, nil); err != nil {
		return err
	}
	s.d.changed()
	return nil
}

// close hangs up the shell and frees the session.
func (s *pane) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.pocketAway != nil {
		close(s.pocketAway)
		s.pocketAway = nil
	}
	close(s.changed) // wakes those waiting on it
	s.changed = make(chan struct{})
	clients := s.clients
	s.clients = map[*attachment]struct{}{}
	silent, wait := s.silentEnd, s.closeWaits
	s.mu.Unlock()
	// The conversations store hears of it, as its pane closes, unless this
	// close belongs to a profile load that replaces or discards it.
	if !silent {
		s.d.noteEnded(s)
	}
	for c := range clients {
		c.send(proto.FrameClosed, nil)
		c.finish()
	}
	if s.term != nil {
		s.term.Close()
	}
	s.mu.Lock()
	bg, proc := s.bg, s.proc
	s.mu.Unlock()
	if bg != nil {
		bg.stop()
	}
	if proc != nil {
		proc.Close()
		if wait {
			select {
			case <-proc.exited:
			case <-time.After(2 * time.Second):
				proc.Kill()
				<-proc.exited
			}
		} else {
			go func() {
				select {
				case <-proc.exited:
				case <-time.After(2 * time.Second):
					proc.Kill()
				}
			}()
		}
	}
}

// setBackground records a background command's process, whose end sets
// the session idle, as a program's end does; s.mu must not be held.
func (s *pane) setBackground(cmd *exec.Cmd) {
	s.mu.Lock()
	s.info.Status, s.info.Message, s.info.Since = proto.Working, "", time.Now().UnixMilli()
	s.mu.Unlock()
	s.wake()
	s.d.git.poke(s.info.WorkDir())
	s.d.changed()
}

// bgDone is a background command's end: the session goes idle, and tells
// of a failure.
func (s *pane) bgDone() {
	s.mu.Lock()
	code, err := s.bg.code, s.bg.err
	s.info.ExitCode = code
	if s.closed || code == 0 && err == "" {
		s.setStatus(proto.Idle)
	} else {
		s.setStatus(proto.Failed)
		s.info.Message = "The agent ended with code " + fmt.Sprint(code)
	}
	s.info.Unread = true
	s.mu.Unlock()
	s.d.changed()
}
