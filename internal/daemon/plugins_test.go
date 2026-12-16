package daemon

import (
	agentreg "hyla/internal/agents"

	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hyla/internal/plugins/daemonhost"
	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/rpc"
	"hyla/internal/proto"
)

// TestDaemonPluginProcessHelper acts as a minimal JSON-RPC 2.0 daemon plugin
// process when invoked with HYLA_TEST_DAEMON_PLUGIN=1.
func TestDaemonPluginProcessHelper(t *testing.T) {
	if os.Getenv("HYLA_TEST_DAEMON_PLUGIN") != "1" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	peer := rpc.NewPeer(os.Stdin, os.Stdout, nil)
	peer.Handle("initialize", func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		return rpc.InitializeResult{
			Name:         "Demo Card",
			Version:      "1.0.0",
			Capabilities: []string{"ui.declarative"},
		}, nil
	})
	peer.Handle("initialized", func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		return nil, nil
	})
	peer.Handle("ui.render", func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		return rpc.UIRenderResult{
			Title: "Demo Card",
			Root: &rpc.UINode{
				Type:  "infoCard",
				Key:   "demo-card",
				Props: map[string]any{"title": "Demo Card"},
			},
		}, nil
	})
	peer.Handle("shutdown", func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		go func() {
			time.Sleep(10 * time.Millisecond)
			cancel()
		}()
		return map[string]any{"ok": true}, nil
	})
	peer.Handle("exit", func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		cancel()
		return nil, nil
	})
	_ = peer.Serve(ctx)
	os.Exit(0)
}

