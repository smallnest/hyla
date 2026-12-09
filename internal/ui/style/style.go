package style

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/ui/theme"
)

// ControlH is the height of macOS's regular controls.
const ControlH = 24

// textScale is how much larger the interface's text is than the sizes the
// views draw it at, in math.Float32bits: 0, before SetTextScale, is 1.
var textScale atomic.Uint32

// SetTextScale sets how much larger the interface's text is than the
// sizes the views draw it at: Settings › Appearance's font size over the
// size the interface is designed at. It applies to what draws next, so
// that a change reaches both windows without their rebuilding.
func SetTextScale(f float32) {
	if !(f > 0) || math.IsInf(float64(f), 0) {
		f = 1
	}
	textScale.Store(math.Float32bits(f))
}

// TextScale is how much larger the interface's text is than the sizes the
// views draw it at: 1 as designed.
func TextScale() float32 {
	if b := textScale.Load(); b != 0 {
		return math.Float32frombits(b)
	}
	return 1
}

// T scales a text size, as FontSize takes it, by TextScale, and a room
// that holds text, as a row's height does: the interface grows with the
// size the user chose, and keeps its proportions.
func T(size float32) float32 {
	if s := TextScale(); s != 1 {
		return size * s
	}
	return size
}

// B2F is a bool as the float a frame animates by.
func B2F(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// Surfaces stand out by their color and an edge, crisp, on whole pixels.
// In the light, the edge is a small soft shadow and no line; in the dark,
// where shadows hardly show, a hairline a little lighter than the
// surface, over a dark shadow, as a lit edge. These are hyla's levels.

// raised lifts a surface off what is under it a little: the card, the
// selected row, buttons.
func Raised(e ui.Element, pal *theme.Palette) ui.Element {
	if pal.Dark {
		return DarkShadow(LitEdge(e, pal))
	}
	return e.Shadow(0, 1, 2, 0, pal.CardShadow).Shadow(0, 1, 6, 0, pal.CardShadow2)
}

// chosen lifts the chosen row of a list, giving it a subtle embossed
// inner highlight and soft drop shadow in light mode, and a lit raised
// bevel in dark mode.
func Chosen(e ui.Element, pal *theme.Palette) ui.Element {
	if pal.Dark {
		return Raised(e, pal).
			InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.08)).
			Shadow(0, 4, 10, -2, ui.RGBA(0, 0, 0, 0.35))
	}
	return e.
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.92)).
		InsetShadow(0, -0.5, 0, 0, ui.RGBA(0, 0, 0, 0.04)).
		Shadow(0, 0, 0, 0.5, ui.RGBA(0, 0, 0, 0.075)).
		Shadow(0, 1, 2, 0, pal.RowShadow).
		Shadow(0, 3, 8, -1, pal.RowShadow.Alpha(0.11))
}

// menu lifts a menu as macOS 27 does, measured from its own: a fill a
// shade off white, lighter at the top; a dark hairline, a pixel of about
// 30% black, with a pixel of white inside it top and bottom; and a soft
// shadow, a little
// below, darkening what is under the menu's edge by about 9% at its sides
// and 16% under it, gone some 9 DIPs out.
func Menu(e ui.Element, pal *theme.Palette) ui.Element {
	if pal.Dark {
		return e.Background(pal.Popover).InsetShadow(0, 0, 0, 1, ui.RGBA(255, 255, 255, 0.12)).
			Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.25)).Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, 0.4))
	}
	return e.LinearGradient(ui.LinearGradient{Angle: 180, From: ui.Hex("#fbfbfb"), To: ui.Hex("#f4f4f5")}).
		InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.9)).InsetShadow(0, -1, 0, 0, ui.RGBA(255, 255, 255, 0.9)).
		InsetShadow(0, 0, 0, 0.5, ui.RGBA(0, 0, 0, 0.3)).
		Shadow(0, 5, 10, 0, ui.RGBA(0, 0, 0, 0.22))
}

// floating lifts a surface above the window: the palette, dialogs.
func Floating(e ui.Element, pal *theme.Palette) ui.Element {
	if pal.Dark {
		return DarkShadow(LitEdge(e, pal)).Shadow(0, 16, 40, 0, pal.FloatShadow)
	}
	return e.Shadow(0, 1, 3, 0, pal.CardShadow).Shadow(0, 16, 40, 0, pal.FloatShadow)
}

// litEdge draws a dark surface's edge as Rex's docs draw their code
// blocks: a 1px border in the text's color, 18% at the top fading
// evenly to 6% at the bottom, as if lit from above.
func LitEdge(e ui.Element, pal *theme.Palette) ui.Element {
	return e.Border(1, pal.Text.Alpha(0.12)).BorderLinearGradient(ui.LinearGradient{
		Angle: 180, From: pal.Text.Alpha(0.18), To: pal.Text.Alpha(0.06),
	})
}

// darkShadow is Rex's surface shadow in the dark: three tight layers.
func DarkShadow(e ui.Element) ui.Element {
	return e.Shadow(0, 1, 1, 0, ui.RGBA(0, 0, 0, 0.2)).Shadow(0, 2, 2, -1, ui.RGBA(0, 0, 0, 0.2)).Shadow(0, 4, 6, -3, ui.RGBA(0, 0, 0, 0.24))
}

