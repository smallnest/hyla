package prefs

import (
	"path/filepath"
	"testing"
)

func TestLoadSaveAndNormalize(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HYLA_HOME", home)
	p := Load()
	if p.SidebarWidth != defaultSidebar || p.FontSize != defaultFont {
		t.Fatalf("defaults: %+v", p)
	}
	if p.Collapsed == nil || p.HiddenProjects == nil {
		t.Fatalf("nil maps: %+v", p)
	}
	p.SidebarWidth = 10
	p.Selected = "s1"
	p.RemoteHosts = []Remote{{Name: "box", Addr: "tailcat://code"}}
	p.SSHHosts = []SSHHost{{Name: "dev", Addr: "me@dev"}}
	p.K8sPods = []K8sPod{{Name: "web-0", Command: "kubectl"}}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	got := Load()
	if got.Selected != "s1" || got.SidebarWidth != minSidebar {
		t.Fatalf("loaded prefs: selected=%q width=%v", got.Selected, got.SidebarWidth)
	}
	if len(got.RemoteHosts) != 1 || !got.RemoteHosts[0].Tailcat() {
		t.Fatalf("remote hosts = %+v", got.RemoteHosts)
	}
	if len(got.SSHHosts) != 1 || len(got.K8sPods) != 1 {
		t.Fatalf("hosts/pods = %+v %+v", got.SSHHosts, got.K8sPods)
	}
	if _, err := filepath.Abs(Path()); err != nil {
		t.Fatal(err)
	}
}
