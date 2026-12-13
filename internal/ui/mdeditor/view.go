package mdeditor

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"hyla/internal/ui/glyph"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
)

// Options configures how View renders and interacts with the host app.
type Options struct {
	Key        string
	Window     *mygo.Window
	Remote     bool
	Palette    *theme.Palette
	CodeTheme  *editor.Theme
	FontFamily string
	FontSize   float32
	AutoFocus  bool
	Modified   func() bool
	OnFocus    func()
	OnSave     func(text string)
}

// View renders the Markdown editor (toolbar, optional link/search bars,
// collapsible outline sidebar, editor/preview canvas, and status bar).
func View(c *ui.Context, st *State, opt Options) {
	if st == nil || st.Source == nil || st.Source.Buffer == nil {
		return
	}
	pal := opt.Palette
	if pal == nil {
		pal = theme.For(c)
	}
	fontSize := opt.FontSize
	if fontSize <= 0 {
		fontSize = 13
	}

	rootKey := opt.Key
	if rootKey == "" {
		rootKey = "mdeditor-" + st.Path
	}
	root := ui.Column(c.Key(rootKey)).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
	if opt.OnFocus != nil && root.FocusWithin() {
		opt.OnFocus()
	}

	// Keyboard shortcuts modeled after Jimo.
	switch {
	case root.Shortcut(ui.Cmd, ui.KeyS) || root.Shortcut(ui.Ctrl, ui.KeyS):
		if opt.OnSave != nil {
			opt.OnSave(st.Value())
		}
	case root.Shortcut(ui.Cmd, ui.KeySlash):
		st.ToggleSource()
	case root.Shortcut(ui.Cmd, ui.KeyF):
		st.OpenSearch(false)
	case root.Shortcut(ui.Cmd|ui.Shift, ui.KeyF):
		st.ToggleFocus()
	case root.Shortcut(ui.Cmd|ui.Shift, ui.KeyO):
		st.ToggleOutline()
	case root.Shortcut(ui.Cmd, ui.KeyG):
		if st.SearchOpen {
			st.FindNext(false)
		}
	case root.Shortcut(ui.Cmd|ui.Shift, ui.KeyG):
		if st.SearchOpen {
			st.FindNext(true)
		}
	case root.Shortcut(ui.Cmd, ui.KeyB):
		if st.Mode != ModePreview {
			st.ToggleWrap("**", "**")
		}
	case root.Shortcut(ui.Cmd, ui.KeyI):
		if st.Mode != ModePreview {
			st.ToggleWrap("*", "*")
		}
	case root.Shortcut(ui.Cmd, ui.KeyK):
		if st.Mode != ModePreview {
			st.OpenLink()
		}
	case root.Shortcut(0, ui.KeyEscape):
		switch {
		case st.LinkOpen:
			st.CloseLink()
		case st.SearchOpen:
			st.CloseSearch()
		case st.FocusMode:
			st.FocusMode = false
		}
	}

	dirty := st.Dirty()
	if opt.Modified != nil {
		dirty = opt.Modified()
	}

	root.Children(func() {
		if !st.FocusMode {
			toolbarView(c, st, pal, dirty, opt.OnSave)
		}
		if st.LinkOpen {
			linkBarView(c, st, pal)
		}
		if st.SearchOpen {
			searchBarView(c, st, pal)
		}

		// Main body: optional collapsible outline sidebar + editor/preview canvas.
		ui.Row(c.Key("md-body")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			if st.ShowOutline && !st.FocusMode {
				outlineView(c, st, pal)
			}
			canvasView(c, st, pal, opt, fontSize)
		})

		statusBarView(c, st, pal, dirty)
	})
}

