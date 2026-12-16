package daemon

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"hyla/internal/detect"
	"hyla/internal/proto"
)

// input writes what the user typed to the program.
// write sends p to the pane's program, as the terminal's paste does, a
// bracketed paste, which the programs that ask for those unwrap and the
// others read as lines typed.
func (s *pane) write(p []byte) {
	const esc = "\x1b[200~"
	s.input(append(append([]byte(esc), p...), 0x1b, '[', '2', '0', '1', '~'))
}

// cutPrefix returns what of s follows p, when p is a directory that s is
// in, as "/api" for "/repo/api" and "/repo": every component of p, never
// a part of one, as "/rep" of "/repo/api".
func cutPrefix(s, p string) (string, bool) {
	p = strings.TrimSuffix(p, "/")
	if s == p {
		return "", true
	}
	if strings.HasPrefix(s, p+"/") {
		return s[len(p):], true
	}
	return "", false
}

// writeRelative writes text into the pane's program, with dir, a
// directory that the paths in it go from, in place of the program's if it
// went elsewhere since: a shell two directories down reads the paths as
// ones of its own directory.
func (s *pane) writeRelative(text, dir string) {
	if dir != "" {
		if now := paneDirOf(s); now.Dir != dir {
			if rest, ok := cutPrefix(now.Dir, dir); ok {
				text = strings.Repeat("cd ..\n", strings.Count(rest, "/")) + text
			}
		}
	}
	s.write([]byte(text))
}

func (s *pane) input(p []byte) {
	s.mu.Lock()
	proc := s.proc
	changed := false
	if len(s.records) > 0 {
		s.dismissFinished()
	}
	// Waiting is over once the user acts, unless the screen still asks,
	// as a permission dialog does until it is answered.
	if s.info.Status == proto.Waiting && !s.declared() && s.seen != detect.Blocked || s.info.Status == proto.Failed {
		s.setStatus(proto.Idle)
		s.info.Message = ""
		changed = true
	}
	if s.info.Unread {
		s.info.Unread = false
		changed = true
	}
	s.mu.Unlock()
	if proc != nil {
		proc.Write(p)
	}
	if changed {
		s.d.changed()
	}
}

// setPage keeps the page a browser pane shows, as the app told it.
func (s *pane) setPage(url, title string) error {
	s.mu.Lock()
	if !s.info.Browser() {
		s.mu.Unlock()
		return fmt.Errorf("pane %s is no browser", s.info.ID)
	}
	changed := s.info.URL != url || s.info.Title != title
	s.info.URL, s.info.Title = url, title
	s.mu.Unlock()
	if changed {
		s.d.save()
		s.d.changed()
	}
	return nil
}

// useTheme gives the panes, and those to come, a client's colors, which
// programs asking about them get: Copilot CLI drew its input box dark on
// a light background, as hylad's terminals answered with a dark theme.
func (d *Daemon) useTheme(t proto.Theme) {
	color := func(c [4]byte) ui.Color { return ui.Color{R: c[0], G: c[1], B: c[2], A: c[3]} }
	th := &terminal.Theme{Foreground: color(t.Foreground), Background: color(t.Background), Cursor: color(t.Cursor)}
	for i, c := range t.Palette {
		th.Palette[i] = color(c)
	}
	d.theme.Store(th)
	d.mu.Lock()
	panes := make([]*pane, 0, len(d.panes))
	for _, p := range d.panes {
		panes = append(panes, p)
	}
	d.mu.Unlock()
	for _, p := range panes {
		if p.term != nil {
			p.term.UseTheme(th)
		}
	}
}

func (s *pane) resize(cols, rows, cellW, cellH int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resizeLocked(cols, rows, cellW, cellH)
}

// ask takes the size a client's terminal fits, which the pane takes when
// the client sizes it (sizer); s.mu is not held.
func (s *pane) ask(c *attachment, cols, rows, cellW, cellH int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.asked = [4]int{cols, rows, cellW, cellH}
	s.stamp++
	c.askedAt = s.stamp
	s.fit()
}

