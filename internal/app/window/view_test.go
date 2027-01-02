package window

import (
	"encoding/json"
	"fmt"
	"hyla/internal/app/host"
	"hyla/internal/app/terms"
	"hyla/internal/ui/layout"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"hyla/internal/actions"
	"hyla/internal/proto"
	"hyla/internal/ui/panes"
	"hyla/internal/ui/sidebar"

	"hyla/internal/settings"
	"hyla/internal/ui/picker"

	"github.com/egoist/mygo/i18n"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/settings/kit"
	"hyla/locales"
)

// testApp is the app with a session of two panes side by side, a | b,
// and no hylad.
func testApp(t *testing.T) *App {
	t.Helper()
	// The windows' marks and the language are the package's, as the app's:
	// neither outlives a test.
	kit.Reset()
	i18n.SetLocaleFunc(nil)
	home := t.TempDir()
	t.Setenv("HYLA_HOME", home)
	// The configuration too: never the user's.
	t.Setenv("HYLA_CONFIG", filepath.Join(home, "config"))
	t.Setenv("HYLA_NO_KEYCHAIN", "1")
	a := newApp()
	q := newQueueLoop()
	a.loop = q
	t.Cleanup(q.close)
	t.Cleanup(a.shutdownPlugins)
	var l *proto.Layout
	a.St = proto.State{
		Projects: []proto.Project{{ID: "p1", Name: "demo", Dir: "/tmp"}},
		Sessions: []proto.Session{{
			ID: "s1", Project: "p1", Name: "demo",
			Panes: []proto.Pane{
				{ID: "a", Shell: "fish", Dir: "/tmp", Status: proto.Idle, Progress: -1},
				{ID: "b", Shell: "zsh", Dir: "/tmp", Status: proto.Idle, Progress: -1},
			},
			Layout: l.Split("a", "b", "right", 0),
			Focus:  "a",
		}},
	}
	a.StateLoaded, a.Selected = true, "s1"
	a.Local().Loaded = true
	return a
}

// countText is how many of texts show s.
func countText(texts []string, s string) int {
	n := 0
	for _, t := range texts {
		if t == s {
			n++
		}
	}
	return n
}

// shot writes the tester's frame to $HYLA_SHOTS, to look at.
func shot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("HYLA_SHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func testDropApp(t *testing.T) *App {
	t.Helper()
	a := testApp(t)
	a.Local().Conn = host.StateReady
	a.Terms.Entries["a"], a.Terms.Entries["b"] = &terms.Entry{}, &terms.Entry{}
	a.Local().Client, _ = projectClient(t, func(method string, _ json.RawMessage) (any, error) {
		return nil, fmt.Errorf("test daemon rejected %s", method)
	})
	return a
}

func TestSidebarReceivesFolderDrops(t *testing.T) {
	a := testDropApp(t)
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	for _, at := range []ui.Point{{X: 10, Y: 30}, {X: 40, Y: 80}, {X: 40, Y: 120}, {X: 100, Y: 400}, {X: 20, Y: 620}} {
		if !tt.DropFiles(at.X, at.Y, t.TempDir()) {
			t.Errorf("sidebar drop at %v was not received", at)
		}
	}
	if tt.DropFiles(a.Prefs.SidebarWidth+3, 400, t.TempDir()) {
		t.Error("sidebar received a drop outside its visible bounds")
	}
	shot(t, tt, "sidebar-folder-drop-light")
	tt.SetDark(true)
	shot(t, tt, "switch-slide-in")
	tt.Advance(time.Second)
	tt.Frame()
	shot(t, tt, "sidebar-folder-drop-dark")
}

func TestSidebarRejectsUnavailableDrops(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(*App)
	}{
		{"hidden", func(a *App) { a.Prefs.SidebarHidden = true }},
		{"connecting", func(a *App) { a.Local().Conn = host.StateConnecting }},
		{"disconnected", func(a *App) { a.Local().Conn = host.StateFailed }},
		{"no client", func(a *App) { a.Local().Client = nil }},
		{"palette", func(a *App) { a.Pal.Open = true }},
		{"folder picker", func(a *App) { a.Picker = picker.State{Open: true, Host: a.Local()} }},
		{"only remote connected", func(a *App) {
			h := &host.Host{Name: "remote", Conn: host.StateReady, Client: a.Local().Client, Loaded: true}
			a.Machines = append(a.Machines, h)
			a.Owner = map[string]*host.Host{"s1": h, "p1": h, "a": h, "b": h}
			a.Local().Conn, a.Local().Client = host.StateFailed, nil
		}},
		{"confirmation", func(a *App) { a.Confirm = &confirm.Ask{Open: true, Title: "Confirm", Action: "Close"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := testDropApp(t)
			tt := newUITester(t, a.testView, 1100, 640)
			tt.Frame()
			tc.set(a)
			tt.Frame()
			if tt.DropFiles(30, 400, t.TempDir()) {
				t.Errorf("sidebar received a drop while %s", tc.name)
			}
		})
	}
}

func TestSidebarLocalDropWithRemoteSelected(t *testing.T) {
	a := testDropApp(t)
	h := &host.Host{Name: "remote", Conn: host.StateFailed, Loaded: true}
	a.Machines = append(a.Machines, h)
	a.Owner = map[string]*host.Host{"s1": h, "p1": h, "a": h, "b": h}
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	if !tt.DropFiles(30, 400, t.TempDir()) {
		t.Error("local sidebar drop was blocked by the selected remote host")
	}
}