func toolbarView(c *ui.Context, st *State, pal *theme.Palette, dirty bool, onSave func(string)) {
	bar := ui.Row(c.Key("md-toolbar")).Height(34).Shrink(0).Padding(0, 8).Gap(2).
		AlignItems(ui.Center)
	bar.Children(func() {
		toolIconBtn(c, "outline", iconOutline, "Outline (⇧⌘O)", st.ShowOutline, pal, func() {
			st.ToggleOutline()
		})
		toolbarSep(c, pal)

		if st.Mode != ModePreview {
			toolTextBtn(c, "h1", headingLabel(1), "Heading 1", false, pal, func() { st.ToggleHeading(1) })
			toolTextBtn(c, "h2", headingLabel(2), "Heading 2", false, pal, func() { st.ToggleHeading(2) })
			toolTextBtn(c, "h3", headingLabel(3), "Heading 3", false, pal, func() { st.ToggleHeading(3) })
			toolbarSep(c, pal)

			toolIconBtn(c, "bold", iconBold, "Bold (⌘B)", false, pal, func() { st.ToggleWrap("**", "**") })
			toolIconBtn(c, "italic", iconItalic, "Italic (⌘I)", false, pal, func() { st.ToggleWrap("*", "*") })
			toolIconBtn(c, "strike", iconStrike, "Strikethrough", false, pal, func() { st.ToggleWrap("~~", "~~") })
			toolIconBtn(c, "code", iconInlineCode, "Inline Code", false, pal, func() { st.ToggleWrap("`", "`") })
			toolIconBtn(c, "link", iconLink, "Link (⌘K)", st.LinkOpen, pal, func() {
				if st.LinkOpen {
					st.CloseLink()
				} else {
					st.OpenLink()
				}
			})
			toolbarSep(c, pal)

			toolIconBtn(c, "bullet", iconBulletList, "Bullet List", false, pal, func() { st.ToggleLinePrefix("- ") })
			toolIconBtn(c, "order", iconOrderList, "Numbered List", false, pal, func() { st.ToggleLinePrefix("1. ") })
			toolIconBtn(c, "task", iconTaskList, "Task List", false, pal, func() { st.ToggleLinePrefix("- [ ] ") })
			toolIconBtn(c, "quote", iconQuote, "Blockquote", false, pal, func() { st.ToggleLinePrefix("> ") })
			toolIconBtn(c, "codeblock", iconCodeBlock, "Code Block", false, pal, func() { st.InsertCodeBlock() })
			toolIconBtn(c, "table", iconTable, "Insert Table", false, pal, func() { st.InsertTable() })
		}

		ui.Spacer(c)

		toolIconBtn(c, "find", glyph.Search, "Find (⌘F)", st.SearchOpen, pal, func() {
			if st.SearchOpen {
				st.CloseSearch()
			} else {
				st.OpenSearch(false)
			}
		})
		toolIconBtn(c, "focus", iconFocus, "Focus Mode (⇧⌘F)", st.FocusMode, pal, func() {
			st.ToggleFocus()
		})
		if onSave != nil {
			toolIconBtn(c, "save", glyph.Save, "Save (⌘S)", dirty, pal, func() {
				onSave(st.Value())
			})
		}
	})
	hDivider(c, pal)
}

func linkBarView(c *ui.Context, st *State, pal *theme.Palette) {
	row := ui.Row(c.Key("md-linkbar")).Height(34).Shrink(0).Padding(0, 10).Gap(6).
		AlignItems(ui.Center).Background(pal.Chip)
	row.Children(func() {
		ui.Icon(c, iconLink).Size(13, 13).TextColor(pal.TextMuted).Shrink(0)
		in := ui.TextInputBase(c.Key("md-link-url"), &st.LinkURL).Grow(1).MinWidth(0).
			FontSize(style.T(12)).Placeholder("https://example.com").Label("Link URL")
		in.AutoFocus()
		if in.Submitted() {
			st.ApplyLink()
		}
		if in.Shortcut(0, ui.KeyEscape) {
			st.CloseLink()
		}
		smallPillBtn(c, "md-link-apply", "Apply", true, pal, func() { st.ApplyLink() })
		toolIconBtn(c, "md-link-close", glyph.Close, "Close", false, pal, func() { st.CloseLink() })
	})
	hDivider(c, pal)
}

