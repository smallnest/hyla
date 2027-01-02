package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/actions"
	"hyla/internal/app/sound"
	"hyla/internal/appdir"
	"hyla/internal/cli"
	"hyla/internal/paths"
	"hyla/internal/platform"
	"hyla/internal/settings"
	"hyla/internal/shell"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/paints"
	"hyla/internal/ui/settings/kit"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

func shellPage(x App, c *ui.Context, pal *theme.Palette) {
	ss, s := x.SettingsState(), x.Settings()
	login := shell.Login()
	note := locales.SetShellGroupDetail()
	if x.HostCount() > 1 {
		note += " " + locales.SetShellThisComputer()
	}
	kit.Group(c, pal, locales.SetShellGroup(), note, func() {
		kit.Row(c, pal, locales.SetShell(), locales.SetShellDetail(paths.ShortDir(login)), func() {
			if !ss.ShellEditing {
				ss.ShellDraft = s.Shell
			}
			in := controls.TextField(c, "shell", &ss.ShellDraft, paths.ShortDir(login), 220, pal)
			ss.ShellEditing = in.Focused()
			// Kept as it is submitted, or as the field loses the focus.
			in.OnSubmit(func() { s.Shell = strings.TrimSpace(ss.ShellDraft) })
			if !ss.ShellEditing && strings.TrimSpace(ss.ShellDraft) != s.Shell {
				s.Shell = strings.TrimSpace(ss.ShellDraft)
			}
		})
		kit.Row(c, pal, locales.SetScrollback(), locales.SetScrollbackDetail(), func() {
			sizes := []int{0, 1, 4, 16, 64}
			if !slices.Contains(sizes, s.Scrollback) {
				sizes = append(sizes, s.Scrollback)
			}
			controls.Popup(c, "sb", &s.Scrollback, sizes, func(mb int) string {
				if mb == 0 {
					return locales.CommonNone()
				}
				return strconv.Itoa(mb) + " MB"
			}, 130, pal)
		})
	})
	kit.Group(c, pal, locales.SetPromptGroup(), locales.SetPromptGroupDetail(), func() {
		kit.Row(c, pal, locales.SetPromptBox(), locales.SetPromptBoxDetail(), func() {
			style.Toggle(c.Key("prompt-box"), &s.PromptBox, pal)
		})
		if !s.PromptBox {
			return
		}
		kit.Row(c, pal, locales.SetPromptComplete(), locales.SetPromptCompleteDetail(), func() {
			style.Toggle(c.Key("prompt-complete"), &s.PromptComplete, pal)
		})
		kit.Row(c, pal, locales.SetPromptSuggest(), locales.SetPromptSuggestDetail(), func() {
			style.Toggle(c.Key("prompt-suggest"), &s.PromptSuggest, pal)
		})
		if !s.PromptSuggest {
			return
		}
		kit.Row(c, pal, locales.SetPromptSuggestURL(), "", func() {
			promptField(c, "prompt-url", &ss.PromptDraft[0], &ss.PromptEditing[0], &s.PromptSuggestURL, "https://api.openai.com/v1", pal)
		})
		kit.Row(c, pal, locales.SetPromptSuggestModel(), "", func() {
			promptField(c, "prompt-model", &ss.PromptDraft[1], &ss.PromptEditing[1], &s.PromptSuggestModel, "gpt-5", pal)
		})
		kit.Row(c, pal, locales.SetPromptSuggestKey(), "", func() {
			place := "sk-…"
			if s.PromptSuggestKey != "" {
				place = "••••••••"
			}
			in := controls.PasswordField(c, "prompt-key", ss.Secret("prompt-key"), &ss.PromptKeyDraft, place, 220, pal).
				Label(locales.SetPromptSuggestKey())
			save := func() {
				if v := strings.TrimSpace(ss.PromptKeyDraft); v != "" {
					s.PromptSuggestKey = v
					ss.PromptKeyDraft = ""
				}
			}
			in.OnSubmit(save)
		})
		kit.Row(c, pal, locales.SetPromptSuggestOutput(), locales.SetPromptSuggestOutputDetail(), func() {
			style.Toggle(c.Key("prompt-output"), &s.PromptSuggestOutput, pal)
		})
	})
	kit.Group(c, pal, locales.SetEnvironment(), locales.SetEnvironmentDetail(), func() {
		for i, kv := range s.Env {
			k, v, _ := strings.Cut(kv, "=")
			ui.Row(c.Key("env"+strconv.Itoa(i))).Padding(8, 0).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, k).Font("monospace").FontSize(style.T(12.5)).FontWeight(600).TextColor(pal.Text)
				ui.Text(c, v).Font("monospace").FontSize(style.T(12.5)).TextColor(pal.TextMuted).Grow(1).SingleLine().Ellipsis("…").MinWidth(0)
				idx := i
				paints.IconButton(c, "rm", glyph.Close, locales.CommonRemove(), pal, func() {
					s.Env = slices.Delete(slices.Clone(s.Env), idx, idx+1)
				})
			})
		}
		ui.Row(c).Padding(8, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			addEnv := func() {
				if kv := strings.TrimSpace(ss.EnvDraft); strings.Contains(kv, "=") {
					s.Env = append(slices.Clone(s.Env), kv)
					ss.EnvDraft = ""
				}
			}
			controls.TextField(c, "env-new", &ss.EnvDraft, "NAME=value", 0, pal).Font("monospace").OnSubmit(addEnv)
			if style.FieldButton(c, "env-add", locales.CommonAdd(), false, pal) {
				addEnv()
			}
		})
	})
}