// claim gives the pane's size to the client the user is in, typing in it
// or showing it as they use the machine (proto.FrameClaim): the pane takes
// the size it asked for last, and the sizes others ask for wait until
// they claim it again. A pane has one size, and a layout synced from the
// app the user is in resizes another machine's app's panes too, whose
// sizes would take it.
func (s *pane) claim(c *attachment) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.claimer == c {
		return
	}
	if _, ok := s.clients[c]; !ok {
		return
	}
	// A client that takes the pane takes its terminal from HylaPocket's
	// stream, which ends here and opens a new one (pocketAway).
	s.endPocketStream()
	s.claimer = c
	s.stamp++
	c.claimed = s.stamp
	s.fit()
}

// release gives the pane back to its clients' size, as when the client
// that took it lets it go (HylaPocket's session.disown_block): the client
// the user is in takes it, as one leaving does for those left (detach).
// The phone sized the pane for its own screen, and the desktop showing the
// pane went narrow with it.
func (s *pane) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fit()
}

// sizer returns the client whose size the pane takes: of those that
// asked one, the one claimed in last, else, none claimed, the one that
// asked last. s.mu is held.
func (s *pane) sizer() *attachment {
	var best *attachment
	for c := range s.clients {
		if c.asked[0] <= 0 {
			continue
		}
		if best == nil || c.claimed > best.claimed || c.claimed == best.claimed && c.askedAt > best.askedAt {
			best = c
		}
	}
	return best
}

// fit gives the pane its sizer's size; s.mu is held.
func (s *pane) fit() {
	if c := s.sizer(); c != nil {
		s.resizeLocked(c.asked[0], c.asked[1], c.asked[2], c.asked[3])
	}
}

// resizeLocked resizes the pane's terminal and program; s.mu is held.
func (s *pane) resizeLocked(cols, rows, cellW, cellH int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	if s.closed || s.term == nil {
		return
	}
	if cellW > 0 && cellH > 0 && (cellW != s.cellW || cellH != s.cellH) {
		// The cells' size in pixels: what the program asking the size in
		// pixels gets, and what the client's mouse reports in pixels count
		// in.
		s.cellW, s.cellH = cellW, cellH
		s.term.ResizePixels(s.info.Cols, s.info.Rows, cellW, cellH)
		if s.proc != nil {
			s.proc.Resize(s.info.Cols, s.info.Rows, cellW, cellH)
		}
	}
	if cols == s.info.Cols && rows == s.info.Rows {
		return
	}
	// The clients show what the screen holds at its old size, which
	// their terminals then take the new size with, as this one does.
	s.frame()
	s.info.Cols, s.info.Rows = cols, rows
	s.term.Resize(cols, rows)
	if s.proc != nil {
		s.proc.Resize(cols, rows, s.cellW, s.cellH)
	}
	// Where this terminal took the size, which the clients' take there
	// too (proto.FrameResized), then what it shows at it.
	for c := range s.clients {
		c.send(proto.FrameResized, proto.ResizePayload(cols, rows))
	}
	s.frame()
}

// clear clears the session's terminal as a client's user asked
// (proto.FrameClear): proto.ClearScreen, the scrollback and the screen
// above the cursor's line, which moves to the top with the shell's prompt,
// but for a full-screen program's screen, which it leaves alone; or
// proto.ClearScrollback. The clients show it with the next frame.
func (s *pane) clear(what byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.term == nil {
		return
	}
	switch what {
	case proto.ClearScreen:
		if !s.term.ClearScreen() {
			return
		}
		if s.proc != nil {
			s.proc.ClearScreen()
		}
	case proto.ClearScrollback:
		s.term.ClearScrollback()
	default:
		return
	}
	s.dirty = true
	s.looked = false
	s.frameSoon()
}

// frameDelay is how long frames wait after output, for more of it: a
// program's redraw comes in pieces.
const frameDelay = 4 * time.Millisecond

// frameSoon sends the clients a frame shortly; s.mu is held.
func (s *pane) frameSoon() {
	// The pocket stream wakes at once: its mirror reads the terminal's
	// record of changes, which goes to whichever mirror reads it first, so
	// a delayed read can miss what this one sees. It wakes whether or not
	// app clients are attached.
	s.pocketPush()
	if s.framing || len(s.clients) == 0 {
		return
	}
	s.framing = true
	time.AfterFunc(frameDelay, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.framing = false
		s.frame()
	})
}

