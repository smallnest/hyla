package controls

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/ui/glyph"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// hyla's form controls, as macOS 27 draws its own: a pop-up button, its
// choice beside the up and down chevrons in a soft disc, which the whole
// button takes on as the pointer comes, opening its menu over itself with
// the current item, checked, on it; a search menu, the same button with a
// search field atop its menu, for long lists; and a text field, rounded,
// with a faint stroke inside and the accent's glow around it while it has
// the focus.

var (
	updownIcon = glyph.Of("lucide-chevrons-up-down")
	checkIcon  = glyph.Of("lucide-check")
)

const (
	PopupH = 28 // a pop-up button's, its disc 22
	// A menu's padding, its items' height, and where their labels start,
	// past the check.
	MenuPad, MenuItemH, MenuTextX = 5, 24, 22
)

// popupFace draws a pop-up button on trig: its text, and the chevrons in
// a disc, which the button's own tint takes the place of as the pointer
// comes, deepening while its menu is open.
func PopupFace(c *ui.Context, trig ui.Element, text string, open bool, pal *theme.Palette) {
	trig.Height(style.T(PopupH)).Padding(0, style.T(3), 0, style.T(10)).Gap(style.T(6)).Radius(style.T(PopupH) / 2).AlignItems(ui.Center).Cursor(ui.CursorDefault)
	tint := pal.Text.Alpha(0.065)
	if pal.Dark {
		tint = ui.RGBA(255, 255, 255, 0.09)
	}
	hover := trig.Hovered() || open
	bg, disc := ui.Transparent, tint
	switch {
	case open || trig.Pressed():
		bg, disc = tint.Mix(pal.Text, 0.06), ui.Transparent
	case hover:
		bg, disc = tint, ui.Transparent
	}
	anim := ui.Animation{Duration: 120 * time.Millisecond}
	trig.Background(trig.AnimateColor("bg", bg, anim))
	trig.Children(func() {
		ui.Text(c, text).FontSize(style.T(13)).TextColor(pal.Text).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		d := ui.Box(c.Key("disc")).Size(style.T(22), style.T(22)).Radius(style.T(11)).Center().Shrink(0)
		d.Background(d.AnimateColor("bg", disc, anim)).Children(func() {
			ui.Icon(c, updownIcon).Size(style.T(16), style.T(16)).TextColor(pal.Text.Alpha(0.85))
		})
	})
}

// popup chooses *value among options, labeled by label, as a pop-up
// button no wider than width. It binds *value itself: the choice lands
// in it.
func Popup[T comparable](c *ui.Context, key string, value *T, options []T, label func(T) string, width float32, pal *theme.Palette) ui.Element {
	sel := ui.SelectBase(c.Key(key), value)
	trig := sel.Trigger.MaxWidth(style.T(width))
	open := sel.Open()
	PopupFace(c, trig, label(*value), open, pal)
	var spot ui.Element
	maxH := float32(0)
	if open {
		spot, maxH = MenuSpot(c, key, trig.Bounds(), max(slices.Index(options, *value), 0), len(options))
	}
	sel.Popup(func(panel ui.Element) {
		MenuPanel(panel, pal).AttachTo(spot, ui.AnchorTopLeft, ui.AnchorTopLeft)
		menuWidths[key] = panel.Bounds().W
		over := panel.Hovered()
		ui.Scroll(c.Key("items")).MaxHeight(maxH - 2*style.T(MenuPad)).Children(func() {
			for _, o := range options {
				item := sel.Item(o)
				// As macOS's: the item under the pointer, or the one the
				// arrows moved to; none while the pointer is off the menu,
				// as the current item, highlighted as the menu opens, is
				// then.
				hi := item.Highlighted() && (item.Hovered() || !over && o != *value)
				MenuRow(c, item, label(o), o == *value, hi, pal)
			}
		})
	})
	return trig
}

// menuWidths are the pop-up menus' widths as last shown, by key, which
// keep a menu that opens again in the window.
var menuWidths = map[string]float32{}

