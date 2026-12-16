package hosts

import (
	"testing"

	"hyla/internal/app/host"
	"hyla/internal/proto"
)

func TestMergeStateKeepsOtherHosts(t *testing.T) {
	local := &host.Host{Name: "local", Loaded: true, Conn: host.StateReady}
	remote := &host.Host{Name: "remote", Addr: "tcp://127.0.0.1:1", Loaded: true, Conn: host.StateReady}
	s := Set{Machines: []*host.Host{local, remote}}
	s.MergeState(local, proto.State{
		Projects: []proto.Project{{ID: "p1", Name: "one"}},
		Sessions: []proto.Session{{ID: "s1", Project: "p1", Panes: []proto.Pane{{ID: "a"}}}},
	})
	s.MergeState(remote, proto.State{
		Projects: []proto.Project{{ID: "p2", Name: "two"}},
		Sessions: []proto.Session{{ID: "s2", Project: "p2", Panes: []proto.Pane{{ID: "b"}}}},
	})
	if s.HostOf("s1") != local || s.HostOf("s2") != remote || s.HostOf("b") != remote {
		t.Fatalf("owner = %+v", s.Owner)
	}
	if len(s.SessionsOf(local)) != 1 || s.SessionsOf(local)[0].ID != "s1" {
		t.Fatalf("local sessions = %+v", s.SessionsOf(local))
	}
	if len(s.ProjectsOf(remote)) != 1 || s.ProjectsOf(remote)[0].ID != "p2" {
		t.Fatalf("remote projects = %+v", s.ProjectsOf(remote))
	}
	if s.AllLoaded() != true {
		t.Fatal("hosts without connecting state should be loaded")
	}
}
