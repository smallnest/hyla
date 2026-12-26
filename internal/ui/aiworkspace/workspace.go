// Package aiworkspace pairs everyday development requests with Hyla tools.
package aiworkspace

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

type State struct {
	Open bool
	Task string
}

type App interface {
	RunID(string, map[string]string)
	PutCopy(string)
	Toast(string)
	FocusTerminal()
}

type workflow struct {
	name, action  string
	example, tool func() string
	terms         string
}

var workflows = []workflow{
	{"universe", "arena.open", locales.WorkspaceUniverse, locales.ActionArenaOpen, "方案|对比|比较|alternatives|compare|designs|approaches|比較|複数案"},
	{"pane-swarm", "swarm.open", locales.WorkspaceTeam, locales.SwarmBoard, "swarm|分工|协作|并行开发|split|divide|across agents|parallel development|分担|並行開発"},
	{"dream", "dream.open", locales.WorkspaceDream, locales.DreamBoard, "晚上|今晚|夜间|夜里|定时|overnight|tonight|schedule|夜間|今夜"},
	{"wormhole", "", locales.WorkspaceTransfer, locales.WorkspaceGuide, "机器|电脑|跨机|迁移|machine|computer|laptop|transfer|マシン|移行"},
}

// An explicit skill wins. Ambiguous requests can always be routed manually.
func recommend(task string) string {
	q := strings.ToLower(strings.TrimSpace(task))
	for _, w := range workflows {
		if q == w.name || q == "/"+w.name || strings.HasPrefix(q, "/"+w.name+" ") {
			return w.name
		}
	}
	for _, w := range workflows {
		for term := range strings.SplitSeq(w.terms, "|") {
			if strings.Contains(q, term) {
				return w.name
			}
		}
	}
	return ""
}

func (w workflow) prompt(task string) string {
	task = strings.TrimSpace(task)
	if task == "" {
		task = w.example()
	}
	if prefix, rest, _ := strings.Cut(task, " "); strings.HasPrefix(prefix, "/") {
		for _, other := range workflows {
			if strings.EqualFold(prefix, "/"+other.name) {
				task = strings.TrimSpace(rest)
				break
			}
		}
	}
	return strings.TrimSpace("/" + w.name + " " + task)
}

func (s *State) View(a App, c *ui.Context, pal *theme.Palette) {
	if !s.Open {
		return
	}
	var action, copyText string
	ui.DialogBase(c.Key("workspace"), &s.Open, func(backdrop, panel ui.Element) {
		backdrop.Background(pal.Overlay)
		style.Floating(panel.Width(700).Padding(20).Gap(10).Radius(14).Background(pal.Popover), pal).Label(locales.WorkspaceTitle())
		ui.Row(c.Key("heading")).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.WorkspaceTitle()).Grow(1).FontSize(style.T(16)).FontWeight(650).TextColor(pal.Text)
			if style.QuietButton(c, "setup", locales.ActionSkillInstall(), "", pal) {
				action = "skill.install"
			}
		})
		ui.Row(c.Key("request")).Children(func() {
			controls.TextField(c, "task", &s.Task, locales.WorkspaceHint(), 0, pal).AutoFocus()
		})
		ui.Text(c, locales.WorkspaceHelp()).FontSize(style.T(12)).TextColor(pal.TextMuted)
		match := recommend(s.Task)
		for _, w := range workflows {
			ui.Row(c.Key(w.name)).Gap(8).Padding(6).Radius(8).Background(pal.Chip).AlignItems(ui.Center).Children(func() {
				ui.Column(c.Key("scenario")).Grow(1).MinWidth(0).Gap(2).Children(func() {
					title := "/" + w.name
					if match == w.name {
						title = locales.WorkspaceRecommended() + "  " + title
					}
					ui.Text(c, title).FontWeight(650).FontSize(style.T(13)).TextColor(pal.Text)
					ui.Text(c, w.example()).FontSize(style.T(12)).TextColor(pal.TextMuted)
				})
				if style.Button(c, "copy", locales.WorkspaceCopy(), "", match == w.name, pal) {
					copyText = w.prompt(s.Task)
				}
				if style.QuietButton(c, "open", w.tool(), "", pal) {
					if w.action == "" {
						copyText = "hyla help wormhole"
					} else {
						action = w.action
					}
				}
			})
		}
		if style.Button(c, "cancel", locales.CommonCancel(), "esc", false, pal) {
			s.Open = false
		}
	})
	if action != "" || copyText != "" {
		s.Open = false
	}
	if !s.Open {
		s.Task = ""
		a.FocusTerminal()
		if copyText != "" {
			a.PutCopy(copyText)
			if copyText == "hyla help wormhole" {
				a.Toast(copyText)
			} else {
				a.Toast(locales.WorkspaceCopied())
			}
		} else if action != "" {
			a.RunID(action, nil)
		}
	}
}