func TestSidebarKeepsTerminalDrops(t *testing.T) {
	a := testDropApp(t)
	term, err := terminal.New(terminal.Options{Conn: idleConn{make(chan struct{})}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	a.Terms.Entries["a"] = &terms.Entry{Term: term}
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	if !tt.DropFiles(400, 340, filepath.Join(t.TempDir(), "image.png")) {
		t.Error("terminal did not receive a file drop while the sidebar target was active")
	}
}

func TestDragPaneToSide(t *testing.T) {
	a := testDropApp(t)
	// The side panel closes: the panes take the window's width here.
	a.Prefs.Side = ""
	tt := newUITester(t, a.testView, 1300, 640)
	tt.Frame()
	grip, ok := tt.Find("zsh")
	if !ok {
		t.Fatalf("no title of pane b; texts %q", tt.Texts())
	}
	// Pick pane b up by its title, and carry it over a's left edge.
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	ar, _ := tt.Find("fish") // pane a's title
	tx, ty := ar.X+10, float32(340)
	tt.Press(x, y)
	for i := 1; i <= 12; i++ {
		f := float32(i) / 12
		tt.Move(x+(tx-x)*f, y+(ty-y)*f)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Split Left") {
		t.Errorf("no preview of a split on the left; texts %q", tt.Texts())
	}
	shot(t, tt, "drag-left")

	// Over a's middle: the panes would swap.
	tt.Move(ar.X+120, 340)
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Swap Panes") {
		t.Errorf("no preview of a swap; texts %q", tt.Texts())
	}
	shot(t, tt, "drag-swap")

	tt.Release(ar.X+120, 340)
	tt.Frame()
	shot(t, tt, "switch-slide-in")
	tt.Advance(time.Second)
	tt.Frame()
	if got := a.St.Sessions[0].Layout.Panes(); !slices.Equal(got, []string{"b", "a"}) {
		t.Fatalf("after the drop, panes %v, want b then a", got)
	}
	if a.focusOf(&a.St.Sessions[0]) != "b" {
		t.Errorf("the pane moved has not the focus")
	}
	shot(t, tt, "dropped")
}

// The sidebar's animation moves the header's title one way only, in
// whole pixels: a title that steps back and forth shakes.
func TestSidebarAnimationMonotonic(t *testing.T) {
	bar := ui.TitleBar{Left: 78, Height: 60}
	for _, width := range []float32{200, 268, 333, 440} {
		prevX := float32(-1)
		prevEdge := float32(-1)
		for i := 0; i <= 20000; i++ {
			ch := layout.For(float32(i)/20000, width, bar)
			x := ch.SideW + ch.MainPad + ch.HeaderPad // the title's left, in the window
			edge := ch.SideW + ch.MainPad             // the card's left edge
			for _, v := range []float32{ch.SideW, ch.MainPad, ch.HeaderPad} {
				if v != float32(int(v)) {
					t.Fatalf("width %v, progress %v: %v is not a whole pixel", width, ch.Shown, v)
				}
			}
			if x < prevX {
				t.Fatalf("width %v, step %d: the title moved back, %v to %v", width, i, prevX, x)
			}
			if edge < prevEdge {
				t.Fatalf("width %v, step %d: the card's edge moved back, %v to %v", width, i, prevEdge, edge)
			}
			prevX, prevEdge = x, edge
		}
		if ch := layout.For(1, width, bar); ch.HeaderPad != 16 || ch.MainPad != 0 || ch.SideW != width {
			t.Errorf("width %v shown: %+v", width, ch)
		}
		if ch := layout.For(0, width, bar); ch.SideW != 0 || ch.MainPad != layout.CardGap {
			t.Errorf("width %v hidden: %+v", width, ch)
		}
	}
}

// The sidebar's animation never holds still before it lands: a frame
// that does not move, then one that does, reads as a stutter.
func TestSidebarAnimationNoHolds(t *testing.T) {
	ease := layout.SidebarMotion.Ease
	frames := int(layout.SidebarMotion.Duration / (time.Second / 60))
	prev := float32(-1)
	for i := 0; i <= frames; i++ {
		w := layout.For(ease(float32(i)/float32(frames)), 268, ui.TitleBar{}).SideW
		if w == prev && w != 268 {
			t.Errorf("frame %d: the sidebar held at %v before landing", i, w)
		}
		prev = w
	}
}

// With the sidebar hidden, only the header at the window's top left
// keeps clear of the traffic lights: a pane under it starts its title
// where any card does.
func TestHeaderPadBelowTopLeft(t *testing.T) {
	a := testApp(t)
	a.Prefs.SidebarHidden = true
	var l *proto.Layout
	a.St.Sessions[0].Layout = l.Split("a", "b", "down", 0)
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	shot(t, tt, "switch-slide-in")
	tt.Advance(time.Second)
	tt.Frame()
	top, ok1 := tt.Find("fish")
	below, ok2 := tt.Find("zsh")
	if !ok1 || !ok2 {
		t.Fatalf("no titles; texts %q", tt.Texts())
	}
	if below.Y <= top.Y {
		t.Fatalf("pane b is not under a: %v, %v", top, below)
	}
	if below.X >= top.X {
		t.Errorf("the title under the top left's starts at %v, as far in as the top left's %v", below.X, top.X)
	}
	shot(t, tt, "header-pad-below")
}

// The window moves from the panes' headers and the gaps around them, and
// not from a press on a pane, which focuses it.
func TestWindowDragRegions(t *testing.T) {
	a := testApp(t)
	// The side panel closes: the panes take the window's width here.
	a.Prefs.Side = ""
	tt := newUITester(t, a.testView, 1300, 640)
	tt.Frame()
	// Pane b's header, past its title: it moves the window, and leaves
	// the focus where it was.
	b, _ := tt.Find("zsh")
	tt.ClickAt(b.X+200, b.Y+b.H/2)
	tt.Frame()
	if f := a.focusOf(&a.St.Sessions[0]); f != "a" {
		t.Errorf("a press on a header's empty stretch moved the focus to %q", f)
	}
	// Pane b's body: it takes the press, and the focus.
	tt.ClickAt(b.X+200, 400)
	tt.Frame()
	if f := a.focusOf(&a.St.Sessions[0]); f != "b" {
		t.Errorf("a press on pane b left the focus on %q", f)
	}
}

// A selection copied as it ends says so; a copy the user asked for, or
// a program's, does not.
func TestCopyOnSelectToast(t *testing.T) {
	a := testApp(t)
	o := a.Terms.TermOptions("a", nil)
	o.OnCopy("x", terminal.CopyUser)
	o.OnCopy("x", terminal.CopyProgram)
	if a.PendingToast != "" {
		t.Errorf("toast %q for a copy that shows itself", a.PendingToast)
	}
	o.OnCopy("x", terminal.CopySelect)
	if a.PendingToast != "Copied to clipboard" {
		t.Errorf("toast %q after copying a selection", a.PendingToast)
	}
}

// The sidebar's + opens the menu that begins work: a session, in a
// project or this machine's home, a project to open, and an SSH host or a
// K8s pod to connect to, which the foot no longer holds as buttons.
func TestSidebarNewSessionMenu(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady
	tt := newUITester(t, a.testView, 1100, 700)
	tt.Frame()
	if err := tt.Click(locales.ActionNewSession()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	want := []string{locales.ActionNewSession(), locales.ActionNewSessionHome(), "-",
		locales.ActionOpenProject(), locales.ActionAddSSHHost(), locales.ActionAddK8sPod()}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("the + menu shows %q, want %q", got, want)
	}
	shot(t, tt, "sidebar-new-session-menu")
	tt.CloseMenu()
}

// The sidebar's foot counts what wants a look, each count going to the
// next session of it, and says nothing while nothing does ($HYLA_SHOTS).
func TestSidebarFooter(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady
	tt := newUITester(t, a.testView, 1100, 700)
	tt.Frame()
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "running") {
			t.Errorf("the foot still says %q", txt)
		}
	}
	base := a.St.Sessions[0]
	add := func(id, name string, st proto.Status, unread bool) {
		s := base
		s.ID, s.Name, s.Status, s.Unread = id, name, st, unread
		a.St.Sessions = append(a.St.Sessions, s)
	}
	add("s2", "deploy", proto.Waiting, true)
	add("s3", "refactor", proto.Working, false)
	add("s4", "tests", proto.Working, false)
	add("s5", "docs", proto.Idle, true)
	tt.Frame()
	shot(t, tt, "switch-slide-in")
	tt.Advance(time.Second)
	tt.Frame()
	shot(t, tt, "sidebar-footer")
	for label, want := range map[string]string{"1 session needs you": "s2", "2 sessions working": "s3", "1 session done, unseen": "s5"} {
		a.Selected = "s1"
		tt.Frame()
		if err := tt.Click(label); err != nil {
			t.Errorf("no %q in the foot: %v", label, err)
			continue
		}
		tt.Frame()
		if a.Selected != want {
			t.Errorf("%q went to %s, want %s", label, a.Selected, want)
		}
	}
}

