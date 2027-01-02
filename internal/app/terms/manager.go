// Package terms owns the app's attached terminals: entries, the LRU of
// attached panes, wheel-rest claims, the attach/reattach lifecycle and the
// terminal options derived from settings.
package terms

import (
	"io"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/client"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// Host is what the terminal manager asks of the window app.
type Host interface {
	HostOf(id string) *host.Host
	Settings() *settings.Settings
	Session(id string) *proto.Session
	Sessions() []proto.Session
	SelectedID() string
	QuickSessionID() string
	QuickShown() bool
	Focused() bool
	IdleTime() time.Duration
	Shows(id string) bool
	UpdateNow(fn func())
	Main(fn func())
	FocusTerminal()
	Zoom(steps int, reset bool)
	OpenLink(id, link string) bool
	PasteImage(id string, d transfer.Data) bool
	Toast(msg string)
	HasWindow() bool
	InvalidateWindow()
	TerminalChanged(id string)
	FindPane() string
	ClearFindPane(id string)
	TermFamily() string
	Log(format string, args ...any)
}

// Manager owns one app's terminals.
type Manager struct {
	ObserveKey func(ui.Modifiers, ui.Key)
	host       Host

	// Entries is the attached terminal of each pane.
	Entries Registry
	lru     []string
	claimMu sync.Mutex
	claims  map[string]*claimWait
}

// NewManager returns an empty terminal manager for host.
func NewManager(host Host) *Manager {
	return &Manager{host: host, Entries: New()}
}

const maxTerms = 12 // terminals kept attached, most recently shown

// Touch moves a terminal to the front of those kept attached, dropping
// the one shown longest ago past the limit.
func (m *Manager) Touch(id string) {
	m.lru = slices.DeleteFunc(m.lru, func(x string) bool { return x == id })
	m.lru = append(m.lru, id)
	for len(m.lru) > maxTerms {
		m.Drop(m.lru[0])
	}
}

func (m *Manager) Drop(id string) {
	m.claimMu.Lock()
	cw := m.claims[id]
	delete(m.claims, id)
	m.claimMu.Unlock()
	if cw != nil {
		cw.t.Stop()
	}
	if e := m.Entries[id]; e != nil {
		if e.Term != nil {
			e.Term.Close()
		}
		if e.Stream != nil {
			e.Stream.Close()
		}
		delete(m.Entries, id)
		m.host.TerminalChanged(id)
	}
	if m.host.FindPane() == id {
		m.host.ClearFindPane(id)
	}
	m.lru = slices.DeleteFunc(m.lru, func(x string) bool { return x == id })
}

// DropAll drops every attached terminal.
func (m *Manager) DropAll() {
	for id := range m.Entries {
		m.Drop(id)
	}
}

// DropWhere drops every attached terminal for which match returns true.
func (m *Manager) DropWhere(match func(id string) bool) {
	for id := range m.Entries {
		if match(id) {
			m.Drop(id)
		}
	}
}

// EnsureTerm attaches a terminal to a session, unless one is.
func (m *Manager) Ensure(id string) {
	h := m.host.HostOf(id)
	if h == nil || m.Entries[id] != nil || h.Conn != host.StateReady || m.host.Shows(id) {
		return
	}
	e := &Entry{Started: time.Now()}
	m.Entries[id] = e
	m.host.TerminalChanged(id)
	dialer := h.Dialer()
	g := &Gated{Ready: make(chan struct{})}
	o := m.TermOptions(id, g)
	// The terminal shows hylad's frames: hylad's terminal is the
	// session's, ours shows what it shows, cell for cell, and lays out
	// nothing of the program's own. It takes the sizes hylad's does,
	// between the frames of one size and the next.
	o.ResizeByConn = true
	go func() {
		stream, err := client.AttachVia(dialer, id)
		if err != nil {
			m.host.Log("pane %s: attach failed: %v", id, err)
			m.attachFailed(id, e, err)
			return
		}
		m.host.Log("pane %s: attached", id)
		g.Stream = stream
		term, err := terminal.New(o)
		if err != nil {
			m.host.Log("pane %s: its terminal failed: %v", id, err)
			stream.Close()
			m.attachFailed(id, e, err)
			return
		}
		term.Resize(stream.Welcome.Cols, stream.Welcome.Rows)
		stream.OnResized = term.Resize
		close(g.Ready)
		m.host.Main(func() {
			if m.Entries[id] != e {
				term.Close()
				stream.Close()
				return
			}
			e.Term, e.Stream = term, stream
			e.Conn = g
			m.host.TerminalChanged(id)
			// Shown, it takes the size of the view that shows it: the
			// window's (claimShown), or the quick terminal's panel.
			if m.quickShowsPane(id) {
				go stream.Claim()
			} else if s := m.host.Session(m.host.SelectedID()); s != nil && m.here() && slices.Contains(ShownPanes(s), id) {
				go stream.Claim()
			}
			if m.host.SelectedID() == id {
				m.host.FocusTerminal()
			}
			// The daemon closes the stream when the pane goes, or takes it
			// from another client: here the app attaches one again, rather
			// than leave the terminal at "[Disconnected]", taking no input.
			go m.Watch(id, e, termEnded(term, stream))
		})
	}()
}

func (m *Manager) attachFailed(id string, e *Entry, err error) {
	m.host.Main(func() {
		if m.Entries[id] == e {
			e.Err = err.Error()
			m.host.TerminalChanged(id)
		}
	})
}

// termEnded is a terminal's end, or its stream's: either says that the
// pane's stream, which the daemon closed, is over.
func termEnded(term *terminal.Terminal, stream *client.Stream) <-chan struct{} {
	ended := make(chan struct{})
	go func() {
		select {
		case <-term.Done():
		case <-stream.Gone:
		case <-stream.Done():
		}
		close(ended)
	}()
	return ended
}

// reattachFloor is how long a terminal had to last for another to take its
// place when its stream ended.
const reattachFloor = 250 * time.Millisecond

// watchTerm drops a pane's terminal when its stream ended, and attaches one
// again while the pane still runs a terminal: a terminal whose stream the
// daemon closed takes no input, and the screen it shows would stay as it
// was. The scrollback the terminal kept goes with it, and the pane's screen
// comes back from hylad, which keeps it.
func (m *Manager) Watch(id string, e *Entry, ended <-chan struct{}) {
	<-ended
	m.host.Main(func() {
		if m.Entries[id] != e {
			m.host.Log("pane %s: its stream ended, and another terminal had taken its place", id)
			return
		}
		there := m.Pane(id) != nil
		// A stream that ended at once ended for a reason attaching again
		// would meet again: the pane's going, or the daemon's.
		again := there && time.Since(e.Started) >= reattachFloor
		m.host.Log("pane %s: its stream ended after %s; the pane is %v, attach again %v",
			id, time.Since(e.Started).Round(time.Millisecond), there, again)
		m.Drop(id)
		if again {
			m.Ensure(id)
		}
	})
}

// termPane is a pane the app still knows that runs a terminal, nil when it
// is gone, or shows a page, a file, a timeline or the subagents.
func (m *Manager) Pane(id string) *proto.Pane {
	sessions := m.host.Sessions()
	for i := range sessions {
		if p := sessions[i].PaneByID(id); p != nil && !p.Shown() {
			return p
		}
	}
	return nil
}

// hereIdle is how long after the user's last input, on the keyboard or
// mouse, they are taken to be at this machine still; awayIdle how long
// without it they are taken to have gone, as to another machine's app.
const (
	hereIdle = 2 * time.Second
	awayIdle = 5 * time.Second
)

// here reports whether the user is at this window: it is focused, and
// they used the machine just now. A window stays focused on a machine the
// user left, whose app then moves its panes without them, as when the
// session it showed closed: the idle time the system tells says they
// left. A system that tells none leaves it to the window's focus.
func (m *Manager) here() bool {
	if !m.host.Focused() {
		return false
	}
	return m.host.IdleTime() < hereIdle
}

// claimShown gives the panes the window shows the window's sizes, which
// another machine's app may have taken (client.Stream.Claim), while the
// user is here.
func (m *Manager) ClaimShown() {
	// The quick terminal's panel shows its own session, whose panes take the
	// panel's size as the window's do.
	if q := m.host.Session(m.host.QuickSessionID()); m.host.QuickShown() && q != nil {
		for _, id := range ShownPanes(q) {
			if e := m.Entries[id]; e != nil && e.Stream != nil {
				go e.Stream.Claim()
			}
		}
	}
	s := m.host.Session(m.host.SelectedID())
	if s == nil || !m.here() {
		return
	}
	for _, id := range ShownPanes(s) {
		if e := m.Entries[id]; e != nil && e.Stream != nil {
			go e.Stream.Claim()
		}
	}
}

// watchReturn claims the panes the window shows as the user comes back
// to this machine after a while away, as at another machine's app, which
// sized them for its own window: they need not type in them or move into
// them for this window to show them whole.
func (m *Manager) WatchReturn() {
	away := false
	for range time.Tick(time.Second) {
		switch idle := m.host.IdleTime(); {
		case idle >= awayIdle:
			away = true
		case away && idle < hereIdle:
			away = false
			m.host.UpdateNow(m.ClaimShown)
		}
	}
}

func (m *Manager) TermFont() terminal.Font {
	f := terminal.Font{Family: m.host.TermFamily(), Size: m.host.Settings().FontSize, Weight: m.host.Settings().FontWeight,
		CellWidth: m.host.Settings().CellWidth, LineHeight: m.host.Settings().LineHeight, Thicken: m.host.Settings().Thicken}
	f.Features = m.FontFeatures()
	return f
}

// fontFeatures are the terminals' OpenType features, as terminal.Font
// takes them: ligatures off unless they're wanted, then the user's
// font-feature, which win over them for the tags they name.
func (m *Manager) FontFeatures() []string {
	var fs []string
	if !m.host.Settings().Ligatures {
		for _, tag := range []string{"calt", "liga", "dlig"} {
			if !slices.ContainsFunc(m.host.Settings().FontFeatures, func(f string) bool { return featureTag(f) == tag }) {
				fs = append(fs, "-"+tag)
			}
		}
	}
	return append(fs, m.host.Settings().FontFeatures...)
}

// featureTag is the tag of a feature as terminal.Font takes it.
func featureTag(f string) string {
	tag, _, _ := strings.Cut(strings.TrimLeft(f, "+-"), "=")
	return tag
}

// uiFeatures converts features as terminal.Font takes them, as -calt,
// into the list ui.Span.Features takes, as calt=0.
func UIFeatures(fs []string) string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		if tag, ok := strings.CutPrefix(f, "-"); ok {
			f = tag + "=0"
		} else {
			f = strings.TrimPrefix(f, "+")
		}
		out = append(out, f)
	}
	return strings.Join(out, ",")
}

