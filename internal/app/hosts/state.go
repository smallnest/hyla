// Package hosts holds the machines the app shows and the merged state of
// their hylads: which host each session, pane and project belongs to.
package hosts

import (
	"strings"

	"hyla/internal/app/host"
	"hyla/internal/proto"
)

// Set is the app's hosts and the state merged from them. It lives on the
// main thread.
type Set struct {
	// Machines are the hylads the app shows, this machine's first.
	Machines []*host.Host
	// Owner is the host of each session, pane and project.
	Owner map[string]*host.Host
	// St is what the hosts hold, each host's sessions and projects after the
	// one before's.
	St proto.State
	// StateLoaded reports whether a state came.
	StateLoaded bool
}

// Local returns this machine's host.
func (s *Set) Local() *host.Host { return s.Machines[0] }

// HostOf returns the host of a session, pane or project; this machine when
// the id is unknown.
func (s *Set) HostOf(id string) *host.Host {
	if h := s.Owner[id]; h != nil {
		return h
	}
	return s.Local()
}

// HostNamed returns a remote host by name, else nil.
func (s *Set) HostNamed(name string) *host.Host {
	for _, h := range s.Machines[1:] {
		if strings.EqualFold(h.Name, name) {
			return h
		}
	}
	return nil
}

// SessionsOf returns a host's sessions, in the state the app shows.
func (s *Set) SessionsOf(h *host.Host) []proto.Session {
	var out []proto.Session
	for _, session := range s.St.Sessions {
		if s.HostOf(session.ID) == h {
			out = append(out, session)
		}
	}
	return out
}

// ProjectsOf returns a host's projects, in the state the app shows.
func (s *Set) ProjectsOf(h *host.Host) []proto.Project {
	var out []proto.Project
	for _, p := range s.St.Projects {
		if s.HostOf(p.ID) == h {
			out = append(out, p)
		}
	}
	return out
}

// SessionsOn is SessionsOf under the name quit asks.
func (s *Set) SessionsOn(h *host.Host) []proto.Session { return s.SessionsOf(h) }

// AllLoaded reports whether every host's state came, or failed to.
func (s *Set) AllLoaded() bool {
	for _, h := range s.Machines {
		if !h.Loaded && h.Conn == host.StateConnecting {
			return false
		}
	}
	return true
}

// OwnerOf returns the ownership map, and SetOwner replaces it.
func (s *Set) OwnerOf() map[string]*host.Host   { return s.Owner }
func (s *Set) SetOwner(o map[string]*host.Host) { s.Owner = o }

// MergeState replaces the state of host h with st, keeping the other hosts'
// state and ownership.
func (s *Set) MergeState(h *host.Host, st proto.State) {
	owner := map[string]*host.Host{}
	var projects []proto.Project
	var sessions []proto.Session
	for _, o := range s.Machines {
		ps, ss := st.Projects, st.Sessions
		if o != h {
			ps, ss = s.ProjectsOf(o), s.SessionsOf(o)
		}
		for _, p := range ps {
			owner[p.ID] = o
		}
		for _, session := range ss {
			owner[session.ID] = o
			for _, p := range session.Panes {
				owner[p.ID] = o
			}
		}
		projects = append(projects, ps...)
		sessions = append(sessions, ss...)
	}
	s.St.Projects, s.St.Sessions, s.Owner = projects, sessions, owner
}