// menuSpot places the menu of a pop-up button, whose bounds are b, as
// macOS does: over the button, its current item, the at'th of n, on the
// button, its label on the button's; then moved into the window, where a
// menu too tall for it scrolls. It returns an element to attach the menu
// to, at its top left, and the height the menu may take.
//
// The menu attaches to this spot rather than to the button: AttachTo
// moves what would leave the window to the other side of its target
// before Top and Left move it, which threw a menu under the bottom of
// the window above the button, and further up.
func MenuSpot(c *ui.Context, key string, b ui.Rect, at, n int) (ui.Element, float32) {
	edge, pad, itemH := float32(8), style.T(MenuPad), style.T(MenuItemH)
	w, h := c.Size()
	maxH := h - 2*edge
	menuH := min(2*pad+float32(n)*itemH, maxH)
	y := b.Y - (pad + float32(at)*itemH + (itemH-style.T(PopupH))/2)
	y = max(edge, min(y, h-edge-menuH))
	x := b.X - (pad + style.T(MenuTextX) - style.T(10))
	if mw := max(menuWidths[key], b.W); x+mw > w-edge {
		x = w - edge - mw
	}
	x = max(edge, x)
	var spot ui.Element
	ui.Overlay(c, func() {
		spot = ui.Box(c.Key(key+"-spot")).Absolute().Left(x).Top(y).Size(0, 0).PassThrough()
	})
	return spot, maxH
}

// menuPanel styles a menu: rounded, lifted off the window.
func MenuPanel(panel ui.Element, pal *theme.Palette) ui.Element {
	return style.Menu(panel.Padding(style.T(MenuPad)).Radius(style.T(13)), pal)
}

// menuItem styles an item of a menu: a check by the current one, and the
// accent behind the one the pointer or the arrows are on.
func MenuItem(c *ui.Context, item ui.Element, label string, current bool, pal *theme.Palette) {
	MenuRow(c, item, label, current, item.Highlighted(), pal)
}

func MenuRow(c *ui.Context, item ui.Element, label string, current, highlighted bool, pal *theme.Palette) {
	item.Height(style.T(MenuItemH)).Padding(0, style.T(12), 0, style.T(6)).Gap(style.T(5)).Radius(style.T(7)).AlignItems(ui.Center)
	fg := pal.Text
	if highlighted {
		item.Background(pal.Accent)
		fg = ui.Hex("#ffffff")
	}
	item.TextColor(fg).Children(func() {
		mark := ui.Icon(c, checkIcon).Size(12, 12).Shrink(0)
		if !current {
			mark.Opacity(0)
		}
		ui.Text(c, label).FontSize(style.T(13)).SingleLine().Ellipsis("…").MinWidth(0)
	})
}

// SearchMenu is a search menu's state: open, what is typed, and the item
// the arrows or the pointer are on.
type SearchMenu struct {
	Open    bool
	Query   string
	Hi      int
	Hovered string  // the item the pointer came to last
	Reveal  bool    // the highlighted item scrolls into view, once
	At      ui.Rect // the button's bounds as the menu opened
}