// termThemes returns the terminal's colors in light and dark windows:
// hyla's, on the card's color, or a Ghostty theme of the user's choice.
func (m *Manager) TermThemes() (light, dark *terminal.Theme) {
	pick := func(name string, def *terminal.Theme) *terminal.Theme {
		if name == "" || name == "hyla" {
			return def
		}
		if t, err := theme.TerminalTheme(name); err == nil {
			return t
		}
		return def
	}
	return pick(m.host.Settings().LightTheme, theme.LightTermFor(m.host.Settings().Background)), pick(m.host.Settings().DarkTheme, theme.DarkTermFor(m.host.Settings().Background))
}

// commandKeys are the keys that, with ⌘ alone on a Mac, send the program a
// control byte, as Ghostty's do.
var commandKeys = map[ui.Key]byte{
	ui.KeyBackspace: 0x15, // Control+U, kill-line
	ui.KeyLeft:      0x01, // Control+A, beginning-of-line
	ui.KeyRight:     0x05, // Control+E, end-of-line
}

func (m *Manager) TermOptions(id string, conn *Gated) terminal.Options {
	light, dark := m.TermThemes()
	o := terminal.Options{
		Conn:          conn,
		Font:          m.TermFont(),
		Theme:         light,
		DarkTheme:     dark,
		Cursor:        map[string]terminal.CursorStyle{"block": terminal.CursorBlock, "bar": terminal.CursorBar, "underline": terminal.CursorUnderline}[m.host.Settings().Cursor],
		NoBlink:       !m.host.Settings().CursorBlink,
		OptionAsAlt:   m.host.Settings().OptionAsAlt,
		ClipboardRead: map[string]terminal.ClipboardAccess{"ask": terminal.ClipboardAsk, "allow": terminal.ClipboardAllow, "deny": terminal.ClipboardDeny}[m.host.Settings().Clipboard],
		RightClick:    map[string]terminal.RightClickAction{"menu": terminal.RightClickContextMenu, "paste": terminal.RightClickPaste, "copyOrPaste": terminal.RightClickCopyOrPaste}[m.host.Settings().RightClick],
		// The pane's card shows under it, dimmed when the user is in
		// another pane.
		Transparent: true,
		// Text lines up with the pane's title; a full-screen program's
		// colors reach the card's edges.
		Padding:      terminal.Padding{X: 16, Y: 6},
		PaddingColor: terminal.PaddingExtend,
		// Text a program colored for the other appearance, as a dark
		// theme's light grays on a light one, stays legible.
		MinimumContrast:  m.host.Settings().MinContrast,
		ScrollMultiplier: terminal.ScrollMultiplier{Precision: m.host.Settings().ScrollPrecision, Discrete: m.host.Settings().ScrollDiscrete},
		// The scrollback-limit hylad's copy keeps, never the terminal's
		// default, 10 MB, which would keep more here than there.
		Scrollback: m.host.Settings().ScrollbackBytes(),
		// Every terminal zooms together, and the size is remembered.
		OnZoom: func(z terminal.Zoom) bool {
			m.host.Zoom(z.Steps, z.Reset)
			return true
		},
		// ⌘K and the context menu's Clear clear hylad's terminal, the
		// session's: cleared here alone, hylad's next frames, drawn from a
		// screen still full, would put rows back wrong.
		OnClear: func(terminal.Clear) bool {
			conn.Clear(proto.ClearScreen)
			return true
		},
		// ⌘⌫ clears the line the shell is on, and ⌘← and ⌘→ go to its
		// start and end, as in Ghostty: they send Control+U, Control+A and
		// Control+E, which shells take as kill-line, beginning-of-line and
		// end-of-line.
		OnKey: func(mods ui.Modifiers, key ui.Key) bool {
			if m.ObserveKey != nil {
				m.ObserveKey(mods, key)
			}
			if runtime.GOOS != "darwin" || mods != ui.Super {
				return false
			}
			b, ok := commandKeys[key]
			if !ok {
				return false
			}
			t := m.TermFor(id)
			if t == nil {
				return false
			}
			t.Send([]byte{b})
			return true
		},
		// The wheel, the user's even over a window not focused, tells they
		// are in this pane, which then takes this window's size back from
		// another machine's app (Stream.Claim); it scrolls as it would. A
		// claim goes once the pointer rests, not once a scroll event, which
		// a trackpad sends by the hundred: each asks the host for the
		// stream's size, and its frames hold the terminal up.
		OnScroll: func(int) bool {
			m.ClaimWhenRest(id, conn)
			return false
		},
		OpenLink: func(link string) bool { return m.host.OpenLink(id, link) },
		// An image alone on the clipboard pastes as the path of a file
		// with it, which agents take as an image they attach.
		OnPaste: func(d transfer.Data) bool { return m.host.PasteImage(id, d) },
		// A selection copied as it ends shows nothing else: say so.
		OnCopy: func(_ string, by terminal.CopySource) {
			if by == terminal.CopySelect {
				m.host.Toast(locales.ToastCopiedToClipboard())
				if m.host.HasWindow() {
					m.host.InvalidateWindow()
				}
			}
		},
	}
	if m.host.Settings().CopyOnSelect {
		o.CopyOnSelect = terminal.CopyOnSelectClipboard
	}
	return o
}