// face styles a control's face: see palette.control.
func Face(e ui.Element, pal *theme.Palette, bg ui.Color) ui.Element {
	e.Background(bg)
	if pal.ControlShadow {
		return e.Shadow(0, 0.5, 1.5, 0, ui.RGBA(0, 0, 0, 0.13)).Shadow(0, 0, 0, 0.5, ui.RGBA(0, 0, 0, 0.05))
	}
	return DarkShadow(LitEdge(e, pal))
}

// button is hyla's button: a raised surface, or the accent's for the
// primary one, with a label and, optionally, its keys.
func Button(c *ui.Context, key, label, keys string, primary bool, pal *theme.Palette) bool {
	return SizedButton(c, key, label, keys, primary, 30, 8, pal)
}

// ButtonDisabled renders a Button that may be disabled: non-interactive, muted,
// and returning false when disabled is true.
func ButtonDisabled(c *ui.Context, key, label, keys string, primary, disabled bool, pal *theme.Palette) bool {
	return sizedButton(c, key, label, keys, primary, 30, 8, pal, false, disabled)
}

// quietButton is a button under others, as a link: its label in the muted
// text, in the accent under the pointer, its detail as the tooltip.
func QuietButton(c *ui.Context, key, label, tip string, pal *theme.Palette) bool {
	b := ui.ButtonBase(c.Key(key)).Padding(4, 8).Radius(6).AlignItems(ui.Center)
	b.TextColor(pal.TextMuted).Label(label).Tooltip(tip)
	if b.Hovered() {
		b.TextColor(pal.Accent)
	}
	b.Children(func() { ui.Text(c, label).FontSize(T(12.5)).FontWeight(500) })
	return b.Clicked()
}

// defaultButton is button, focused when its dialog first appears, so that
// Return presses it.
func DefaultButton(c *ui.Context, key, label, keys string, primary bool, pal *theme.Palette) bool {
	return SizedButtonAt(c, key, label, keys, primary, 30, 8, pal, true)
}

// fieldButton is a button beside a text field, of the field's height and
// corners, as a form's Add.
func FieldButton(c *ui.Context, key, label string, primary bool, pal *theme.Palette) bool {
	return SizedButton(c, key, label, "", primary, ControlH+2, 7, pal)
}

func SizedButton(c *ui.Context, key, label, keys string, primary bool, height, radius float32, pal *theme.Palette) bool {
	return SizedButtonAt(c, key, label, keys, primary, height, radius, pal, false)
}

func SizedButtonAt(c *ui.Context, key, label, keys string, primary bool, height, radius float32, pal *theme.Palette, focus bool) bool {
	return sizedButton(c, key, label, keys, primary, height, radius, pal, focus, false)
}

func sizedButton(c *ui.Context, key, label, keys string, primary bool, height, radius float32, pal *theme.Palette, focus, disabled bool) bool {
	b := ui.ButtonBase(c.Key(key)).Height(T(height)).Padding(0, T(14)).Gap(T(8)).Radius(radius).AlignItems(ui.Center).Label(label).Disabled(disabled)
	if focus && !disabled {
		b.AutoFocus()
	}
	bg, fg := pal.Control, pal.Text
	if primary {
		bg, fg = pal.Accent, ui.Hex("#ffffff")
	}
	if disabled {
		bg, fg = pal.Control, pal.TextFaint
		b.Opacity(0.5)
	} else {
		switch {
		case b.Pressed():
			bg = bg.Mix(ui.Hex("#000000"), 0.08)
		case b.Hovered() && primary:
			bg = bg.Mix(ui.Hex("#ffffff"), 0.08)
		case b.Hovered():
			bg = pal.ControlHover
		}
	}
	Face(b, pal, b.AnimateColor("bg", bg, ui.Animation{Duration: 90e6})).TextColor(fg)
	b.Children(func() {
		ui.Text(c, label).FontSize(T(13)).FontWeight(500).SingleLine()
		if keys != "" {
			ui.Text(c, keys).FontSize(T(12)).TextColor(fg.Alpha(0.55)).SingleLine()
		}
	})
	return !disabled && b.Clicked()
}

// toggle is hyla's switch: a track that shows on and off alike, the
// accent's when on, with a knob that springs across. It returns the
// switch, for OnChange.
func Toggle(c *ui.Context, on *bool, pal *theme.Palette) ui.Element {
	sw := ui.SwitchBase(c, on).Size(T(38), T(22)).Radius(T(11)).Padding(T(2)).Shrink(0)
	track := pal.Text.Alpha(0.14)
	if pal.Dark {
		track = ui.RGBA(255, 255, 255, 0.2)
	}
	if *on {
		track = pal.Accent
	}
	sw.Background(sw.AnimateColor("track", track, ui.Animation{Duration: 150 * time.Millisecond}))
	x := sw.AnimateTo("knob", B2F(*on)*T(16), ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.15}})
	sw.Children(func() {
		ui.Box(c).Size(T(18), T(18)).Radius(T(9)).Background(ui.Hex("#ffffff")).Translate(x, 0).
			Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.22)).Shadow(0, 0, 0, 0.5, ui.RGBA(0, 0, 0, 0.06))
	})
	return sw
}
