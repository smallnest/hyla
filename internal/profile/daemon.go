package profile

import (
	"fmt"
	"slices"

	"hyla/internal/proto"
)

// Daemon is the session skeleton a profile keeps: the projects, the live
// sessions with the panes they had, their directories, commands that
// identify them, coding agents' sessions to resume, and layouts. Terminal
// histories and the agents' conversations themselves are not part of it.
type Daemon struct {
	Version  int                  `json:"version"`
	Projects []proto.Project      `json:"projects"`
	Sessions []DaemonSession      `json:"sessions"`
	Ended    []proto.EndedSession `json:"ended,omitempty"`
	Saved    int64                `json:"saved"`
}

// DaemonSession is one session of a profile.
type DaemonSession struct {
	ID         string        `json:"id"`
	Project    string        `json:"project"`
	Name       string        `json:"name,omitempty"`
	AgentNamed bool          `json:"agentNamed,omitempty"`
	Created    int64         `json:"created"`
	Layout     *proto.Layout `json:"layout,omitempty"`
	Focus      string        `json:"focus,omitempty"`
	Panes      []DaemonPane  `json:"panes"`
}

// DaemonPane is one pane of a profile: a terminal or agent pane, a
// browser page, a file, a timeline, subagents, a sessions pane, or a
// plugin's view, with the place it had in its session.
type DaemonPane struct {
	ID          string              `json:"id"`
	Dir         string              `json:"dir,omitempty"`
	Command     []string            `json:"command,omitempty"`
	URL         string              `json:"url,omitempty"`
	Title       string              `json:"title,omitempty"`
	File        string              `json:"file,omitempty"`
	Timeline    string              `json:"timeline,omitempty"`
	Subagents   bool                `json:"subagents,omitempty"`
	Sessions    string              `json:"sessions,omitempty"`
	Hongguo     bool                `json:"hongguo,omitempty"`
	Plugin      string              `json:"plugin,omitempty"`
	PluginView  string              `json:"pluginView,omitempty"`
	PluginArgs  map[string]string   `json:"pluginArgs,omitempty"`
	PluginTitle string              `json:"pluginTitle,omitempty"`
	Background  bool                `json:"background,omitempty"`
	Agent       *proto.AgentSession `json:"agent,omitempty"`
	Turn        *proto.Turn         `json:"turn,omitempty"`
	Resume      *ResumeRecord       `json:"resume,omitempty"`
	Created     int64               `json:"created"`
	Cols        int                 `json:"cols"`
	Rows        int                 `json:"rows"`
}

// ResumeRecord is a program's reported resume command (OSC 7577), kept
// with the pane it ran in. A profile stores it but does not replay it when
// loaded: only an agent's conversation resumes.
type ResumeRecord struct {
	PID  int      `json:"pid"`
	Argv []string `json:"argv"`
	Cwd  string   `json:"cwd,omitempty"`
	Time int64    `json:"time,omitempty"`
}

// Validate checks that d is a coherent session skeleton: unique IDs,
// layouts that match each session's panes, and projects that exist.
func (d *Daemon) Validate() []string {
	var out []string
	if d.Version != 0 && d.Version != 2 {
		out = append(out, fmt.Sprintf("unsupported daemon state version %d", d.Version))
	}
	projects := map[string]bool{}
	for _, p := range d.Projects {
		switch {
		case p.ID == "":
			out = append(out, "project with empty id")
		case projects[p.ID]:
			out = append(out, fmt.Sprintf("duplicate project id %q", p.ID))
		default:
			projects[p.ID] = true
		}
	}
	if len(d.Projects) > 0 && !projects["default"] {
		// A profile from another machine may name its home project
		// differently; the session must still refer to one of its
		// projects, checked below.
	}
	sessionIDs := map[string]bool{}
	paneIDs := map[string]bool{}
	for _, s := range d.Sessions {
		switch {
		case s.ID == "":
			out = append(out, "session with empty id")
		case sessionIDs[s.ID]:
			out = append(out, fmt.Sprintf("duplicate session id %q", s.ID))
		}
		sessionIDs[s.ID] = true
		if s.Project == "" {
			out = append(out, fmt.Sprintf("session %q has no project", s.ID))
		} else if !projects[s.Project] {
			out = append(out, fmt.Sprintf("session %q names unknown project %q", s.ID, s.Project))
		}
		if len(s.Panes) == 0 {
			out = append(out, fmt.Sprintf("session %q has no panes", s.ID))
			continue
		}
		local := map[string]bool{}
		for _, p := range s.Panes {
			switch {
			case p.ID == "":
				out = append(out, fmt.Sprintf("session %q has a pane with empty id", s.ID))
			case paneIDs[p.ID]:
				out = append(out, fmt.Sprintf("duplicate pane id %q", p.ID))
			}
			paneIDs[p.ID] = true
			local[p.ID] = true
			if p.Agent != nil && p.Agent.ID == "" {
				out = append(out, fmt.Sprintf("pane %q names an empty agent session", p.ID))
			}
		}
		if s.Layout != nil {
			got := s.Layout.Panes()
			if len(got) != len(local) {
				out = append(out, fmt.Sprintf("session %q layout has %d panes, session has %d", s.ID, len(got), len(local)))
			}
			seen := map[string]bool{}
			for _, id := range got {
				if !local[id] {
					out = append(out, fmt.Sprintf("session %q layout names unknown pane %q", s.ID, id))
				}
				if seen[id] {
					out = append(out, fmt.Sprintf("session %q layout repeats pane %q", s.ID, id))
				}
				seen[id] = true
			}
		}
		if s.Focus != "" && !local[s.Focus] {
			out = append(out, fmt.Sprintf("session %q focuses unknown pane %q", s.ID, s.Focus))
		}
	}
	// Ended conversations belong to the daemon's history, not to a
	// profile; reject a file that carries them so an old or hand-made file
	// cannot smuggle history into a switch.
	if len(d.Ended) > 0 {
		out = append(out, "profile contains ended conversation history")
	}
	return out
}

// LayoutFor returns the session's layout when it matches its panes, else
// a simple row of its panes.
func LayoutFor(s DaemonSession) *proto.Layout {
	if l := s.Layout; l != nil {
		got := l.Panes()
		if len(got) == len(s.Panes) && slices.ContainsFunc(s.Panes, func(p DaemonPane) bool { return true }) {
			ok := true
			for _, p := range s.Panes {
				if slices.Index(got, p.ID) < 0 {
					ok = false
					break
				}
			}
			if ok {
				return l.Clone()
			}
		}
	}
	if len(s.Panes) == 0 {
		return nil
	}
	var l *proto.Layout
	for i, p := range s.Panes {
		if i == 0 {
			l = &proto.Layout{Pane: p.ID}
			continue
		}
		l = l.Split(s.Panes[0].ID, p.ID, "right", 0.5)
	}
	return l
}
