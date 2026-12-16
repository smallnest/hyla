// Package hostlink holds what the app makes of the machines it reaches:
// the state it shows, merged from their hylads', and how the app stands
// with each of them.
package hostlink

import (
	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// App is what the machines' state asks of the app.
type App interface {
	// ConfirmRestart asks to restart a machine's hylad.
	ConfirmRestart(h *host.Host)
	// DaemonVersion is hylad's version, as this app knows it.
	DaemonVersion() string
}

// State says how the app stands with this machine's hylad: a dot while it
// connects or failed to, a chip when it wants restarting.
func State(a App, c *ui.Context, pal *theme.Palette, h *host.Host) {
	if h.Remote() {
		// Another machine's hylad is not this app's to restart: it says
		// where it stands, and the user connects or disconnects it.
		switch h.Conn {
		case host.StateReady:
			dot(c, pal, pal.Online, locales.HostStatusConnected())
		case host.StateConnecting:
			dot(c, pal, pal.Attention, locales.StatusConnecting())
		case host.StateFailed:
			label := h.Err
			if label == "" {
				label = locales.HostCantConnect(h.Name)
			}
			dot(c, pal, pal.Danger, label)
		case host.StateVersion:
			dot(c, pal, pal.Attention, locales.HostStatusVersion())
		case host.StateDisconnected:
			dot(c, pal, pal.TextFaint, locales.StatusDisconnected())
		}
		return
	}
	switch {
	case h.Conn == host.StateConnecting && h.Loaded:
		dot(c, pal, pal.Attention, locales.HostReconnecting())
	case h.Conn == host.StateConnecting:
		dot(c, pal, pal.TextFaint, locales.StatusConnecting())
	case h.Conn == host.StateFailed:
		dot(c, pal, pal.Danger, locales.HostCantConnect(h.Name))
	case h.Conn == host.StateVersion || h.Stale():
		b := ui.ButtonBase(c.Key("restart")).Height(22).Padding(0, 7).Gap(5).Radius(11).AlignItems(ui.Center).
			Label(locales.CommonRestart()).Tooltip(locales.HostStaleTip(h.Name, h.DaemonApp, a.DaemonVersion()))
		if b.Hovered() {
			b.Background(pal.RowHover)
		}
		b.Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(pal.Attention)
			ui.Text(c, locales.CommonRestart()).FontSize(style.T(12)).FontWeight(500).TextColor(pal.Attention).SingleLine()
		})
		if b.Clicked() {
			a.ConfirmRestart(h)
		}
	}
}

// dot says how the app stands with this machine's hylad: a dot, and its
// words as the tooltip.
func dot(c *ui.Context, pal *theme.Palette, col ui.Color, label string) {
	ui.Box(c).Size(7, 7).Radius(3.5).Background(col).Shrink(0).Margin(0, 4, 0, 0).Label(label).Tooltip(label)
}
