package window

import (
	"hyla/internal/app/host"
	"path/filepath"
	"strings"

	"hyla/internal/proto"

	"hyla/locales"
)

// maxDropFiles and maxDropLevel bound what a drop's listing takes: files
// a folder holds, and how deep it goes.
const (
	maxDropFiles = 2000
	maxDropLevel = 8
)

// PasteDrop pastes the paths of what was dropped into the program of the
// pane, as its shell takes them: they are of this machine, where the
// program runs too.
func (a *App) PasteDrop(id string, dropped []string) {
	h := a.hostOf(id)
	cl := h.Client
	if cl == nil {
		a.toast(locales.HostNotConnected(h.Label()))
		return
	}
	go func() {
		var pd proto.PaneDir
		if err := cl.Call("pane.dir", proto.PaneDirParams{Pane: id}, &pd); err != nil {
			a.main(func() { a.toast(err.Error()) })
			return
		}
		if !h.Windows() && !filepath.IsAbs(pd.Dir) {
			a.main(func() { a.toast(locales.DropDirUnknown()) })
			return
		}
		names := make([]string, len(dropped))
		for i, f := range dropped {
			names[i] = filepath.Base(f)
		}
		if err := cl.Call("paste.text", proto.PasteTextParams{Pane: id, Text: pastedLine(h, pd.Dir, names), Dir: pd.Dir}, nil); err != nil {
			a.main(func() { a.toast(err.Error()) })
		}
	}()
}

func pastedLine(h *host.Host, dir string, names []string) string {
	words := make([]string, len(names))
	for i, n := range names {
		words[i] = host.PastedPath(h, filepath.Join(dir, n))
	}
	return strings.Join(words, " ")
}
