package window

import (
	"sync"

	"github.com/egoist/mygo/ui"

	"hyla/internal/settings"
	"hyla/internal/ui/theme"
)

// applied is the settings the window shows: the last Apply's.
var applied struct {
	sync.RWMutex
	s settings.Settings
}

// appliedSettings is the settings the window shows, for what it builds.
func appliedSettings() settings.Settings {
	applied.RLock()
	defer applied.RUnlock()
	return applied.s
}

// borderless returns the theme with hyla's look: its accent, and no lines
// around controls, which stand out by their fill: white fields and
// buttons on soft panels.
func borderless(c *ui.Context, pal *theme.Palette) *ui.Theme {
	t := *c.Theme()
	// Text is the setting's: the interface's font, and the size the
	// Appearance page sets, which the terminals' size is not.
	s := appliedSettings()
	if size := s.AppFontSize; size >= settings.MinAppFontSize && size <= settings.MaxAppFontSize {
		t.FontSize = size
	}
	if appFont := s.AppFontFamilies(); appFont != "" {
		t.Font = appFont
	}
	t.Accent = pal.Accent
	t.Selection = pal.Accent.Alpha(0.25)
	t.Border = ui.Transparent
	t.Surface = pal.Control
	t.SurfaceHover = pal.ControlHover
	t.SurfacePressed = pal.ControlHover.Mix(pal.Text, 0.06)
	return &t
}

// appTextScale is how much larger the interface's text is than the sizes
// its views draw it at, which style.T scales by: the Appearance page's
// size over the one the interface is designed at, 1 for a size out of
// range.
func appTextScale(s settings.Settings) float32 {
	if s.AppFontSize < settings.MinAppFontSize || s.AppFontSize > settings.MaxAppFontSize {
		return 1
	}
	return s.AppFontSize / settings.DefaultAppFontSize
}