// searchPopup chooses value among options as a pop-up button, whose menu
// opens below it with a search field atop, for lists too long to scroll
// through: typing filters them, the arrows move, Return chooses and
// Escape closes. With custom set, a query no option is offers itself, as
// custom labels it: "Use “%s”". choose gets the choice.
func SearchPopup(c *ui.Context, menus *map[string]*SearchMenu, key, value string, options []string, width float32, custom func(string) string, pal *theme.Palette, choose func(string)) {
	if *menus == nil {
		*menus = map[string]*SearchMenu{}
	}
	m := (*menus)[key]
	if m == nil {
		m = &SearchMenu{}
		(*menus)[key] = m
	}
	trig := ui.ButtonBase(c.Key(key)).MaxWidth(style.T(width)).Label(value)
	if trig.Clicked() {
		m.Open = !m.Open
		m.Query, m.Hovered, m.Reveal = "", "", true
		m.Hi = max(slices.Index(options, value), 0)
		m.At = trig.Bounds()
	}
	// The window resizing closes the menu, which would follow the button
	// off where it opened.
	if b := trig.Bounds(); m.Open && (abs(b.X-m.At.X) > 0.5 || abs(b.Y-m.At.Y) > 0.5) {
		m.Open = false
	}
	if m.Open {
		// As a menu of macOS's, the menu holds the window while it is
		// open: a backdrop under it takes the wheel, so the page does not
		// scroll, and a press, which closes the menu and goes no further.
		ui.Overlay(c, func() {
			back := ui.ButtonBase(c.Key(key + "-back")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Label(locales.CloseTheMenu())
			if back.Clicked() {
				m.Open = false
			}
		})
	}
	PopupFace(c, trig, value, m.Open, pal)
	// The list takes what the window has below the button, or above it,
	// where the menu goes when there is more room there, less the search
	// field and the menu's padding.
	const edge, gap, inset = 8, 4, 3 // the window's edge kept; the gap to the button; the field's inset past MenuPad
	b := trig.Bounds()
	_, h := c.Size()
	room := max(h-(b.Y+b.H)-gap-edge, b.Y-gap-edge)
	listH := min(style.T(300), room-(2*style.T(MenuPad)+2*style.T(inset)+style.T(style.ControlH+2)+style.T(MenuPad)))
	ui.PopoverBase(c.Key(key+"-menu"), trig, &m.Open, func(panel ui.Element) {
		MenuPanel(panel, pal).Margin(gap, 0, 0, 0).Width(max(style.T(width), style.T(260)))
		q := strings.ToLower(strings.TrimSpace(m.Query))
		var shown []string
		exact := false
		for _, o := range options {
			if q == "" || strings.Contains(strings.ToLower(o), q) {
				shown = append(shown, o)
			}
			exact = exact || strings.ToLower(o) == q
		}
		labels := slices.Clone(shown)
		if custom != nil && q != "" && !exact {
			shown = append(shown, strings.TrimSpace(m.Query))
			labels = append(labels, custom(strings.TrimSpace(m.Query)))
		}
		m.Hi = min(max(m.Hi, 0), max(len(shown)-1, 0))
		pick := func(i int) {
			if i >= 0 && i < len(shown) {
				m.Open = false
				if shown[i] != value {
					choose(shown[i])
				}
			}
		}
		var in ui.Element
		// Inset past the items, so that its focus glow keeps clear of
		// the menu's edge.
		frame := ui.Row(c.Key("search")).Margin(style.T(inset), style.T(inset), style.T(MenuPad)+style.T(inset), style.T(inset)).Cursor(ui.CursorText)
		frame.Children(func() {
			ui.Icon(c, glyph.Of("f7-search")).Size(12, 12).TextColor(pal.TextFaint).Shrink(0)
			in = ui.TextInputBase(c.Key("q"), &m.Query).AutoFocus().Grow(1).MinWidth(0).AlignSelf(ui.Stretch).FontSize(style.T(13)).
				Placeholder(locales.CommonSearch()).Label(locales.CommonSearch())
		})
		Field(c, frame, in.Focused(), pal)
		in.OnChange(func() { m.Hi, m.Reveal = 0, true })
		in.OnShortcut(0, ui.KeyDown, func() { m.Hi, m.Reveal = min(m.Hi+1, len(shown)-1), true })
		in.OnShortcut(0, ui.KeyUp, func() { m.Hi, m.Reveal = max(m.Hi-1, 0), true })
		in.OnSubmit(func() { pick(m.Hi) })
		if len(shown) == 0 {
			ui.Text(c, locales.CommonNoResults()).FontSize(style.T(13)).TextColor(pal.TextFaint).Padding(6, 12)
			return
		}
		reveal := m.Reveal
		m.Reveal = false
		// The pointer coming to an item moves the highlight once the items
		// are built, and the menu builds again: moved as a row learns it,
		// the rows built before it would keep the old one lit too.
		moved := -1
		ui.Scroll(c.Key("items")).MaxHeight(max(listH, style.T(MenuItemH))).Children(func() {
			for i, o := range shown {
				row := ui.Row(c.Key(o)).Label(labels[i])
				if row.Hovered() && m.Hovered != o {
					moved = i
				}
				if row.Clicked() {
					pick(i)
				}
				MenuRow(c, row, labels[i], o == value, i == m.Hi, pal)
				if reveal && i == m.Hi {
					row.ScrollIntoView()
				}
			}
		})
		if moved >= 0 {
			m.Hovered, m.Hi = shown[moved], moved
			c.After(0)
		}
	})
}

// field styles a text field's frame, around its input.
func Field(c *ui.Context, frame ui.Element, focused bool, pal *theme.Palette) ui.Element {
	frame.Height(style.T(style.ControlH+2)).Padding(0, style.T(8)).Gap(style.T(6)).Radius(style.T(7)).AlignItems(ui.Center)
	stroke := ui.RGBA(0, 0, 0, 0.13)
	bg := ui.Hex("#ffffff")
	if pal.Dark {
		stroke, bg = ui.RGBA(255, 255, 255, 0.13), ui.RGBA(255, 255, 255, 0.06)
	}
	frame.Background(bg).InsetShadow(0, 0, 0, 1, stroke)
	glow := frame.Animate("glow", style.B2F(focused), 120*time.Millisecond)
	if glow > 0 {
		frame.Shadow(0, 0, 0, 3.5*glow, pal.Accent.Alpha(0.32*glow)).InsetShadow(0, 0, 0, 1, pal.Accent.Alpha(0.75*glow))
	}
	return frame
}

// textField edits *value in a field, returning its input, for
// Submitted, OnSubmit and Focused.
func TextField(c *ui.Context, key string, value *string, placeholder string, width float32, pal *theme.Palette) ui.Element {
	var in ui.Element
	frame := ui.Row(c.Key(key)).Cursor(ui.CursorText)
	if width > 0 {
		frame.Width(style.T(width))
	} else {
		frame.Grow(1)
	}
	frame.Children(func() {
		// The input fills the field, its padding its own, so that a click
		// anywhere in the field lands in it.
		in = ui.TextInputBase(c.Key("in"), value).Grow(1).MinWidth(0).AlignSelf(ui.Stretch).Padding(0, 8).FontSize(style.T(13)).Placeholder(placeholder).Label(placeholder)
	})
	Field(c, frame, in.Focused(), pal).Padding(0)
	return in
}

// Secret is a password field's state between frames: whether it shows what it
// holds, and the input that takes the focus back as the eye changes that.
type Secret struct {
	Shown   bool
	refocus bool
	input   ui.Handle
}

// PasswordField edits *value in a field, as TextField does, that shows what
// it holds as dots, with an eye at its end: while the field has the focus, the
// eye shows it, and hides it again.
func PasswordField(c *ui.Context, key string, s *Secret, value *string, placeholder string, width float32, pal *theme.Palette) ui.Element {
	return secretInput(c, key, s, value, placeholder, width, true, pal)
}

// SecretInput edits *value as PasswordField does, without the field's frame:
// the rows of a page that show their fields bare, as the Sync page does,
// keep their shape.
func SecretInput(c *ui.Context, key string, s *Secret, value *string, placeholder string, pal *theme.Palette) ui.Element {
	return secretInput(c, key, s, value, placeholder, 0, false, pal)
}

func secretInput(c *ui.Context, key string, s *Secret, value *string, placeholder string, width float32, framed bool, pal *theme.Palette) ui.Element {
	// The eye's ask, taken before the input is built: it is the frame after
	// the click that has the input the eye chose.
	refocus := s.refocus
	s.refocus = false
	var in ui.Element
	overEye := false
	frame := ui.Row(c.Key(key)).Cursor(ui.CursorText)
	switch {
	case !framed:
	case width > 0:
		frame.Width(style.T(width))
	default:
		frame.Grow(1)
	}
	frame.Children(func() {
		// An editor that hides its text keeps hiding it, so the two ways to
		// see the value are two inputs, a node each, over the one string.
		k := "shown"
		if !s.Shown {
			k = "masked"
		}
		in = ui.TextInputBase(c.Key(k), value).Bind(&s.input).Grow(1).MinWidth(0).AlignSelf(ui.Stretch).
			FontSize(13).Placeholder(placeholder).Label(placeholder)
		if framed {
			in.Padding(0, 8)
		}
		if !s.Shown {
			in.Password()
		}
		tip, icon := locales.CommonShowPassword(), glyph.Eye
		if s.Shown {
			tip, icon = locales.CommonHidePassword(), glyph.EyeOff
		}
		eye := ui.ButtonBase(c.Key("eye")).Size(20, 18).Radius(5).Center().Shrink(0).Margin(0, 4, 0, 0).
			Label(tip).Tooltip(tip).TextColor(pal.TextFaint)
		overEye = eye.Hovered()
		if overEye {
			eye.Background(pal.RowHover).TextColor(pal.TextMuted)
		}
		eye.Children(func() {
			ui.Icon(c, icon).Size(13, 13)
		})
		if eye.Clicked() {
			s.Shown = !s.Shown
			s.refocus = true
		}
	})
	if framed {
		Field(c, frame, in.Focused(), pal).Padding(0)
	}
	if refocus {
		// The eye changed what the field shows: the focus goes back to it,
		// which is no blur of the user's.
		s.input.Focus(c)
		return in
	}
	// A reveal lasts while the field has the focus: leaving the field, or the
	// page it is on, hides what it holds again. The eye is part of the field,
	// so the press that moves the focus to it hides nothing.
	if !in.Focused() && !s.refocus && !overEye {
		s.Shown = false
	}
	return in
}

// slider sets *value between lo and hi, as macOS's slider: a thin track,
// the accent's up to a white knob, which the pointer and the arrows move.
// Held, the knob grows into a lens of glass that the track shows through,
// as AppKit's does, and as MyGo's own slider draws it. The knob's half
// width pads the track, so that the value spans the knob's travel.
func Slider(c *ui.Context, key string, value *float64, lo, hi float64, width float32, pal *theme.Palette) ui.Element {
	const knobW, knobH, trackH = 20, 16, 4
	s := ui.SliderBase(c.Key(key), value, lo, hi).Width(width).Height(style.T(style.ControlH)).Padding(0, style.T(knobW)/2).FocusRing(false)
	track := pal.Text.Alpha(0.14)
	if pal.Dark {
		track = ui.RGBA(255, 255, 255, 0.18)
	}
	f := float32(0)
	if hi > lo {
		f = float32((*value - lo) / (hi - lo))
	}
	f = min(max(f, 0), 1)
	held := s.Animate("held", style.B2F(s.Pressed()), 150*time.Millisecond)
	accent, dark, focus := pal.Accent, pal.Dark, s.FocusVisible()
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		x0, x1 := r.X+knobW/2, r.X+r.W-knobW/2
		cy := r.Y + r.H/2
		x := x0 + (x1-x0)*f
		g := 1 + 0.35*held
		knob := ui.Rect{X: x - knobW*g/2, Y: cy - knobH*g/2, W: knobW * g, H: knobH * g}
		rad := knob.H / 2
		if held > 0 {
			// The lens lightens what is behind it, under the track.
			p.Fill(knob, ui.RGBA(255, 255, 255, 0.1*held), rad)
		}
		p.Fill(ui.Rect{X: x0 - trackH/2, Y: cy - trackH/2, W: x1 - x0 + trackH, H: trackH}, track, trackH/2)
		p.Fill(ui.Rect{X: x0 - trackH/2, Y: cy - trackH/2, W: x - x0 + trackH, H: trackH}, accent, trackH/2)
		face, rim, drop := ui.Hex("#ffffff"), ui.RGBA(0, 0, 0, 0.22), ui.RGBA(0, 0, 0, 0.14)
		if dark {
			face, rim, drop = ui.Hex("#e0e1e1"), ui.RGBA(0, 0, 0, 0.7), ui.RGBA(0, 0, 0, 0.3)
		}
		if held > 0 {
			p.Shadow(knob, rad, 0, 8, 14, -3, drop.Alpha(held))
		}
		if held < 1 {
			// A tight shadow edges the knob, a soft one lifts it.
			p.Shadow(knob, rad, 0, 0.5, 1, 0, ui.RGBA(0, 0, 0, 0.08*(1-held)))
			p.Shadow(knob, rad, 0, 1.5, 7, 0, ui.RGBA(0, 0, 0, 0.1*(1-held)))
			p.Fill(knob, face.Alpha(1-held), rad)
		}
		if held > 0 {
			// The lens's rim, lit on the inside.
			p.Stroke(knob, rim.Alpha(held), rad, 1)
			p.Stroke(ui.Rect{X: knob.X + 1, Y: knob.Y + 1, W: knob.W - 2, H: knob.H - 2}, ui.RGBA(255, 255, 255, 0.25*held), rad-1, 1)
		}
		if focus {
			p.FocusRing(knob, [4]float32{rad, rad, rad, rad})
		}
	})
	return s
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
