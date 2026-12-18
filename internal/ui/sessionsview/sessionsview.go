// Package sessionsview holds the sessions pane: the sessions of the coding
// agent running in a pane, as the agent keeps them, newest first. A click
// switches that pane's agent to the session.
package sessionsview

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/labels"
	"hyla/internal/proto"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/info"
	"hyla/internal/ui/paints"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// tick is how often the pane reads the agent's sessions again.
const tick = 10 * time.Second

// recentWindow is how long ago a session counts as recent: the last day.
const recentWindow = 24 * time.Hour

// App is what the view asks of the app it shows in.
type App interface {
	// SelectedSession is the session the window shows, and HostOf the
	// machine a session or a pane is of.
	SelectedSession() *proto.Session
	HostOf(id string) *host.Host
	// AgentSessionsNow is what the view shows, and SetAgentSessions holds it.
	AgentSessionsNow() *Info
	SetAgentSessions(st *Info)
	// Main runs fn on the main thread, AfterFrame runs fn after the frame.
	Main(fn func())
	AfterFrame(fn func())
	// Toast tells a failure.
	Toast(msg string)
}

// Info is what the sessions pane shows.
type Info struct {
	Session string
	Target  string // the pane the sessions pane names, as the pane holds it
	ReadAt  time.Time
	Busy    bool
	Res     *proto.AgentSessions
	Err     string
	// Switching is the session a click is switching the agent to.
	Switching string
	// RecentClosed and OlderClosed are the sections the user folded.
	RecentClosed, OlderClosed bool
}

// Pane draws a pane's coding agent's sessions in a pane of its own.
func Pane(x App, c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	st := InfoOf(x, s, p)
	tickRead(x, c, st, s, p)
	ui.Scroll(c.Key("sessions-pane")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Padding(2, 6, 6, 6).AlignItems(ui.Stretch).Children(func() {
			list(x, c, pal, s, st)
		})
	})
}

// InfoOf returns the pane's state, made once.
func InfoOf(x App, s *proto.Session, p *proto.Pane) *Info {
	st := x.AgentSessionsNow()
	if st == nil || st.Session != s.ID || st.Target != p.Sessions {
		st = &Info{Session: s.ID, Target: p.Sessions}
		x.SetAgentSessions(st)
	}
	return st
}

// tickRead asks hylad for the agent's sessions as it falls due, and at
// once when the pane's target switched sessions elsewhere.
func tickRead(x App, c *ui.Context, st *Info, s *proto.Session, p *proto.Pane) {
	if st.Res != nil && st.Res.Pane != "" && !st.Busy && time.Since(st.ReadAt) >= time.Second {
		if tp := s.PaneByID(st.Res.Pane); tp != nil && tp.AgentSessionID != "" && tp.AgentSessionID != st.Res.Current {
			st.ReadAt = time.Time{}
		}
	}
	if !st.Busy && time.Since(st.ReadAt) >= tick {
		st.ReadAt, st.Busy = time.Now(), true
		read(x, st, s, p)
	}
	c.After(tick)
}

func read(x App, st *Info, s *proto.Session, p *proto.Pane) {
	h := x.HostOf(s.ID)
	if h == nil || h.Client == nil {
		st.Busy = false
		return
	}
	cl := h.Client
	target := p.Sessions
	go func() {
		var r proto.AgentSessions
		err := cl.Call("sessions.get", proto.AgentSessionsParams{Session: s.ID, Pane: target}, &r)
		x.Main(func() {
			if x.AgentSessionsNow() != st {
				return
			}
			st.Busy = false
			if err != nil {
				st.Err = locales.SessionsDown()
				return
			}
			st.Res, st.ReadAt, st.Err = &r, time.Now(), ""
		})
	}()
}