func searchBarView(c *ui.Context, st *State, pal *theme.Palette) {
	matches := st.Matches()
	countText := "0/0"
	if len(matches) > 0 {
		idx := st.SearchIdx
		if idx < 0 || idx >= len(matches) {
			idx = 0
		}
		countText = fmt.Sprintf("%d/%d", idx+1, len(matches))
	} else if st.SearchQuery == "" {
		countText = ""
	}

	col := ui.Column(c.Key("md-searchbar")).Shrink(0).Padding(4, 10).Gap(4).
		Background(pal.Chip)
	col.Children(func() {
		ui.Row(c.Key("md-find-row")).Height(26).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, glyph.Search).Size(12, 12).TextColor(pal.TextMuted).Shrink(0)
			prevQuery := st.SearchQuery
			in := ui.TextInputBase(c.Key("md-find-input"), &st.SearchQuery).Grow(1).MinWidth(0).
				FontSize(style.T(12)).Placeholder("Find in document…").Label("Find")
			in.AutoFocus()
			if st.SearchQuery != prevQuery {
				st.SearchIdx = 0
				st.SelectCurrentMatch()
			}
			if in.Submitted() {
				st.FindNext(false)
			}
			if in.Shortcut(0, ui.KeyEscape) {
				st.CloseSearch()
			}
			if countText != "" {
				ui.Text(c, countText).FontSize(style.T(11)).TextColor(pal.TextFaint).
					FontFeatures("tnum").SingleLine().Shrink(0)
			}
			toolIconBtn(c, "md-find-prev", glyph.ChevronUp, "Previous (⇧⌘G)", false, pal, func() { st.FindNext(true) })
			toolIconBtn(c, "md-find-next", glyph.ChevronDown, "Next (⌘G)", false, pal, func() { st.FindNext(false) })
			toolIconBtn(c, "md-toggle-replace", iconReplace, "Replace", st.ReplaceOpen, pal, func() {
				st.ReplaceOpen = !st.ReplaceOpen
			})
			toolIconBtn(c, "md-find-close", glyph.Close, "Close (Esc)", false, pal, func() { st.CloseSearch() })
		})

		if st.ReplaceOpen {
			ui.Row(c.Key("md-replace-row")).Height(26).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconReplace).Size(12, 12).TextColor(pal.TextMuted).Shrink(0)
				rin := ui.TextInputBase(c.Key("md-replace-input"), &st.ReplaceQuery).Grow(1).MinWidth(0).
					FontSize(style.T(12)).Placeholder("Replace with…").Label("Replace")
				if rin.Submitted() {
					st.Replace(false)
				}
				if rin.Shortcut(0, ui.KeyEscape) {
					st.CloseSearch()
				}
				smallPillBtn(c, "md-repl-one", "Replace", false, pal, func() { st.Replace(false) })
				smallPillBtn(c, "md-repl-all", "All", false, pal, func() { st.Replace(true) })
			})
		}
	})
	hDivider(c, pal)
}

func outlineView(c *ui.Context, st *State, pal *theme.Palette) {
	headings := st.Headings()
	active := st.ActiveHeading(headings)

	side := ui.Column(c.Key("md-outline")).Width(188).Shrink(0).MinHeight(0).Padding(8, 6)
	side.Children(func() {
		ui.Text(c, "OUTLINE").FontSize(style.T(10.5)).FontWeight(600).
			TextColor(pal.TextFaint).Padding(0, 6, 6, 6).SingleLine()

		if len(headings) == 0 {
			ui.Text(c, "No headings").FontSize(style.T(12)).TextColor(pal.TextFaint).
				Padding(4, 6).SingleLine()
			return
		}

		ui.Scroll(c.Key("md-outline-scroll")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(2).AlignItems(ui.Stretch).Children(func() {
				for i, h := range headings {
					h := h
					indent := float32(6 + max(h.Level-1, 0)*10)
					row := ui.Row(c.Key("md-h-"+strconv.Itoa(i))).Height(24).
						Padding(0, 6, 0, indent).AlignItems(ui.Center).Radius(5).
						Cursor(ui.CursorPointer).Tooltip(h.Text)
					isActive := i == active
					switch {
					case isActive:
						row.Background(pal.RowSelected)
					case row.Hovered():
						row.Background(pal.RowHover)
					}
					if row.Clicked() {
						st.JumpToHeading(h)
					}
					row.Children(func() {
						fg := pal.TextMuted
						weight := 400
						if isActive {
							fg = pal.Accent
							weight = 600
						} else if h.Level == 1 {
							fg = pal.Text
							weight = 500
						}
						ui.Text(c, h.Text).FontSize(style.T(12)).FontWeight(weight).
							TextColor(fg).SingleLine().Ellipsis("…").MinWidth(0)
					})
				}
			})
		})
	})
	vDivider(c, pal)
}

