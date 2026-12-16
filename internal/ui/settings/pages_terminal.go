package settings

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"hyla/internal/settings"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/paints"
	"hyla/internal/ui/settings/kit"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// fontChoices are the fonts the picker offers: hyla's own first, then
// the system's, then common coding fonts the user may have installed.
var fontChoices = []string{"JetBrains Mono Nerd Font", "System", "SF Mono", "Menlo", "Monaco", "JetBrains Mono", "Fira Code", "Cascadia Code",
	"Iosevka", "Berkeley Mono", "Geist Mono", "IBM Plex Mono", "Source Code Pro", "Hack", "Maple Mono"}

// fontOptions are the families the font menu offers: hyla's own, the
// system's, the common coding fonts, and every monospaced family the
// machine has, so that a font installed with the system is there to pick.
// Fonts installed while hyla runs show after a restart, as MyGo lists
// them once. The system's is named in the language the app shows now.
func fontOptions() []string {
	return append([]string{fontChoices[0], locales.SetFontSystem()}, otherFonts()...)
}

// otherFonts are the families of fontOptions after hyla's own and the
// system's, listed once.
var otherFonts = sync.OnceValue(func() []string {
	var opts []string
	seen := map[string]bool{fontChoices[0]: true, bundledFont: true}
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		opts = append(opts, name)
	}
	for _, name := range fontChoices[2:] {
		add(name)
	}
	for _, f := range ui.FontFamilies() {
		if f.Monospaced {
			add(f.Name)
		}
	}
	return opts
})

