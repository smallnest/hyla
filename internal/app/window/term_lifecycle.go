package window

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/client"
	"hyla/internal/platform"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/panes"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

const maxTerms = 12 // terminals kept attached, most recently shown

// termEntry is a session's terminal in the app: attached to hylad, which
// streams the session to it.
type termEntry struct {
	term    *terminal.Terminal
	stream  *client.Stream
	err     string
	started time.Time
}

// Touch moves a terminal to the front of those kept attached, dropping
// the one shown longest ago past the limit.
func (a *App) Touch(id string) {
	a.Lru = slices.DeleteFunc(a.Lru, func(x string) bool { return x == id })
	a.Lru = append(a.Lru, id)
	for len(a.Lru) > maxTerms {
		a.dropTerm(a.Lru[0])
	}
}

func (a *App) dropTerm(id string) {
	a.claimMu.Lock()
	cw := a.Claims[id]
	delete(a.Claims, id)
	a.claimMu.Unlock()
	if cw != nil {
		cw.t.Stop()
	}
	if e := a.Terms[id]; e != nil {
		if e.term != nil {
			e.term.Close()
		}
		if e.stream != nil {
			e.stream.Close()
		}
		delete(a.Terms, id)
	}
	if a.Find.Pane == id {
		a.Find.Pane = ""
	}
	a.Lru = slices.DeleteFunc(a.Lru, func(x string) bool { return x == id })
}