// promptField is a row's field over one of the prompt box's settings,
// kept as a draft while it is edited, so that the configuration is
// written as the field is submitted rather than at every key.
func promptField(c *ui.Context, key string, draft *string, editing *bool, value *string, placeholder string, pal *theme.Palette) {
	if !*editing {
		*draft = *value
	}
	in := controls.TextField(c, key, draft, placeholder, 220, pal)
	*editing = in.Focused()
	set := func() {
		if v := strings.TrimSpace(*draft); v != *value {
			*value = v
		}
	}
	in.OnSubmit(set)
	// Kept as it is submitted, or as the field loses the focus.
	if !*editing && strings.TrimSpace(*draft) != *value {
		*value = strings.TrimSpace(*draft)
	}
}

func notificationsPage(x App, c *ui.Context, pal *theme.Palette) {
	s := x.Settings()
	note := ""
	if !mygo.NotificationsSupported() {
		note = locales.SetNotifyUnpackaged()
	}
	// A chime for each state: the sound, which rings as it is chosen, and
	// one switch, which rings it as it turns on. A state turns its chime
	// on and off with its notification, as the system tells of the state
	// and Hyla rings for it.
	pick := func(row *settings.When) {
		ui.Select(c, &row.Sound, sound.Names()).Width(150).Shrink(0).OnChange(func() {
			sound.Play(row.Sound)
		})
	}
	on := func(key string, switchOn *bool, row *settings.When) {
		style.Toggle(c.Key(key), switchOn, pal).OnChange(func() {
			row.On = *switchOn
			if row.On {
				sound.Play(row.Sound)
			}
		})
	}
	kit.Group(c, pal, locales.SetNotifyWhen(), note, func() {
		kit.Row(c, pal, locales.SetNotifyWaiting(), locales.SetNotifyWaitingDetail(), func() {
			pick(&s.Chimes.WhenWaiting)
			on("nw", &s.NotifyWaiting, &s.Chimes.WhenWaiting)
		})
		kit.Row(c, pal, locales.SetNotifyDone(), locales.SetNotifyDoneDetail(), func() {
			pick(&s.Chimes.WhenDone)
			on("nd", &s.NotifyDone, &s.Chimes.WhenDone)
		})
		kit.Row(c, pal, locales.SetNotifyFailed(), locales.SetNotifyFailedDetail(), func() {
			pick(&s.Chimes.WhenFailed)
			on("nf", &s.NotifyFailed, &s.Chimes.WhenFailed)
		})
	})
}