// claimWhenRest tells the host the user is in the pane id, as its stream's
// Claim does, once the wheel rests: a wheel's scroll, and every one of a
// trackpad's, comes sooner. Each claim makes the host size the pane to
// this window, and its frames wait for that. A scroll after the last puts
// the claim off, rather than start one of its own to drop.
func (m *Manager) ClaimWhenRest(id string, conn Claimer) {
	m.claimMu.Lock()
	defer m.claimMu.Unlock()
	if m.claims == nil {
		m.claims = map[string]*claimWait{}
	}
	if cw := m.claims[id]; cw != nil {
		cw.t.Reset(ClaimRest)
		return
	}
	cw := &claimWait{}
	cw.t = time.AfterFunc(ClaimRest, func() { m.claimAtRest(id, cw, conn) })
	m.claims[id] = cw
}

// claimAtRest claims the pane id for the wheel's rest cw, if it is still
// the pane's last, on the main thread.
func (m *Manager) claimAtRest(id string, cw *claimWait, conn Claimer) {
	m.host.Main(func() {
		m.claimMu.Lock()
		last := m.claims[id] == cw
		if last {
			delete(m.claims, id)
		}
		m.claimMu.Unlock()
		if !last || m.Entries[id] == nil {
			return
		}
		conn.Claim()
	})
}

