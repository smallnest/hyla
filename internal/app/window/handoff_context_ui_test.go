package window

import (
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/internal/ui/settings/search"
	"hyla/locales"
)

func TestHandoffDialogAndContextCardUI(t *testing.T) {
	useUpdaterPlugin()
	a := testApp(t)
	m := a.Menu()
	if m.ItemByID("pane.handoff") == nil {
		t.Fatal("missing pane.handoff menu item")
	}
	if search.ActionWords["pane.handoff"] == "" {
		t.Fatal("missing search keywords for pane.handoff")
	}

	a.Local().Conn = host.StateReady
	mainQ := make(chan func(), 32)
	a.mainHook = func(fn func()) { mainQ <- fn }

	a.St.Sessions = append(a.St.Sessions, proto.Session{
		ID:   "sess-ho-1",
		Name: "collab",
		Panes: []proto.Pane{
			{ID: "pane-claude-1", Agent: "claude", Dir: "/tmp/demo"},
			{ID: "pane-codex-2", Agent: "codex", Dir: "/tmp/demo"},
		},
		Focus: "pane-claude-1",
	})
	a.Selected = "sess-ho-1"

	var mu sync.Mutex
	var handoffReq proto.HandoffParams
	var setReq proto.ContextSetParams
	autoSync := false
	entries := []proto.ContextEntry{
		{
			Key:         "arch",
			Content:     "Use HTTP 206 loopback server for segments",
			AuthorPane:  "pane-claude-1",
			AuthorAgent: "claude",
			Rev:         1,
			UpdatedAt:   time.Now().UnixMilli(),
		},
	}

	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		mu.Lock()
		defer mu.Unlock()
		switch method {
		case "pane.handoff":
			if err := json.Unmarshal(raw, &handoffReq); err != nil {
				return nil, err
			}
			return proto.HandoffResult{
				File:          "/tmp/ho_1.md",
				TargetPane:    "pane-codex-2",
				TargetSession: "sess-ho-1",
				TargetAgent:   "codex",
			}, nil
		case "context.list":
			return proto.ContextBoard{
				SessionID: "sess-ho-1",
				Rev:       int64(len(entries)),
				AutoSync:  autoSync,
				Entries:   append([]proto.ContextEntry(nil), entries...),
			}, nil
		case "context.set":
			if err := json.Unmarshal(raw, &setReq); err != nil {
				return nil, err
			}
			e := proto.ContextEntry{
				Key:       setReq.Key,
				Content:   setReq.Content,
				Rev:       int64(len(entries) + 1),
				UpdatedAt: time.Now().UnixMilli(),
			}
			entries = append([]proto.ContextEntry{e}, entries...)
			return e, nil
		case "context.config":
			var cfg proto.ContextConfigParams
			_ = json.Unmarshal(raw, &cfg)
			autoSync = cfg.AutoSync
			return proto.ContextBoard{
				SessionID: "sess-ho-1",
				Rev:       int64(len(entries)),
				AutoSync:  autoSync,
				Entries:   append([]proto.ContextEntry(nil), entries...),
			}, nil
		case "dir", "procs", "ports", "focus", "report", "view":
			return nil, nil
		default:
			return nil, errors.New("unexpected method " + method)
		}
	})
	defer stop()
	a.Local().Client = cl

	tt := ui.NewTester(a.view, 1180, 760)
	// Open handoff dialog and verify target agent default differs from source "claude".
	a.run("pane.handoff", nil)
	tt.Frame()
	if a.HandoffAsk == nil || a.HandoffAsk.TargetAgent != "codex" {
		t.Fatalf("expected HandoffAsk defaulting to codex, got %+v", a.HandoffAsk)
	}
	a.HandoffAsk.Prompt = "Implement media range handler"
	tt.Frame()
	if err := tt.Click(locales.HandoffSubmit()); err != nil {
		t.Fatalf("click handoff submit: %v", err)
	}
	drainTestMain(t, tt, mainQ, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return handoffReq.From == "pane-claude-1" && a.HandoffAsk == nil
	})
	if handoffReq.ToAgent != "codex" || handoffReq.Prompt != "Implement media range handler" {
		t.Fatalf("unexpected handoff request: %+v", handoffReq)
	}

	// Open Info side panel and verify Shared Context card renders entries and posts new ones.
	a.Prefs.InfoFolded = map[string]bool{}
	a.run("info.toggle", nil)
	drainTestMain(t, tt, mainQ, func() bool {
		return tt.HasText("Use HTTP 206 loopback server for segments")
	})

	st := a.contextState("sess-ho-1")
	st.KeyInput = "db"
	st.ContentInput = "Use WAL mode"
	tt.Frame()
	if err := tt.Click(locales.ContextAdd()); err != nil {
		t.Fatalf("click share context: %v", err)
	}
	drainTestMain(t, tt, mainQ, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return setReq.Key == "db" && setReq.Content == "Use WAL mode"
	})
}

