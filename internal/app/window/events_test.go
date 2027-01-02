package window

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/app/terms"
	"hyla/internal/proto"
	"hyla/internal/ui/panes"
	"hyla/internal/ui/theme"
	"hyla/internal/ui/webpane"
)

func TestRunLaterWithoutFrames(t *testing.T) {
	a := testApp(t)
	var calls []int
	a.RunLater(func() {
		calls = append(calls, 1)
		a.RunLater(func() { calls = append(calls, 3) })
	})
	a.AfterFrame(func() { calls = append(calls, 2) })
	if len(calls) != 0 {
		t.Fatal("callback ran inline")
	}
	a.drainPump()
	if !slices.Equal(calls, []int{1, 2, 3}) {
		t.Fatalf("callback order %v", calls)
	}
	if a.drainPump() != 0 {
		t.Fatal("action repeated")
	}
}

func TestDeferredCloseAfterStateReplacement(t *testing.T) {
	a := testApp(t)
	a.RunLater(func() { panes.ClosePane(a, a.Session("s1"), "b", false) })
	s := a.Session("s1")
	s.Panes = s.Panes[:1]
	s.Layout = nil
	a.drainPump()
	if a.Session("s1") == nil || a.Selected != "s1" {
		t.Fatal("stale close removed the remaining pane")
	}
}

type observingLoop struct {
	*queueLoop
	changes []viewChange
}

func (l *observingLoop) Changed(c viewChange) { l.changes = append(l.changes, c) }

func TestModelChangesWithoutFrames(t *testing.T) {
	a := testApp(t)
	l := &observingLoop{queueLoop: a.loopQueue()}
	a.loop = l
	a.TakeStateOf(a.Local(), a.St)
	a.addPending(a.Local(), proto.Session{ID: "s2", Project: "p1"})
	a.ReplaceSession(a.Local(), proto.Session{ID: "s2", Project: "p1", Name: "updated"})
	a.selectSession("s2")
	a.selectSession("s2")
	a.Terms.Entries["a"] = &terms.Entry{}
	a.Terms.Drop("a")
	cfg := a.settingsIn.Clone()
	cfg.WindowOpacity = 0.53
	a.apply(cfg, false)
	want := []viewChange{
		sessionsChanged, sessionsChanged, sessionsChanged, // snapshot, pending, replacement
		selectionChanged, terminalChanged, settingsChanged,
	}
	if !slices.Equal(l.changes, want) {
		t.Fatalf("changes %v, want %v", l.changes, want)
	}
}

func TestBrowserFindAcrossFrames(t *testing.T) {
	a := testApp(t)
	e := &webpane.Entry{}
	a.Find.Pane, a.Find.Focus, a.Find.Query = "a", true, "previous"
	tt := ui.NewTester(func(c *ui.Context) {
		if a.Find.Pane != "" {
			webpane.Find(a, c, theme.For(c), e)
		}
	}, 480, 100)
	tt.Frame()
	tt.Type("ab")
	tt.Frame()
	tt.Type("cd")
	tt.Frame()
	if a.Find.Query != "abcd" {
		t.Fatalf("query = %q", a.Find.Query)
	}
	tt.Key(0, ui.KeyEscape)
	a.drainPump()
	if a.Find.Pane != "" {
		t.Fatal("escape did not close find")
	}
	tt.Frame()
	a.openFind()
	tt.Frame()
	tt.Type("new")
	tt.Frame()
	if a.Find.Query != "new" {
		t.Fatalf("reopened query = %q", a.Find.Query)
	}
}

// Exercise a real terminal against the loopback hylad. Nothing builds a
// view between the initial attach, losing the stream and the replacement.
func TestTerminalReconnectWithoutFrames(t *testing.T) {
	a := testApp(t)
	h := &host.Host{Name: "loopback", Addr: aRemoteHylad(t, "test", proto.State{}), Token: "test", Conn: host.StateReady}
	a.Owner = map[string]*host.Host{"a": h}
	t.Cleanup(a.Terms.DropAll)
	a.EnsureTerm("a")
	first := a.Terms.Entries.Get("a")
	if first == nil {
		t.Fatal("attach not scheduled")
	}
	ready := func(previous *terms.Entry) *terms.Entry {
		t.Helper()
		a.waitPump(t, 5*time.Second, func() bool {
			e := a.Terms.Entries.Get("a")
			if e == nil || e == previous {
				return false
			}
			if e.Err != "" {
				t.Fatal(e.Err)
			}
			return e.Term != nil && e.Stream != nil
		})
		return a.Terms.Entries.Get("a")
	}
	ready(nil)
	first.Started = time.Now().Add(-time.Second)
	first.Stream.Close()
	second := ready(first)
	cfg := a.settingsIn.Clone()
	cfg.CursorBlink = !cfg.CursorBlink
	a.apply(cfg, false)
	if a.Terms.Entries.Get("a") != nil {
		t.Fatal("settings reattached inline")
	}
	ready(second)
}
