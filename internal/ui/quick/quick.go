package quick

import (
	"hyla/internal/paths"

	"log"
	"math"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/actions"
	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/paints"
	"hyla/internal/ui/panes"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// The quick terminal is a floating window, as Rex's terminal is: a share of
// the screen with the pointer, centered on it, over every app, full-screen
// ones included. It shows a session's panes as the window does, their headers
// telling the shell, its directory, and the ways to split, zoom and close
// them, so that it works without the app's menu, which a panel never makes
// active. Its global shortcut shows it, and pressed again hides it. The
// session runs in this machine's hylad, as the window's do, so it keeps
// running as it hides, as Hyla quits and as it updates; the sidebar lists it
// with the others, and the window leaves the session's card to the panel
// while it shows.

const (
	// Action is the action that toggles the quick terminal.
	Action = "quickTerminal.toggle"
	// The panel takes a share of the work area of the display with the
	// pointer, centered on it, and never less than this.
	quickW, quickH = 0.72, 0.68
	quickMinW      = 480
	quickMinH      = 320
	// quickRadius rounds the panel as it rounds a pane's card, which fills
	// it. quickSettle is how far it drops in as it shows.
	quickRadius = 14
	quickSettle = 10
	quickSlide  = 180 * time.Millisecond

	// quickErrDelay is how long the panel shows a spinner before an error,
	// so that its window comes up first.
	quickErrDelay = 150 * time.Millisecond
)

// State is the quick terminal's state, on the main thread.
type State struct {
	Win      *mygo.Window   // the panel, made as it first shows
	Shown    bool           // shown, or sliding down
	Big      bool           // as big as the window, or sliding back
	Back     mygo.Rectangle // where it goes back to: the frame it grew from
	Creating bool           // its session is being made
	Err      string         // why there is no session
	ErrAt    time.Time      // when the error shows, the panel coming up first
	// WantFocus asks the view to give the keyboard to the pane the session
	// is in, once the panes are its own.
	WantFocus bool
	// Keys is the global shortcut registered, and Asked what the settings
	// asked for last, which failed when it is not Keys.
	Keys, Asked string
	Slides      atomic.Int64 // counts slides: the last one moves the panel
}

// ApplyGlobalShortcuts registers the quick terminal's shortcut as the
// settings say: none while the user types a shortcut in Settings, which
// would else toggle the terminal rather than record.
func ApplyGlobalShortcuts(a App) {
	q := a.Quick()
	want := ""
	if a.Recording() == "" {
		act, _ := actions.Find(Action)
		want = actions.Keys(act, a.Settings().Shortcuts)
	}
	if want == q.Asked {
		return
	}
	q.Asked = want
	if q.Keys != "" {
		mygo.GlobalShortcut.Unregister(q.Keys)
		q.Keys = ""
	}
	if want == "" {
		return
	}
	if err := mygo.GlobalShortcut.Register(want, func() { Toggle(a) }); err != nil {
		log.Println("hyla: quick terminal:", err)
		a.Toast(locales.ToastGlobalShortcutFailed(actions.Glyphs(want), err.Error()))
		return
	}
	q.Keys = want
}

// Toggle shows the quick terminal, or hides it.
func Toggle(a App) {
	if a.Quick().Shown {
		Hide(a)
	} else {
		Show(a)
	}
}

// session returns the session the quick terminal shows, nil while it has
// none: hylad lost it, or the user closed it.
func session(a App) *proto.Session {
	s := a.SessionOf(a.QuickSession())
	if s == nil || a.HostOf(s.ID) != a.LocalHost() {
		return nil
	}
	return s
}

// Show shows the panel, starting its session first when it has none.
func Show(a App) {
	q := a.Quick()
	if q.Win == nil {
		makeQuick(a)
	}
	q.Err, q.ErrAt = "", time.Time{}
	if session(a) == nil {
		makeSession(a)
	}
	for _, p := range session(a).Panes {
		a.EnsureTerm(p.ID)
	}
	r := quickFrame(a)
	q.Shown, q.WantFocus = true, true
	// It comes at the frame it keeps, as it came the first time: the
	// window's, which it grew to, is not the frame it shows in.
	q.Big = false
	slideQuick(a, r, r.Y-quickSettle, r.Y, nil)
	q.Win.Show()
	q.Win.Focus()
	a.ReportView()
}

// quickFrame is where the quick terminal shows: a share of the work area of
// the display with the pointer, centered on it, or the size the user last
// gave the panel.
func quickFrame(a App) mygo.Rectangle {
	wa := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	w, h := a.QuickSize()
	if w <= 0 || h <= 0 {
		w, h = int(float64(wa.Width)*quickW), int(float64(wa.Height)*quickH)
	}
	return quickPlace(wa, w, h)
}

// quickPlace centers a panel as big as w by h on the work area, which it
// never leaves, and never narrower or shorter than its least.
func quickPlace(wa mygo.Rectangle, w, h int) mygo.Rectangle {
	w = min(max(w, quickMinW), wa.Width)
	h = min(max(h, quickMinH), wa.Height)
	return mygo.Rectangle{X: wa.X + (wa.Width-w)/2, Y: wa.Y + (wa.Height-h)/2, Width: w, Height: h}
}

// Grow takes the panel to the window's frame, where it lies over the window
// as big as it is, or, grown already, back to the frame it grew from: the
// one it came with, which is the one it comes with again.
func Grow(a App) {
	q := a.Quick()
	if q.Big {
		q.Big = false
		if q.Win == nil {
			return
		}
		back := q.Back
		if back.Width <= 0 || back.Height <= 0 {
			back = quickFrame(a)
		}
		q.Win.SetBounds(back)
		return
	}
	q.Big = true
	if q.Win == nil {
		return
	}
	q.Back = q.Win.Bounds()
	to, ok := a.MainFrame()
	if !ok {
		// No window to lie over, as none is open: the panel takes the
		// work area it is on, which is the most there is.
		wa := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
		to = quickPlace(wa, wa.Width, wa.Height)
	}
	q.Win.SetBounds(to)
}

// Hide slides the quick terminal up a little, which gives the keyboard back
// to the app the user was in, and keeps the size it has.
func Hide(a App) {
	q := a.Quick()
	if !q.Shown {
		return
	}
	q.Shown = false
	if q.Win == nil {
		return
	}
	r := q.Win.Bounds()
	// The size it keeps is the one it goes back to, not the window's it
	// grew to: the next time, it comes as it came the first.
	size := r
	if q.Big && q.Back.Width > 0 && q.Back.Height > 0 {
		size = q.Back
	}
	q.Big = false
	if w, h := a.QuickSize(); w != size.Width || h != size.Height {
		a.SetQuickSize(size.Width, size.Height)
	}
	slideQuick(a, r, r.Y, r.Y-quickSettle, q.Win.Hide)
	a.ReportView()
}

// slideQuick moves the panel, as big as r, from the top edge from to to,
// then runs done: at once where the desktop asks for less motion.
func slideQuick(a App, r mygo.Rectangle, from, to int, done func()) {
	q := a.Quick()
	n := q.Slides.Add(1)
	if mygo.Theme.Preferences().ReduceMotion {
		r.Y = to
		q.Win.SetBounds(r)
		if done != nil {
			done()
		}
		return
	}
	r.Y = from
	q.Win.SetBounds(r)
	start := time.Now()
	go func() {
		tick := time.NewTicker(time.Second / 120)
		defer tick.Stop()
		for range tick.C {
			if q.Slides.Load() != n {
				return // another slide took over
			}
			p := min(float64(time.Since(start))/float64(quickSlide), 1)
			ease := 1 - math.Pow(1-p, 3)
			q.Win.SetPosition(r.X, from+int(math.Round(float64(to-from)*ease)))
			if p == 1 {
				if done != nil {
					q.Win.Update(func() {
						if q.Slides.Load() == n {
							done()
						}
					})
				}
				return
			}
		}
	}()
}

// makeQuick makes the quick terminal's panel, hidden.
func makeQuick(a App) {
	q := a.Quick()
	q.Win = mygo.NewWindow(mygo.WindowOptions{
		Title:        locales.ActionQuickTerminal(),
		Panel:        true,
		Hidden:       true,
		Frameless:    true,
		CornerRadius: quickRadius,
		MinWidth:     quickMinW,
		MinHeight:    quickMinH,
		Width:        960,
		Height:       400,
		Content:      ui.View(Panel(a)),
	})
	// Its panes take the size it shows them at, as the window's do, once the
	// frame that laid them out is done.
	q.Win.OnFocus(func() { a.Update(func() { a.ClaimShown() }) })
	// Closing it, as with ⌘W, hides it; a quit closes it with the app.
	q.Win.OnClose(func(e *mygo.CloseEvent) {
		if a.Quitting() {
			return
		}
		e.PreventDefault()
		Hide(a)
	})
}

// makeSession starts the session the quick terminal shows, at home: the one
// of the last run may be among hylad's, which the panel shows as they come.
func makeSession(a App) {
	q := a.Quick()
	if q.Creating {
		return
	}
	h := a.LocalHost()
	if h.Client == nil || h.Conn == host.StateFailed || h.Conn == host.StateVersion {
		// The panel shows that, with Try Again, instead of a spinner that
		// never ends.
		q.Err = h.Err
		if h.Conn != host.StateFailed {
			q.Err = locales.HostNotConnected(h.Label())
		}
		q.ErrAt = time.Now().Add(quickErrDelay)
		return
	}
	q.Creating = true
	cl := h.Client
	go func() {
		var s proto.Session
		err := cl.Call("create", proto.CreateParams{Dir: paths.Home(), Name: locales.ActionQuickTerminal()}, &s)
		q.Win.Update(func() {
			q.Creating = false
			if err != nil {
				q.Err, q.ErrAt = err.Error(), time.Now().Add(quickErrDelay)
				return
			}
			a.AddPending(h, s)
			a.SetQuickSession(s.ID)
			a.SavePrefs()
			a.Update(func() {}) // the sidebar shows it
		})
	}()
}

// Changed follows a state of hylad: a panel whose session was closed, or
// whose pane was, goes with it.
func Changed(a App) {
	q := a.Quick()
	if q.Shown && q.Err == "" && !q.Creating && session(a) == nil {
		Hide(a)
	}
}

// refs is the app as the panel asks for the panes' handles: keys of its own,
// so that a pane's handle is never bound in the window's frames and the
// panel's at once, where a Focus without a window would not know which.
type refs struct{ App }

func (r refs) PaneRef(id string) *ui.Handle { return r.App.PaneRef("quick:" + id) }

// ZoomControl is the panel's zoom button: the panel grows to the window's
// frame and lies over it, and pressed again, goes back to the frame it came
// with, rather than a pane filling the panel alone, which it already does
// while the session has one.
func (r refs) ZoomControl(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	grow := func() { r.App.RunLater(func() { Grow(r.App) }) }
	if r.App.Quick().Big {
		paints.IconButton(c, "zoom", glyph.Unzoom, locales.QuickBack(), pal, grow)
		return
	}
	paints.IconButton(c, "zoom", glyph.Zoom, locales.QuickGrow(), pal, grow)
}

// CloseSession hides the panel when the session closed is its own, whose last
// pane was closed: the quick terminal keeps running as it hides, and its row
// stays in the sidebar, where the user finds it again.
func (r refs) CloseSession(id string, ask bool) {
	if id == r.App.QuickSession() {
		Hide(r.App)
		return
	}
	r.App.CloseSession(id, ask)
}

// Panel is the panel's content: the session's panes, or what keeps them.
func Panel(a App) func(c *ui.Context) { return func(c *ui.Context) { view(a, c) } }

// view is the panel's content: the session's panes, in their layout, or what
// says why there are none.
func view(a App, c *ui.Context) {
	q := a.Quick()
	pal := theme.For(c)
	c.Root().Background(pal.Card)
	s := session(a)
	if s == nil {
		ui.Column(c).Fill().Center().Children(func() {
			if q.Err == "" || time.Now().Before(q.ErrAt) {
				c.After(quickErrDelay)
				ui.Spinner(c)
				return
			}
			a.PaneMessageOfQuick(c, pal, locales.PaneCantShow(), q.Err, locales.CommonTryAgain(), func() {
				q.Err, q.ErrAt = "", time.Time{}
				makeSession(a)
			})
		})
		return
	}
	// A session restored without its layout shows the pane it is in.
	l := s.Layout
	if l == nil {
		p := s.FocusPane()
		if p == nil {
			ui.Column(c).Fill().Center().Children(func() { ui.Spinner(c) })
			return
		}
		l = &proto.Layout{Pane: p.ID}
	}
	ui.Column(c).Fill().Children(func() {
		panes.LayoutNode(refs{a}, c, pal, ui.TitleBar{}, 1, s, l, "quick", true, false, false)
	})
	// The panel's actions, split and zoom and close, run with its own frame:
	// the window's end of frame may never come.
	if a.DrainLater() && q.Win != nil {
		q.Win.Invalidate()
	}
	if q.WantFocus {
		// The panes are the panel's own now: the keyboard goes to the one
		// the session is in.
		q.WantFocus = false
		if p := s.FocusPane(); p != nil {
			a.PaneRef(p.ID).Focus(c)
		}
	}
}
