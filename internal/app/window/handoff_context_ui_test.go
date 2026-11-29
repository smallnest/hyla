package window

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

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