// The status of a session gives way, while the pointer is on its row, to a
// close button of the same size, so that hovering moves no text; a click
// closes it as the menu does, asking first while a program other than the
// shell runs (confirm-close).
func TestSessionHoverClose(t *testing.T) {
	for _, mode := range []string{"compact", "detailed"} {
		for _, selected := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/selected=%t", mode, selected), func(t *testing.T) {
				a := testApp(t)
				a.settingsIn.SidebarRows, a.settingsIn.ConfirmClose = mode, true
				other := a.St.Sessions[0]
				other.ID, other.Name = "s2", "other session"
				other.Panes = []proto.Pane{{ID: "c", Shell: "fish", Progress: -1}}
				other.Layout, other.Focus = nil, "c"
				a.St.Sessions = append(a.St.Sessions, other)
				id, remaining := "s2", "s1"
				if selected {
					id, remaining = remaining, id
				}
				s := a.session(id)
				s.Name, s.Process, s.Status = "hover target", "claude", proto.Working
				tt := newUITester(t, a.testView, 1100, 640)
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				label := locales.ActionCloseSession()
				if _, ok := tt.Find(label); ok {
					t.Fatal("close button shown without hover")
				}
				before, ok := tt.Find("hover target")
				if !ok {
					t.Fatalf("no session title; texts %q", tt.Texts())
				}
				for range 2 {
					tt.Move(before.X+before.W/2, before.Y+before.H/2)
					tt.Frame()
					if _, ok := tt.Find(label); !ok {
						t.Fatal("hover did not show close button")
					}
					if after, _ := tt.Find("hover target"); after != before {
						t.Fatalf("hover moved title: %v → %v", before, after)
					}
					tt.Move(1000, 600)
					tt.Frame()
					if _, ok := tt.Find(label); ok {
						t.Fatal("close button remained after pointer left")
					}
				}
				tt.Move(before.X+before.W/2, before.Y+before.H/2)
				tt.Frame()
				button, ok := tt.Find(label)
				if !ok {
					t.Fatal("close button did not return")
				}
				shot(t, tt, fmt.Sprintf("session-close-%s-%t", mode, selected))
				tt.Move(button.X+button.W/2, button.Y+button.H/2)
				tt.Frame()
				tt.Press(button.X+button.W/2, button.Y+button.H/2)
				tt.Frame()
				tt.Release(button.X+button.W/2, button.Y+button.H/2)
				tt.Frame()
				// A busy session asks first, as the menu does: one wrong
				// click must not end a working program.
				if a.Confirm == nil || !a.Confirm.Open {
					t.Fatal("closing a busy session from the row did not ask")
				}
				if a.session(id) == nil {
					t.Fatalf("the session closed before the answer")
				}
				a.Confirm.Run()
				a.Confirm = nil
				if a.session(id) != nil || len(a.St.Sessions) != 1 || a.Selected != remaining {
					t.Fatalf("wrong session closed: selected=%q sessions=%v", a.Selected, a.St.Sessions)
				}
			})
		}
	}
}

// A session's tooltip shows below the pointer where it rested, as macOS
// shows tooltips, not centered over the row ($HYLA_SHOTS).
func TestSessionTooltipAtPointer(t *testing.T) {
	for _, dx := range []float32{20, 160} {
		a := testApp(t)
		a.St.Sessions[0].Process = "claude"
		a.St.Sessions[0].Dir = "/Users/someone/dev/hyla"
		tt := newUITester(t, a.testView, 1100, 700)
		tt.Frame()
		r, ok := tt.Find("1") // the project header's count, above the row
		if !ok {
			t.Fatal("no project header")
		}
		x, y := 12+dx, r.Y+r.H/2+34 // the session row's middle
		tt.Move(x, y)
		tt.Advance(2 * time.Second)
		tt.Frame()
		var tip ui.Rect
		found := false
		for _, txt := range tt.Texts() {
			if strings.HasPrefix(txt, "claude · ") {
				tip, found = tt.Find(txt)
			}
		}
		if !found {
			t.Fatalf("dx %g: no tooltip; texts %q", dx, tt.Texts())
		}
		if d := tip.X - x; d < 0 || d > 16 {
			t.Errorf("dx %g: tooltip text at x %g, the pointer at %g", dx, tip.X, x)
		}
		if d := tip.Y - y; d < 12 || d > 36 {
			t.Errorf("dx %g: tooltip text at y %g, the pointer at %g", dx, tip.Y, y)
		}
		shot(t, tt, fmt.Sprintf("session-tooltip-%g", dx))
	}
}

// A hylad of another version of Hyla gets a chip to restart it, which asks
// first while a program runs, as the restart ends it.
func TestRestartStaleDaemon(t *testing.T) {
	a := testApp(t)
	a.Local().Conn, a.Local().DaemonApp = host.StateReady, "1.9.0"
	a.St.Sessions[0].Process = "claude"
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	if err := tt.Click("Restart Service"); err != nil {
		t.Fatalf("no chip to restart hylad: %v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	if a.Confirm == nil || !strings.Contains(a.Confirm.Detail, "Hyla 1.9.0") {
		t.Fatalf("no question before the restart: %+v", a.Confirm)
	}

	a.Confirm, a.Local().DaemonApp = nil, mygo.App.Version()
	tt.Frame()
	if tt.HasText("Restart Service") {
		t.Error("a chip to restart a hylad of this version")
	}
}

// idleConn is a Conn that shows only what a test feeds the terminal.
type idleConn struct{ closed chan struct{} }

func (c idleConn) Read([]byte) (int, error) {
	<-c.closed
	return 0, os.ErrClosed
}
func (c idleConn) Write(b []byte) (int, error) { return len(b), nil }
func (c idleConn) Close() error {
	select {
	case <-c.closed:
	default:
		close(c.closed)
	}
	return nil
}

// Find searches the pane the user is in, its scrollback too: the bar
// counts the matches as one types, Enter and the buttons go through them,
// and Escape closes it, the highlights going; Find Next opens it again
// with the last query.
func TestFindBar(t *testing.T) {
	if testing.Short() {
		t.Skip("downloads libghostty-vt")
	}
	if err := terminal.Load(); err != nil {
		t.Fatal(err)
	}
	a := testApp(t)
	term, err := terminal.New(terminal.Options{Conn: idleConn{make(chan struct{})}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	var b strings.Builder
	for i := range 200 {
		if i%50 == 7 {
			b.WriteString("error: build failed\r\n")
		} else {
			b.WriteString("ok " + strconv.Itoa(i) + "\r\n")
		}
	}
	term.Feed([]byte(b.String()))
	a.Terms.Entries["a"] = &terms.Entry{Term: term}
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	a.run("find.open", nil)
	tt.Frame()
	tt.Type("ERROR")
	for range 50 {
		tt.Frame()
		if s := term.SearchStatus(); !s.Searching && s.Selected > 0 {
			break
		}
	}
	tt.Frame()
	if !tt.HasText("1 of 4") {
		t.Fatalf("no count; texts %q", tt.Texts())
	}
	shot(t, tt, "find")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("2 of 4") {
		t.Errorf("after Enter twice and Shift+Enter; texts %q", tt.Texts())
	}
	if err := tt.Click(a.tip(locales.ActionFindNext(), "find.next")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("3 of 4") {
		t.Errorf("after the button for the next; texts %q", tt.Texts())
	}
	shot(t, tt, "find-scrolled")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if a.Find.Pane != "" || tt.HasText("3 of 4") || term.SearchStatus().Text != "" {
		t.Errorf("Escape left the bar open or the search on: %+v; texts %q", term.SearchStatus(), tt.Texts())
	}
	a.run("find.next", nil)
	tt.Frame()
	tt.Frame()
	if a.Find.Pane != "a" || a.Find.Query != "ERROR" || term.SearchStatus().Text != "ERROR" {
		t.Errorf("Find Next did not search again: %+v, %+v", a.Find.Query, term.SearchStatus())
	}
}

// Command over the path of an image a pane printed, relative to its
// directory, shows the image beside it, until Command is let go of,
// which lets go of the image too.
func TestImagePeek(t *testing.T) {
	if testing.Short() {
		t.Skip("downloads libghostty-vt")
	}
	if err := terminal.Load(); err != nil {
		t.Fatal(err)
	}
	a := testApp(t)
	dir := t.TempDir()
	a.St.Sessions[0].Panes[0].Dir = dir
	f, err := os.Create(filepath.Join(dir, "shot.png"))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 30, 20))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{230, 120, 40, 255}), image.Point{}, draw.Src)
	png.Encode(f, img)
	f.Close()
	term, err := terminal.New(terminal.Options{Conn: idleConn{make(chan struct{})}, OpenLink: func(link string) bool { return a.openLink("a", link) }})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("saved shot.png:3 and notes.txt\r\n"))
	a.Terms.Entries["a"] = &terms.Entry{Term: term}
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	b, ok := tt.Find("Terminal")
	if !ok {
		t.Fatalf("no terminal; texts %q", tt.Texts())
	}
	// Along the first row to the path, Command pressed with the pointer
	// still.
