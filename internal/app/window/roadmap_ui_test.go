package window

import (
	"encoding/json"
	"fmt"
	"testing"

	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/locales"
)

func TestDreamAndSwarmBoards(t *testing.T) {
	useUpdaterPlugin()
	a := testApp(t)
	a.Local().Conn = host.StateReady
	mainQ := make(chan func(), 32)
	a.loop = newChannelLoop(mainQ)
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "factory.list":
			return []proto.FactoryRun{{ID: "dream-demo", Dream: true, Tasks: []proto.FactoryTask{{ID: "one", Title: "quality", Branch: "dream-review-branch", Status: "verified"}}}}, nil
		case "swarm.list":
			return []proto.Swarm{{ID: "group-a", Goal: "review my change", Messages: []proto.SwarmMessage{{Seq: 1, Body: "testing"}}}}, nil
		case "focus", "report":
			return nil, nil
		}
		return nil, fmt.Errorf("unexpected RPC %s", method)
	})
	defer stop()
	a.Local().Client = cl
	tt := newUITester(t, a.testView, 1180, 760)
	for _, tc := range []struct{ action, title, body string }{{"dream.open", locales.DreamBoard(), "dream-review-branch"}, {"swarm.open", locales.SwarmBoard(), "review my change"}} {
		if a.Menu().ItemByID(tc.action) == nil {
			t.Fatal(tc.action)
		}
		a.run(tc.action, nil)
		drainTestMain(t, tt, mainQ, func() bool { return tt.HasText(tc.title) && tt.HasText(tc.body) })
		if err := tt.Click(locales.MqRefresh()); err != nil {
			t.Fatal(err)
		}
		drainTestMain(t, tt, mainQ, func() bool { return a.BoardsAsk != nil && !a.BoardsAsk.Busy && tt.HasText(tc.body) })
		if err := tt.Click(locales.CommonCancel()); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
}

func TestAIWorkspace(t *testing.T) {
	useUpdaterPlugin()
	a := testApp(t)
	tt := newUITester(t, a.testView, 1080, 720)
	if a.Menu().ItemByID("workspace.open") == nil {
		t.Fatal("missing menu")
	}
	a.run("workspace.open", nil)
	tt.Frame()
	tt.Frame()
	for _, name := range []string{"universe", "dream", "wormhole", "pane-swarm"} {
		if !tt.HasText("/" + name) {
			t.Fatalf("missing %s", name)
		}
	}
	tt.Type("test overnight")
	tt.Frame()
	if a.Workspace.Task != "test overnight" || !a.Workspace.Open {
		t.Fatalf("task=%+v", a.Workspace)
	}
	if !tt.HasText(locales.WorkspaceRecommended() + "  /dream") {
		t.Fatalf("no recommendation: %v", tt.Texts())
	}
	if err := tt.Click(locales.WorkspaceGuide()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.Workspace.Open || a.Workspace.Task != "" {
		t.Fatal("workspace did not close")
	}
	if got := tt.Clipboard(); got != "hyla help wormhole" {
		t.Fatalf("guide: %q", got)
	}
	a.run("workspace.open", nil)
	tt.Frame()
	tt.Frame()
	tt.Type("compare three designs")
	tt.Frame()
	if err := tt.Click(locales.WorkspaceCopy()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "/universe compare three designs" {
		t.Fatalf("prompt: %q", got)
	}
}
