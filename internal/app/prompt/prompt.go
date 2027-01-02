// Package prompt owns the prompt box: the box a pane shows under its
// terminal while its shell waits at a prompt, the files and folders of
// the pane's directory it offers as the user types a path, and the
// model's suggestion of how the command may go on.
package prompt

import (
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/fuzzy"
	"hyla/locales"
)

// Wait is how long the box waits, after the last key, before it asks the
// model how the command may go on.
const Wait = 700 * time.Millisecond

// MinPrefix is how much of a path the box completes: one character, so
// that its opening is the user's own doing.
const MinPrefix = 1

// maxItems is how many things the box offers at once.
const maxItems = 8

// Item is one thing the box offers: a file or folder of the pane's
// directory, or what the model said may come next.
type Item struct {
	// Name is what the list shows, and what the search matched.
	Name string
	// Text is what the draft holds in place of the prefix the item is
	// for: a folder with its slash, a file with a space, or the whole of
	// the model's suggestion.
	Text string
	// Dir is true for a folder, which opens rather than goes.
	Dir bool
	// Suggest is true for the model's suggestion.
	Suggest bool
}

// Entry is one thing a directory holds, as the app listed it.
type Entry struct {
	Name string
	Dir  bool
}

// Box is one pane's prompt box.
type Box struct {
	// Draft is what the user wrote, and Caret where the pipe is, in
	// runes; -1 follows the end of it, as the field reads a write.
	Draft string
	Caret int
	// WantFocus asks the box for the keyboard, once.
	WantFocus bool
	// WantCaret is where the box puts the pipe, in runes, -1 for nowhere:
	// what it wrote is what the caret follows, and Caret is where the
	// field itself last left it.
	WantCaret int
	// Dismissed is true while the user put the box away for this pane,
	// which its shortcut turns back.
	Dismissed bool
	// Input is the field's identity, which the box keeps its place and
	// its focus by.
	Input ui.Handle

	// Items are what the box offers now, and Index the one the user is
	// on. Token is the path the items are for, Prefix the part of it
	// they replace, Start where that part begins in runes, Dir the
	// directory listed and Gen the listing asked for last. Err is why a
	// listing failed.
	Items  []Item
	Index  int
	Token  string
	Prefix string
	Start  int
	Dir    string
	Gen    int
	Err    string

	// Typing is when the draft last changed, and Asking is true while
	// the model is being asked about it. Suggest is what it said, for
	// the draft it is of, and SuggestErr why it could not say.
	Typing     time.Time
	Asking     bool
	Suggest    string
	SuggestFor string
	SuggestErr string
	// SuggestGen is the ask the answer must be of, so that a late one
	// does not land on a draft it was not asked about.
	SuggestGen int

	// seen is the draft the box last looked at.
	seen string
}

// State owns the boxes, by pane.
type State struct {
	Boxes map[string]*Box
	// timers wait for the typing to stop, and gens count the asks, by
	// pane.
	timers map[string]*time.Timer
	gens   map[string]int
	// stopped is true once the app is on its way out, which the waits of
	// a quit do not outlive.
	stopped bool
}

// Host is what the box asks of the app it acts through.
type Host interface {
	// Main runs fn on the main thread.
	Main(fn func())
	// Toast tells a failure.
	Toast(msg string)
	// Keys writes to the pane's terminal, as the user's own keys do, and
	// reports whether it reached one.
	Keys(pane string, b []byte) bool
	// List lists a directory of the pane's machine: dir is the path as
	// the draft has it, and the answer comes back through Listed.
	List(pane, dir string, gen int)
	// Ask asks the model how the draft may go on, and answers through
	// Asked. It runs off the main thread.
	Ask(pane, draft string, gen int)
	// Hold keeps the user's own keys out of the pane's terminal, or lets
	// them go, while the box takes them.
	Hold(pane string, on bool)
}