func terminalPage(x App, c *ui.Context, pal *theme.Palette) {
	ss, s := x.SettingsState(), x.Settings()
	terminalPreview(x, c, pal)
	kit.Group(c, pal, locales.SetText(), "", func() {
		kit.Row(c, pal, locales.SetFont(), locales.SetFontDetail(), func() {
			// The picker's names for the settings' values: "" is hyla's
			// font, "monospace" the system's.
			family := s.FontFamily
			switch family {
			case "":
				family = "JetBrains Mono Nerd Font"
			case "monospace":
				family = locales.SetFontSystem()
			}
			opts := fontOptions()
			if !slices.Contains(opts, family) {
				opts = append([]string{family}, opts...)
			}
			controls.SearchPopup(c, &ss.Menus, "font", family, opts, 240, locales.SetUseFont, pal, func(v string) {
				switch v {
				case "JetBrains Mono Nerd Font":
					v = ""
				case locales.SetFontSystem():
					v = "monospace"
				}
				s.FontFamily = v
			})
		})
		kit.Group(c, pal, "", locales.SetFontFallbackDetail(), func() {
			fontFallbackField(x, c, pal)
		})
		kit.Row(c, pal, locales.SetSize(), locales.SetSizeDetail(x.Keys("text.bigger"), x.Keys("text.smaller")), func() {
			sizes := []float32{10, 11, 12, 13, 14, 15, 16, 18, 20, 22, 24, 28}
			if !slices.Contains(sizes, s.FontSize) {
				sizes = append(sizes, s.FontSize)
				slices.Sort(sizes)
			}
			controls.Popup(c, "size", &s.FontSize, sizes, func(v float32) string { return strconv.FormatFloat(float64(v), 'f', -1, 32) + " pt" }, 90, pal)
		})
		kit.Row(c, pal, locales.SetLineHeight(), "", func() {
			v := float64(s.LineHeight)
			controls.Slider(c, "lh", &v, 1, 2, 160, pal).OnChange(func() { s.LineHeight = float32(int(v*100+0.5)) / 100 })
			ui.Textf(c, "%.2f×", s.LineHeight).FontSize(style.T(12.5)).TextColor(pal.TextMuted).Width(style.T(40)).FontFeatures("tnum")
		})
		kit.Row(c, pal, locales.SetWeight(), "", func() {
			controls.Popup(c, "weight", &s.FontWeight, []int{100, 200, 300, 400, 500, 600}, func(w int) string {
				return map[int]string{
					100: locales.SetWeightThin(), 200: locales.SetWeightExtraLight(),
					300: locales.SetWeightLight(), 400: locales.SetWeightRegular(),
					500: locales.SetWeightMedium(), 600: locales.SetWeightSemibold(),
				}[w]
			}, 140, pal)
		})
		kit.Row(c, pal, locales.SetLigatures(), locales.SetLigaturesDetail(), func() {
			style.Toggle(c.Key("liga"), &s.Ligatures, pal)
		})
		kit.Row(c, pal, locales.SetFontFeatures(), locales.SetFontFeaturesDetail(), func() {
			fontFeaturesField(x, c, pal)
		})
		kit.Row(c, pal, locales.SetThicken(), locales.SetThickenDetail(), func() {
			style.Toggle(c.Key("thicken"), &s.Thicken, pal)
		})
	})
	themes := theme.TerminalThemes()
	kit.Group(c, pal, locales.SetColors(), locales.SetColorsDetail(), func() {
		kit.Row(c, pal, locales.SetLightWindows(), "", func() {
			controls.SearchPopup(c, &ss.Menus, "light", s.LightTheme, themes, 240, nil, pal, func(v string) { s.LightTheme = v })
		})
		kit.Row(c, pal, locales.SetDarkWindows(), "", func() {
			controls.SearchPopup(c, &ss.Menus, "dark", s.DarkTheme, themes, 240, nil, pal, func(v string) { s.DarkTheme = v })
		})
		kit.Row(c, pal, locales.SetDimUnfocused(), locales.SetDimUnfocusedDetail(), func() {
			style.Toggle(c.Key("dim-unfocused"), &s.DimUnfocused, pal)
		})
	})
	// As the window's translucency: an opacity, and a blur or none.
	kit.Group(c, pal, locales.SetPaneGlass(), "", func() {
		kit.Row(c, pal, locales.SetPaneOpacity(), locales.SetPaneOpacityDetail(), func() {
			v := float64(s.PaneOpacity)
			controls.Slider(c, "pane-opacity", &v, 0, 1, 160, pal).OnChange(func() {
				s.PaneOpacity = float32(int(v*100+0.5)) / 100
			})
			ui.Textf(c, "%.0f%%", s.PaneOpacity*100).FontSize(style.T(12.5)).TextColor(pal.TextMuted).Width(style.T(40)).FontFeatures("tnum")
		})
		kit.Row(c, pal, locales.SetPaneBlur(), locales.SetPaneBlurDetail(), func() {
			style.Toggle(c.Key("pane-blur"), &s.PaneBlur, pal)
		})
		kit.Row(c, pal, locales.SetPaneMaterial(), locales.SetPaneMaterialDetail(), func() {
			controls.Popup(c, "pane-material", &s.PaneMaterial, []string{"glass", "plastic", "glass-clear"}, materialName, 200, pal)
		})
		detail := locales.SetPaneImageDetail()
		if s.PaneImage != "" {
			detail = filepath.Base(s.PaneImage)
		}
		kit.Row(c, pal, locales.SetPaneImage(), detail, func() {
			if style.Button(c, "pane-image", locales.SetSidebarImageChoose(), "", false, pal) {
				x.PickPaneImage()
			}
			if s.PaneImage != "" && style.Button(c, "pane-image-clear", locales.CommonRemove(), "", false, pal) {
				s.PaneImage = ""
			}
		})
		if s.PaneImage != "" {
			kit.Row(c, pal, locales.SetPaneImageOpacity(), locales.SetPaneImageOpacityDetail(), func() {
				v := float64(s.PaneImageOpacity)
				controls.Slider(c, "pane-image-opacity", &v, 0, 1, 160, pal).OnChange(func() {
					s.PaneImageOpacity = float32(int(v*100+0.5)) / 100
				})
				ui.Textf(c, "%.0f%%", s.PaneImageOpacity*100).FontSize(style.T(12.5)).TextColor(pal.TextMuted).Width(style.T(40)).FontFeatures("tnum")
			})
			kit.Row(c, pal, locales.SetPaneImageFit(), locales.SetPaneImageFitDetail(), func() {
				controls.Popup(c, "pane-image-fit", &s.PaneImageFit, settings.PaneImageFits, paneFitName, 200, pal)
			})
		}
	})
	kit.Group(c, pal, locales.SetCursor(), "", func() {
		kit.Row(c, pal, locales.SetShape(), locales.SetShapeDetail(), func() {
			kit.Segmented(c, "cursor", &s.Cursor, []string{"block", "bar", "underline"}, []string{locales.SetCursorBlock(), locales.SetCursorBar(), locales.SetCursorUnderline()})
		})
		kit.Row(c, pal, locales.SetBlink(), "", func() { style.Toggle(c.Key("blink"), &s.CursorBlink, pal) })
	})
	kit.Group(c, pal, locales.SetInput(), "", func() {
		kit.Row(c, pal, locales.SetOptionMeta(), locales.SetOptionMetaDetail(), func() {
			style.Toggle(c.Key("optalt"), &s.OptionAsAlt, pal)
		})
		kit.Row(c, pal, locales.SetCopyOnSelect(), locales.SetCopyOnSelectDetail(), func() {
			style.Toggle(c.Key("cos"), &s.CopyOnSelect, pal)
		})
		kit.Row(c, pal, locales.SetRightClick(), "", func() {
			controls.Popup(c, "rc", &s.RightClick, []string{"menu", "paste", "copyOrPaste"}, func(id string) string {
				return map[string]string{"menu": locales.SetRightClickMenu(), "paste": locales.SetRightClickPaste(), "copyOrPaste": locales.SetRightClickCopyOrPaste()}[id]
			}, 170, pal)
		})
		kit.Row(c, pal, locales.SetClipboardRead(), locales.SetClipboardReadDetail(), func() {
			kit.Segmented(c, "clip", &s.Clipboard, []string{"ask", "allow", "deny"}, []string{locales.SetAsk(), locales.SetAllow(), locales.SetDeny()})
		})
	})
	// mouse-scroll-multiplier's discrete: and precision:.
	kit.Group(c, pal, locales.SetScrolling(), "", func() {
		kit.Row(c, pal, locales.SetWheelScroll(), locales.SetWheelScrollDetail(), func() {
			rows := []float32{1, 2, 3, 4, 5, 6, 8, 10}
			if !slices.Contains(rows, s.ScrollDiscrete) {
				rows = append(rows, s.ScrollDiscrete)
				slices.Sort(rows)
			}
			controls.Popup(c, "wheel", &s.ScrollDiscrete, rows, func(n float32) string {
				if n == float32(int(n)) {
					return locales.SetScrollRows(int(n))
				}
				return strconv.FormatFloat(float64(n), 'f', -1, 32)
			}, 110, pal)
		})
		kit.Row(c, pal, locales.SetTrackpadScroll(), locales.SetTrackpadScrollDetail(), func() {
			v := float64(s.ScrollPrecision)
			controls.Slider(c, "trackpad", &v, 0.25, 3, 160, pal).OnChange(func() { s.ScrollPrecision = float32(int(v*20+0.5)) / 20 })
			ui.Textf(c, "%.2f×", s.ScrollPrecision).FontSize(style.T(12.5)).TextColor(pal.TextMuted).Width(style.T(40)).FontFeatures("tnum")
		})
	})
}