// frame sends each client what brings its terminal to what this one
// shows, and asks for another frame when a synchronized update holds this
// one back; s.mu is held.
func (s *pane) frame() {
	due := false
	for c := range s.clients {
		f, later := c.mirror.Frame()
		if len(f) > 0 {
			c.send(proto.FrameOutput, f)
		}
		due = due || later
	}
	s.pocketPush()
	if due && !s.framing {
		s.framing = true
		time.AfterFunc(50*time.Millisecond, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.framing = false
			s.frame()
		})
	}
}

// attach registers a client, returning the first frame of its mirror,
// which starts its terminal over from what the session shows; frames
// follow output.
func (s *pane) attach(c *attachment) (first []byte, cols, rows int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.term == nil {
		return nil, 0, 0, false
	}
	m, err := s.term.NewMirror()
	if err != nil {
		return nil, 0, 0, false
	}
	c.mirror = m
	first, _ = m.Frame()
	s.clients[c] = struct{}{}
	return first, s.info.Cols, s.info.Rows, true
}

func (s *pane) detach(c *attachment) {
	s.mu.Lock()
	if _, ok := s.clients[c]; ok {
		delete(s.clients, c)
		c.mirror.Close()
	}
	if s.claimer == c {
		s.claimer = nil
	}
	// The client left, the user's of those left takes the pane, as one
	// left on another machine would show it cut off at the gone one's.
	s.fit()
	s.mu.Unlock()
}

// history returns what to save of the session, when it changed: its
// scrollback and screen down to the cursor (terminal.History), which a
// restore shows above the new shell.
func (s *pane) history(force bool) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.term == nil || !s.dirty && !force {
		return nil
	}
	s.dirty = false
	return s.term.History()
}

// readText returns the session's text: the screen, or with scrollback; a
// browser's is its page's title and URL.
func (s *pane) readText(scrollback bool, lines int) string {
	s.mu.Lock()
	if s.term == nil {
		text := strings.TrimSpace(s.info.Title + "\n" + s.info.URL)
		s.mu.Unlock()
		return text + "\n"
	}
	text := s.term.Text()
	rows := s.info.Rows
	s.mu.Unlock()
	all := strings.Split(strings.TrimRight(text, "\n "), "\n")
	if !scrollback && lines <= 0 {
		lines = rows
	}
	if lines > 0 && len(all) > lines {
		all = all[len(all)-lines:]
	}
	for i, l := range all {
		all[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(all, "\n") + "\n"
}

// attachment is a client attached to a session: its frames go out in
// order through a queue, so that a slow client never holds the session.
type attachment struct {
	conn   net.Conn
	mirror *terminal.Mirror // what its terminal shows of the session's
	// asked is the size its terminal fits (pane.ask), askedAt and claimed
	// when it asked it and the user last claimed the pane in it
	// (pane.stamp); pane.mu guards them.
	asked            [4]int
	askedAt, claimed uint64
	out              chan []byte
	once             sync.Once
	done             chan struct{}
}

func newAttachment(conn net.Conn) *attachment {
	return &attachment{conn: conn, out: make(chan []byte, 8192), done: make(chan struct{})}
}

func (a *attachment) send(kind byte, payload []byte) {
	f := proto.AppendFrames(nil, kind, payload)
	select {
	case a.out <- f:
	case <-a.done:
	default:
		// Too far behind: drop it, and it attaches again, from a first
		// frame.
		a.finish()
	}
}

// finish ends the attachment: the writer flushes what is queued, as a
// closing frame, then closes the connection.
func (a *attachment) finish() {
	a.once.Do(func() { close(a.done) })
}

// write sends the queued frames until the client goes.
func (a *attachment) write() {
	defer a.conn.Close()
	for {
		select {
		case f := <-a.out:
			if _, err := a.conn.Write(f); err != nil {
				a.finish()
				return
			}
		case <-a.done:
			a.conn.SetWriteDeadline(time.Now().Add(time.Second))
			for {
				select {
				case f := <-a.out:
					if _, err := a.conn.Write(f); err != nil {
						return
					}
				default:
					return
				}
			}
		}
	}
}