func agentsPage(x App, c *ui.Context, pal *theme.Palette) {
	ss, s := x.SettingsState(), x.Settings()
	kit.Group(c, pal, locales.SetRemoteControl(), "", func() {
		kit.Row(c, pal, locales.SetRemoteControlRow(), locales.SetRemoteControlDetail(), func() {
			style.Toggle(c.Key("remote"), &s.RemoteControl, pal)
		})
	})
	codeBlock(c, pal, "hyla do pane.split.down\nhyla do session.attention\nhyla actions        # what hyla do runs")
	kit.Group(c, pal, locales.SetCli(), locales.SetCliDetail(), func() {
		detail := locales.SetCliNotInstalled()
		if ss.CLIPath != "" {
			detail = ss.CLIPath
		}
		kit.Row(c, pal, locales.SetCliRow(), detail, func() {
			label := locales.CommonInstall()
			if ss.CLIPath != "" {
				label = locales.CommonReinstall()
			}
			if style.Button(c, "cli", label, "", ss.CLIPath == "", pal) {
				x.InstallCLI()
				time.AfterFunc(1500*time.Millisecond, func() { x.Main(x.RefreshAgents) })
			}
		})
	})
	kit.Group(c, pal, locales.SetSkills(), locales.SetSkillsDetail(), func() {
		states := cli.SkillStates()
		// One row for every agent, while some is not current: the same
		// install, for each of them, without a row by row.
		need := false
		for _, st := range states {
			need = need || st.State != "current"
		}
		if need {
			kit.Row(c, pal, locales.SetSkillRow(), "", func() {
				label, update := locales.SetSkillInstallAll(), false
				for _, st := range states {
					update = update || st.State == "outdated"
				}
				if update {
					label = locales.SetSkillUpdateAll()
				}
				if style.Button(c, "skill-all", label, "", true, pal) {
					for _, st := range states {
						if err := cli.InstallSkill(st.Agent); err != nil {
							c.Toast(err.Error())
							return
						}
					}
					x.Main(x.RefreshAgents)
				}
			})
		}
		for _, st := range states {
			name := map[string]string{"claude": "Claude Code", "agents": "Codex, OpenCode, Pi, Pigo"}[st.Agent]
			detail := map[string]string{"current": locales.SetSkillInstalled(), "outdated": locales.SetSkillOutdated(), "missing": locales.SetSkillMissing(), "conflict": locales.SetSkillConflict()}[st.State] + " · " + paths.ShortDir(st.Dir)
			kit.Row(c, pal, name, detail, func() {
				agent := st.Agent
				if st.State != "missing" && st.State != "conflict" && style.Button(c, "rm-"+agent, locales.CommonRemove(), "", false, pal) {
					if err := cli.RemoveSkill(agent); err != nil {
						c.Toast(err.Error())
					}
				}
				if st.State != "current" && st.State != "conflict" {
					label := locales.CommonInstall()
					if st.State == "outdated" {
						label = locales.CommonUpdate()
					}
					if style.Button(c, "in-"+agent, label, "", true, pal) {
						if err := cli.InstallSkill(agent); err != nil {
							c.Toast(err.Error())
						}
					}
				}
			})
		}
	})
	kit.Group(c, pal, locales.SetProgramStatus(), locales.SetProgramStatusDetail(), nil)
	codeBlock(c, pal, "hyla report working \"Deploying\" --progress 40\nhyla report blocked \"Approve the migration?\" --kind permission\nhyla report done \"Deployed\"")
}

func codeBlock(c *ui.Context, pal *theme.Palette, code string) {
	ui.Text(c, code).Font("monospace").FontSize(style.T(12)).LineHeight(1.55).TextColor(pal.Text).
		Padding(12, 16).Radius(10).Background(pal.Chip).Selectable()
}