// Box returns a pane's box, made when it has none.
func (st *State) Box(pane string) *Box {
	if st.Boxes == nil {
		st.Boxes = map[string]*Box{}
	}
	b := st.Boxes[pane]
	if b == nil {
		// WantFocus puts the pipe in the box as it appears: the terminal
		// under it has the keyboard until the box takes it.
		b = &Box{Caret: -1, WantCaret: -1, WantFocus: true}
		st.Boxes[pane] = b
	}
	return b
}

// Show reports whether the box belongs under a pane: the settings ask for
// it, the pane runs a shell of its own waiting at a prompt, the user is in
// it, and the user has not put the box away for it.
func (st *State) Show(p *proto.Pane, s settings.Settings, focused bool) bool {
	if !s.PromptBox || !focused || p == nil {
		return false
	}
	if p.Shown() || p.Status == proto.Exited || p.Process != "" || p.NoEcho {
		// The shell is not at a prompt: what the user put away was put
		// away for the prompt that is gone.
		if b := st.Boxes[p.ID]; b != nil && b.Dismissed {
			b.Dismissed = false
		}
		return false
	}
	if b := st.Boxes[p.ID]; b != nil && b.Dismissed {
		return false
	}
	return true
}

// Toggle puts the box away for a pane, or brings it back, with the
// keyboard.
func (st *State) Toggle(pane string) {
	b := st.Box(pane)
	b.Dismissed = !b.Dismissed
	if b.Dismissed {
		st.forget(b)
	}
	b.WantFocus = !b.Dismissed
}

// Dismiss puts the box away for a pane, as Escape does.
func (st *State) Dismiss(pane string) {
	b := st.Box(pane)
	b.Dismissed = true
	st.forget(b)
}

// Drop forgets a pane's box, as a pane that goes does.
func (st *State) Drop(pane string) {
	if st.timers != nil {
		if t := st.timers[pane]; t != nil {
			t.Stop()
			delete(st.timers, pane)
		}
	}
	delete(st.Boxes, pane)
}

// Stop cancels the waits a quit does not need.
func (st *State) Stop() {
	st.stopped = true
	for pane, t := range st.timers {
		t.Stop()
		delete(st.timers, pane)
	}
}

// forget puts what the box offers aside, as a draft that changed makes it
// stale.
func (st *State) forget(b *Box) {
	b.Items, b.Index, b.Err = nil, 0, ""
	b.Token, b.Prefix, b.Dir = "", "", ""
}

// Changed tells the box what the draft holds now: it lists the directory
// the path at the caret is in, and, once the typing stops, asks the model
// how the command may go on.
func (st *State) Changed(h Host, pane string, s settings.Settings) {
	if st.stopped {
		return
	}
	b := st.Box(pane)
	if b.Draft == b.seen {
		return
	}
	b.seen = b.Draft
	b.Err = ""
	// What the draft changed is what the box offered, and the model is
	// asked again only of a draft it is not already for.
	if b.Draft != b.SuggestFor {
		b.Suggest, b.SuggestErr, b.Asking = "", "", false
	}
	tok, prefix, dir, start, ok := token(b.Draft, b.Caret)
	switch {
	case !s.PromptComplete || !ok:
		st.forget(b)
	case tok == b.Token:
	default:
		b.Token, b.Prefix, b.Dir, b.Start = tok, prefix, dir, start
		b.Items, b.Index = nil, 0
		b.Gen++
		h.List(pane, dir, b.Gen)
	}
	st.soon(h, pane, s)
}

// soon waits for the typing to stop, then asks the model.
func (st *State) soon(h Host, pane string, s settings.Settings) {
	if st.timers == nil {
		st.timers = map[string]*time.Timer{}
	}
	if t := st.timers[pane]; t != nil {
		t.Stop()
		delete(st.timers, pane)
	}
	b := st.Box(pane)
	b.Typing = time.Now()
	if !s.PromptSuggest || !ready(s) || strings.TrimSpace(b.Draft) == "" {
		return
	}
	gen := st.next(pane)
	b.SuggestGen = gen
	st.timers[pane] = time.AfterFunc(Wait, func() {
		h.Main(func() { st.ask(h, pane, gen) })
	})
}

