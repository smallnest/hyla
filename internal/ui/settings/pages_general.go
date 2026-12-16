package settings

import (
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"hyla/internal/adblock"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/settings/kit"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/internal/ui/wash"
	"hyla/locales"
)

func generalPage(x App, c *ui.Context, pal *theme.Palette) {
	ss, s := x.SettingsState(), x.Settings()
	kit.Group(c, pal, locales.SetSessions(), locales.SetSessionsDetail(x.Tip(strings.TrimSuffix(x.ActionTitle("app.quitAll"), "…"), "app.quitAll")), func() {
		kit.Row(c, pal, locales.SetNewSessionsStartIn(), "", func() {
			kit.Segmented(c, "newdir", &s.NewSessionDir, []string{"current", "project", "home"}, []string{locales.SetDirCurrent(), locales.SetDirProject(), locales.SetDirHome()})
		})
		kit.Row(c, pal, locales.SetSessionName(), locales.SetSessionNameDetail(), func() {
			kit.Segmented(c, "sessionname", &s.SessionName, []string{proto.NameFocused, proto.NameLead, proto.NameFolder},
				[]string{locales.SetNameFocused(), locales.SetNameLead(), locales.SetNameFolder()})
		})
		kit.Row(c, pal, locales.SetSidebarRows(), locales.SetSidebarRowsDetail(), func() {
			kit.Segmented(c, "sidebar-rows", &s.SidebarRows, []string{"detailed", "compact"}, []string{locales.SetRowsDetailed(), locales.SetRowsCompact()})
		})
		kit.Row(c, pal, locales.SetFocusFollowsMouse(), locales.SetFocusFollowsMouseDetail(), func() {
			style.Toggle(c.Key("focusmouse"), &s.FocusFollowsMouse, pal)
		})
		kit.Row(c, pal, locales.SetAskBeforeClosing(), locales.SetAskBeforeClosingDetail(), func() {
			style.Toggle(c.Key("confirm"), &s.ConfirmClose, pal)
		})
		kit.Row(c, pal, locales.SetAgentExitRestart(), locales.SetAgentExitRestartDetail(), func() {
			style.Toggle(c.Key("agent-exit"), &s.AgentExitRestart, pal)
		})
		kit.Row(c, pal, locales.SetQuitEndsSessions(), locales.SetQuitEndsSessionsDetail(), func() {
			style.Toggle(c.Key("quit-ends"), &s.QuitEndsSessions, pal)
		})
		kit.Row(c, pal, locales.SetRestoreSessions(), locales.SetRestoreSessionsDetail(), func() {
			style.Toggle(c.Key("restore"), &s.RestoreSessions, pal)
		})
		if s.RestoreSessions {
			kit.Row(c, pal, locales.SetResumeAgents(), locales.SetResumeAgentsDetail(), func() {
				style.Toggle(c.Key("resume"), &s.ResumeAgents, pal)
			})
			kit.Row(c, pal, locales.SetResumePrograms(), locales.SetResumeProgramsDetail(), func() {
				style.Toggle(c.Key("resume-programs"), &s.ResumePrograms, pal)
			})
			if s.ResumePrograms {
				kit.Row(c, pal, locales.SetResumeAllow(), locales.SetResumeAllowDetail(), func() {
					if !ss.ResumeAllowEditing {
						ss.ResumeAllowDraft = strings.Join(s.ResumeCommands, ", ")
					}
					in := controls.TextField(c, "resume-allow", &ss.ResumeAllowDraft, "nvim, lazygit, htop", 220, pal)
					ss.ResumeAllowEditing = in.Focused()
					set := func() {
						var list []string
						for _, a := range strings.Split(ss.ResumeAllowDraft, ",") {
							if a = strings.TrimSpace(a); a != "" && !slices.Contains(list, a) {
								list = append(list, a)
							}
						}
						if !slices.Equal(list, s.ResumeCommands) {
							s.ResumeCommands = list
						}
					}
					in.OnSubmit(set)
					if !ss.ResumeAllowEditing {
						set()
					}
				})
			}
		}
	})
	kit.Group(c, pal, locales.SetGit(), locales.SetGitDetail(), func() {
		kit.Row(c, pal, locales.SetGitStatus(), locales.SetGitStatusDetail(), func() {
			style.Toggle(c.Key("git-status"), &s.GitStatus, pal)
		})
		kit.Row(c, pal, locales.SetDiffLayout(), locales.SetDiffLayoutDetail(), func() {
			kit.Segmented(c, "diff-layout", &s.DiffLayout, []string{"auto", "unified", "split"},
				[]string{locales.SetDiffAuto(), locales.ChangesUnified(), locales.ChangesSplit()})
		})
	})
	// Windows and Linux always show the icon, in the notification area.
	if runtime.GOOS == "darwin" {
		detail := ""
		if s.AppIcon != "dock" {
			detail = locales.SetAppIconDetail()
		}
		kit.Group(c, pal, "", "", func() {
			kit.Row(c, pal, locales.SetAppIcon(), detail, func() {
				controls.Popup(c, "app-icon", &s.AppIcon, settings.AppIcons, appIconName, 180, pal)
			})
		})
	}
	kit.Group(c, pal, locales.SetStartup(), "", func() {
		kit.Row(c, pal, locales.SetOpenAtLogin(), "", func() {
			style.Toggle(c.Key("login"), &ss.LoginOpen, pal).OnChange(func() {
				if err := mygo.App.SetOpenAtLogin(ss.LoginOpen); err != nil {
					ss.LoginOpen = !ss.LoginOpen
					ss.Toast = locales.SetLoginFailed(err.Error())
				}
			})
		})
	})
	updatesGroup(x, c, pal)
}