// terminalPreview shows text as the terminals would draw it: the font,
// its size and line height, and the colors of the window's appearance.
func terminalPreview(x App, c *ui.Context, pal *theme.Palette) {
	s := x.Settings()
	light, dark := x.TermThemes()
	th := light
	if pal.Dark {
		th = dark
	}
	features := x.UIFeatures(x.FontFeatures())
	line := func(spans ...ui.Span) {
		// The preview draws in the UI's font, and takes the terminals' size,
		// weight and features: another family shapes the lines with its own
		// advances, and the preview keeps no cell width of its own.
		for i := range spans {
			spans[i].Size, spans[i].Weight, spans[i].Features = s.FontSize, s.FontWeight, features
		}
		ui.RichText(c, spans...).LineHeight(s.LineHeight).SingleLine()
	}
	box := style.Raised(ui.Column(c).Radius(12).Padding(16, 18).Gap(0).Background(th.Background), pal)
	box.Children(func() {
		// Nerd Fonts' folder and branch icons: fonts without them show
		// boxes, which is worth knowing before picking one.
		line(ui.Span{Text: "\uf07b ~/dev/hyla ", Color: th.Palette[4]}, ui.Span{Text: "\ue0a0 main ", Color: th.Palette[5]}, ui.Span{Text: "❯ ", Color: th.Palette[2]}, ui.Span{Text: "git status", Color: th.Foreground})
		line(ui.Span{Text: "modified:   ", Color: th.Foreground}, ui.Span{Text: "settings_view.go", Color: th.Palette[1]})
		line(ui.Span{Text: "func ", Color: th.Palette[5]}, ui.Span{Text: "main", Color: th.Palette[4]}, ui.Span{Text: "() { x := a != b && c >= d => ok }", Color: th.Foreground})
		ui.Row(c).Gap(4).Margin(10, 0, 0, 0).Children(func() {
			for i := range 16 {
				ui.Box(c).Size(16, 10).Radius(3).Background(th.Palette[i])
			}
		})
	})
}

// fontFallbackField shows font-fallback as the families in the order they
// are tried, each removed by its x, and above them a search menu of the
// families installed, which adds one: a font may lack Chinese, emoji or
// icons, which a fallback of the user's draws.
func fontFallbackField(x App, c *ui.Context, pal *theme.Palette) {
	fallbackListField(x, c, pal, "fb", "fallback", x.FallbackFonts(), fallbackOptions(), x.AddFallback, x.RemoveFallback)
}

func appFontFallbackField(x App, c *ui.Context, pal *theme.Palette) {
	fallbackListField(x, c, pal, "app-fb", "app-fallback", x.AppFallbackFonts(), appFallbackOptions(), x.AddAppFallback, x.RemoveAppFallback)
}