find:
	for y := b.Y; y < b.Y+40; y += 4 {
		for x := b.X; x < b.X+b.W/2; x += 3 {
			tt.Move(x, y)
			tt.HoldModifiers(ui.Cmd)
			if link, _, _ := term.HoveredLink(); link != "" {
				break find
			}
		}
	}
	tt.Frame()
	if link, path, _ := term.HoveredLink(); link != "shot.png:3" || !path {
		t.Fatalf("hovered %q, %v; text %q", link, path, term.Text())
	}
	if want := filepath.Join(dir, "shot.png"); a.Peek.Path != want {
		t.Fatalf("peeks at %q, want %q", a.Peek.Path, want)
	}
	// The decoded image lands, as the window's update would bring it, and
	// shows in the flyout.
	data, _ := os.ReadFile(a.Peek.Path)
	a.Peek.BM, _ = ui.DecodeBitmap(data)
	tt.Frame()
	ft := newUITester(t, a.peekView, panes.MinWidth, 20+panes.Pad+panes.Caption)
	ft.Frame()
	if !ft.HasText("shot.png") || !ft.HasText("30 × 20") {
		t.Fatalf("no preview; texts %q", ft.Texts())
	}
	shot(t, ft, "peek")
	tt.HoldModifiers(0)
	tt.Frame()
	if a.Peek.BM != nil || a.Peek.Path != "" {
		t.Errorf("the preview stays once Command is let go of: %+v", a.Peek)
	}
}

// A split top to bottom, with one side by side inside it, gives every
// split element a key of its own: MyGo panics on two elements with one key
// under one parent, as when a column split made a Row before its Column.
func TestNestedSplitKeys(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	s.Panes = append(s.Panes, proto.Pane{ID: "c", Shell: "bash", Dir: "/tmp", Status: proto.Idle, Progress: -1})
	s.Layout = &proto.Layout{Ratio: 0.5, A: &proto.Layout{Pane: "a"},
		B: &proto.Layout{Row: true, Ratio: 0.5, A: &proto.Layout{Pane: "b"}, B: &proto.Layout{Pane: "c"}}}
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	tt.Frame()
	for _, title := range []string{"fish", "zsh", "bash"} {
		if !tt.HasText(title) {
			t.Errorf("no pane %s; texts %q", title, tt.Texts())
		}
	}
	shot(t, tt, "split-light")
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	shot(t, tt, "split-dark")
}