// browserPage is Settings › Browser: what browser panes block.
func browserPage(x App, c *ui.Context, pal *theme.Palette) {
	s := x.Settings()
	lists := ""
	if s.BlockAds {
		lists = locales.SetAdListsNote()
	}
	kit.Group(c, pal, locales.SetAdBlocking(), lists, func() {
		kit.Row(c, pal, locales.SetBlockAds(), locales.SetBlockAdsDetail(), func() {
			style.Toggle(c.Key("browser-block-ads"), &s.BlockAds, pal)
		})
		if s.BlockAds {
			adListRows(c, pal, s)
		}
	})
}

// adListRows are the filter lists to block with: those Hyla offers, and
// those of other URLs the configuration names.
func adListRows(c *ui.Context, pal *theme.Palette, s *settings.Settings) {
	sources := slices.Clone(adblock.Catalog)
	for _, id := range s.AdLists {
		if src, ok := adblock.Find(id); ok && !slices.ContainsFunc(sources, func(c adblock.Source) bool { return c.ID == id }) {
			sources = append(sources, src)
		}
	}
	for _, src := range sources {
		on := slices.Contains(s.AdLists, src.ID)
		kit.Row(c, pal, src.Name, adListDetail(src), func() {
			style.Toggle(c.Key("adlist-"+src.ID), &on, pal).OnChange(func() {
				// In the order of the rows, whatever order the file had.
				var lists []string
				for _, other := range sources {
					if other.ID == src.ID && on || other.ID != src.ID && slices.Contains(s.AdLists, other.ID) {
						lists = append(lists, other.ID)
					}
				}
				if lists == nil {
					lists = []string{}
				}
				s.AdLists = lists
			})
		})
	}
}

// adListDetail says what a filter list blocks, or where it is.
func adListDetail(src adblock.Source) string {
	switch src.ID {
	case "easylist":
		return locales.SetAdListEasylist()
	case "easyprivacy":
		return locales.SetAdListEasyprivacy()
	case "peter-lowe":
		return locales.SetAdListPeterLowe()
	case "easylist-china":
		return locales.SetAdListEasylistChina()
	case "fanboy-cookie":
		return locales.SetAdListFanboyCookie()
	case "fanboy-social":
		return locales.SetAdListFanboySocial()
	case "fanboy-annoyance":
		return locales.SetAdListFanboyAnnoyance()
	}
	return src.URL
}

