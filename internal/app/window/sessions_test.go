package window

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/internal/ui/sessionsview"
	"hyla/locales"
)

func TestViewMenuSessions(t *testing.T) {
	useUpdaterPlugin()
	a := testApp(t)
	m := a.Menu()
	if m.ItemByID("sessions.open") == nil {
		t.Error("no sessions.open in the menus")
	}
}

func TestSessionsOpenSplits(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady
	s := a.session("s1")
	p := &s.Panes[0]
	p.Agent = "claude"
	got := make(chan proto.CreateParams, 2)
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "split":
			var p proto.CreateParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			got <- p
			return proto.Session{ID: "s1"}, nil
		}
		return nil, errors.New("unexpected method " + method)
	})
	a.Local().Client = cl
	defer stop()

	a.run("sessions.open", nil)
	select {
	case p := <-got:
		if p.Split != "a" || p.Sessions != "a" || p.Direction != "right" || p.Subagents || p.Timeline != "" {
			t.Fatalf("Sessions split %+v, want a sessions pane beside a", p)
		}
	case <-time.After(time.Second):
		t.Fatal("Sessions split no pane")
	}
}

func TestSessionsOpenNoAgent(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		return nil, errors.New("unexpected method " + method)
	})
	a.Local().Client = cl
	defer stop()
	a.run("sessions.open", nil)
	if a.PendingToast != locales.SessionsNoAgent() {
		t.Errorf("toast = %q, want %q", a.PendingToast, locales.SessionsNoAgent())
	}
}

func TestSessionsOpenGoesToItsPane(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady
	s := a.session("s1")
	s.Panes[1] = proto.Pane{ID: "b", Sessions: "a", Dir: "/tmp", Status: proto.Idle, Progress: -1}
	s.Focus = "a"
	split := make(chan struct{}, 1)
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "split":
			split <- struct{}{}
			return proto.Session{ID: "s1"}, nil
		case "focus":
			return nil, nil
		}
		return nil, errors.New("unexpected method " + method)
	})
	a.Local().Client = cl
	defer stop()

	a.run("sessions.open", nil)
	select {
	case <-split:
		t.Fatal("Sessions split a second pane")
	case <-time.After(50 * time.Millisecond):
	}
	if got := a.Focus["s1"]; got != "b" {
		t.Errorf("the user is in %q, want the sessions pane", got)
	}
}

func sessionsDemo(t *testing.T) *App {
	t.Helper()
	a := testApp(t)
	s := a.session("s1")
	p := &s.Panes[0]
	p.Agent = "claude"
	p.AgentSession = &proto.AgentSession{Agent: "claude", ID: "recent"}
	p.AgentSessionID = "recent"
	s.Panes[1] = proto.Pane{ID: "b", Sessions: "a", Dir: "/tmp", Status: proto.Idle, Progress: -1}
	s.Focus = "a"
	now := time.Now()
	a.AgentSessions = &sessionsview.Info{Session: "s1", Target: "a", ReadAt: now, Res: &proto.AgentSessions{
		Session: "s1", Pane: "a", Agent: "claude", Current: "recent", Read: now.UnixMilli(),
		Sessions: []proto.AgentSessionInfo{
			{ID: "recent", Title: "Fix login", Dir: "/tmp/proj", Updated: now.Add(-2 * time.Hour).UnixMilli()},
			{ID: "old", Title: "Old work", Dir: "/tmp/proj", Updated: now.Add(-25 * time.Hour).UnixMilli()},
		},
	}}
	return a
}

func TestSessionsPaneDemo(t *testing.T) {
	a := sessionsDemo(t)
	tt := newUITester(t, a.testView, 1280, 720)
	for i := 0; i < 30 && tt.FramePending(); i++ {
		tt.Frame()
		tt.Advance(time.Second)
	}
	tt.Frame()
	shot(t, tt, "sessions-pane")
	for _, want := range []string{
		locales.SideSessions(),
		locales.SessionsRecent("1"),
		locales.SessionsOlder("1"),
		"Fix login", "Old work",
	} {
		if !tt.HasText(want) {
			t.Errorf("no %q in the sessions pane: %v", want, tt.Texts())
		}
	}
}

func TestSessionsPaneClickSwitches(t *testing.T) {
	a := sessionsDemo(t)
	a.Local().Conn = host.StateReady
	var mu sync.Mutex
	var switched proto.SwitchAgentSessionParams
	res := *a.AgentSessions.Res
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "sessions.switch":
			var p proto.SwitchAgentSessionParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			mu.Lock()
			switched = p
			mu.Unlock()
			return true, nil
		case "sessions.get":
			res.Current = "old"
			return res, nil
		}
		return nil, errors.New("unexpected method " + method)
	})
	a.Local().Client = cl
	defer stop()

	tt := newUITester(t, a.testView, 1280, 720)
	tt.Frame()
	if err := tt.Click("Old work"); err != nil {
		t.Fatalf("click: %v", err)
	}
	a.waitPumpFrame(t, tt, time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return switched.ID == "old"
	})
	mu.Lock()
	got := switched
	mu.Unlock()
	if got.Session != "s1" || got.Pane != "a" || got.ID != "old" {
		t.Errorf("switch = %+v", got)
	}
	a.waitPump(t, time.Second, func() bool {
		return a.AgentSessions != nil && a.AgentSessions.Res != nil && a.AgentSessions.Res.Current == "old"
	})
}

func TestSessionsPaneFold(t *testing.T) {
	a := sessionsDemo(t)
	tt := newUITester(t, a.testView, 1280, 720)
	tt.Frame()

	recent := locales.SessionsRecent("1")
	if err := tt.Click(recent); err != nil {
		t.Fatalf("click %q: %v", recent, err)
	}
	tt.Frame()
	if tt.HasText("Fix login") {
		t.Error("recent sessions stayed shown after folding Recent")
	}
	if !tt.HasText("Old work") {
		t.Error("folding Recent hid Older's sessions")
	}
	if err := tt.Click(recent); err != nil {
		t.Fatalf("click %q again: %v", recent, err)
	}
	tt.Frame()
	if !tt.HasText("Fix login") {
		t.Error("recent sessions stayed hidden after opening Recent")
	}

	older := locales.SessionsOlder("1")
	if err := tt.Click(older); err != nil {
		t.Fatalf("click %q: %v", older, err)
	}
	tt.Frame()
	if tt.HasText("Old work") {
		t.Error("older sessions stayed shown after folding Older")
	}
	if !tt.HasText("Fix login") {
		t.Error("folding Older hid Recent's sessions")
	}
	if err := tt.Click(older); err != nil {
		t.Fatalf("click %q again: %v", older, err)
	}
	tt.Frame()
	if !tt.HasText("Old work") {
		t.Error("older sessions stayed hidden after opening Older")
	}
}