// AskNow asks the model at once, as the user asks it to wait no longer.
func (st *State) AskNow(h Host, pane string, s settings.Settings) {
	if !s.PromptSuggest || !ready(s) {
		h.Toast(locales.PromptNotConfigured())
		return
	}
	b := st.Box(pane)
	if strings.TrimSpace(b.Draft) == "" {
		return
	}
	b.SuggestGen = st.next(pane)
	st.ask(h, pane, b.SuggestGen)
}

// next counts an ask of a pane.
func (st *State) next(pane string) int {
	if st.gens == nil {
		st.gens = map[string]int{}
	}
	st.gens[pane]++
	return st.gens[pane]
}

// ask asks the model, once, as the main thread runs it.
func (st *State) ask(h Host, pane string, gen int) {
	if st.stopped {
		return
	}
	if t := st.timers[pane]; t != nil {
		t.Stop()
		delete(st.timers, pane)
	}
	b := st.Box(pane)
	if b.SuggestGen != gen || strings.TrimSpace(b.Draft) == "" {
		return
	}
	b.Asking = true
	h.Ask(pane, b.Draft, gen)
}

// Asked gives the model's answer back, as the app answers Ask.
func (st *State) Asked(pane string, gen int, draft, text, err string) {
	b := st.Box(pane)
	if b.SuggestGen != gen || b.Draft != draft {
		return // the user went on, and this answers a draft that is gone
	}
	b.Asking = false
	b.Suggest, b.SuggestFor, b.SuggestErr = text, draft, err
}

// Listed gives a directory's entries back, as the app answers List.
func (st *State) Listed(pane string, gen int, entries []Entry, err string) {
	b := st.Box(pane)
	if b.Gen != gen {
		return // a later listing is the one the box shows
	}
	if err != "" {
		b.Err = err
		return
	}
	type scored struct {
		Item
		score int
	}
	var found []scored
	for _, e := range entries {
		if e.Name == "" {
			continue
		}
		sc := fuzzy.Score(b.Prefix, e.Name)
		if sc < 0 {
			continue
		}
		it := Item{Name: e.Name, Dir: e.Dir}
		if e.Dir {
			it.Text = e.Name + "/"
		} else {
			it.Text = e.Name + " "
		}
		found = append(found, scored{it, sc})
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].Dir != found[j].Dir {
			return found[i].Dir
		}
		if found[i].score != found[j].score {
			return found[i].score > found[j].score
		}
		return found[i].Name < found[j].Name
	})
	items := make([]Item, 0, min(len(found), maxItems))
	for _, f := range found {
		if len(items) >= maxItems {
			break
		}
		items = append(items, f.Item)
	}
	b.Items = items
	if b.Index >= len(b.Items) {
		b.Index = max(0, len(b.Items)-1)
	}
}

// Offers is what the box shows: what the model said, when it said
// something, above the files and folders the path matches.
func (st *State) Offers(pane string) []Item {
	b := st.Boxes[pane]
	if b == nil {
		return nil
	}
	var items []Item
	if b.Suggest != "" && b.SuggestFor == b.Draft {
		items = append(items, Item{Name: b.Suggest, Text: b.Suggest, Suggest: true})
	}
	if b.Token != "" {
		items = append(items, b.Items...)
	}
	return items
}

// Move puts the user on another of what the box offers.
func (st *State) Move(pane string, by int) {
	b := st.Box(pane)
	n := len(st.Offers(pane))
	if n == 0 {
		return
	}
	b.Index = ((b.Index+by)%n + n) % n
}

// Index is the thing the user is on, -1 when the box offers nothing.
func (st *State) Index(pane string) int {
	b := st.Boxes[pane]
	if b == nil {
		return -1
	}
	n := len(st.Offers(pane))
	if n == 0 {
		return -1
	}
	return min(max(b.Index, 0), n-1)
}