func advancedPage(x App, c *ui.Context, pal *theme.Palette) {
	ss, s := x.SettingsState(), x.Settings()
	kit.Group(c, pal, locales.SetConfiguration(), locales.SetConfigurationDetail(), func() {
		kit.Row(c, pal, locales.SetConfigFile(), paths.ShortDir(settings.Path()), func() {
			if style.Button(c, "reveal-config", locales.CommonShowIn(platform.FileManager()), "", false, pal) {
				ensureConfig(x)
				platform.RevealPath(settings.Path())
			}
			if style.Button(c, "edit-config", locales.CommonOpen(), "", true, pal) {
				x.OpenConfig()
			}
		})
		for i, p := range ss.Problems {
			ui.Row(c.Key("problem"+strconv.Itoa(i))).Padding(0, 0, 8, 0).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(pal.Attention).Shrink(0)
				ui.Text(c, p).FontSize(style.T(12.5)).TextColor(pal.Attention).Grow(1).MinWidth(0)
			})
		}
	})
	kit.Group(c, pal, locales.SetProxy(), locales.SetProxyDetail(), func() {
		kit.Row(c, pal, locales.SetProxyTitle(), "", func() {
			if !ss.ProxyEditing {
				ss.ProxyDraft = s.HTTPProxy
			}
			in := controls.TextField(c, "proxy", &ss.ProxyDraft, "http://127.0.0.1:7890", 260, pal).Font("monospace")
			ss.ProxyEditing = in.Focused()
			// Kept as it is submitted, or as the field loses the focus.
			in.OnSubmit(func() { s.HTTPProxy = strings.TrimSpace(ss.ProxyDraft) })
			if !ss.ProxyEditing && strings.TrimSpace(ss.ProxyDraft) != s.HTTPProxy {
				s.HTTPProxy = strings.TrimSpace(ss.ProxyDraft)
			}
		})
	})
	kit.Group(c, pal, locales.SetBackgroundService(), locales.SetBackgroundServiceDetail(), func() {
		kit.Row(c, pal, "hylad", ss.Service, func() {
			if style.Button(c, "svc-restart", locales.CommonRestart(), "", false, pal) {
				ss.Confirm = &confirm.Ask{
					Open: true, Title: locales.ConfirmRestartServiceTitle(),
					Detail: locales.RestartServiceDetail(),
					Action: locales.CommonRestart(), Destroy: true,
					Run: func() { x.RestartDaemon(); time.AfterFunc(2*time.Second, func() { x.Main(x.RefreshService) }) },
				}
			}
		})
		kit.Row(c, pal, locales.SetLog(), paths.ShortDir(filepath.Join(appdir.Dir(), "hylad.log")), func() {
			if style.Button(c, "log", locales.CommonShow(), "", false, pal) {
				platform.RevealPath(filepath.Join(appdir.Dir(), "hylad.log"))
			}
		})
	})
	kit.Group(c, pal, locales.SetData(), locales.SetDataDetail(), func() {
		kit.Row(c, pal, locales.SetFolder(), paths.ShortDir(appdir.Dir()), func() {
			if style.Button(c, "reveal", locales.CommonShowIn(platform.FileManager()), "", false, pal) {
				platform.OpenPath(appdir.Dir())
			}
		})
		kit.Row(c, pal, locales.SetReset(), locales.SetResetDetail(), func() {
			if style.Button(c, "reset", locales.SetResetButton(), "", false, pal) {
				ss.Confirm = &confirm.Ask{
					Open: true, Title: locales.SetResetTitle(), Detail: locales.SetResetConfirmDetail(), Action: locales.SetResetAction(), Destroy: true,
					Run: func() { x.ApplySettings(settings.Default()) },
				}
			}
		})
	})
}

// ensureConfig writes the configuration file, with its header, when
// there is none yet, so that there is a file to open.
func ensureConfig(x App) {
	if _, err := os.Stat(settings.Path()); err != nil {
		settings.Save(*x.Settings())
	}
}

// openConfig opens the configuration in the user's text editor.
func openConfig(x App) {
	ensureConfig(x)
	platform.OpenTextFile(settings.Path())
}

// --- keyboard ---

func keyboardPage(x App, c *ui.Context, pal *theme.Palette) {
	ss, s := x.SettingsState(), x.Settings()
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		controls.TextField(c, "kb-search", &ss.Filter, locales.SetKeyboardSearch(), 0, pal)
		if len(s.Shortcuts) > 0 && style.Button(c, "kb-reset", locales.SetRestoreDefaults(), "", false, pal) {
			s.Shortcuts = nil
			ss.Notice = ""
		}
	})
	if ss.Notice != "" {
		ui.Text(c, ss.Notice).FontSize(style.T(12)).TextColor(pal.Attention).Padding(0, 4)
	}
	q := strings.ToLower(strings.TrimSpace(ss.Filter))
	allActs := actions.List()
	menus := []string{"Hyla", "Session", "Edit", "Pane", "View", "Plugins"}
	for _, menu := range menus {
		var acts []actions.Action
		for _, act := range allActs {
			keys := actions.Glyphs(actions.Keys(act, s.Shortcuts))
			found := q == "" || strings.Contains(strings.ToLower(x.ActionTitle(act.ID)), q) || strings.Contains(strings.ToLower(act.Title), q) || strings.Contains(strings.ToLower(keys), q) || strings.Contains(act.ID, q)
			if kit.Hits != nil {
				found = found && kit.Hits[strings.TrimSuffix(x.ActionTitle(act.ID), "…")]
			}
			inGroup := (act.PluginID == "" && act.Menu == menu) || (menu == "Plugins" && act.PluginID != "")
			if inGroup && found {
				acts = append(acts, act)
			}
		}
		if len(acts) == 0 {
			continue
		}
		var title string
		if menu == "Plugins" {
			title = locales.MenuPlugins()
		} else {
			title = map[string]func() string{"Hyla": locales.MenuApp, "Session": locales.MenuSession, "Edit": locales.MenuEdit, "Pane": locales.MenuPane, "View": locales.MenuView}[menu]()
		}
		ui.Column(c.Key("kb-grp-" + menu)).Gap(8).Children(func() {
			kit.Group(c, pal, title, "", func() {
				for _, act := range acts {
					shortcutRow(x, c, pal, act)
				}
			})
		})
	}
	ui.Text(c, locales.SetKeyboardHelp()).FontSize(style.T(12)).TextColor(pal.TextFaint).Padding(0, 4)
}