func updatesGroup(x App, c *ui.Context, pal *theme.Palette) {
	ss := x.SettingsState()
	u := &ss.Updates
	version := "Hyla " + mygo.App.Version()
	switch {
	case !u.Enabled:
		version += locales.SetVersionNoUpdate()
	case u.LastChecked.IsZero():
		version += locales.SetVersionNotChecked()
	default:
		version += locales.SetVersionLastChecked(durationWords(time.Since(u.LastChecked)))
	}
	kit.Group(c, pal, locales.SetUpdates(), "", func() {
		kit.Row(c, pal, locales.SetVersion(), version, func() {
			if style.Button(c, "check-updates", locales.SetCheckForUpdates(), "", false, pal) {
				checkUpdates()
			}
		})
		kit.Row(c, pal, locales.SetAutoCheck(), locales.SetAutoCheckDetail(), func() {
			style.Toggle(c.Key("auto-check"), &u.Automatic, pal).OnChange(func() { updater.SetAutomaticChecks(u.Automatic) })
		})
		kit.Row(c, pal, locales.SetAutoInstall(), locales.SetAutoInstallDetail(), func() {
			style.Toggle(c.Key("auto-download"), &u.Download, pal).OnChange(func() { updater.SetAutomaticDownloads(u.Download) })
		})
	})
}

// materialName names a window material as Settings offers it.
func materialName(id string) string {
	switch id {
	case "window":
		return locales.SetMaterialWindow()
	case "popover":
		return locales.SetMaterialPopover()
	case "plastic":
		return locales.SetMaterialPlastic()
	case "glass":
		return locales.SetMaterialGlass()
	case "glass-clear":
		return locales.SetMaterialGlassClear()
	}
	return locales.SetMaterialSidebar()
}

