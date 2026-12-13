package window

import (
	"context"
	"net"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/app/link"
	"hyla/internal/cli"
	"hyla/internal/proto"
	"hyla/internal/remote"
	"hyla/internal/remotedesktop"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/hostlink"
	"hyla/internal/ui/hosts"
	"hyla/internal/ui/settings/draft"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// The app, as the machines' pages and the sidebar ask it. The names
// Local and SelectSession are the palette's already: PaletteLocal and
// PaletteSelectSession.
var _ hosts.App = (*App)(nil)

// RemoteHosts are the other machines the app reaches.
func (a *App) RemoteHosts() []hosts.Remote { return a.Prefs.RemoteHosts }

func (a *App) SetRemoteHosts(rs []hosts.Remote) { a.Prefs.RemoteHosts = rs }

func (a *App) SetMachines(ms []*host.Host) { a.Machines = ms }

// PaletteLocal and PaletteSelectSession are the palette's names, which
// this file does not take.
func (a *App) PaletteLocal() *host.Host { return a.Local() }

func (a *App) PaletteSelectSession(id string) { a.selectSession(id) }

func (a *App) HostNamed(name string) *host.Host { return a.hostNamed(name) }

func (a *App) SessionsOf(h *host.Host) []proto.Session { return a.sessionsOn(h) }

func (a *App) ProjectsOf(h *host.Host) []proto.Project { return a.projectsOn(h) }

func (a *App) Connect(h *host.Host) { link.ConnectHost(a, h) }

func (a *App) InvalidateHosts() {
	if a.Win != nil {
		a.Win.Invalidate()
	}
	if a.SetWin != nil {
		a.SetWin.Invalidate()
	}
}

func (a *App) MergeState(h *host.Host, st proto.State) {
	a.St.Projects, a.St.Sessions, a.Owner = hostlink.Merge(a, h, st)
}

// StopDaemon stops this machine's hylad.
func (a *App) StopDaemon() error { return cli.StopDaemon() }

func (a *App) HostDraft() *draft.HostDraft { return &a.Ss.Remote }

func (a *App) PairCodeDraft() *draft.TCHostDraft { return &a.Ss.TCHost }

func (a *App) TailcatDraft() *draft.TailcatDraft { return &a.Ss.Tailcat }

func (a *App) P2PDraft() *draft.P2PDraft { return &a.Ss.P2P }

func (a *App) BeaconTowerDraft() *draft.BeaconTowerDraft { return &a.Ss.BeaconTower }

func (a *App) BTHostDraft() *draft.BTHostDraft { return &a.Ss.BTHost }

func (a *App) TCPListen(c *ui.Context, pal *theme.Palette, d *draft.P2PDraft) {
	a.tcpListen(c, pal, d)
}

// syncRemoteHosts follows the machines the app reaches.
func (a *App) syncRemoteHosts() { hosts.Sync(a) }

func (a *App) p2pGroup(c *ui.Context, pal *theme.Palette) { hosts.P2PGroup(a, c, pal) }

func (a *App) RemoteHostHeader(c *ui.Context, pal *theme.Palette, h *host.Host, top float32) {
	hosts.HostHeader(a, c, pal, h, top)
}

// OpenRemoteDesktop starts (or reuses) a local token-authenticated WebSocket
// bridge over BeaconTower to h and opens the HTML5 remote desktop viewer in a
// browser pane.
func (a *App) OpenRemoteDesktop(h *host.Host) {
	if h == nil || !h.BT || h.Code == "" {
		return
	}
	if a.rdBridges == nil {
		a.rdBridges = map[string]*remotedesktop.LocalBridge{}
	}
	b := a.rdBridges[h.Name]
	if b == nil {
		code := h.Code
		var err error
		b, err = remotedesktop.NewLocalBridge(h.Name, func(ctx context.Context) (net.Conn, error) {
			return remote.OpenBeaconTowerDesktop(ctx, code)
		})
		if err != nil {
			a.toast(locales.HostCantConnect(h.Name) + ": " + err.Error())
			return
		}
		a.rdBridges[h.Name] = b
	}
	a.BringToFront()
	a.openBrowser(b.URL())
}

func (a *App) closeRemoteDesktopBridge(name string) {
	if a.rdBridges == nil {
		return
	}
	if b, ok := a.rdBridges[name]; ok {
		delete(a.rdBridges, name)
		go b.Close()
	}
}

// SettingsConfirm asks q in the Settings window, where the machines'
// pages are: the question shows over the page, not behind it.
func (a *App) SettingsConfirm(q *confirm.Ask) { a.Ss.Confirm = q }

// SettingsToast tells msg in the Settings window.
func (a *App) SettingsToast(msg string) { a.Ss.Toast = msg }
