package pluginsettings

import (
	"testing"

	"hyla/internal/plugins/manifest"
)

func TestParsePluginTabID(t *testing.T) {
	pid, sid, ok := parsePluginTabID("plugin:com.example.radar:radar")
	if !ok || pid != "com.example.radar" || sid != "radar" {
		t.Fatalf("parsePluginTabID = (%q, %q, %v)", pid, sid, ok)
	}
	if _, _, ok := parsePluginTabID("pane"); ok {
		t.Fatal("plain id parsed as plugin tab")
	}
}

func TestSlotHasHostProcess(t *testing.T) {
	app := &manifest.InstalledPlugin{Manifest: &manifest.Manifest{App: &manifest.HostProcessSpec{}}}
	daemon := &manifest.InstalledPlugin{Manifest: &manifest.Manifest{Daemon: &manifest.HostProcessSpec{}}}
	if !slotHasHostProcess(app, "app") || slotHasHostProcess(app, "daemon") {
		t.Fatal("app host process detection wrong")
	}
	if slotHasHostProcess(daemon, "app") || !slotHasHostProcess(daemon, "daemon") {
		t.Fatal("daemon host process detection wrong")
	}
	if !slotHasHostProcess(app, "") || slotHasHostProcess(nil, "") {
		t.Fatal("default host process detection wrong")
	}
}
