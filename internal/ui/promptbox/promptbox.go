// Package promptbox draws the prompt box: the box a pane shows under its
// terminal while its shell waits at a prompt, the files and folders of the
// pane's directory it offers as the user types a path, and the model's
// suggestion of how the command may go on.
package promptbox

import (
	"strconv"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/prompt"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/paints"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"

	"hyla/locales"
)

// maxRows is how many of what the box offers it shows at once.
const maxRows = 8

// App is what the box asks of the app it draws in.
type App interface {
	// PromptBox is the box's state, and what it acts through.
	PromptBox() (*prompt.State, prompt.Host)
	// Settings are the settings the box follows.
	Settings() *settings.Settings
}

// Shows reports whether a pane's prompt box belongs under its terminal:
// the terminal asks before it draws, so that it can keep its own keys and
// cursor out of the way in the same frame.
func Shows(x App, p *proto.Pane, focused bool) bool {
	st, _ := x.PromptBox()
	if st == nil {
		return false
	}
	return st.Show(p, *x.Settings(), focused)
}

// Box draws a pane's prompt box, and reports whether it is there: it
// belongs under the terminal of the pane the user is in, while its shell
// waits at a prompt, and takes the keys while it shows.
func Box(x App, c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane, focused bool) bool {
	st, h := x.PromptBox()
	if st == nil || h == nil {
		return false
	}
	set := *x.Settings()
	if !st.Show(p, set, focused) {
		// Let the terminal have the keys back: the box held them only
		// while it showed.
		h.Hold(p.ID, false)
		return false
	}
	pane := p.ID
	b := st.Box(pane)

	// The terminal above keeps the keys while the box shows: a press on it
	// would take the focus for a frame, and type the keys there.
	h.Hold(pane, true)

	tint := pal.Text.Alpha(0.02)
	if pal.Dark {
		tint = pal.Text.Alpha(0.03)
	}
	ui.Column(c.Key("prompt-box")).Shrink(0).Padding(8, 14, 10, 14).Gap(6).Background(tint).Children(func() {
		ui.Box(c.Key("prompt-divider")).Height(1).FillWidth().Shrink(0).Background(pal.Divider).
			Margin(-8, -14, 6, -14)
		ui.Row(c.Key("prompt-row")).Gap(8).AlignItems(ui.End).Children(func() {
			in := ui.TextAreaBase(c.Key("prompt-field"), &b.Draft).
				Grow(1).MinWidth(0).Font(termFamily(set)).FontSize(fieldSize(set)).
				Lines(1, 6).Placeholder(locales.PromptPlaceholder()).
				PlaceholderColor(pal.TextFaint).Label(locales.PromptPlaceholder()).
				Bind(&b.Input)
			if b.WantFocus {
				b.WantFocus = false
				in.Focus()
			}
			if b.WantCaret >= 0 {
				pos := min(b.WantCaret, utf8.RuneCountInString(b.Draft))
				b.WantCaret = -1
				in.SetTextSelection(pos, pos)
			}
			if start, end := in.TextSelection(); start == end {
				st.SetCaret(pane, start)
			}
			in.OnTextKey(func(k ui.TextKey) bool { return key(st, h, pane, k) })
			if label := hint(st, pane, set); label != "" {
				ui.Text(c, label).FontSize(style.T(11)).TextColor(pal.TextFaint).SingleLine().
					Ellipsis("…").Shrink(1).MinWidth(0).Padding(0, 0, 4, 0)
			}
			paints.IconButton(c, "prompt-run", glyph.Return, locales.PromptRun(), pal, func() {
				st.Send(h, pane)
			})
		})
		if items := st.Offers(pane); len(items) > 0 {
			list(st, c, pal, pane, items)
		}
	})
	// What the user typed is what the box offers from here: the listing of
	// a path, and the model, are asked for now.
	st.Changed(h, pane, set)
	return true
}