func canvasView(c *ui.Context, st *State, pal *theme.Palette, opt Options, fontSize float32) {
	st.Source.Font = ui.Font{Family: opt.FontFamily, Size: max(fontSize-1, 11)}
	st.Source.Theme = opt.CodeTheme
	st.Source.ReadOnly = false
	st.Source.NoActiveLine = false
	st.Source.NoScrollPastEnd = false
	st.Source.SoftWrap = true

	sourceEditor := func() {
		ed := editor.View(c.Key("md-src-"+st.Path), st.Source).Grow(1).FillWidth().MinHeight(0)
		if opt.AutoFocus {
			ed.AutoFocus()
		}
		if opt.OnFocus != nil && ed.FocusWithin() {
			opt.OnFocus()
		}
	}

	switch st.Mode {
	case ModeSource:
		sourceEditor()
	case ModePreview:
		previewPaneView(c, st, pal, opt, fontSize)
	default: // ModeSplit
		ui.Row(c.Key("md-split")).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c.Key("md-split-left")).Grow(1).Basis(0).MinWidth(0).MinHeight(0).
				AlignItems(ui.Stretch).Children(sourceEditor)
			vDivider(c, pal)
			ui.Column(c.Key("md-split-right")).Grow(1).Basis(0).MinWidth(0).MinHeight(0).
				AlignItems(ui.Stretch).Children(func() {
				previewPaneView(c, st, pal, opt, fontSize)
			})
		})
	}
}

func previewPaneView(c *ui.Context, st *State, pal *theme.Palette, opt Options, fontSize float32) {
	body := st.previewBody()
	if wv := ensureWebPreview(st, opt, pal, fontSize, body); wv != nil {
		ui.WebView(c.Key("md-preview-web-"+st.Path), wv).Grow(1).FillWidth().MinHeight(0)
		return
	}
	th := editorialTheme(pal, fontSize)
	ui.Scroll(c.Key("md-preview-scroll")).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c.Key("md-preview-wrap")).FillWidth().Padding(20, 24, 36, 24).AlignItems(ui.Center).Children(func() {
			col := ui.Column(c.Key("md-preview-col")).WidthPercent(100).MaxWidth(760).AlignItems(ui.Stretch)
			col.Children(func() {
				if strings.TrimSpace(body) == "" {
					ui.Text(c, "Empty document").FontSize(style.T(13)).TextColor(pal.TextFaint)
					return
				}
				markdown.View(c.Key("md-preview"), body, &markdown.Options{
					Theme:    &th,
					WrapCode: true,
					OnLink:   func(url string) { c.OpenURL(url) },
				})
			})
		})
	})
}

func statusBarView(c *ui.Context, st *State, pal *theme.Palette, dirty bool) {
	chars, words, _ := st.Stats()
	notice := st.Notice()
	if notice != "" {
		c.After(2600 * time.Millisecond)
	}

	hDivider(c, pal)
	bar := ui.Row(c.Key("md-status")).Height(26).Shrink(0).Padding(0, 10).Gap(8).
		AlignItems(ui.Center)
	bar.Children(func() {
		if st.FocusMode {
			smallPillBtn(c, "md-exit-focus", "Exit Focus", false, pal, func() {
				st.FocusMode = false
			})
		}

		// Save status dot + label or transient notice.
		if notice != "" {
			ui.Text(c, notice).FontSize(style.T(11)).TextColor(pal.Accent).SingleLine().Shrink(0)
		} else if dirty {
			ui.Box(c).Size(6, 6).Radius(3).Background(pal.Attention).Shrink(0)
			ui.Text(c, "Modified").FontSize(style.T(11)).TextColor(pal.TextMuted).SingleLine().Shrink(0)
		} else {
			ui.Box(c).Size(6, 6).Radius(3).Background(pal.Online).Shrink(0)
			ui.Text(c, "Saved").FontSize(style.T(11)).TextColor(pal.TextFaint).SingleLine().Shrink(0)
		}

		ui.Spacer(c)

		ui.Text(c, fmt.Sprintf("%d chars · %d words", chars, words)).
			FontSize(style.T(11)).TextColor(pal.TextFaint).FontFeatures("tnum").SingleLine().Shrink(0)

		modeSwitchView(c, st, pal)
	})
}

func modeSwitchView(c *ui.Context, st *State, pal *theme.Palette) {
	ui.Row(c.Key("md-modes")).Gap(2).Padding(2).Radius(6).Background(pal.Chip).AlignItems(ui.Center).
		Tooltip("Toggle Source (⌘/)").Children(func() {
		modeBtn(c, "md-mode-src", "Source", st.Mode == ModeSource, pal, func() { st.SetMode(ModeSource) })
		modeBtn(c, "md-mode-split", "Split", st.Mode == ModeSplit, pal, func() { st.SetMode(ModeSplit) })
		modeBtn(c, "md-mode-prev", "Preview", st.Mode == ModePreview, pal, func() { st.SetMode(ModePreview) })
	})
}

