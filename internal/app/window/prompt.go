package window

import (
	"context"
	"path"

	"hyla/internal/app/prompt"
	"hyla/internal/proto"
	"hyla/internal/suggest"

	"hyla/locales"
)

// PromptBox is the prompt box's state, and what it acts through, which the
// panes draw under a pane's terminal while its shell waits at a prompt.
func (a *App) PromptBox() (*prompt.State, prompt.Host) { return &a.PromptBoxes, promptHost{a} }

// promptHost is the app as the prompt box asks it: the main thread, the
// pane's terminal, its directory, the listing of a directory, and the
// model.
type promptHost struct{ a *App }

func (h promptHost) Main(fn func())                  { h.a.main(fn) }
func (h promptHost) Toast(msg string)                { h.a.toast(msg) }
func (h promptHost) Keys(pane string, b []byte) bool { return h.a.promptKeys(pane, b) }
func (h promptHost) List(pane, dir string, gen int)  { h.a.promptList(pane, dir, gen) }
func (h promptHost) Ask(pane, draft string, gen int) {
	h.a.promptAsk(pane, draft, gen)
}

// Hold keeps the user's keys out of the pane's terminal, or lets them go,
// while the box takes them.
func (h promptHost) Hold(pane string, on bool) { h.a.Terms.Hold(pane, on) }

// promptKeys writes to a pane's terminal, as the user's own keys do: the
// box writes what Enter runs, and the keys it gives back to the shell. It
// reports whether a terminal was there to take them.
func (a *App) promptKeys(pane string, b []byte) bool {
	e := a.Terms.Entries.Get(pane)
	if e == nil || e.Stream == nil {
		a.toast(locales.PromptNotConnected())
		return false
	}
	payload := append([]byte(nil), b...)
	stream := e.Stream
	go func() { _, _ = stream.Write(payload) }()
	return true
}

// promptDir is the directory the pane's program runs in, "" when the pane
// is gone.
func (a *App) promptDir(pane string) string {
	if p := a.promptPane(pane); p != nil {
		return p.WorkDir()
	}
	return ""
}

// promptScreen is the text of the pane's screen, as the box sends it when
// the settings say to, capped to the last of it.
func (a *App) promptScreen(pane string) string {
	t := a.TermFor(pane)
	if t == nil {
		return ""
	}
	r := []rune(t.Text())
	if len(r) > screenRunes {
		r = r[len(r)-screenRunes:]
	}
	return string(r)
}

// screenRunes is how much of a pane's screen the box sends.
const screenRunes = 2000

// promptPane is the pane a box belongs to, nil once the pane is gone.
func (a *App) promptPane(id string) *proto.Pane {
	for i := range a.St.Sessions {
		if p := a.St.Sessions[i].PaneByID(id); p != nil {
			return p
		}
	}
	return nil
}

// promptList lists a directory of the pane's machine for the box: dir is
// the path as the draft has it, relative to the pane's own directory.
func (a *App) promptList(pane, dir string, gen int) {
	h := a.HostOf(pane)
	if h == nil || h.Client == nil {
		return
	}
	where := a.promptDir(pane)
	abs := dir
	if abs == "" {
		abs = where
	} else if !path.IsAbs(abs) {
		abs = path.Join(where, abs)
	} else {
		abs = path.Clean(abs)
	}
	if abs == "" {
		return
	}
	cl := h.Client
	go func() {
		var l proto.FSList
		err := cl.Call("fs.list", proto.FSListParams{Dir: abs, Hidden: false}, &l)
		entries := make([]prompt.Entry, 0, len(l.Entries))
		for _, e := range l.Entries {
			entries = append(entries, prompt.Entry{Name: e.Name, Dir: e.Dir})
		}
		text := ""
		if err != nil {
			text = err.Error()
		}
		a.main(func() {
			a.PromptBoxes.Listed(pane, gen, entries, text)
			a.changed(promptChanged)
		})
	}()
}

// promptAsk asks the model how the draft may go on, off the main thread,
// with what the settings say to send.
func (a *App) promptAsk(pane, draft string, gen int) {
	s := a.settingsIn
	cfg := suggest.Config{
		URL:   s.PromptSuggestURL,
		Key:   s.PromptSuggestKey,
		Model: s.PromptSuggestModel,
		Dir:   a.promptDir(pane),
	}
	if s.PromptSuggestOutput {
		cfg.Output = a.promptScreen(pane)
	}
	go func() {
		text, err := suggest.Ask(context.Background(), cfg, draft)
		why := ""
		if err != nil {
			why = err.Error()
		}
		a.main(func() {
			a.PromptBoxes.Asked(pane, gen, draft, text, why)
			a.changed(promptChanged)
		})
	}()
}

// togglePromptBox turns the prompt box on where the settings do not ask for
// it, and otherwise puts the box of the pane the user is in away, or
// brings it back.
func (a *App) togglePromptBox() {
	s := a.session(a.Selected)
	if s == nil {
		return
	}
	p := s.PaneByID(a.focusOf(s))
	if p == nil {
		return
	}
	if !a.settingsIn.PromptBox {
		next := a.settingsIn
		next.PromptBox = true
		b := a.PromptBoxes.Box(p.ID)
		b.Dismissed, b.WantFocus = false, true
		a.applySettings(next)
		a.changed(promptChanged)
		return
	}
	a.PromptBoxes.Toggle(p.ID)
	a.changed(promptChanged)
}

// dropPromptBoxes forgets the boxes of the panes that are gone.
func (a *App) dropPromptBoxes() {
	for id := range a.PromptBoxes.Boxes {
		if a.promptPane(id) == nil {
			a.PromptBoxes.Drop(id)
			// A pane that is gone holds nothing: its keys go with it.
			a.Terms.Hold(id, false)
		}
	}
}