func appearancePage(x App, c *ui.Context, pal *theme.Palette) {
	ss, s := x.SettingsState(), x.Settings()
	kit.Group(c, pal, "", "", func() {
		kit.Row(c, pal, locales.SetAppearance(), "", func() {
			kit.Segmented(c, "appearance", &s.Appearance, []string{"system", "light", "dark"}, []string{locales.SetThemeSystem(), locales.SetThemeLight(), locales.SetThemeDark()})
		})
		kit.Row(c, pal, locales.SetLanguage(), "", func() {
			controls.Popup(c, "language", &s.Language, append([]string{"system"}, settings.Languages...), languageName, 180, pal)
		})
		kit.Row(c, pal, locales.SetTranslucent(), locales.SetTranslucentDetail(), func() {
			style.Toggle(c.Key("vibrancy"), &s.Vibrancy, pal)
		})
		kit.Row(c, pal, locales.SetSessionSwitch(), locales.SetSessionSwitchDetail(), func() {
			controls.Popup(c, "session-switch", &s.SessionSwitch, settings.SessionSwitches, sessionSwitchName, 160, pal)
		})
		kit.Row(c, pal, locales.SetWindowOpacity(), locales.SetWindowOpacityDetail(), func() {
			v := float64(s.WindowOpacity)
			controls.Slider(c, "window-opacity", &v, 0, 1, 160, pal).OnChange(func() {
				s.WindowOpacity = float32(int(v*100+0.5)) / 100
			})
			ui.Textf(c, "%.0f%%", s.WindowOpacity*100).FontSize(style.T(12.5)).TextColor(pal.TextMuted).Width(style.T(40)).FontFeatures("tnum")
		})
		kit.Row(c, pal, locales.SetWindowBlur(), locales.SetWindowBlurDetail(), func() {
			style.Toggle(c.Key("window-blur"), &s.WindowBlur, pal)
		})
		kit.Row(c, pal, locales.SetWindowMaterial(), locales.SetWindowMaterialDetail(), func() {
			controls.Popup(c, "window-material", &s.WindowMaterial, []string{"sidebar", "window", "popover", "plastic", "glass", "glass-clear"}, materialName, 200, pal)
		})
		detail := locales.SetSidebarImageDetail()
		if s.SidebarImage != "" {
			detail = filepath.Base(s.SidebarImage)
		}
		kit.Row(c, pal, locales.SetSidebarImage(), detail, func() {
			if style.Button(c, "sidebar-image", locales.SetSidebarImageChoose(), "", false, pal) {
				x.PickSidebarImage()
			}
			if s.SidebarImage != "" && style.Button(c, "sidebar-image-clear", locales.CommonRemove(), "", false, pal) {
				s.SidebarImage = ""
			}
		})
		if s.SidebarImage != "" {
			kit.Row(c, pal, locales.SetSidebarImageOpacity(), locales.SetSidebarImageOpacityDetail(), func() {
				v := float64(s.SidebarImageOpacity)
				controls.Slider(c, "sidebar-image-opacity", &v, 0, 1, 160, pal).OnChange(func() {
					s.SidebarImageOpacity = float32(int(v*100+0.5)) / 100
				})
				ui.Textf(c, "%.0f%%", s.SidebarImageOpacity*100).FontSize(style.T(12.5)).TextColor(pal.TextMuted).Width(style.T(40)).FontFeatures("tnum")
			})
		}
	})
	kit.Group(c, pal, locales.SetAppFontGroup(), "", func() {
		kit.Row(c, pal, locales.SetAppFont(), locales.SetAppFontDetail(), func() {
			family := strings.TrimSpace(s.AppFontFamily)
			if family == "" || strings.EqualFold(family, "system-ui") {
				family = locales.SetFontSystem()
			}
			opts := appFontOptions()
			if !slices.Contains(opts, family) {
				opts = append([]string{family}, opts...)
			}
			controls.SearchPopup(c, &ss.Menus, "app-font", family, opts, 240, locales.SetUseFont, pal, func(v string) {
				if v == locales.SetFontSystem() {
					v = ""
				}
				s.AppFontFamily = v
			})
		})
		kit.Row(c, pal, locales.SetSize(), locales.SetAppFontSizeDetail(), func() {
			// The interface's own: its sizes up to 20, and the 13 it is
			// designed at among them.
			sizes := []float32{10, 11, 12, 13, 14, 15, 16, 18, 20}
			if !slices.Contains(sizes, s.AppFontSize) {
				sizes = append(sizes, s.AppFontSize)
				slices.Sort(sizes)
			}
			controls.Popup(c, "app-size", &s.AppFontSize, sizes, func(v float32) string {
				return strconv.FormatFloat(float64(v), 'f', -1, 32) + " pt"
			}, 90, pal)
		})
		kit.Group(c, pal, "", locales.SetAppFontFallbackDetail(), func() {
			appFontFallbackField(x, c, pal)
		})
	})
	kit.Group(c, pal, locales.SetPetGroup(), "", func() {
		kit.Row(c, pal, locales.SetPet(), locales.SetPetDetail(), func() {
			style.Toggle(c.Key("pet"), &s.Pet, pal)
		})
		kit.Row(c, pal, locales.SetPetWhich(), x.PetGallery(), func() {
			x.PetChooser(c, pal)
		})
		kit.Row(c, pal, locales.SetPetSize(), locales.SetPetSizeDetail(), func() {
			v := float64(s.PetSize)
			controls.Slider(c, "pet-size", &v, 0.5, 3, 160, pal).OnChange(func() {
				// The pet grows as the knob drags; the settings keep its
				// size when the knob goes.
				s.PetSize = float32(int(v*10+0.5)) / 10
				x.PetGrow()
			})
			ui.Textf(c, "%.1f×", s.PetSize).FontSize(style.T(12.5)).TextColor(pal.TextMuted).Width(style.T(40)).FontFeatures("tnum")
		})
	})
	ui.Column(c).Gap(8).Children(func() {
		// The washes under their own title.
		kit.GroupTitle(c, pal, locales.SetBackground())
		ui.Row(c).Gap(12).Wrap().Children(func() {
			for _, b := range settings.Backgrounds {
				backgroundTile(x, c, pal, b.ID, backgroundName(b.ID, b.Name))
			}
			for _, pw := range wash.PluginList() {
				backgroundTile(x, c, pal, pw.ID, pw.Name)
			}
		})
	})
}

