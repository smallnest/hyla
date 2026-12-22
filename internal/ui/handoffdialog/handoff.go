package handoffdialog

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

var targetAgents = []string{"claude", "codex", "agy", "opencode", "pi", "pigo"}

// SiblingPane describes another terminal pane in the same session.
type SiblingPane struct {
	ID    string
	Label string
	Agent string
}

// Ask holds the cross-agent Handoff dialog state.
type Ask struct {
	Open        bool
	Host        *host.Host
	SessionID   string
	SourcePane  string
	SourceAgent string
	Mode        string // "split" | "pane"
	TargetAgent string
	TargetPane  string
	Siblings    []SiblingPane
	Prompt      string
	Busy        bool
	Err         string
}

// Open initializes and opens the Handoff dialog for the focused terminal pane.
func Open(a App) {
	h := a.SelectedHost()
	if h == nil || h.Client == nil {
		label := "local"
		if h != nil {
			label = h.Label()
		}
		a.Toast(locales.HostNotConnected(label))
		return
	}
	s := a.SelectedSession()
	if s == nil {
		return
	}
	focusID := a.FocusOf(s)
	p := s.PaneByID(focusID)
	if p == nil {
		p = s.FocusPane()
	}
	if p == nil || p.Shown() {
		return
	}

	srcAgent := strings.ToLower(strings.TrimSpace(p.Agent))
	defaultAgent := "codex"
	for _, cand := range targetAgents {
		if cand != srcAgent {
			defaultAgent = cand
			break
		}
	}

	var siblings []SiblingPane
	for _, sp := range s.Panes {
		if sp.ID == p.ID || sp.Shown() {
			continue
		}
		lbl := sp.ID
		if len(lbl) > 8 {
			lbl = lbl[:8]
		}
		if sp.Agent != "" {
			lbl = fmt.Sprintf("%s (%s)", sp.Agent, lbl)
		} else if sp.Process != "" {
			lbl = fmt.Sprintf("%s (%s)", sp.Process, lbl)
		}
		siblings = append(siblings, SiblingPane{
			ID:    sp.ID,
			Label: lbl,
			Agent: sp.Agent,
		})
	}
	defaultPane := ""
	if len(siblings) > 0 {
		defaultPane = siblings[0].ID
	}

	a.SetHandoffAsk(&Ask{
		Open:        true,
		Host:        h,
		SessionID:   s.ID,
		SourcePane:  p.ID,
		SourceAgent: srcAgent,
		Mode:        "split",
		TargetAgent: defaultAgent,
		TargetPane:  defaultPane,
		Siblings:    siblings,
	})
}

// View draws the Handoff dialog while d is non-nil.
func View(a App, c *ui.Context, pal *theme.Palette, d *Ask) {
	if d == nil {
		return
	}
	ui.DialogBase(c.Key("handoff"), &d.Open, func(backdrop, panel ui.Element) {
		backdrop.Background(pal.Overlay)
		style.Floating(panel.Width(600).Padding(22).Gap(12).Radius(14).Background(pal.Popover), pal).
			Label(locales.HandoffTitle())

		ui.Column(c.Key("ho-hdr")).Gap(2).Children(func() {
			ui.Text(c, locales.HandoffTitle()).FontSize(style.T(15)).FontWeight(650).TextColor(pal.Text)
			ui.Text(c, locales.HandoffSubtitle()).FontSize(style.T(12.5)).TextColor(pal.TextMuted).LineHeight(1.35)
		})

		ui.Row(c.Key("ho-mode")).Gap(8).AlignItems(ui.Center).Children(func() {
			if style.SizedButton(c, "mode-split", locales.HandoffModeSplit(), "", d.Mode == "split", 26, 7, pal) {
				d.Mode = "split"
			}
			if style.SizedButton(c, "mode-pane", locales.HandoffModePane(), "", d.Mode == "pane", 26, 7, pal) {
				d.Mode = "pane"
			}
		})

		if d.Mode == "pane" {
			ui.Column(c.Key("ho-panes")).Gap(6).Children(func() {
				ui.Text(c, locales.HandoffTargetPane()).FontSize(style.T(12)).FontWeight(600).TextColor(pal.TextMuted)
				if len(d.Siblings) == 0 {
					ui.Box(c.Key("no-sibs")).Padding(10, 12).Radius(8).Background(pal.Chip).Children(func() {
						ui.Text(c, locales.HandoffNoSiblingPanes()).FontSize(style.T(12)).TextColor(pal.TextMuted)
					})
				} else {
					ui.Row(c.Key("sib-list")).Gap(6).Wrap().Children(func() {
						for _, sp := range d.Siblings {
							if style.SizedButton(c, "sib-"+sp.ID, sp.Label, "", d.TargetPane == sp.ID, 26, 7, pal) {
								d.TargetPane = sp.ID
							}
						}
					})
				}
			})
		} else {
			ui.Column(c.Key("ho-agents")).Gap(6).Children(func() {
				ui.Text(c, locales.HandoffTargetAgent()).FontSize(style.T(12)).FontWeight(600).TextColor(pal.TextMuted)
				ui.Row(c.Key("agent-chips")).Gap(6).Wrap().Children(func() {
					for _, ag := range targetAgents {
						if style.SizedButton(c, "ag-"+ag, ag, "", d.TargetAgent == ag, 26, 7, pal) {
							d.TargetAgent = ag
						}
					}
				})
			})
		}

		pIn := controls.TextField(c, "ho-prompt", &d.Prompt, locales.HandoffPromptPlaceholder(), 0, pal)
		submit := pIn.Submitted()

		if d.Err != "" {
			ui.Text(c, d.Err).FontSize(style.T(12)).TextColor(pal.Danger)
		}

		canSubmit := !d.Busy && (d.Mode == "split" || (d.Mode == "pane" && d.TargetPane != ""))
		ui.Row(c.Key("ho-actions")).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if style.Button(c, "ho-cancel", locales.CommonCancel(), "esc", false, pal) {
				d.Open = false
			}
			if (style.Button(c, "ho-go", locales.HandoffSubmit(), "return", true, pal) || submit) && canSubmit {
				submitHandoff(a, d)
			}
		})
	})

	if !d.Open {
		a.SetHandoffAsk(nil)
		a.FocusTerminal()
	}
}

func submitHandoff(a App, d *Ask) {
	if d.Busy || d.Host == nil || d.Host.Client == nil {
		return
	}
	cl := d.Host.Client
	req := proto.HandoffParams{
		From:      d.SourcePane,
		Prompt:    strings.TrimSpace(d.Prompt),
		Direction: "right",
	}
	if d.Mode == "pane" {
		req.ToPane = d.TargetPane
	} else {
		req.ToAgent = d.TargetAgent
	}
	d.Busy = true
	d.Err = ""
	go func() {
		var res proto.HandoffResult
		err := cl.Call("pane.handoff", req, &res)
		a.Main(func() {
			if a.HandoffAskNow() != d {
				return
			}
			d.Busy = false
			if err != nil {
				d.Err = err.Error()
				return
			}
			d.Open = false
			targetAgent := res.TargetAgent
			if targetAgent == "" {
				targetAgent = "pane"
			}
			a.Toast(locales.HandoffDoneToast(targetAgent, res.TargetPane))
			if res.TargetSession != "" {
				a.SelectSession(res.TargetSession)
			}
			if s := a.SelectedSession(); s != nil && res.TargetPane != "" {
				a.SetFocus(s, res.TargetPane)
			}
		})
	}()
}