func shortcutRow(x App, c *ui.Context, pal *theme.Palette, act actions.Action) {
	ss, s := x.SettingsState(), x.Settings()
	keys := actions.Keys(act, s.Shortcuts)
	_, custom := s.Shortcuts[act.ID]
	ui.Row(c.Key(act.ID)).Padding(7, 0).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, strings.TrimSuffix(x.ActionTitle(act.ID), "…")).FontSize(style.T(13.5)).TextColor(pal.Text).SingleLine()
			if act.Global {
				ui.Text(c, locales.SetShortcutGlobal()).FontSize(style.T(11.5)).TextColor(pal.TextFaint).SingleLine()
			}
		})
		if custom && keys != act.Keys {
			b := ui.ButtonBase(c.Key("undo")).Size(22, 22).Radius(6).Center().TextColor(pal.TextFaint).Label(locales.SetUseDefault(actions.Glyphs(act.Keys))).Tooltip(locales.SetDefaultKeys(actions.Glyphs(act.Keys)))
			if b.Hovered() {
				b.Background(pal.RowHover).TextColor(pal.Text)
			}
			b.Children(func() { ui.Icon(c, glyph.Return).Size(12, 12) })
			if b.Clicked() {
				delete(s.Shortcuts, act.ID)
				if len(s.Shortcuts) == 0 {
					s.Shortcuts = nil
				}
			}
		}
		recording := ss.Recording == act.ID
		chip := ui.ButtonBase(c.Key("keys")).Height(26).MinWidth(84).Padding(0, 10).Radius(7).Center().Label(locales.SetShortcutFor(strings.TrimSuffix(x.ActionTitle(act.ID), "…")))
		bg := pal.Control
		switch {
		case recording:
			bg = pal.Accent.Alpha(0.18)
		case chip.Hovered():
			bg = pal.ControlHover
		}
		style.Face(chip, pal, bg)
		if chip.Clicked() && !recording {
			x.StartRecording(act.ID)
			ss.RecordRef.Focus()
		}
		if recording {
			chip.Bind(&ss.RecordRef).HandleInput(func(ev ui.InputEvent) bool {
				if ev.Kind != ui.InputKeyDown {
					return ev.Kind == ui.InputText
				}
				return recordKey(x, act, ev.Mods, ev.Key)
			})
			if !ss.RecordRef.Focused(c) && !chip.Pressed() {
				// Focus went elsewhere: the shortcut stays.
				c.After(200 * time.Millisecond)
			}
		}
		chip.Children(func() {
			switch {
			case recording:
				ui.Text(c, locales.SetTypeShortcut()).FontSize(style.T(12.5)).TextColor(pal.Accent).SingleLine()
			case keys == "":
				ui.Text(c, locales.CommonNone()).FontSize(style.T(12.5)).TextColor(pal.TextFaint).SingleLine()
			default:
				ui.Text(c, actions.Glyphs(keys)).FontSize(style.T(13)).TextColor(pal.Text).SingleLine().FontFeatures("tnum")
			}
		})
	})
}

// setRecording starts or ends typing a shortcut. While one is typed, the
// menus give up their key equivalents, which macOS gives keys to first:
// else typing one bound already, as ⌘D, would split a pane, not record.
func setRecording(x App, id string) {
	ss := x.SettingsState()
	if ss.Recording == id {
		return
	}
	was := ss.Recording != ""
	ss.Recording = id
	if was != (id != "") && x.RootWindow() != nil {
		mygo.App.SetMenu(x.Menu())
		x.ApplyGlobalShortcuts()
	}
}