// list draws what the box offers: what the model said may come next, and
// the files and folders the path matches.
func list(st *prompt.State, c *ui.Context, pal *theme.Palette, pane string, items []prompt.Item) {
	on := st.Index(pane)
	ui.Column(c.Key("prompt-items")).Shrink(0).Radius(10).Padding(4).Gap(1).
		Background(pal.Popover).Border(1, pal.Edge).Children(func() {
		for i, it := range items {
			if i >= maxRows {
				break
			}
			row := ui.Row(c.Key("pi"+strconv.Itoa(i))).Height(26).Radius(6).Padding(0, 8).Gap(8).AlignItems(ui.Center)
			if i == on {
				row.Background(pal.RowSelected)
			}
			row.OnClick(func() { take(st, pane, i) })
			row.Children(func() {
				icon := glyph.OpenFile
				switch {
				case it.Dir:
					icon = glyph.Folder
				case it.Suggest:
					icon = glyph.Sparkles
				}
				ui.Icon(c, icon).Size(12, 12).TextColor(pal.TextMuted).Shrink(0)
				ui.Text(c, it.Name).FontSize(style.T(12.5)).TextColor(pal.Text).SingleLine().
					Ellipsis("…").Shrink(1).MinWidth(0)
				if it.Suggest {
					ui.Text(c, locales.PromptSuggestion()).FontSize(style.T(10.5)).TextColor(pal.TextFaint).Shrink(0)
				}
			})
		}
	})
}

// hint is the word beside the field: what it is waiting for, and what its
// keys do.
func hint(st *prompt.State, pane string, set settings.Settings) string {
	if !set.PromptSuggest {
		return ""
	}
	b := st.Box(pane)
	switch {
	case b.Asking:
		return locales.PromptAsking()
	case b.SuggestErr != "":
		return b.SuggestErr
	}
	return locales.PromptHint()
}

// key gives the box its own keys first: what it offers, what runs, and the
// shell's own Control keys, which go back to it.
func key(st *prompt.State, h prompt.Host, pane string, k ui.TextKey) bool {
	offering := len(st.Offers(pane)) > 0
	switch {
	case k.Key == ui.KeyEscape && k.Mods == 0:
		st.Dismiss(pane)
		return true
	case k.Key == ui.KeyDown && k.Mods == 0 && offering:
		st.Move(pane, 1)
		return true
	case k.Key == ui.KeyUp && k.Mods == 0 && offering:
		st.Move(pane, -1)
		return true
	case k.Key == ui.KeyTab && k.Mods == 0:
		if i := st.Index(pane); i >= 0 {
			take(st, pane, i)
			return true
		}
		return false
	case k.Key == ui.KeyEnter && k.Mods == 0:
		if i := st.Index(pane); i >= 0 {
			take(st, pane, i)
			return true
		}
		st.Send(h, pane)
		return true
	case k.Key == ui.KeyEnter && (k.Mods == ui.Shift || k.Mods == ui.Alt):
		return false // the field breaks the line
	case k.Key == ui.KeyC && k.Mods&ui.Ctrl != 0:
		// Control+C clears what is typed, as it clears the shell's line.
		b := st.Box(pane)
		b.Draft, b.WantCaret, b.WantFocus = "", 0, true
		return true
	case k.Mods&ui.Ctrl != 0 && k.Key >= ui.KeyA && k.Key <= ui.KeyZ:
		// The shell's own keys, as Control+R, Control+L and Control+A of
		// its line editor: they are not the box's to write.
		h.Keys(pane, []byte{byte(k.Key-ui.KeyA) + 1})
		return true
	}
	return false
}

// take puts what the box offers at i into the draft.
func take(st *prompt.State, pane string, i int) {
	if _, took := st.Take(pane, i); took {
		st.Box(pane).WantFocus = true
	}
}

// termFamily is the family the field draws with, as the terminals do.
func termFamily(set settings.Settings) string {
	f := set.FontFamily
	if f == "" {
		f = "monospace"
	}
	return f
}

// fieldSize is the field's text, a little smaller than the terminal's own.
func fieldSize(set settings.Settings) float32 {
	if set.FontSize <= 0 {
		return style.T(13)
	}
	return style.T(set.FontSize)
}