// Take puts what the box offers at index i into the draft: a path in place
// of the part of it the user typed, or the model's suggestion at the
// caret. It reports whether the box goes on offering there, and whether it
// took anything at all.
func (st *State) Take(pane string, i int) (again, took bool) {
	b := st.Box(pane)
	items := st.Offers(pane)
	if i < 0 || i >= len(items) {
		return false, false
	}
	it := items[i]
	r := []rune(b.Draft)
	caret := caretOf(b, r)
	if it.Suggest {
		if it.Text == "" {
			return false, false
		}
		b.Draft = string(r[:caret]) + it.Text + string(r[caret:])
		b.WantCaret = caret + len([]rune(it.Text))
	} else {
		start := min(max(b.Start, 0), caret)
		b.Draft = string(r[:start]) + it.Text + string(r[caret:])
		b.WantCaret = start + len([]rune(it.Text))
	}
	b.WantFocus, b.seen = true, b.Draft
	st.forget(b)
	b.Suggest, b.SuggestFor, b.SuggestErr, b.Asking = "", "", "", false
	// A folder is a path to go on in, and the next listing is of it.
	return it.Dir, true
}

// Send writes the draft to the pane as the user's Enter does: one line as
// it is, and several as a bracketed paste, which keeps their breaks. It
// clears the draft only once the pane took it, and reports whether it did.
func (st *State) Send(h Host, pane string) bool {
	b := st.Box(pane)
	if strings.TrimSpace(b.Draft) == "" {
		return false
	}
	text := b.Draft
	ok := false
	if strings.ContainsAny(text, "\r\n") {
		ok = h.Keys(pane, []byte("\x1b[200~"+text+"\x1b[201~\r"))
	} else {
		ok = h.Keys(pane, []byte(text+"\r"))
	}
	if !ok {
		// The pane took nothing: what the user wrote stays, to be sent
		// where a terminal is attached.
		return false
	}
	b.Draft, b.WantCaret = "", 0
	b.WantFocus, b.seen = true, ""
	st.forget(b)
	b.Suggest, b.SuggestFor, b.SuggestErr, b.Asking = "", "", "", false
	return true
}

// Insert puts text in the draft at the caret, as a file dropped on the box
// does, and breaks the line the field is on.
func (st *State) Insert(pane string, text string) {
	b := st.Box(pane)
	r := []rune(b.Draft)
	caret := caretOf(b, r)
	b.Draft = string(r[:caret]) + text + string(r[caret:])
	b.WantCaret = caret + len([]rune(text))
	b.WantFocus = true
}

// Caret is where the pipe is in the draft, in runes, -1 for its end.
func (st *State) Caret(pane string) int { return st.Box(pane).Caret }

// SetCaret keeps where the field put the pipe.
func (st *State) SetCaret(pane string, caret int) { st.Box(pane).Caret = caret }

// caretOf is where b's pipe is in r, clamped to r.
func caretOf(b *Box, r []rune) int {
	if b.Caret < 0 {
		return len(r)
	}
	return min(b.Caret, len(r))
}

// token returns the path the caret is in: the word it ends, the part of
// that word the items replace, the directory it is in ("" for the pane's
// own), and where that part begins. It says no when the word is shorter
// than MinPrefix.
func token(draft string, caret int) (tok, prefix, dir string, start int, ok bool) {
	r := []rune(draft)
	if caret < 0 || caret > len(r) {
		caret = len(r)
	}
	word := caret
	for word > 0 {
		if c := r[word-1]; c == ' ' || c == '\t' || c == '\n' {
			break
		}
		word--
	}
	// @ and a quote mark a path in a prompt; they stay as they were.
	lead := word
	for lead < caret && (r[lead] == '@' || r[lead] == '"' || r[lead] == '\'') {
		lead++
	}
	text := string(r[lead:caret])
	if len([]rune(text)) < MinPrefix {
		return "", "", "", 0, false
	}
	begin := lead
	if i := strings.LastIndexByte(text, '/'); i >= 0 {
		dir = text[:i]
		begin = lead + len([]rune(text[:i])) + 1
	}
	return text, string(r[begin:caret]), dir, begin, true
}

// ready reports whether the settings name somewhere to ask.
func ready(s settings.Settings) bool {
	return strings.TrimSpace(s.PromptSuggestURL) != "" && strings.TrimSpace(s.PromptSuggestModel) != ""
}