// EnsureTerm attaches a terminal to a session, unless one is.
func (a *App) EnsureTerm(id string) {
	h := a.hostOf(id)
	if a.Terms[id] != nil || h.Conn != host.StateReady || a.Shows(id) {
		return
	}
	e := &termEntry{started: time.Now()}
	a.Terms[id] = e
	dialer := h.Dialer()
	go func() {
		stream, err := client.AttachVia(dialer, id)
		if err != nil {
			appLog("pane %s: attach failed: %v", id, err)
			a.UpdateNow(func() {
				if a.Terms[id] == e {
					e.err = err.Error()
				}
			})
			return
		}
		appLog("pane %s: attached", id)
		g := &gated{Stream: stream, Ready: make(chan struct{})}
		o := a.TermOptions(id, g)
		// The terminal shows hylad's frames: hylad's terminal is the
		// session's, ours shows what it shows, cell for cell, and lays out
		// nothing of the program's own. It takes the sizes hylad's does,
		// between the frames of one size and the next.
		o.ResizeByConn = true
		term, err := terminal.New(o)
		if err != nil {
			appLog("pane %s: its terminal failed: %v", id, err)
			stream.Close()
			a.UpdateNow(func() {
				if a.Terms[id] == e {
					e.err = err.Error()
				}
			})
			return
		}
		term.Resize(stream.Welcome.Cols, stream.Welcome.Rows)
		stream.OnResized = term.Resize
		close(g.Ready)
		a.UpdateNow(func() {
			if a.Terms[id] != e {
				term.Close()
				stream.Close()
				return
			}
			e.term, e.stream = term, stream
			// Shown, it takes the size of the view that shows it: the
			// window's (claimShown), or the quick terminal's panel.
			if a.quickShowsPane(id) {
				go stream.Claim()
			} else if s := a.session(a.Selected); s != nil && a.here() && slices.Contains(shownPanes(s), id) {
				go stream.Claim()
			}
			if a.Selected == id {
				a.focusTerminal()
			}
			// The daemon closes the stream when the pane goes, or takes it
			// from another client: here the app attaches one again, rather
			// than leave the terminal at "[Disconnected]", taking no input.
			go a.watchTerm(id, e, termEnded(term, stream))
		})
	}()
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
func (a *App) watchTerm(id string, e *termEntry, ended <-chan struct{}) {
	<-ended
	a.main(func() {
		if a.Terms[id] != e {
			appLog("pane %s: its stream ended, and another terminal had taken its place", id)
			return
		}
		there := a.termPane(id) != nil
		// A stream that ended at once ended for a reason attaching again
		// would meet again: the pane's going, or the daemon's.
		again := there && time.Since(e.started) >= reattachFloor
		appLog("pane %s: its stream ended after %s; the pane is %v, attach again %v",
			id, time.Since(e.started).Round(time.Millisecond), there, again)
		a.dropTerm(id)
		if again {
			a.EnsureTerm(id)
		}
	})
}

// appLog writes a line to the app's log, $HYLA_HOME/hyla-app.log, for what
// the code cannot see otherwise, as a pane's terminal that ended: it never
// fails, and says nothing where the log cannot be written.
func appLog(format string, args ...any) {
	path := filepath.Join(proto.Dir(), "hyla-app.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
}

// termPane is a pane the app still knows that runs a terminal, nil when it
// is gone, or shows a page, a file, a timeline or the subagents.
func (a *App) termPane(id string) *proto.Pane {
	for i := range a.St.Sessions {
		if p := a.St.Sessions[i].PaneByID(id); p != nil && !p.Shown() {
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
func (a *App) here() bool {
	if !a.focused {
		return false
	}
	return a.IdleTime == nil || a.IdleTime() < hereIdle
}

// claimShown gives the panes the window shows the window's sizes, which
// another machine's app may have taken (client.Stream.Claim), while the
// user is here.
func (a *App) claimShown() {
	// The quick terminal's panel shows its own session, whose panes take the
	// panel's size as the window's do.
	if q := a.session(a.Prefs.QuickSession); a.quick.Shown && q != nil {
		for _, id := range shownPanes(q) {
			if e := a.Terms[id]; e != nil && e.stream != nil {
				go e.stream.Claim()
			}
		}
	}
	s := a.session(a.Selected)
	if s == nil || !a.here() {
		return
	}
	for _, id := range shownPanes(s) {
		if e := a.Terms[id]; e != nil && e.stream != nil {
			go e.stream.Claim()
		}
	}
}

// watchReturn claims the panes the window shows as the user comes back
// to this machine after a while away, as at another machine's app, which
// sized them for its own window: they need not type in them or move into
// them for this window to show them whole.
func (a *App) watchReturn() {
	away := false
	for range time.Tick(time.Second) {
		switch idle := a.IdleTime(); {
		case idle >= awayIdle:
			away = true
		case away && idle < hereIdle:
			away = false
			a.UpdateNow(a.claimShown)
		}
	}
}

func (a *App) termFont() terminal.Font {
	f := terminal.Font{Family: a.termFamily(), Size: a.settingsIn.FontSize, Weight: a.settingsIn.FontWeight,
		CellWidth: a.settingsIn.CellWidth, LineHeight: a.settingsIn.LineHeight, Thicken: a.settingsIn.Thicken}
	f.Features = a.fontFeatures()
	return f
}

// fontFeatures are the terminals' OpenType features, as terminal.Font
// takes them: ligatures off unless they're wanted, then the user's
// font-feature, which win over them for the tags they name.
func (a *App) fontFeatures() []string {
	var fs []string
	if !a.settingsIn.Ligatures {
		for _, tag := range []string{"calt", "liga", "dlig"} {
			if !slices.ContainsFunc(a.settingsIn.FontFeatures, func(f string) bool { return featureTag(f) == tag }) {
				fs = append(fs, "-"+tag)
			}
		}
	}
	return append(fs, a.settingsIn.FontFeatures...)
}

// featureTag is the tag of a feature as terminal.Font takes it.
func featureTag(f string) string {
	tag, _, _ := strings.Cut(strings.TrimLeft(f, "+-"), "=")
	return tag
}

// uiFeatures converts features as terminal.Font takes them, as -calt,
// into the list ui.Span.Features takes, as calt=0.
func uiFeatures(fs []string) string {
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
func (a *App) termThemes() (light, dark *terminal.Theme) {
	pick := func(name string, def *terminal.Theme) *terminal.Theme {
		if name == "" || name == "hyla" {
			return def
		}
		if t, err := theme.TerminalTheme(name); err == nil {
			return t
		}
		return def
	}
	return pick(a.settingsIn.LightTheme, theme.LightTermFor(a.settingsIn.Background)), pick(a.settingsIn.DarkTheme, theme.DarkTermFor(a.settingsIn.Background))
}

// commandKeys are the keys that, with ⌘ alone on a Mac, send the program a
// control byte, as Ghostty's do.
var commandKeys = map[ui.Key]byte{
	ui.KeyBackspace: 0x15, // Control+U, kill-line
	ui.KeyLeft:      0x01, // Control+A, beginning-of-line
	ui.KeyRight:     0x05, // Control+E, end-of-line
}

func (a *App) TermOptions(id string, conn *gated) terminal.Options {
	light, dark := a.termThemes()
	o := terminal.Options{
		Conn:          conn,
		Font:          a.termFont(),
		Theme:         light,
		DarkTheme:     dark,
		Cursor:        map[string]terminal.CursorStyle{"block": terminal.CursorBlock, "bar": terminal.CursorBar, "underline": terminal.CursorUnderline}[a.settingsIn.Cursor],
		NoBlink:       !a.settingsIn.CursorBlink,
		OptionAsAlt:   a.settingsIn.OptionAsAlt,
		ClipboardRead: map[string]terminal.ClipboardAccess{"ask": terminal.ClipboardAsk, "allow": terminal.ClipboardAllow, "deny": terminal.ClipboardDeny}[a.settingsIn.Clipboard],
		RightClick:    map[string]terminal.RightClickAction{"menu": terminal.RightClickContextMenu, "paste": terminal.RightClickPaste, "copyOrPaste": terminal.RightClickCopyOrPaste}[a.settingsIn.RightClick],
		// The pane's card shows under it, dimmed when the user is in
		// another pane.
		Transparent: true,
		// Text lines up with the pane's title; a full-screen program's
		// colors reach the card's edges.
		Padding:      terminal.Padding{X: 16, Y: 6},
		PaddingColor: terminal.PaddingExtend,
		// Text a program colored for the other appearance, as a dark
		// theme's light grays on a light one, stays legible.
		MinimumContrast:  a.settingsIn.MinContrast,
		ScrollMultiplier: terminal.ScrollMultiplier{Precision: a.settingsIn.ScrollPrecision, Discrete: a.settingsIn.ScrollDiscrete},
		// The scrollback-limit hylad's copy keeps, never the terminal's
		// default, 10 MB, which would keep more here than there.
		Scrollback: a.settingsIn.ScrollbackBytes(),
		// Every terminal zooms together, and the size is remembered.
		OnZoom: func(z terminal.Zoom) bool {
			a.zoom(z.Steps, z.Reset)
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
			if runtime.GOOS != "darwin" || mods != ui.Super {
				return false
			}
			b, ok := commandKeys[key]
			if !ok {
				return false
			}
			t := a.TermFor(id)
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
			a.claimWhenRest(id, conn)
			return false
		},
		OpenLink: func(link string) bool { return a.openLink(id, link) },
		// An image alone on the clipboard pastes as the path of a file
		// with it, which agents take as an image they attach.
		OnPaste: func(d transfer.Data) bool { return a.PasteImage(id, d) },
		// A selection copied as it ends shows nothing else: say so.
		OnCopy: func(_ string, by terminal.CopySource) {
			if by == terminal.CopySelect {
				a.toast(locales.ToastCopiedToClipboard())
				if a.Win != nil {
					a.Win.Invalidate()
				}
			}
		},
	}
	if a.settingsIn.CopyOnSelect {
		o.CopyOnSelect = terminal.CopyOnSelectClipboard
	}
	return o
}

// claimWhenRest tells the host the user is in the pane id, as its stream's
// Claim does, once the wheel rests: a wheel's scroll, and every one of a
// trackpad's, comes sooner. Each claim makes the host size the pane to
// this window, and its frames wait for that. A scroll after the last puts
// the claim off, rather than start one of its own to drop.
func (a *App) claimWhenRest(id string, conn claimer) {
	a.claimMu.Lock()
	defer a.claimMu.Unlock()
	if a.Claims == nil {
		a.Claims = map[string]*claimWait{}
	}
	if cw := a.Claims[id]; cw != nil {
		cw.t.Reset(claimRest)
		return
	}
	cw := &claimWait{}
	cw.t = time.AfterFunc(claimRest, func() { a.claimAtRest(id, cw, conn) })
	a.Claims[id] = cw
}

// claimAtRest claims the pane id for the wheel's rest cw, if it is still
// the pane's last, on the main thread.
func (a *App) claimAtRest(id string, cw *claimWait, conn claimer) {
	a.main(func() {
		a.claimMu.Lock()
		last := a.Claims[id] == cw
		if last {
			delete(a.Claims, id)
		}
		a.claimMu.Unlock()
		if !last || a.Terms[id] == nil {
			return
		}
		conn.Claim()
	})
}

// claimWait is a pane's wheel resting, and the timer that ends the rest.
type claimWait struct{ t *time.Timer }

// claimer asks a host for the size of the pane a stream shows.
type claimer interface{ Claim() error }

// claimRest is how long the wheel rests before a pane claims the size: more
// than the least between a trackpad's scroll events, short enough that the
// user, arriving, waits for nothing they see.
const claimRest = 150 * time.Millisecond

// zoom makes every terminal's text bigger or smaller, which Settings
// remembers as the font's size.
func (a *App) zoom(steps int, reset bool) {
	s := a.settingsIn
	s.FontSize = min(max(s.FontSize+float32(steps), 8), 36)
	if reset {
		s.FontSize = settings.Default().FontSize
	}
	if s.FontSize != a.settingsIn.FontSize {
		a.applySettings(s)
	}
}

// openLink opens what a Command+click opens: URLs with the system, and
// file paths printed in the session, relative to its directory, in the
// app that opens them.
func (a *App) openLink(id, link string) bool {
	if strings.Contains(link, "://") {
		return false
	}
	path := a.resolvePath(id, link)
	if path == "" {
		return false
	}
	platform.OpenPath(path)
	return true
}

// resolvePath returns the file a path printed in a pane names, relative to
// the directory of the program that printed it, or "" for no such file.
// id is a pane's, or a session's for its pane in front.
func (a *App) resolvePath(id, link string) string {
	path := panes.Path(link)
	if strings.HasPrefix(path, "~/") || runtime.GOOS == "windows" && strings.HasPrefix(path, `~`) {
		path = filepath.Join(proto.Home(), path[2:])
	}
	if !filepath.IsAbs(path) {
		if dir := a.workDir(id); dir != "" {
			path = filepath.Join(dir, path)
		}
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// workDir returns the working directory of the pane, or of the session's
// pane in front, by id.
func (a *App) workDir(id string) string {
	for i := range a.St.Sessions {
		if p := a.St.Sessions[i].PaneByID(id); p != nil {
			return p.WorkDir()
		}
	}
	if s := a.session(id); s != nil {
		return s.WorkDir()
	}
	return ""
}