func list(x App, c *ui.Context, pal *theme.Palette, s *proto.Session, st *Info) {
	if st.Err != "" {
		info.Empty(c, pal, st.Err)
		return
	}
	res := st.Res
	if res == nil {
		info.Empty(c, pal, locales.SessionsWait())
		return
	}
	if res.Note != "" {
		info.Empty(c, pal, res.Note)
		return
	}
	if len(res.Sessions) == 0 {
		info.Empty(c, pal, locales.SessionsEmpty())
		return
	}
	now := c.Now()
	cutoff := now.Add(-recentWindow).UnixMilli()
	var recent, older []proto.AgentSessionInfo
	for _, row := range res.Sessions {
		if row.Updated > 0 && row.Updated >= cutoff {
			recent = append(recent, row)
		} else {
			older = append(older, row)
		}
	}
	ui.Column(c).AlignItems(ui.Stretch).Gap(2).Children(func() {
		if len(recent) > 0 {
			section(c, pal, "sec-recent", locales.SessionsRecent(strconv.Itoa(len(recent))), &st.RecentClosed)
			if !st.RecentClosed {
				for _, row := range recent {
					sessionRow(x, c, pal, s, st, row, now)
				}
			}
		}
		if len(older) > 0 {
			if len(recent) > 0 {
				ui.Box(c).Height(8)
			}
			section(c, pal, "sec-older", locales.SessionsOlder(strconv.Itoa(len(older))), &st.OlderClosed)
			if !st.OlderClosed {
				for _, row := range older {
					sessionRow(x, c, pal, s, st, row, now)
				}
			}
		}
	})
}

func section(c *ui.Context, pal *theme.Palette, key, label string, closed *bool) {
	hdr := ui.Row(c.Key(key)).MinHeight(28).Padding(2, 10, 2, 8).Gap(5).Radius(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if hdr.Hovered() {
		hdr.Background(pal.RowHover)
	}
	if hdr.Clicked() {
		*closed = !*closed
	}
	hdr.Children(func() {
		chev := ui.Icon(c, glyph.Chevron).Size(10, 10).TextColor(pal.TextFaint).Shrink(0)
		turn := float32(0)
		if !*closed {
			turn = 90
		}
		chev.Rotate(chev.AnimateTo("turn", turn, ui.Snappy))
		ui.Text(c, label).FontSize(style.T(11.5)).FontWeight(600).TextColor(pal.TextMuted).SingleLine()
	})
}

func sessionRow(x App, c *ui.Context, pal *theme.Palette, s *proto.Session, st *Info, row proto.AgentSessionInfo, now time.Time) {
	r := ui.Row(c.Key("agent-session-"+row.ID)).MinHeight(34).Padding(0, 14, 0, 14).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	current := st.Res != nil && st.Res.Current == row.ID
	switch {
	case current:
		r.Background(pal.Accent.Alpha(0.12))
	case r.Hovered():
		r.Background(pal.RowHover)
	}
	if r.Clicked() {
		switchSession(x, s, st, row)
	}
	if row.Dir != "" {
		r.Tooltip(row.Dir)
	}
	weight := 400
	if current {
		weight = 600
	}
	r.Children(func() {
		ui.Text(c, sessionTitle(row)).FontSize(style.T(13)).TextColor(pal.Text).FontWeight(weight).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if ago := paints.Ago(row.Updated, now); ago != "" {
			ui.Text(c, ago).FontSize(style.T(11)).TextColor(pal.TextFaint).FontFeatures("tnum").SingleLine().Shrink(0)
		}
	})
}

func sessionTitle(row proto.AgentSessionInfo) string {
	if row.Title != "" {
		return row.Title
	}
	if row.Dir != "" {
		if name := labels.DirName(row.Dir); name != "" {
			return name
		}
	}
	return row.ID
}

// switchSession asks hylad to switch the pane's agent to row's session.
func switchSession(x App, s *proto.Session, st *Info, row proto.AgentSessionInfo) {
	if st.Switching != "" || st.Res == nil || st.Res.Current == row.ID {
		return
	}
	h := x.HostOf(s.ID)
	if h == nil || h.Client == nil {
		x.Toast(locales.SessionsDown())
		return
	}
	st.Switching = row.ID
	cl, target := h.Client, st.Res.Pane
	go func() {
		var ok bool
		err := cl.Call("sessions.switch", proto.SwitchAgentSessionParams{Session: s.ID, Pane: target, ID: row.ID}, &ok)
		x.Main(func() {
			if x.AgentSessionsNow() != st {
				return
			}
			st.Switching = ""
			if err != nil {
				x.Toast(locales.SessionsSwitchFailed(err.Error()))
				return
			}
			if st.Res != nil {
				st.Res.Current = row.ID
				st.ReadAt = time.Time{}
			}
		})
	}()
}
