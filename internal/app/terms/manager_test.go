package terms

import (
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"

	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

type fakeHost struct {
	mu           sync.Mutex
	hosts        map[string]*host.Host
	settings     settings.Settings
	sessions     []proto.Session
	selectedID   string
	quickSession string
	quickShown   bool
	focused      bool
	idleTime     time.Duration
	shows        map[string]bool
	findPane     string
	termFamily   string
	toasts       []string
	logs         []string
	pump         chan func()
	changes      []string
}

func newFakeHost() *fakeHost {
	return &fakeHost{
		hosts:      map[string]*host.Host{},
		settings:   settings.Default(),
		shows:      map[string]bool{},
		termFamily: "monospace",
		focused:    true,
		pump:       make(chan func(), 64),
	}
}

func (f *fakeHost) HostOf(id string) *host.Host {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hosts[id]
}

func (f *fakeHost) Settings() *settings.Settings { return &f.settings }

func (f *fakeHost) Session(id string) *proto.Session {
	for i := range f.sessions {
		if f.sessions[i].ID == id {
			return &f.sessions[i]
		}
	}
	return nil
}

func (f *fakeHost) Sessions() []proto.Session { return f.sessions }
func (f *fakeHost) SelectedID() string        { return f.selectedID }
func (f *fakeHost) QuickSessionID() string    { return f.quickSession }
func (f *fakeHost) QuickShown() bool          { return f.quickShown }
func (f *fakeHost) Focused() bool             { return f.focused }
func (f *fakeHost) IdleTime() time.Duration   { return f.idleTime }
func (f *fakeHost) Shows(id string) bool      { return f.shows[id] }
func (f *fakeHost) UpdateNow(fn func())       { f.enqueue(fn) }
func (f *fakeHost) Main(fn func())            { f.enqueue(fn) }
func (f *fakeHost) FocusTerminal()            {}
func (f *fakeHost) Zoom(int, bool)            {}
func (f *fakeHost) OpenLink(string, string) bool {
	return false
}
func (f *fakeHost) PasteImage(string, transfer.Data) bool { return false }
func (f *fakeHost) Toast(msg string)                      { f.toasts = append(f.toasts, msg) }
func (f *fakeHost) HasWindow() bool                       { return false }
func (f *fakeHost) InvalidateWindow()                     {}
func (f *fakeHost) TerminalChanged(id string)             { f.changes = append(f.changes, id) }
func (f *fakeHost) FindPane() string                      { return f.findPane }
func (f *fakeHost) ClearFindPane(id string) {
	if f.findPane == id {
		f.findPane = ""
	}
}
func (f *fakeHost) TermFamily() string { return f.termFamily }
func (f *fakeHost) Log(format string, args ...any) {
	f.mu.Lock()
	f.logs = append(f.logs, format)
	f.mu.Unlock()
}

func (f *fakeHost) enqueue(fn func()) {
	if fn != nil {
		f.pump <- fn
	}
}

func (f *fakeHost) drain() int {
	n := 0
	for {
		select {
		case fn := <-f.pump:
			fn()
			n++
		default:
			return n
		}
	}
}

type fakeClaimer struct {
	calls atomic.Int32
}

func (c *fakeClaimer) Claim() error {
	c.calls.Add(1)
	return nil
}

func deadLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestManagerTouchLRUEvictsOldest(t *testing.T) {
	fh := newFakeHost()
	m := NewManager(fh)

	for i := range maxTerms {
		id := string(rune('a' + i))
		m.Entries[id] = &Entry{}
		m.Touch(id)
	}
	if m.Entries.Len() != maxTerms {
		t.Fatalf("len = %d, want %d", m.Entries.Len(), maxTerms)
	}

	// Re-touch "a" so "b" becomes oldest, then set findPane on "b" and add one more.
	m.Touch("a")
	fh.findPane = "b"
	m.Entries["extra"] = &Entry{}
	m.Touch("extra")

	if m.Entries.Len() != maxTerms {
		t.Fatalf("after eviction len = %d, want %d", m.Entries.Len(), maxTerms)
	}
	if m.Entries.Get("b") != nil {
		t.Fatal("expected oldest entry 'b' to be evicted")
	}
	if m.Entries.Get("a") == nil || m.Entries.Get("extra") == nil {
		t.Fatal("expected recently touched entries 'a' and 'extra' to stay")
	}
	if fh.findPane != "" {
		t.Fatalf("findPane = %q, want cleared on eviction", fh.findPane)
	}
}

func TestManagerDropWhereAndDropAll(t *testing.T) {
	fh := newFakeHost()
	hA := &host.Host{Name: "a"}
	hB := &host.Host{Name: "b"}
	fh.hosts["p1"], fh.hosts["p2"], fh.hosts["p3"] = hA, hB, hA
	m := NewManager(fh)
	m.Entries["p1"] = &Entry{}
	m.Entries["p2"] = &Entry{}
	m.Entries["p3"] = &Entry{}

	m.DropWhere(func(id string) bool { return fh.HostOf(id) == hA })
	if m.Entries.Get("p1") != nil || m.Entries.Get("p3") != nil {
		t.Fatal("DropWhere left host A entries behind")
	}
	if m.Entries.Get("p2") == nil {
		t.Fatal("DropWhere dropped host B entry")
	}

	m.DropAll()
	if m.Entries.Len() != 0 {
		t.Fatalf("DropAll left %d entries", m.Entries.Len())
	}
}

func TestManagerEnsureGuardsAndMainThreadSettingsRead(t *testing.T) {
	fh := newFakeHost()
	m := NewManager(fh)

	// Nil host must be ignored safely.
	m.Ensure("missing")
	if m.Entries.Len() != 0 {
		t.Fatal("Ensure added entry for nil host")
	}

	// Not ready and shown panes must not attach.
	fh.hosts["connecting"] = &host.Host{Conn: host.StateConnecting}
	m.Ensure("connecting")
	fh.hosts["shown"] = &host.Host{Addr: deadLoopbackAddr(t), Conn: host.StateReady}
	fh.shows["shown"] = true
	m.Ensure("shown")
	if m.Entries.Len() != 0 {
		t.Fatalf("Ensure added guarded entries: %d", m.Entries.Len())
	}

	// Ready remote host with closed port captures TermOptions on caller goroutine
	// before spawning attach goroutine, so concurrent settings mutations are race-free.
	fh.hosts["p1"] = &host.Host{Name: "dead", Addr: deadLoopbackAddr(t), Conn: host.StateReady}
	m.Ensure("p1")
	e := m.Entries.Get("p1")
	if e == nil {
		t.Fatal("Ensure did not create entry")
	}
	// Simulate concurrent main-thread settings mutations while attach runs.
	fh.settings.FontSize = 18
	fh.settings.Ligatures = true

	deadline := time.Now().Add(2 * time.Second)
	for e.Err == "" && time.Now().Before(deadline) {
		fh.drain()
		time.Sleep(5 * time.Millisecond)
	}
	if e.Err == "" {
		t.Fatal("expected attach failure to populate Entry.Err")
	}
}

func TestManagerWatchReattachRules(t *testing.T) {
	fh := newFakeHost()
	h := &host.Host{Name: "dead", Addr: deadLoopbackAddr(t), Conn: host.StateReady}
	fh.hosts["p1"] = h
	fh.sessions = []proto.Session{{
		ID:    "s1",
		Panes: []proto.Pane{{ID: "p1"}},
	}}
	m := NewManager(fh)

	ended := make(chan struct{})
	close(ended)

	// 1. Replaced entry: Watch for stale entry leaves replacement untouched.
	oldEntry := &Entry{Started: time.Now().Add(-time.Second)}
	other := &Entry{Started: time.Now()}
	m.Entries["p1"] = other
	m.Watch("p1", oldEntry, ended)
	fh.drain()
	if m.Entries.Get("p1") != other {
		t.Fatal("Watch replaced newer entry")
	}

	// 2. Young entry: drops without reattaching.
	young := &Entry{Started: time.Now()}
	m.Entries["p1"] = young
	m.Watch("p1", young, ended)
	fh.drain()
	if m.Entries.Get("p1") != nil {
		t.Fatal("Watch reattached young entry")
	}

	// 3. Old live entry: drops and starts a new Ensure entry.
	m.Entries["p1"] = oldEntry
	m.Watch("p1", oldEntry, ended)
	fh.drain()
	again := m.Entries.Get("p1")
	if again == nil || again == oldEntry {
		t.Fatalf("Watch did not reattach live old entry: got %v", again)
	}
	// Drain background attach error before cleanup.
	deadline := time.Now().Add(2 * time.Second)
	for again.Err == "" && time.Now().Before(deadline) {
		fh.drain()
		time.Sleep(5 * time.Millisecond)
	}

	// 4. Gone pane: drops without reattaching.
	fh.sessions[0].Panes = nil
	m.Entries["p1"] = oldEntry
	m.Watch("p1", oldEntry, ended)
	fh.drain()
	if m.Entries.Get("p1") != nil {
		t.Fatal("Watch left entry for gone pane")
	}
}

func TestManagerClaimWhenRestDebouncesAndDrops(t *testing.T) {
	fh := newFakeHost()
	m := NewManager(fh)
	m.Entries["p1"] = &Entry{Started: time.Now()}
	c := &fakeClaimer{}

	for range 20 {
		m.ClaimWhenRest("p1", c)
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.calls.Load() == 0 && time.Now().Before(deadline) {
		fh.drain()
		time.Sleep(5 * time.Millisecond)
	}
	if got := c.calls.Load(); got != 1 {
		t.Fatalf("Claim calls = %d, want 1", got)
	}

	// Dropping p1 before ClaimRest elapses cancels any pending claim.
	m.ClaimWhenRest("p1", c)
	m.Drop("p1")
	time.Sleep(ClaimRest + 40*time.Millisecond)
	fh.drain()
	if got := c.calls.Load(); got != 1 {
		t.Fatalf("dropped pane triggered Claim: %d calls, want 1", got)
	}
}

func TestFontFeaturesAndUIFeatures(t *testing.T) {
	fh := newFakeHost()
	m := NewManager(fh)

	fh.settings.Ligatures = false
	fh.settings.FontFeatures = []string{"+ss01", "-liga"}
	got := m.FontFeatures()
	want := []string{"-calt", "-dlig", "+ss01", "-liga"}
	if !slices.Equal(got, want) {
		t.Fatalf("FontFeatures = %q, want %q", got, want)
	}
	if ui := UIFeatures(got); ui != "calt=0,dlig=0,ss01,liga=0" {
		t.Fatalf("UIFeatures = %q", ui)
	}
}

func TestShownPanes(t *testing.T) {
	var l *proto.Layout
	s := &proto.Session{
		ID:     "s1",
		Panes:  []proto.Pane{{ID: "a"}, {ID: "b"}},
		Layout: l.Split("a", "b", "right", 0),
		Focus:  "a",
	}
	if got := ShownPanes(s); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("ShownPanes(split) = %q", got)
	}
	s.Zoomed = "b"
	if got := ShownPanes(s); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("ShownPanes(zoomed) = %q", got)
	}
	s.Zoomed, s.Layout = "", nil
	if got := ShownPanes(s); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("ShownPanes(no layout) = %q", got)
	}
	s.Panes, s.Focus = nil, ""
	if got := ShownPanes(s); got != nil {
		t.Fatalf("ShownPanes(empty) = %q, want nil", got)
	}
}

func TestAttachNotifications(t *testing.T) {
	h := newFakeHost()
	h.hosts["p"] = &host.Host{Name: "dead", Addr: deadLoopbackAddr(t), Conn: host.StateReady}
	m := NewManager(h)
	m.Ensure("p")
	m.Ensure("p")
	if !slices.Equal(h.changes, []string{"p"}) {
		t.Fatalf("attaching: %v", h.changes)
	}
	select {
	case fn := <-h.pump:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("no attach result")
	}
	e := m.Entries.Get("p")
	if e.Err == "" || len(h.changes) != 2 {
		t.Fatalf("no error notification: %v", h.changes)
	}
	m.Drop("p")
	m.Drop("p")
	m.attachFailed("p", e, net.ErrClosed)
	h.drain()
	if len(h.changes) != 3 || m.Entries.Get("p") != nil {
		t.Fatalf("stale failure published: %v", h.changes)
	}
}
