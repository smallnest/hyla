package window

import (
	"time"

	ui "github.com/egoist/mygo/ui"

	"hyla/internal/proto"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/layout"
	"hyla/internal/ui/paints"
	"hyla/internal/ui/panes"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

func (a *App) ChromeForPanel() panes.Chrome {
	return panes.Chrome{SideW: a.ChromeState.SideW, MainPad: a.ChromeState.MainPad, HeaderPad: a.ChromeState.HeaderPad, Lead: layout.Lead(a.Bar)}
}

func (a *App) PaneChat() map[string]bool { return a.PaneChatMap }

func (a *App) PaneBrowser(c *ui.Context, pal *theme.Palette, bar ui.TitleBar, shown float32, s *proto.Session, p *proto.Pane, top, left, right, multi, focused, hovered bool) bool {
	return a.paneBrowser(c, pal, bar, shown, s, p, top, left, right, multi, focused, hovered)
}
func (a *App) Term(pane string) *panes.TermEntry {
	e := a.Terms.Entries[pane]
	if e == nil {
		return nil
	}
	return &panes.TermEntry{Term: e.Term, Err: e.Err, Started: e.Started}
}
func (a *App) FindPane() string                            { return a.Find.Pane }
func (a *App) PaneArt() panes.Art                          { return panes.Art{Path: a.PaneArtimage.Path, BM: a.PaneArtimage.BM} }
func (a *App) WindowCtl(c *ui.Context, pal *theme.Palette) { windowControls(c, pal, a.Win) }

// ZoomControl draws the zoom button of a pane's header: pressed, the pane
// fills the window's panes, and pressed again, they come back.
func (a *App) ZoomControl(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	sid, pid := s.ID, p.ID
	zoom := func() { a.RunLater(func() { panes.ZoomPane(a, a.Session(sid), pid) }) }
	if s.Zoomed == p.ID {
		paints.IconButton(c, "zoom", glyph.Unzoom, a.Tip(locales.PaneShowAll(), "pane.zoom"), pal, zoom)
		return
	}
	paints.IconButton(c, "zoom", glyph.Zoom, a.Tip(locales.ActionZoomPane(), "pane.zoom"), pal, zoom)
}

func (a *App) HoverPane() string { return a.HoverPaneID }

func (a *App) SetHoverPane(id string) { a.HoverPaneID = id }

func (a *App) HoverAt() [2]float32 { return a.HoverAtPoint }

func (a *App) SetHoverAt(at [2]float32) { a.HoverAtPoint = at }

func (a *App) Arrived(pane string) bool { return a.ArrivedPanes[pane] }

func (a *App) TakeArrived(pane string) { delete(a.ArrivedPanes, pane) }

func (a *App) SetArrived(pane string) { a.ArrivedPanes[pane] = true }

func (a *App) LastZone() panes.Zone { return panes.Zone(a.LastDropZone) }

func (a *App) SetLastZone(z panes.Zone) { a.LastDropZone = z }

func (a *App) Preview() panes.Preview { return panes.Preview{Key: a.PreviewPane, Since: a.PreviewAt} }

func (a *App) SetPreview(pane string, since time.Time) {
	a.PreviewPane, a.PreviewAt = pane, since
}

func (a *App) DrawnPreview() { a.PreviewDrawn = true }

func (a *App) LayoutDrag(split string) (bool, float64) {
	d := a.SplitDrag
	if d.split != split {
		return false, 0
	}
	return true, d.ratio
}

func (a *App) LayoutDragKey() string { return a.SplitDrag.split }

func (a *App) SetLayoutDrag(session, split string, ratio float64) {
	d := &a.SplitDrag
	if d.split != split {
		d.session, d.split = session, split
	}
	d.ratio = ratio
}

func (a *App) ClearLayoutDrag() { a.SplitDrag.session, a.SplitDrag.split = "", "" }

// paneBackgroundOf is what a pane's card shows in place of its background.
func (a *App) paneBackgroundOf(pal *theme.Palette, bg ui.Color, p *proto.Pane) ui.Material {
	return panes.PaneBackground(a, pal, bg, p)
}