// A browser pane shows a toolbar over its page, as its header, with an
// address bar that a blank page asks to type in and a new browser pane
// gives the keyboard; it attaches no terminal.
func TestBrowserPane(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	s.Panes[1] = proto.Pane{ID: "b", Dir: "/tmp", URL: proto.BlankURL, Status: proto.Idle, Progress: -1}
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	tt.Frame()
	for _, text := range []string{locales.BrowserBlank()} {
		if !tt.HasText(text) {
			t.Errorf("no %q; texts %q", text, tt.Texts())
		}
	}
	if a.Terms.Entries["b"] != nil {
		t.Error("a browser pane attached a terminal")
	}
	e := a.Webs["b"]
	if e == nil {
		t.Fatal("no browser for pane b")
	}
	// A blank page's address bar takes the keyboard: what is typed there
	// goes to the page, as a URL.
	tt.Type("localhost:5173")
	tt.Frame()
	if e.Address != "localhost:5173" {
		t.Errorf("typed %q into the address bar", e.Address)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.URL != "http://localhost:5173" {
		t.Errorf("went to %q", e.URL)
	}

	// Its toolbar is its header: no title over it, page's or other.
	s = &a.St.Sessions[0]
	s.Panes[1].Title = "Vite App"
	tt.Frame()
	if tt.HasText("Vite App") || tt.HasText("browser") || !tt.HasText(locales.BrowserAddress()) {
		t.Errorf("a browser pane shows a title bar; texts %q", tt.Texts())
	}
	// A new browser pane, in a browser, gives its address bar the
	// keyboard, with what it holds to type over.
	a.setFocus(s, "b")
	a.run("pane.browser", nil)
	tt.Frame()
	tt.Type("kero.sh")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.URL != "https://kero.sh" {
		t.Errorf("Open Location went to %q", e.URL)
	}
	shot(t, tt, "browser")
}

// An address typed in the palette opens in a browser, first of what it
// finds; words find the browser's actions, but open nothing.
func TestPaletteOpensAddress(t *testing.T) {
	a := testApp(t)
	tt := newUITester(t, a.testView, 1100, 640)
	a.OpenPalette()
	tt.Frame()
	tt.Type("localhost:5173")
	tt.Frame()
	// The palette's rows follow its label.
	texts := tt.Texts()
	rows := texts[slices.Index(texts, locales.PaletteLabel())+1:]
	if len(rows) < 2 || rows[0] != locales.PaletteOpenInBrowser() || rows[1] != "http://localhost:5173" {
		t.Fatalf("the address is not the first item; rows %q", rows)
	}
	a.Pal.Query = ""
	tt.Frame()
	tt.Type("web")
	tt.Frame()
	if tt.HasText(locales.PaletteOpenInBrowser()) || !tt.HasText(locales.ActionNewBrowser()) {
		t.Errorf("words: texts %q", tt.Texts())
	}
}

// With focus-follows-mouse, the pointer going into a pane focuses it, but
// a pane that comes under a pointer standing still does not.
func TestFocusFollowsMouse(t *testing.T) {
	a := testApp(t)
	a.settingsIn.FocusFollowsMouse = true
	s := &a.St.Sessions[0]
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	ar, _ := tt.Find("fish") // pane a's title
	br, _ := tt.Find("zsh")  // pane b's
	move := func(x float32) {
		tt.Move(x, 340)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	move(ar.X + 40)
	if got := a.focusOf(s); got != "a" {
		t.Fatalf("over a, focus %q", got)
	}
	move(br.X + 40)
	if got := a.focusOf(s); got != "b" {
		t.Fatalf("into b, focus %q, want b", got)
	}

	// The keyboard takes the focus back to a: b, under the pointer, keeps
	// it from there, as the pointer moves on in it.
	a.setFocus(s, "a")
	tt.Frame()
	move(br.X + 60)
	if got := a.focusOf(s); got != "a" {
		t.Fatalf("moving in b after the keyboard focused a, focus %q", got)
	}

	// The panes swap places under the pointer standing still, and back.
	var l *proto.Layout
	s.Layout = l.Split("b", "a", "right", 0)
	shot(t, tt, "switch-slide-in")
	tt.Advance(time.Second)
	tt.Frame()
	s.Layout = l.Split("a", "b", "right", 0)
	shot(t, tt, "switch-slide-in")
	tt.Advance(time.Second)
	tt.Frame()
	if got := a.focusOf(s); got != "a" {
		t.Fatalf("b came under the pointer standing still, and took the focus")
	}

	// Off, the pointer leaves the focus be.
	a.settingsIn.FocusFollowsMouse = false
	move(ar.X + 40)
	move(br.X + 40)
	if got := a.focusOf(s); got != "a" {
		t.Fatalf("with the setting off, focus %q", got)
	}
}

// writes is a Conn that keeps what the terminal sends to the program.
type writes struct {
	idleConn
	got chan []byte
}

func (w writes) Write(b []byte) (int, error) {
	w.got <- append([]byte(nil), b...)
	return len(b), nil
}

// ⌘⌫, ⌘← and ⌘→ send Control+U, Control+A and Control+E, which clear the
// line and go to its start and end, and only on a Mac, where ⌘ is not the
// terminal's Control.
func TestCommandKeysEditLine(t *testing.T) {
	if testing.Short() {
		t.Skip("downloads libghostty-vt")
	}
	if err := terminal.Load(); err != nil {
		t.Fatal(err)
	}
	a := testApp(t)
	conn := writes{idleConn{make(chan struct{})}, make(chan []byte, 8)}
	term, err := terminal.New(terminal.Options{Conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	a.Terms.Entries["a"] = &terms.Entry{Term: term}
	o := a.Terms.TermOptions("a", nil)
	for _, k := range []struct {
		key  ui.Key
		want string
	}{{ui.KeyBackspace, "\x15"}, {ui.KeyLeft, "\x01"}, {ui.KeyRight, "\x05"}} {
		if took := o.OnKey(ui.Super, k.key); took != (runtime.GOOS == "darwin") {
			t.Fatalf("⌘+%v taken: %v", k.key, took)
		}
		if runtime.GOOS != "darwin" {
			continue
		}
		select {
		case b := <-conn.got:
			if string(b) != k.want {
				t.Errorf("⌘+%v sent %q, want %q", k.key, b, k.want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("⌘+%v sent nothing", k.key)
		}
	}
	for _, k := range []struct {
		mods ui.Modifiers
		key  ui.Key
	}{
		{0, ui.KeyBackspace}, {ui.Super | ui.Shift, ui.KeyBackspace}, {ui.Super, ui.KeyDelete},
		{0, ui.KeyLeft}, {ui.Super | ui.Shift, ui.KeyLeft}, {ui.Super | ui.Alt, ui.KeyRight},
	} {
		if o.OnKey(k.mods, k.key) {
			t.Errorf("%v+%v taken", k.mods, k.key)
		}
	}
}

// A long name in a narrow sidebar ends in an ellipsis: the time beside
// it, and the ⌘ shortcut in its place, show whole.
func TestSidebarRowKeepsTime(t *testing.T) {
	widths := func(name string) (ago, key float32) {
		a := testApp(t)
		a.Prefs.SidebarWidth = minSidebar
		tt := newUITester(t, a.testView, 1100, 640)
		a.St.Sessions[0].Name = name
		a.St.Sessions[0].Since = tt.Now().Add(-3 * time.Hour).UnixMilli()
		tt.Frame()
		r, ok := tt.Find(locales.AgoHours(3))
		if !ok {
			t.Fatalf("%q: no time shown", name)
		}
		tt.HoldModifiers(ui.Cmd)
		tt.Frame()
		k, ok := tt.Find(actions.Glyphs("CmdOrCtrl+1"))
		if !ok {
			t.Fatalf("%q: no shortcut shown", name)
		}
		return r.W, k.W
	}
	t0, k0 := widths("demo")
	t1, k1 := widths("Investigate why the session list truncates long generated titles")
	if t1 < t0 || k1 < k0 {
		t.Errorf("with a long name, the time is %g wide (want %g) and the shortcut %g (want %g)", t1, t0, k1, k0)
	}
}

// A session's name sits RowChildIndent past its project's name.
func TestSessionAlign(t *testing.T) {
	a := testApp(t)
	a.St.Projects[0].Name = "proj"
	a.St.Sessions[0].Name = "sess"
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	p, ok := tt.Find("proj")
	if !ok {
		t.Fatalf("no project name; texts %q", tt.Texts())
	}
	s, ok := tt.Find("sess")
	if !ok {
		t.Fatalf("no session name; texts %q", tt.Texts())
	}
	if want := p.X + layout.RowChildIndent; s.X != want {
		t.Errorf("the session's name starts at %v, want %v (project's %v + %v)", s.X, want, p.X, layout.RowChildIndent)
	}
}

// Dragging a project's name moves it among its host's projects, before
// or after the project it is dropped on.
func TestProjectOrder(t *testing.T) {
	a := testApp(t)
	a.St.Projects = append(a.St.Projects,
		proto.Project{ID: "p2", Name: "two"},
		proto.Project{ID: "p3", Name: "three"})
	a.Prefs.ProjectOrder = []string{"p3", "p1", "p2"}
	ids := func() []string {
		var out []string
		for _, g := range sidebar.HostGroups(a.order(), a.Local()) {
			out = append(out, g.Project.ID)
		}
		return out
	}
	if got := ids(); !slices.Equal(got, []string{"p3", "p1", "p2"}) {
		t.Fatalf("ordered %v", got)
	}
	sidebar.MoveProject(a.order(), sidebar.ProjectDrag{Host: a.Local(), ID: "p1"}, "p3", false)
	if got := ids(); !slices.Equal(got, []string{"p1", "p3", "p2"}) {
		t.Errorf("before p3: %v", got)
	}
	sidebar.MoveProject(a.order(), sidebar.ProjectDrag{Host: a.Local(), ID: "p2"}, "p1", false)
	if got := ids(); !slices.Equal(got, []string{"p2", "p1", "p3"}) {
		t.Errorf("before p1: %v", got)
	}
}

// A project with a session that needs you wears attention's color, as the
// session's status icon does, so that a folded project still tells it;
// while it has none, it keeps its own color.
func TestProjectBadgeAttention(t *testing.T) {
	a := testApp(t)
	a.St.Projects = append(a.St.Projects, proto.Project{ID: "p2", Name: "two"})
	base := a.St.Sessions[0]
	waiting := base
	waiting.ID, waiting.Name, waiting.Project, waiting.Status, waiting.Unread = "s2", "deploy", "p2", proto.Waiting, false
	a.St.Sessions = append(a.St.Sessions, waiting)
	// The sidebar's width, and its first rows below the header.
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	row := func(name string) ui.Rect {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no %q project; texts %q", name, tt.Texts())
		}
		return r
	}
	// The badge of a project is the square left of its name.
	badge := func(name string) color.RGBA {
		r := row(name)
		img := tt.Image()
		x, y := int(r.X)-10, int(r.Y+r.H/2)
		return img.RGBAAt(x, y)
	}
	attention, plain := badge("two"), badge("demo")
	if attention == plain {
		t.Fatalf("the badge of the project that needs you is %v, as the other's", attention)
	}
	// Folded, it keeps attention's color: its sessions are out of sight.
	a.Prefs.Collapsed["demo"] = true
	tt.Frame()
	if folded := badge("two"); folded != attention {
		t.Errorf("the folded badge is %v, was %v", folded, attention)
	}
	// Its color was its place among the projects, which the waiting
	// takes: answered, it takes it back.
	own := color.RGBA{79, 138, 106, 255} // projectBadges[1], p2's place
	for i := range a.St.Sessions {
		if a.St.Sessions[i].ID == "s2" {
			a.St.Sessions[i].Status = proto.Working
		}
	}
	a.Prefs.Collapsed = map[string]bool{}
	tt.Frame()
	if got := badge("two"); got != own {
		t.Errorf("the badge of the project answered is %v, its own %v", got, own)
	}
}

// A project's name dragged onto another project's lower half puts it
// after that project.
func TestProjectDrag(t *testing.T) {
	a := testApp(t)
	a.St.Projects = append(a.St.Projects, proto.Project{ID: "p2", Name: "two"})
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	src, ok := tt.Find("demo")
	if !ok {
		t.Fatalf("no demo project; texts %q", tt.Texts())
	}
	dst, ok := tt.Find("two")
	if !ok {
		t.Fatalf("no two project; texts %q", tt.Texts())
	}
	tt.Press(src.X+10, src.Y+src.H/2)
	for i := 1; i <= 10; i++ {
		f := float32(i) / 10
		x := src.X + 10
		y := src.Y + src.H/2 + (dst.Y+dst.H-4-src.Y-src.H/2)*f
		tt.Move(x, y)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	tt.Release(dst.X+10, dst.Y+dst.H-4)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	if !slices.Equal(a.Prefs.ProjectOrder, []string{"p2", "p1"}) {
		t.Errorf("order %v, want p2 then p1", a.Prefs.ProjectOrder)
	}
}

// dragRow drags the row showing from onto the row showing to, above its
// middle, or below it when below: as the pointer does, a few DIPs at a
// time, then lets go.
func dragRow(t *testing.T, tt *ui.Tester, from, to string, below bool) {
	t.Helper()
	tt.Frame()
	src, ok := tt.Find(from)
	if !ok {
		t.Fatalf("no %q row; texts %q", from, tt.Texts())
	}
	dst, ok := tt.Find(to)
	if !ok {
		t.Fatalf("no %q row; texts %q", to, tt.Texts())
	}
	// A detailed row is RowH2 high, its name on the first line: a point 2
	// DIPs past the name's top is above its middle, 30 past it below.
	y := dst.Y + 2
	if below {
		y = dst.Y + 30
	}
	tt.Press(src.X+10, src.Y+src.H/2)
	for i := 1; i <= 10; i++ {
		f := float32(i) / 10
		tt.Move(src.X+10, src.Y+src.H/2+(y-src.Y-src.H/2)*f)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	tt.Release(src.X+10, y)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
}

// Dragging a session's row moves it among its project's sessions, above
// or below the row it is let go on, and the sidebar keeps that order.
func TestSessionDrag(t *testing.T) {
	a := testApp(t)
	a.St.Sessions[0].Name = "one"
	a.St.Sessions = append(a.St.Sessions,
		proto.Session{ID: "s2", Project: "p1", Name: "two", Created: 200},
		proto.Session{ID: "s3", Project: "p1", Name: "three", Created: 300})
	tt := newUITester(t, a.testView, 1100, 640)
	ids := func() []string {
		var out []string
		for _, g := range sidebar.HostGroups(a.order(), a.Local()) {
			out = append(out, g.Sessions...)
		}
		return out
	}
	// three, let go on one's upper half, goes before it; the sessions it
	// does not pass keep their order.
	dragRow(t, tt, "three", "one", false)
	if got := ids(); !slices.Equal(got, []string{"s3", "s1", "s2"}) {
		t.Errorf("three before one: %v", got)
	}
	if !slices.Equal(a.Prefs.SessionOrder, []string{"s3", "s1", "s2"}) {
		t.Errorf("kept %v, want s3 s1 s2", a.Prefs.SessionOrder)
	}
	// one, let go on two's lower half, goes after it.
	dragRow(t, tt, "one", "two", true)
	if got := ids(); !slices.Equal(got, []string{"s3", "s2", "s1"}) {
		t.Errorf("one after two: %v", got)
	}
	if got := sidebar.VisibleOrder(a.order()); !slices.Equal(got, []string{"s3", "s2", "s1"}) {
		t.Errorf("the sidebar lists %v, want s3 s2 s1", got)
	}
}

// A session drag reorders its project's sessions alone, and the sessions
// of no project, which a project has no id for, have an order of their
// own too.
func TestReorderSession(t *testing.T) {
	a := testApp(t)
	a.St.Projects = append(a.St.Projects, proto.Project{ID: "p2", Name: "two"})
	a.St.Sessions = append(a.St.Sessions,
		proto.Session{ID: "s2", Project: "p1", Created: 200},
		proto.Session{ID: "s3", Project: "p2", Created: 300},
		proto.Session{ID: "s4", Project: "", Created: 400},
		proto.Session{ID: "s5", Project: "", Created: 500})
	order := func() [][]string {
		var out [][]string
		for _, g := range sidebar.HostGroups(a.order(), a.Local()) {
			out = append(out, slices.Clone(g.Sessions))
		}
		return out
	}
	sidebar.ReorderSession(a.order(), sidebar.SessionDrag{Group: "p1", ID: "s1"}, "s2", true)
	// A drag of another group's session, or onto another group, moves
	// nothing.
	sidebar.ReorderSession(a.order(), sidebar.SessionDrag{Group: "p2", ID: "s1"}, "s3", false)
	sidebar.ReorderSession(a.order(), sidebar.SessionDrag{Group: "p1", ID: "s1"}, "s3", false)
	if got := order(); !slices.Equal(got[0], []string{"s2", "s1"}) {
		t.Errorf("p1 holds %v, want s2 s1", got[0])
	}
	if got := order(); !slices.Equal(got[1], []string{"s3"}) {
		t.Errorf("p2 holds %v, want s3", got[1])
	}
	// This machine's sessions of no project drag under "other:<host>".
	sidebar.ReorderSession(a.order(), sidebar.SessionDrag{Group: "other:" + a.Local().Name, ID: "s5"}, "s4", false)
	if got := order(); !slices.Equal(got[2], []string{"s5", "s4"}) {
		t.Errorf("the sessions of no project are %v, want s5 s4", got[2])
	}
}

// The Order choice sorts a project's sessions by created or updated time.
func TestSidebarOrder(t *testing.T) {
	a := testApp(t)
	a.St.Sessions[0].Created, a.St.Sessions[0].Activity = 100, 200
	a.St.Sessions = append(a.St.Sessions,
		proto.Session{ID: "s2", Project: "p1", Created: 200, Activity: 100},
		proto.Session{ID: "s3", Project: "p1", Created: 300, Activity: 400})
	ids := func() []string {
		var out []string
		for _, g := range sidebar.HostGroups(a.order(), a.Local()) {
			out = append(out, g.Sessions...)
		}
		return out
	}
	a.Prefs.SidebarOrder = "created"
	if got := ids(); !slices.Equal(got, []string{"s1", "s2", "s3"}) {
		t.Errorf("created: %v", got)
	}
	a.Prefs.SidebarOrder = "updated"
	if got := ids(); !slices.Equal(got, []string{"s3", "s1", "s2"}) {
		t.Errorf("updated: %v", got)
	}
	a.Prefs.SidebarGroup = "none"
	if got := sidebar.VisibleOrder(a.order()); !slices.Equal(got, []string{"s3", "s1", "s2"}) {
		t.Errorf("flat updated: %v", got)
	}
}

// By Date groups sessions under the day they were created, the newest
// day first.
func TestSidebarDateGroups(t *testing.T) {
	a := testApp(t)
	now := time.Now()
	a.St.Sessions[0].Created = now.UnixMilli()
	a.St.Sessions = append(a.St.Sessions,
		proto.Session{ID: "s2", Project: "p1", Created: now.Add(-24 * time.Hour).UnixMilli()})
	dgs := sidebar.DateGroups(a.order(), a.Local())
	if len(dgs) != 2 {
		t.Fatalf("%d date groups, want 2", len(dgs))
	}
	if !dgs[0].Day.After(dgs[1].Day) {
		t.Errorf("days %v then %v", dgs[0].Day, dgs[1].Day)
	}
	if got := dgs[0].Sessions[0]; got != "s1" {
		t.Errorf("today's first session %s", got)
	}
	a.Prefs.SidebarGroup = "date"
	if got := sidebar.VisibleOrder(a.order()); !slices.Equal(got, []string{"s1", "s2"}) {
		t.Errorf("date order: %v", got)
	}
}

// A project's square takes its first letter, and keeps its color by id,
// with a color of its own among the projects.
func TestProjectBadge(t *testing.T) {
	for name, want := range map[string]string{"feature-4.3": "F", "dora-go": "D", "呆蛙精灵": "呆"} {
		if got := sidebar.ProjectInitial(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
	a := testApp(t)
	a.St.Projects = append(a.St.Projects,
		proto.Project{ID: "p2", Name: "two"},
		proto.Project{ID: "p3", Name: "three"})
	p1 := proto.Project{ID: "p1", Name: "one"}
	if sidebar.BadgeColor(a.St.Projects, p1) != sidebar.BadgeColor(a.St.Projects, proto.Project{ID: "p1", Name: "renamed"}) {
		t.Error("the badge's color changed with the name")
	}
	seen := map[ui.Color]bool{}
	for _, p := range []proto.Project{p1, {ID: "p2"}, {ID: "p3"}} {
		c := sidebar.BadgeColor(a.St.Projects, p)
		if seen[c] {
			t.Errorf("projects share the color %v", c)
		}
		seen[c] = true
	}
	if sidebar.BadgeColor(a.St.Projects, proto.Project{}) == sidebar.BadgeColor(a.St.Projects, p1) {
		t.Error("the other project has the same color as a project")
	}
}

// Collapsing the project of the session shown hides its sessions too; the
// badge and the chevron still tell which project it is.
func TestCollapseSelectedProject(t *testing.T) {
	a := testApp(t)
	a.St.Projects[0].Name = "proj"
	a.St.Sessions[0].Name = "sess"
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	p, ok := tt.Find("proj")
	if !ok {
		t.Fatalf("no project name; texts %q", tt.Texts())
	}
	// The dot sits over the badge's lower right corner.
	badgeX := p.X - layout.ProjectBadgeGap - layout.ProjectBadge
	badgeY := p.Y + p.H/2 - layout.ProjectBadge/2
	dot := func() color.RGBA {
		return tt.Image().RGBAAt(int(badgeX+layout.ProjectBadge-1), int(badgeY+layout.ProjectBadge-1))
	}
	red := func(c color.RGBA) bool { return c.R > 180 && c.G < 140 && c.B < 140 }
	if red(dot()) {
		t.Error("the open project's badge shows the dot")
	}
	tt.ClickAt(p.X+20, p.Y+p.H/2)
	tt.Frame()
	if !a.Prefs.Collapsed["p1"] {
		t.Fatal("the project did not collapse")
	}
	if tt.HasText("sess") {
		t.Error("the selected session still shows under its collapsed project")
	}
	if !red(dot()) {
		t.Error("the collapsed project's badge has no red dot for the shown session")
	}
	tt.ClickAt(p.X+20, p.Y+p.H/2)
	tt.Frame()
	if a.Prefs.Collapsed["p1"] || !tt.HasText("sess") {
		t.Error("the project did not open again")
	}
	if red(dot()) {
		t.Error("the opened project's badge still shows the dot")
	}
}

// Hide Project takes a project and its sessions out of the sidebar, and
// Show Project on its row in Hidden Projects puts them back.
func TestHideProject(t *testing.T) {
	a := testApp(t)
	a.St.Projects[0].Name = "proj"
	a.St.Sessions[0].Name = "sess"
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	if _, ok := tt.Find("proj"); !ok {
		t.Fatalf("no project name; texts %q", tt.Texts())
	}
	if err := tt.RightClick("proj"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Menu(); !slices.Contains(got, locales.SidebarHideProject()) {
		t.Fatalf("the project's menu shows %q, no Hide Project", got)
	}
	if err := tt.ChooseMenuItem(locales.SidebarHideProject()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.Prefs.HiddenProjects["p1"] {
		t.Fatal("the project was not hidden")
	}
	if tt.HasText("sess") {
		t.Error("the hidden project's session still shows")
	}
	if !tt.HasText(locales.SidebarHiddenProjects()) {
		t.Fatalf("no Hidden Projects header; texts %q", tt.Texts())
	}
	// The section starts folded: only the header shows, no project row.
	if name := tt.Texts(); countText(name, "proj") != 0 {
		t.Errorf("the hidden project's row shows while the section is folded: %q", name)
	}
	hdr, ok := tt.Find(locales.SidebarHiddenProjects())
	if !ok {
		t.Fatalf("no Hidden Projects header; texts %q", tt.Texts())
	}
	tt.ClickAt(hdr.X, hdr.Y+hdr.H/2)
	tt.Frame()
	if !a.Prefs.HiddenOpen {
		t.Fatal("the section did not open")
	}
	if n := countText(tt.Texts(), "proj"); n != 1 {
		t.Errorf("the project's name shows %d times, want once, under Hidden Projects", n)
	}
	h, ok := tt.Find("proj")
	if !ok {
		t.Fatalf("no hidden project's row; texts %q", tt.Texts())
	}
	// A click on the row leaves it hidden: only Show Project brings it
	// back.
	tt.ClickAt(h.X, h.Y+h.H/2)
	tt.Frame()
	if !a.Prefs.HiddenProjects["p1"] {
		t.Error("a click on a hidden project showed it")
	}
	if tt.HasText("sess") {
		t.Error("the hidden project's session came back with a click")
	}
	if err := tt.RightClick("proj"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.SidebarUnhideProject()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Prefs.HiddenProjects["p1"] {
		t.Error("the project stayed hidden")
	}
	if tt.HasText(locales.SidebarHiddenProjects()) {
		t.Error("the Hidden Projects section stayed, with no project hidden")
	}
	if !tt.HasText("sess") {
		t.Error("the project's session did not come back")
	}
	if n := countText(tt.Texts(), "proj"); n != 1 {
		t.Errorf("the project's name shows %d times, want its header's alone", n)
	}
}

// A project folded shows its header alone, and the project after it sits
// nearer than one whose sessions stand between: headers apart need less
// room than a row.
func TestFoldedProjectsSitCloser(t *testing.T) {
	a := testApp(t)
	a.St.Projects = []proto.Project{
		{ID: "p1", Name: "one", Dir: "/tmp/one"},
		{ID: "p2", Name: "two", Dir: "/tmp/two"},
	}
	a.Prefs.ProjectOrder = []string{"p1", "p2"}
	tt := newUITester(t, a.testView, 1100, 640)
	pitch := func() float32 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		one, ok := tt.Find("one")
		if !ok {
			t.Fatalf("no first project; texts %q", tt.Texts())
		}
		two, ok := tt.Find("two")
		if !ok {
			t.Fatalf("no second project; texts %q", tt.Texts())
		}
		return two.Y - one.Y
	}
	open := pitch()
	a.Prefs.Collapsed = map[string]bool{"p1": true, "p2": true}
	folded := pitch()
	if folded >= open {
		t.Fatalf("folded projects sit %v apart, no nearer than %v open", folded, open)
	}
	if folded >= layout.RowH2 {
		t.Errorf("folded projects sit %v apart, a row's room or more", folded)
	}
}

// A detailed row shows, under the session's name, its status message,
// else its branch and changes; a compact one keeps to one line.
func TestSidebarRows(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady
	a.St.Sessions[0].Dir = "/Users/someone/dev/demo"
	base := a.St.Sessions[0]
	add := func(id, name string, st proto.Status, msg string, g *proto.GitInfo) {
		s := base
		s.ID, s.Name, s.Status, s.Message, s.Git = id, name, st, msg, g
		a.St.Sessions = append(a.St.Sessions, s)
	}
	add("s2", "migrate", proto.Working, "Migrating the\ndatabase", nil)
	add("s3", "login", proto.Idle, "", &proto.GitInfo{Root: "/tmp/demo", Branch: "fix-login-redirect-after-oauth", Default: "main", Ahead: 2, Files: 3, Added: 40, Removed: 2})
	a.St.Sessions[1].Progress = 40
	tt := newUITester(t, a.testView, 1100, 700)
	tt.Frame()
	shot(t, tt, "sidebar-rows-detailed")
	texts := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"Migrating the database", "fix-login-redirect-after-oauth ↑2 · 3 files +40 −2", "/Users/someone/dev/demo"} {
		if !strings.Contains(texts, want) {
			t.Errorf("detailed rows have no %q; texts %q", want, tt.Texts())
		}
	}
	a.settingsIn.SidebarRows = "compact"
	tt.Frame()
	shot(t, tt, "sidebar-rows-compact")
	texts = strings.Join(tt.Texts(), "\n")
	if strings.Contains(texts, "Migrating the database") {
		t.Errorf("a compact row shows the message")
	}
	if !strings.Contains(texts, "fix-login-redirect-after-oauth") {
		t.Errorf("a compact row lost its branch; texts %q", tt.Texts())
	}
}

// A session shown in place of another fades in, lifting a little, while
// the one it leaves blurs and fades away over it, and once the switch is
// done, the session left is gone.
func TestSessionSwitchAnimates(t *testing.T) {
	a := testApp(t)
	second := a.St.Sessions[0]
	second.ID, second.Name, second.Panes, second.Layout = "s2", "second", second.Panes[:1], nil
	a.St.Sessions = append(a.St.Sessions, second)
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	tt.Frame()
	if a.ShownSessionID != "s1" {
		t.Fatalf("shown %q", a.ShownSessionID)
	}
	// What the first shows, right of the second's only card: the session
	// left stays there while it goes.
	at := func(img *image.RGBA) color.RGBA { return img.RGBAAt(1050, 300) }
	before := at(tt.Image())
	a.selectSession("s2")
	tt.Frame()
	if a.ShownSessionID != "s2" {
		t.Fatalf("switched: shown %q", a.ShownSessionID)
	}
	if on := at(tt.Image()); on == before {
		t.Errorf("the session left goes at once: %v, as before", on)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if w := a.paneRef("b").Bounds(nil).W; w != 0 {
		t.Errorf("a pane of the session left stays, %v wide", w)
	}
}

// A session shown with the switch off comes at once; one shown with the
// dissolve fades in as the one it leaves blurs away; and one shown
// sliding, pushing, covering or zooming (as with a video) comes in from
// off its place, moving there as the frames that come after show it.
//
// A test of the app shows the panes of a session in their place on the
// frame after the one that brings them in (panes), and so cannot see
// them come in: it checks the poses the switch asks for.
func TestSessionSwitchStyles(t *testing.T) {
	a := testApp(t)
	for _, style := range settings.SessionSwitches {
		a.settingsIn.SessionSwitch = style
		sw := panes.Switch(style)
		if style == "none" {
			if sw != panes.SwitchNone || panes.Transition(sw).Duration >= 0 || panes.Transition(sw).Exit != nil {
				t.Errorf("none: goes as %v, %+v", sw, panes.Transition(sw))
			}
			continue
		}
		if style == "dissolve" {
			tr := panes.Transition(sw)
			if tr.Exit == nil || tr.Exit.Blur == 0 || tr.Animation == nil {
				t.Errorf("dissolve: goes as %+v", tr)
			}
			continue
		}
		from := panes.Pose(sw, panes.Motion(sw), true)
		if from.XPercent == 0 && from.Scale == 1 {
			t.Errorf("%s: comes in from its place, %+v", style, from)
		}
	}
}

// newUITester creates a software-rasterized ui.Tester and skips under
// `go test -short` (used by `-race` CI and pre-push gates), because CPU pixel
// rasterization under the race detector takes 3-15s per test.
//
// Concurrency, lifecycle, and invariant UI tests that must run under `-race`
// call `ui.NewTester` directly; all non-rasterizing tests and any newly added
// test default to running under `go test -race -short ./internal/app/window`.
func newUITester(t *testing.T, view func(*ui.Context), width, height int) *ui.Tester {
	t.Helper()
	if testing.Short() {
		t.Skip("software UI rasterization test skipped in -short (-race) mode")
	}
	return ui.NewTester(view, width, height)
}

func newUITesterWith(t *testing.T, view func(*ui.Context), width, height int, o ui.TesterOptions) *ui.Tester {
	t.Helper()
	if testing.Short() {
		t.Skip("software UI rasterization test skipped in -short (-race) mode")
	}
	return ui.NewTesterWith(view, width, height, o)
}
