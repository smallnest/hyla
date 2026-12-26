package boardsdialog

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"hyla/internal/proto"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// OpenBoard opens the Dream board (dream true) or the Swarm board.
func OpenBoard(a App, dream bool) {
	h := a.SelectedHost()
	if h == nil || h.Client == nil {
		a.Toast(locales.HostNotConnected(""))
		return
	}
	d := &State{Open: true, Host: h, board: "swarm"}
	if dream {
		d.board = "dream"
	}
	a.SetBoardsAsk(d)
	loadBoard(a, d)
}

func loadBoard(a App, d *State) {
	if d.board == "dream" {
		var runs []proto.FactoryRun
		execute(a, d, "factory.list", nil, &runs, func() {
			d.dreams = nil
			for i := len(runs) - 1; i >= 0; i-- {
				if runs[i].Dream {
					d.dreams = append(d.dreams, runs[i])
				}
			}
			d.Loaded = true
		})
	} else {
		var groups []proto.Swarm
		execute(a, d, "swarm.list", proto.SwarmListParams{}, &groups, func() { d.swarms = groups; d.Loaded = true })
	}
}

// View draws the Dream or Swarm board while d is non-nil.
func View(a App, c *ui.Context, pal *theme.Palette, d *State) {
	if d == nil {
		return
	}
	boardView(a, c, pal, d)
}

func boardView(a App, c *ui.Context, pal *theme.Palette, d *State) {
	title := locales.SwarmBoard()
	if d.board == "dream" {
		title = locales.DreamBoard()
	}
	ui.DialogBase(c.Key(d.board), &d.Open, func(backdrop, panel ui.Element) {
		backdrop.Background(pal.Overlay)
		style.Floating(panel.Width(720).MaxHeight(590).Padding(20).Gap(10).Radius(14).Background(pal.Popover), pal).Label(title)
		ui.Row(c.Key("head")).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(style.T(16)).FontWeight(650).Grow(1).TextColor(pal.Text)
			if d.Busy {
				ui.Spinner(c)
			}
			if style.QuietButton(c, "reload", locales.MqRefresh(), "", pal) {
				loadBoard(a, d)
			}
			if style.Button(c, "close", locales.CommonCancel(), "esc", false, pal) {
				d.Open = false
			}
		})
		if d.Err != "" {
			ui.Text(c, d.Err).TextColor(pal.Danger)
		}
		if d.Loaded && len(d.dreams)+len(d.swarms) == 0 {
			ui.Text(c, locales.BoardEmpty()).TextColor(pal.TextMuted)
		}
		ui.Scroll(c.Key("rows")).MaxHeight(460).Children(func() {
			ui.Column(c.Key("list")).Gap(10).Children(func() {
				for _, run := range d.dreams {
					dreamCard(a, c, pal, d, run)
				}
				for _, group := range d.swarms {
					swarmCard(a, c, pal, d, group)
				}
			})
		})
	})
	if !d.Open {
		a.SetBoardsAsk(nil)
		a.FocusTerminal()
	}
}

func dreamCard(a App, c *ui.Context, pal *theme.Palette, d *State, run proto.FactoryRun) {
	ui.Column(c.Key(run.ID)).Padding(12).Radius(10).Gap(6).Background(pal.Chip).Children(func() {
		when := time.UnixMilli(max(run.StartAt, run.CreatedAt)).Format("01-02 15:04")
		ui.Text(c, when+" · "+run.ID+" · "+run.Agent+" · "+run.Status).TextColor(pal.Accent).FontWeight(600)
		ui.Text(c, run.Repo).TextColor(pal.TextMuted).SingleLine().Ellipsis("…")
		for _, task := range run.Tasks {
			ui.Row(c.Key(task.ID)).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, strings.TrimPrefix(task.Title, "Hyla Dream / ")+" · "+task.Status).TextColor(pal.Text).Grow(1)
				if task.Tokens > 0 || task.CostUSD > 0 {
					ui.Text(c, fmt.Sprintf("%d tokens · $%.3f", task.Tokens, task.CostUSD)).TextColor(pal.TextMuted)
				}
				if task.SessionID != "" && style.QuietButton(c, "session-"+task.ID, task.SessionID, "", pal) {
					a.SelectSession(task.SessionID)
					d.Open = false
				}
				if task.Worktree != "" && style.QuietButton(c, "replay-"+task.ID, "Replay", "", pal) {
					var out proto.DreamReplayResult
					execute(a, d, "dream.replay", proto.DreamReplayParams{Run: run.ID, Task: task.ID}, &out, func() { a.SelectSession(out.Session.ID); d.Open = false })
				}
			})
			if task.Branch != "" {
				ui.Text(c, task.Branch).FontSize(style.T(11)).TextColor(pal.TextMuted)
			}
			if problem := task.Error + task.TripReason; problem != "" {
				ui.Text(c, problem).TextColor(pal.Danger)
			}
		}
	})
}

func swarmCard(a App, c *ui.Context, pal *theme.Palette, d *State, g proto.Swarm) {
	ui.Column(c.Key(g.ID)).Padding(12).Radius(10).Gap(6).Background(pal.Chip).Children(func() {
		ui.Text(c, g.Title+" · "+g.ID).TextColor(pal.Accent).FontWeight(600)
		if g.Goal != "" {
			ui.Text(c, g.Goal).TextColor(pal.Text)
		}
		for _, m := range g.Members {
			ui.Text(c, "@"+m.Name+" · "+m.Agent+" · "+m.Role+" · "+m.State).TextColor(pal.TextMuted)
		}
		for _, msg := range g.Messages[max(0, len(g.Messages)-50):] {
			ui.Text(c, fmt.Sprintf("#%d  @%s  %s   %s", msg.Seq, msg.From, msg.Channel, msg.Body)).TextColor(pal.Text)
		}
		if d.selected == g.ID {
			ui.Row(c.Key("post-" + g.ID)).Gap(6).Children(func() {
				controls.TextField(c, "message", &d.message, locales.BoardMessage(), 0, pal)
				if style.QuietButton(c, "send", locales.BoardPost(), "", pal) && strings.TrimSpace(d.message) != "" {
					execute(a, d, "swarm.post", proto.SwarmPostParams{Swarm: g.ID, From: "user", Body: d.message}, nil, func() { d.message = ""; loadBoard(a, d) })
				}
			})
		} else if style.QuietButton(c, "post-"+g.ID, locales.BoardPost(), "", pal) {
			d.selected = g.ID
			d.message = ""
		}
	})
}