func TestPaneContextMenuIncludesHandoffForTerminalOnly(t *testing.T) {
	useUpdaterPlugin()
	a := testApp(t)
	a.Local().Conn = host.StateReady
	mainQ := make(chan func(), 16)
	a.mainHook = func(fn func()) { mainQ <- fn }

	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		return nil, nil
	})
	defer stop()
	a.Local().Client = cl

	a.St.Sessions = append(a.St.Sessions, proto.Session{
		ID:   "sess-menu-1",
		Name: "collab",
		Panes: []proto.Pane{
			{ID: "pane-term-1", Agent: "claude", Process: "claude", Dir: "/tmp/demo"},
			{ID: "pane-term-2", Agent: "codex", Process: "codex", Dir: "/tmp/demo"},
			{ID: "pane-sub-3", Subagents: true},
		},
		Layout: (&proto.Layout{Pane: "pane-term-1"}).
			Split("pane-term-1", "pane-term-2", "right", 0).
			Split("pane-term-2", "pane-sub-3", "down", 0),
		Focus: "pane-term-1",
	})
	a.Selected = "sess-menu-1"

	tt := ui.NewTester(a.view, 1180, 760)
	tt.Frame()

	// Right-clicking an unfocused terminal pane's header shows Handoff and focuses that pane when chosen.
	if err := tt.RightClick("codex"); err != nil {
		t.Fatalf("right click terminal pane header: %v", err)
	}
	tt.Frame()
	got := tt.Menu()
	if !slices.Contains(got, locales.ActionHandoff()) {
		t.Fatalf("terminal pane context menu = %q, want %q included", got, locales.ActionHandoff())
	}
	if err := tt.ChooseMenuItem(locales.ActionHandoff()); err != nil {
		t.Fatalf("choose handoff from context menu: %v", err)
	}
	drainTestMain(t, tt, mainQ, func() bool {
		return a.HandoffAsk != nil
	})
	if a.HandoffAsk.SourcePane != "pane-term-2" {
		t.Fatalf("expected context menu handoff from clicked pane pane-term-2, got %+v", a.HandoffAsk)
	}
	a.HandoffAsk = nil
	tt.Frame()

	// Non-terminal panes (Shown() == true, such as Subagents) omit Handoff from their pane header context menu.
	if err := tt.RightClick(locales.SideSubagents()); err != nil {
		t.Fatalf("right click non-terminal pane header: %v", err)
	}
	tt.Frame()
	if got := tt.Menu(); slices.Contains(got, locales.ActionHandoff()) {
		t.Fatalf("non-terminal pane context menu unexpectedly contains %q: %q", locales.ActionHandoff(), got)
	}
	tt.CloseMenu()
}

func TestHandoffInSessionAndPaneMenus(t *testing.T) {
	useUpdaterPlugin()
	a := testApp(t)
	m := a.Menu()
	submenuItems := func(subLabel string) []*mygo.MenuItem {
		for _, top := range m.Items() {
			if top.Label == subLabel {
				return top.Submenu
			}
		}
		return nil
	}
	hasHandoff := func(items []*mygo.MenuItem) bool {
		for _, it := range items {
			if it.ID == "pane.handoff" {
				return true
			}
		}
		return false
	}

	sessionItems := submenuItems(locales.MenuSession())
	if !hasHandoff(sessionItems) {
		t.Fatalf("expected pane.handoff in %q menu", locales.MenuSession())
	}
	if len(sessionItems) < 6 {
		t.Fatalf("session menu unexpectedly short: %d items", len(sessionItems))
	}
	wantHead := []string{"project.open", "session.new", "session.newHome", "session.newWorktree"}
	for i, wantID := range wantHead {
		if sessionItems[i].ID != wantID {
			t.Fatalf("session menu[%d].ID = %q, want %q", i, sessionItems[i].ID, wantID)
		}
	}
	if sessionItems[4].Type != mygo.MenuItemSeparator {
		t.Fatalf("session menu[4].Type = %v, want separator before arena.open", sessionItems[4].Type)
	}
	if sessionItems[5].ID != "arena.open" {
		t.Fatalf("session menu[5].ID = %q, want arena.open", sessionItems[5].ID)
	}

	paneItems := submenuItems(locales.MenuPane())
	if !hasHandoff(paneItems) {
		t.Fatalf("expected pane.handoff in %q menu", locales.MenuPane())
	}
}