func modeBtn(c *ui.Context, key, label string, active bool, pal *theme.Palette, onClick func()) {
	btn := ui.Row(c.Key(key)).Height(18).Padding(0, 6).Radius(4).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).KeepFocus()
	fg := pal.TextMuted
	switch {
	case active:
		btn.Background(pal.RowSelected)
		fg = pal.Text
	case btn.Hovered():
		btn.Background(pal.RowHover)
	}
	if btn.Clicked() {
		onClick()
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(style.T(10.5)).FontWeight(500).TextColor(fg).SingleLine()
	})
}

func editorialTheme(pal *theme.Palette, fontSize float32) markdown.Theme {
	codeBg := pal.Text.Alpha(0.06)
	border := pal.Divider
	if pal.Dark {
		codeBg = pal.Text.Alpha(0.08)
	}
	return markdown.Theme{
		FontSize:            max(fontSize, 13.5),
		LineHeight:          1.62,
		Text:                pal.Text,
		Muted:               pal.TextMuted,
		Strong:              pal.Text,
		Code:                pal.Text,
		CodeBackground:      codeBg,
		BlockSpacing:        0.75,
		ItemSpacing:         0.28,
		QuoteBar:            pal.Accent.Alpha(0.65),
		QuoteText:           pal.TextMuted,
		Rule:                border,
		CodeBlockBackground: codeBg,
		CodeBlockBorder:     border,
		TableBorder:         border,
		TableHeader:         codeBg,
	}
}

func toolIconBtn(c *ui.Context, key string, ic *ui.SVG, tip string, active bool, pal *theme.Palette, onClick func()) {
	btn := ui.ButtonBase(c.Key("md-tb-"+key)).Size(24, 24).Center().Radius(5).
		Cursor(ui.CursorPointer).Label(tip).Tooltip(tip).KeepFocus()
	fg := pal.TextMuted
	switch {
	case active:
		btn.Background(pal.Accent.Alpha(0.14))
		fg = pal.Accent
	case btn.Hovered():
		btn.Background(pal.RowHover)
		fg = pal.Text
	}
	if btn.Clicked() {
		onClick()
	}
	btn.Children(func() {
		ui.Icon(c, ic).Size(14, 14).TextColor(fg)
	})
}

func toolTextBtn(c *ui.Context, key, label, tip string, active bool, pal *theme.Palette, onClick func()) {
	btn := ui.ButtonBase(c.Key("md-tb-"+key)).Height(24).Padding(0, 5).Center().Radius(5).
		Cursor(ui.CursorPointer).Label(tip).Tooltip(tip).KeepFocus()
	fg := pal.TextMuted
	switch {
	case active:
		btn.Background(pal.Accent.Alpha(0.14))
		fg = pal.Accent
	case btn.Hovered():
		btn.Background(pal.RowHover)
		fg = pal.Text
	}
	if btn.Clicked() {
		onClick()
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(style.T(11)).FontWeight(600).TextColor(fg).SingleLine()
	})
}

func smallPillBtn(c *ui.Context, key, label string, primary bool, pal *theme.Palette, onClick func()) {
	btn := ui.Row(c.Key(key)).Height(22).Padding(0, 8).Center().Radius(5).
		Cursor(ui.CursorPointer).KeepFocus()
	fg := pal.Text
	switch {
	case primary:
		btn.Background(pal.Accent)
		fg = ui.Hex("#ffffff")
	case btn.Hovered():
		btn.Background(pal.RowHover)
	default:
		btn.Background(pal.Control)
	}
	if btn.Clicked() {
		onClick()
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(style.T(11)).FontWeight(500).TextColor(fg).SingleLine()
	})
}

func toolbarSep(c *ui.Context, pal *theme.Palette) {
	ui.Box(c).Width(1).Height(14).Margin(0, 3).Background(pal.Divider).Shrink(0)
}

func hDivider(c *ui.Context, pal *theme.Palette) {
	ui.Box(c).Height(1).FillWidth().Background(pal.Divider).Shrink(0)
}

func vDivider(c *ui.Context, pal *theme.Palette) {
	ui.Box(c).Width(1).AlignSelf(ui.Stretch).Background(pal.Divider).Shrink(0)
}