// claimWait is a pane's wheel resting, and the timer that ends the rest.
type claimWait struct{ t *time.Timer }

// claimer asks a host for the size of the pane a stream shows.
type Claimer interface{ Claim() error }

// ClaimRest is how long the wheel rests before a pane claims the size: more
// than the least between a trackpad's scroll events, short enough that the
// user, arriving, waits for nothing they see.
const ClaimRest = 150 * time.Millisecond

// quickShowsPane tells whether the quick terminal's panel shows the pane.
func (m *Manager) quickShowsPane(id string) bool {
	if !m.host.QuickShown() {
		return false
	}
	for _, s := range m.host.Sessions() {
		if s.PaneByID(id) != nil {
			return s.ID == m.host.QuickSessionID()
		}
	}
	return false
}

// TermFor returns a pane's terminal, nil when none is attached.
func (m *Manager) TermFor(id string) *terminal.Terminal {
	if e := m.Entries[id]; e != nil {
		return e.Term
	}
	return nil
}

// Gated holds back a stream's frames until its terminal takes the size of
// the first, which then shows the session as it is.
type Gated struct {
	*client.Stream
	Ready chan struct{}
	// held is true while the user's own keys belong to the prompt box,
	// which writes what they run itself.
	held atomic.Bool
}

func (g *Gated) Read(p []byte) (int, error) {
	<-g.Ready
	return g.Stream.Read(p)
}