// shortcutNeeds tells what a shortcut needs, typed without it.
func shortcutNeeds() string {
	if runtime.GOOS == "darwin" {
		return locales.SetShortcutNeedsMac()
	}
	return locales.SetShortcutNeedsPc()
}

// recordKey takes a key typed for a shortcut, reporting whether it took it.
func recordKey(x App, act actions.Action, mods ui.Modifiers, key ui.Key) bool {
	ss := x.SettingsState()
	switch {
	case key == ui.KeyEscape && mods == 0:
		x.StartRecording("")
		return true
	case (key == ui.KeyBackspace || key == ui.KeyDelete) && mods == 0:
		setShortcut(x, act.ID, "")
		x.StartRecording("")
		return true
	}
	name, ok := keyNames[key]
	if !ok {
		return false // a modifier alone, or a key menus can't take
	}
	if mods&(ui.Super|ui.Ctrl|ui.Alt) == 0 && !strings.HasPrefix(name, "F") {
		ss.Notice = shortcutNeeds()
		return true
	}
	accel := strings.Join(append(modAccel(mods), name), "+")
	setShortcut(x, act.ID, accel)
	x.StartRecording("")
	return true
}

// modAccel writes the modifiers of an accelerator, as the system's menus
// spell them: CmdOrCtrl is macOS' Command, Super the Windows key.
func modAccel(mods ui.Modifiers) []string {
	var parts []string
	if mods&ui.Super != 0 && runtime.GOOS == "darwin" {
		parts = append(parts, "CmdOrCtrl")
	} else if mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	return parts
}

// KeyCombo labels a recorded shortcut for viewers who may not know the
// Mac's menu symbols. Ordinary typing and unnamed keys stay private.
func KeyCombo(mods ui.Modifiers, key ui.Key) string {
	name, ok := keyNames[key]
	if !ok || mods&(ui.Super|ui.Ctrl|ui.Alt) == 0 {
		return ""
	}
	if runtime.GOOS != "darwin" {
		return actions.Glyphs(strings.Join(append(modAccel(mods), name), "+"))
	}
	// Keep the modifier order of the Mac's menus.
	var label strings.Builder
	if mods&ui.Ctrl != 0 {
		label.WriteString("Ctrl+")
	}
	if mods&ui.Alt != 0 {
		label.WriteString("Option+")
	}
	if mods&ui.Shift != 0 {
		label.WriteString("Shift+")
	}
	if mods&ui.Super != 0 {
		label.WriteString("Command+")
	}
	label.WriteString(name)
	return label.String()
}

// setShortcut binds an action, taking the keys from any other that had
// them.
func setShortcut(x App, id, accel string) {
	ss, s := x.SettingsState(), x.Settings()
	sc := map[string]string{}
	for k, v := range s.Shortcuts {
		sc[k] = v
	}
	ss.Notice = ""
	if accel != "" {
		for _, other := range actions.List() {
			if other.ID != id && strings.EqualFold(actions.Keys(other, sc), accel) {
				sc[other.ID] = ""
				ss.Notice = locales.SetShortcutTaken(actions.Glyphs(accel), strings.TrimSuffix(x.ActionTitle(other.ID), "…"))
			}
		}
	}
	act, _ := actions.Find(id)
	if accel == act.Keys {
		delete(sc, id)
	} else {
		sc[id] = accel
	}
	if len(sc) == 0 {
		sc = nil
	}
	s.Shortcuts = sc
}

// keyNames are the keys a shortcut takes, by their accelerator names.
var keyNames = func() map[ui.Key]string {
	m := map[ui.Key]string{
		ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeySpace: "Space", ui.KeyBackspace: "Backspace", ui.KeyDelete: "Delete",
		ui.KeyEscape: "Escape", ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
		ui.KeyLeft: "Left", ui.KeyRight: "Right", ui.KeyUp: "Up", ui.KeyDown: "Down",
		ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/", ui.KeySemicolon: ";",
		ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
	}
	fs := []ui.Key{ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12}
	for i, k := range fs {
		m[k] = "F" + strconv.Itoa(i+1)
	}
	digits := []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	for i, k := range digits {
		m[k] = strconv.Itoa(i)
	}
	letters := []ui.Key{ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI, ui.KeyJ, ui.KeyK, ui.KeyL, ui.KeyM,
		ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR, ui.KeyS, ui.KeyT, ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ}
	for i, k := range letters {
		m[k] = string(rune('A' + i))
	}
	return m
}()
