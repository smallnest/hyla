package window

import (
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/ui/picker"
	"hyla/internal/ui/theme"
)

// The app, as the picker lists and opens what it offers.
var _ picker.App = (*App)(nil)

func (a *App) OpenProjectAt(h *host.Host, dir string) { a.openProjectAt(h, dir) }

func (a *App) PickerView(c *ui.Context, pal *theme.Palette) { picker.View(c, &a.Picker, a, pal) }