// Write sends the terminal's own keys to hylad, unless the prompt box
// holds them: the keys of the frame the focus moves could otherwise be
// left behind. hylad's answers to the terminal's queries (DA, DSR, the
// colors) are not the user's, and go as they are.
func (g *Gated) Write(p []byte) (int, error) {
	if g.held.Load() && !terminalReply(p) {
		return len(p), nil
	}
	if g.Stream == nil {
		return 0, io.ErrClosedPipe
	}
	return g.Stream.Write(p)
}

// Hold keeps the user's keys out of the terminal, or lets them go.
func (g *Gated) Hold(on bool) { g.held.Store(on) }

// terminalReply reports whether p is a terminal's answer to a query of
// the pane's program, and not the user's own typing.
func terminalReply(p []byte) bool {
	if len(p) < 3 || p[0] != 0x1b {
		return false
	}
	switch p[1] {
	case '[':
		// The focus reports, and the answers to DA, DSR, CPR and the
		// terminal's own size.
		if len(p) == 3 && (p[2] == 'I' || p[2] == 'O') {
			return true
		}
		switch p[len(p)-1] {
		case 'c', 'R', 'n', 't', 'u', 'm':
			for _, b := range p[2 : len(p)-1] {
				if (b < '0' || b > '9') && b != ';' && b != '?' && b != '>' && b != '=' {
					return false
				}
			}
			return len(p) > 3
		}
		return false
	case ']':
		// The answers to the color queries (OSC 4, 10, 11, 12).
		return len(p) > 4 && (p[2] == '4' || p[2] == '1')
	case 'P':
		// A DCS answer.
		return true
	}
	return false
}

// Hold keeps the user's keys out of a pane's terminal, or lets them go,
// while the prompt box takes them.
func (m *Manager) Hold(id string, on bool) {
	if e := m.Entries[id]; e != nil && e.Conn != nil {
		e.Conn.Hold(on)
	}
}

// ShownPanes returns the panes of a session the window shows, as panes lays
// them out: the zoomed one alone, or the one the user is in without a layout.
func ShownPanes(s *proto.Session) []string {
	p := s.PaneByID(s.Zoomed)
	if p == nil && s.Layout != nil && len(s.Panes) > 1 {
		ids := make([]string, len(s.Panes))
		for i, p := range s.Panes {
			ids[i] = p.ID
		}
		return ids
	}
	if p == nil {
		p = s.FocusPane()
	}
	if p == nil {
		return nil
	}
	return []string{p.ID}
}