func fallbackListField(x App, c *ui.Context, pal *theme.Palette, rowPrefix, menuKey string, cur, opts []string, addFn func(string), removeFn func(int)) {
	ss := x.SettingsState()
	for i, f := range cur {
		family, at := f, i
		ui.Row(c.Key(rowPrefix+"-"+family)).Padding(8, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "%d", at+1).FontSize(style.T(12)).TextColor(pal.TextFaint).Width(style.T(14)).FontFeatures("tnum").Shrink(0)
			ui.Text(c, family).FontSize(style.T(13)).TextColor(pal.Text).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Grow(1)
			paints.IconButton(c, rowPrefix+"-x-"+family, glyph.Close, locales.CommonRemove(), pal, func() {
				removeFn(at)
			})
		})
	}
	label := locales.SetFallbackAdd()
	if len(cur) > 0 {
		label = locales.SetFallbackAddMore()
	}
	ui.Row(c).Padding(8, 0).AlignItems(ui.Center).Children(func() {
		controls.SearchPopup(c, &ss.Menus, menuKey, label, opts, 240, locales.SetUseFont, pal, func(v string) {
			addFn(v)
		})
	})
}

var appCommonFonts = []string{
	"SF Pro", "Inter", "Helvetica Neue", "PingFang SC", "Hiragino Sans", "Segoe UI",
	"Noto Sans", "Noto Sans SC", "Noto Sans JP", "MiSans", "LXGW WenKai", "Source Han Sans SC",
	"JetBrains Mono Nerd Font",
}

// appFontOptions lists System first, then installed UI & CJK families for the App interface.
func appFontOptions() []string {
	return append([]string{locales.SetFontSystem()}, appAllFonts()...)
}

// appFallbackOptions lists all installed font families (CJK & UI first) for App UI fallback selection.
func appFallbackOptions() []string {
	return appAllFonts()
}

var appAllFonts = sync.OnceValue(func() []string {
	var out, rest []string
	seen := map[string]bool{bundledFont: true}
	add := func(list *[]string, name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		*list = append(*list, name)
	}
	for _, name := range appCommonFonts {
		add(&out, name)
	}
	for _, f := range ui.FontFamilies() {
		if cjkFamily(f.Name) {
			add(&out, f.Name)
		} else {
			add(&rest, f.Name)
		}
	}
	return append(out, rest...)
})

// fallbackOptions are the families a fallback may be: the font menu's
// after hyla's own and the system's, then every other family the machine
// has: first those whose names name Chinese, Japanese or Korean, then the
// rest, each listed once. MyGo lists the machine's families once, so one
// installed while hyla runs shows after a restart.
func fallbackOptions() []string {
	var out, rest []string
	seen := map[string]bool{fontChoices[0]: true, bundledFont: true}
	add := func(list *[]string, name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		*list = append(*list, name)
	}
	for _, name := range fontChoices[2:] {
		add(&out, name)
	}
	for _, f := range ui.FontFamilies() {
		if f.Monospaced {
			add(&out, f.Name)
		}
	}
	for _, f := range ui.FontFamilies() {
		if cjkFamily(f.Name) {
			add(&out, f.Name)
		} else {
			add(&rest, f.Name)
		}
	}
	return append(out, rest...)
}

// cjkFamily tells, by the name, that a family draws Chinese, Japanese or
// Korean, as the fallback a terminal's font lacks them wants.
func cjkFamily(name string) bool {
	for _, s := range []string{"CJK", "Hei", "Song", "Kai", "Ming", "Gothic", "Mincho", "Myeongjo", "YaHei", "Gulim",
		"PingFang", "Hiragino", "Noto Sans SC", "Noto Sans TC", "Noto Sans JP", "Noto Sans KR", "Noto Serif SC", "Noto Serif TC", "Noto Serif JP", "Noto Serif KR",
		"Source Han", "WenQuanYi", "Droid Sans Fallback", "Sarasa", "LXGW", "Hong Kong", "Macau", "Zhuyin"} {
		if strings.Contains(name, s) {
			return true
		}
	}
	return false
}

// fontFeaturesField edits font-feature as a comma-separated list. What
// it can read applies as it is submitted or loses the focus; a tag it
// can't is left in the field, marked, for the user to fix.
func fontFeaturesField(x App, c *ui.Context, pal *theme.Palette) {
	ss, s := x.SettingsState(), x.Settings()
	if !ss.FeaturesEditing {
		ss.FeaturesDraft = strings.Join(s.FontFeatures, ", ")
	}
	in := controls.TextField(c, "features", &ss.FeaturesDraft, "ss01, cv05=2, -calt", 200, pal).Font("monospace")
	ss.FeaturesEditing = in.Focused()
	_, err := settings.ParseFontFeatures(ss.FeaturesDraft)
	if err != nil {
		in.TextColor(pal.Danger)
	}
	keep := func() {
		if fs, err := settings.ParseFontFeatures(ss.FeaturesDraft); err == nil && !slices.Equal(fs, s.FontFeatures) {
			s.FontFeatures = fs
		}
	}
	in.OnSubmit(keep)
	if !ss.FeaturesEditing {
		keep()
	}
}