func linkTestDaemonPlugin(t *testing.T, baseDir, pluginID string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	plugDir := filepath.Join(t.TempDir(), pluginID)
	if err := os.MkdirAll(plugDir, 0o755); err != nil {
		t.Fatal(err)
	}
	toml := fmt.Sprintf(`api_version = 1
id = %q
name = "Demo Card"
version = "1.0.0"

[permissions]
scopes = ["ui.slot"]

[daemon]
command = [%q, "-test.run=^TestDaemonPluginProcessHelper$"]
transport = "stdio"
auto_start = false
keep_alive = false

[env]
HYLA_TEST_DAEMON_PLUGIN = "1"

[[ui.slots]]
id = "card"
mount = "info.card"
title = "Demo Card"
mode = "declarative"
host = "daemon"
`, pluginID, exe)
	if err := os.WriteFile(filepath.Join(plugDir, manifest.ManifestFileName), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	st := &manifest.Store{BaseDir: baseDir}
	if _, err := st.Link(plugDir, true); err != nil {
		t.Fatal(err)
	}
}

func TestDaemonPluginListCallAndPluginPanePersistence(t *testing.T) {
	dir := t.TempDir()
	const testPluginID = "com.example.daemon-card"
	linkTestDaemonPlugin(t, dir, testPluginID)

	d := &Daemon{
		dir:      dir,
		log:      log.New(io.Discard, "", 0),
		panes:    map[string]*pane{},
		subs:     map[*controlConn]struct{}{},
		watchers: map[*controlConn]struct{}{},
		clients:  map[*proto.ClientInfo]struct{}{},
		changeCh: make(chan struct{}, 1),
		saveCh:   make(chan struct{}, 1),
		quit:     make(chan struct{}),
	}
	empty := ""
	d.viewed.Store(&empty)
	d.initPlugins()
	t.Cleanup(func() {
		if d.plugins != nil {
			d.plugins.ShutdownAll()
		}
		agentreg.ClearPlugin()
	})

	list := d.pluginList()
	foundDemo := false
	for _, st := range list {
		if st.ID == testPluginID {
			foundDemo = true
		}
	}
	if !foundDemo {
		t.Fatalf("expected %s in plugin.list, got %+v", testPluginID, list)
	}
	if d.plugins.HasKeepAliveRunning() {
		t.Fatal("HasKeepAliveRunning must be false when no keep_alive plugins are running")
	}

	// Call ui.render on test daemon plugin via daemon pluginCall proxy
	rawParams, _ := json.Marshal(rpc.UIRenderParams{SlotID: "card", Mount: "info.card"})
	resRaw, err := d.pluginCall(rpc.PluginCallParams{
		PluginID: testPluginID,
		Method:   "ui.render",
		Params:   rawParams,
	})
	if err != nil {
		t.Fatalf("pluginCall ui.render %s: %v", testPluginID, err)
	}
	var uiRes rpc.UIRenderResult
	if err := json.Unmarshal(resRaw, &uiRes); err != nil {
		t.Fatalf("unmarshal ui.render result: %v", err)
	}
	if uiRes.Root == nil || uiRes.Root.Type != "infoCard" {
		t.Fatalf("unexpected %s render result: %+v", testPluginID, uiRes)
	}

	// Plugin pane creation + saveState / restorePane roundtrip without starting a PTY shell.
	d.projects = []proto.Project{{ID: "proj1", Name: "Home", Dir: dir, Default: true}}
	sess, err := d.create(proto.CreateParams{
		Project:     "proj1",
		Plugin:      testPluginID,
		PluginView:  "dashboard",
		PluginTitle: "Demo Stats",
		PluginArgs:  map[string]string{"tab": "today"},
	})
	if err != nil {
		t.Fatalf("create plugin pane: %v", err)
	}
	if len(sess.Panes) != 1 || !sess.Panes[0].PluginPane() || sess.Panes[0].PaneName() != "Demo Stats" {
		t.Fatalf("unexpected plugin pane created: %+v", sess)
	}

	d.saveState()
	restored := d.restorePane("s-restored", savedPane{
		ID:          sess.Panes[0].ID,
		Plugin:      testPluginID,
		PluginView:  "dashboard",
		PluginTitle: "Demo Stats",
		PluginArgs:  map[string]string{"tab": "today"},
		Cols:        80,
		Rows:        24,
	})
	if restored == nil || !restored.info.PluginPane() || restored.term != nil || restored.proc != nil {
		t.Fatalf("unexpected restored plugin pane: %+v", restored)
	}

	// Plugin agent process detection & resumeCommand
	agentreg.SetPlugin("com.example.myagent", []agentreg.Meta{{
		ID:         "myagent",
		Name:       "My Agent",
		Processes:  []string{"myagent-cli"},
		ResumeArgv: []string{"myagent-cli", "--resume", "{id}"},
	}})
	if got := detectAgent("myagent-cli", nil); got != "myagent" {
		t.Fatalf("detectAgent(myagent-cli) = %q, want myagent", got)
	}
	cmd := resumeCommand(&proto.AgentSession{Agent: "myagent", ID: "conv-123"})
	if len(cmd) != 3 || cmd[0] != "myagent-cli" || cmd[2] != "conv-123" {
		t.Fatalf("unexpected plugin resumeCommand: %v", cmd)
	}
}

func TestDaemonPluginStartupAndToggleLifecycle(t *testing.T) {
	dir := t.TempDir()
	const testPluginID = "com.example.daemon-card"
	linkTestDaemonPlugin(t, dir, testPluginID)

	d := &Daemon{
		dir:      dir,
		log:      log.New(io.Discard, "", 0),
		panes:    map[string]*pane{},
		subs:     map[*controlConn]struct{}{},
		watchers: map[*controlConn]struct{}{},
		clients:  map[*proto.ClientInfo]struct{}{},
		changeCh: make(chan struct{}, 1),
		saveCh:   make(chan struct{}, 1),
		quit:     make(chan struct{}),
	}
	empty := ""
	d.viewed.Store(&empty)
	d.initPlugins()
	t.Cleanup(func() {
		if d.plugins != nil {
			d.plugins.ShutdownAll()
		}
		agentreg.ClearPlugin()
	})

	waitPluginState := func(want string) rpc.PluginStatus {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			for _, st := range d.pluginList() {
				if st.ID == testPluginID && st.State == want {
					return st
				}
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s state %q; list=%+v", testPluginID, want, d.pluginList())
		return rpc.PluginStatus{}
	}

	// Enabled daemon plugin starts automatically even when its manifest has AutoStart=false.
	waitPluginState(daemonhost.StateRunning)

	// Disabling stops it to StateStopped.
	if err := d.pluginStore().Enable(testPluginID, false); err != nil {
		t.Fatal(err)
	}
	if err := d.plugins.Reload(); err != nil {
		t.Fatal(err)
	}
	waitPluginState(daemonhost.StateStopped)

	// Re-enabling starts it back to StateRunning.
	if err := d.pluginStore().Enable(testPluginID, true); err != nil {
		t.Fatal(err)
	}
	if err := d.plugins.Reload(); err != nil {
		t.Fatal(err)
	}
	waitPluginState(daemonhost.StateRunning)
}