// languageName names a language in itself, as "简体中文", so that whoever
// reads it finds theirs; "system" in the language the app shows.
// sessionSwitchName names how a session shown in place of another comes
// in, as a slide transition's name does.
func sessionSwitchName(id string) string {
	switch id {
	case "none":
		return locales.SwitchNone()
	case "slide":
		return locales.SwitchSlide()
	case "push":
		return locales.SwitchPush()
	case "cover":
		return locales.SwitchCover()
	case "zoom":
		return locales.SwitchZoom()
	}
	return locales.SwitchDissolve()
}

// paneFitName names how a terminal's picture fills its card, as a macOS
// desktop picture's options do.
func paneFitName(id string) string {
	switch id {
	case "fit":
		return locales.PaneFit()
	case "stretch":
		return locales.PaneStretch()
	case "center":
		return locales.PaneCenter()
	case "tile":
		return locales.PaneTile()
	}
	return locales.PaneFill()
}

func languageName(tag string) string {
	if tag == "system" {
		return locales.SetLanguageSystem()
	}
	return i18n.Autonym(tag)
}

// appIconName names a place the app's icon shows (settings.AppIcons).
func appIconName(id string) string {
	switch id {
	case "dock":
		return locales.SetAppIconDock()
	case "menubar":
		return locales.SetAppIconMenuBar()
	}
	return locales.SetAppIconBoth()
}

// localeTag is the tag of a language setting for App.SetLocale: "" follows
// the system's languages.
func localeTag(language string) string {
	if language == "system" {
		return ""
	}
	return language
}

// backgroundName is a wash's name in the language the app shows.
func backgroundName(id, name string) string {
	if t, ok := map[string]func() string{"rex": locales.BgPetal, "inkstone": locales.BgInkstone, "dock": locales.BgDock}[id]; ok {
		return t()
	}
	return name
}

// backgroundTile previews a wash, choosing it on a click.
func backgroundTile(x App, c *ui.Context, pal *theme.Palette, id, name string) {
	s := x.Settings()
	sel := s.Background == id
	tile := ui.ButtonBase(c.Key("bg-" + id)).Column().Width(104).Gap(8).AlignItems(ui.Stretch).Label(name)
	if tile.Clicked() {
		s.Background = id
		if id == "dock" {
			// The Dock's is Liquid Glass under a thin veil: choose it, and
			// let the veil show where the wash covered nothing at all.
			s.WindowMaterial = "glass"
			if s.WindowOpacity < 0.2 {
				s.WindowOpacity = 0.45
			}
		}
	}
	tile.Children(func() {
		sw := style.Raised(ui.Box(c).Size(104, 68).Radius(12), pal).Clip()
		base, glow := wash.Washes(id, pal.Dark)
		sw.LinearGradient(base)
		sw.Children(func() {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).LinearGradient(glow)
			if scene := wash.Table[id].Scene; scene != nil {
				// The tile is little: the scene at its size, as the window
				// has it.
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Draw(func(p *ui.Painter, r ui.Rect) { scene(p, r, pal.Dark, 1) })
			}
			// A card on it, as the window shows them.
			tilePal := theme.ForBackground(c, id)
			ui.Box(c).Absolute().Top(12).Left(26).Right(8).Bottom(-6).Radius(7).Background(tilePal.Card)
			ui.Box(c).Absolute().Top(20).Left(8).Width(12).Height(4).Radius(2).Background(tilePal.TextFaint.Alpha(0.5))
			if sel {
				ui.Box(c).Absolute().Top(6).Right(6).Size(18, 18).Radius(9).Center().Background(pal.Accent).Children(func() {
					ui.Box(c).Size(10, 10).Draw(func(p *ui.Painter, r ui.Rect) {
						ck := (&ui.Path{}).MoveTo(r.X+1, r.Y+5.2).LineTo(r.X+4, r.Y+8).LineTo(r.X+9, r.Y+2)
						p.StrokePath(ck, 1.6, ui.Hex("#ffffff"))
					})
				})
			}
		})
		lbl := ui.Text(c, name).FontSize(style.T(12.5)).TextColor(pal.TextMuted).TextAlign(ui.Center)
		if sel {
			lbl.TextColor(pal.Text).FontWeight(600)
		}
	})
}
