package window

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"hyla/internal/app/filepane"
	"hyla/internal/proto"
	"hyla/internal/ui/files"
	"hyla/internal/ui/mdeditor"
	"hyla/internal/ui/theme"

	"hyla/locales"
)

// A file pane shows a file of its host in MyGo's editor, colored by its
// language, as a terminal shows a program's cells: the daemon keeps the
// path, and the app reads the file through fs.read as the Files view does.
// Markdown files open in the dedicated Markdown editor with live preview
// and formatting tools. The user edits it, and Save, in the pane's header,
// or Command-S and Control-S, writes it back through fs.write.

// filePaneFor returns a pane's file state, made as the pane first shows.
func (a *App) filePaneFor(p *proto.Pane) *filepane.State {
	return a.Files.Of(p.ID, a.HostOf(p.ID), p.File)
}

// mdPaneFor returns the Markdown editor state attached to a Markdown file pane.
func (a *App) mdPaneFor(p *proto.Pane, f *filepane.State) *mdeditor.State {
	if a.mdPanes == nil {
		a.mdPanes = map[string]*mdeditor.State{}
	}
	md := a.mdPanes[p.ID]
	if md == nil || md.Path != f.Path {
		if md != nil {
			md.Close()
		}
		md = mdeditor.Attach(f.Path, f.St)
		a.mdPanes[p.ID] = md
	}
	md.SyncSource(f.St, f.Modified())
	return md
}

// FilePane shows the file of a file pane, and reads it as it first shows
// or changes on disk.
func (a *App) FilePane(c *ui.Context, pal *theme.Palette, s *proto.Session, p *proto.Pane) {
	f := a.filePaneFor(p)
	filepane.Read(f, a.HostOf(p.ID).Client, a.Update, files.RemoteError)
	ui.Box(c.Key("body")).Grow(1).MinHeight(0).Children(func() {
		switch {
		case f.Err != "":
			a.PaneMessage(c, pal, locales.FilesCantRead(), f.Err, "", nil)
		case f.Binary:
			a.PaneMessage(c, pal, locales.FilesBinary(), f.Path, "", nil)
		case f.Large:
			a.PaneMessage(c, pal, locales.FilesLarge(), f.Path, "", nil)
		// A read whose answer never came leaves a text the user typed in
		// its place, with Busy, yet shows, as one in its editor's.
		case f.Busy && f.St == nil || f.St == nil && f.BM == nil:
			ui.Column(c).Fill().Center().Children(func() { ui.Spinner(c) })
		case f.BM != nil:
			ui.Column(c.Key("image")).Fill().Padding(8).Center().Children(func() {
				ui.Image(c, f.BM).Shrink(1)
			})
		case mdeditor.IsMarkdown(f.Path):
			st := f.St
			st.SoftWrap = true
			st.LineNumbers = editor.LineNumbersOn
			md := a.mdPaneFor(p, f)
			mdeditor.View(c, md, mdeditor.Options{
				Key:        "file-" + p.ID,
				Window:     a.Win,
				Remote:     a.HostOf(p.ID).Remote(),
				Palette:    pal,
				CodeTheme:  a.codeTheme(c, pal),
				FontFamily: a.termFamily(),
				FontSize:   a.settingsIn.FontSize,
				AutoFocus:  true,
				Modified:   f.Modified,
				OnFocus: func() {
					if a.focusOf(s) != p.ID {
						a.setFocus(s, p.ID)
					}
				},
				OnSave: func(string) {
					a.saveFilePane(f)
				},
			})
		default:
			st := f.St
			st.SoftWrap = true
			st.LineNumbers = editor.LineNumbersOn
			st.Font = ui.Font{Family: a.termFamily(), Size: max(a.settingsIn.FontSize-1, 10)}
			st.Theme = a.codeTheme(c, pal)
			ed := editor.View(c.Key("file-"+p.ID), st).Fill()
			// The editor takes the focus the frame it opens, as the Files
			// viewer's does, so that typing goes to it: then it leaves the
			// focus only when the user does, as a click in its pane's
			// header returns it.
			ed.AutoFocus()
			// Command-S and Control-S save, as the Save button does.
			if ed.Shortcut(ui.Cmd, ui.KeyS) || ed.Shortcut(ui.Ctrl, ui.KeyS) {
				a.saveFilePane(f)
			}
			if ed.FocusWithin() && a.focusOf(s) != p.ID {
				a.setFocus(s, p.ID)
			}
		}
	})
}

// FileModified tells that a file pane holds text the user did not save.
func (a *App) FileModified(p *proto.Pane) bool { return a.filePaneFor(p).Modified() }

// FileSave saves the file of a file pane, as its Save button asks.
func (a *App) FileSave(p *proto.Pane) { a.saveFilePane(a.filePaneFor(p)) }

// saveFilePane writes the text of a file pane's file to the host of its
// state, and says what a refused save came to.
func (a *App) saveFilePane(f *filepane.State) {
	filepane.Save(f, f.Host.Client, a.Update, func(err error) string {
		msg := locales.FilePaneSaveFailed(filepath.Base(f.Path), files.RemoteError(err))
		a.Toast(msg)
		return msg
	})
}
