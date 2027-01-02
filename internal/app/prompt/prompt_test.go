package prompt

import (
	"strings"
	"testing"

	"hyla/internal/proto"
	"hyla/internal/settings"
)

// fakeHost records what the box asks of the app it acts through.
type fakeHost struct {
	toasts []string
	keys   []string
	lists  []string
	asks   []string
	held   map[string]bool
	// takes is what Keys reports: false stands for a pane that ran no
	// terminal to send to.
	takes bool
}

func (h *fakeHost) Main(fn func()) { fn() }
func (h *fakeHost) Toast(msg string) {
	h.toasts = append(h.toasts, msg)
}
func (h *fakeHost) Keys(pane string, b []byte) bool {
	h.keys = append(h.keys, string(b))
	return h.takes
}
func (h *fakeHost) List(pane, dir string, gen int) { h.lists = append(h.lists, dir) }
func (h *fakeHost) Screen(pane string) string      { return "" }
func (h *fakeHost) Dir(pane string) string         { return "" }
func (h *fakeHost) Ask(pane, draft string, gen int) {
	h.asks = append(h.asks, draft)
}
func (h *fakeHost) Hold(pane string, on bool) {
	if h.held == nil {
		h.held = map[string]bool{}
	}
	h.held[pane] = on
}

func boxSettings() settings.Settings {
	s := settings.Default()
	s.PromptBox = true
	return s
}

func TestToken(t *testing.T) {
	cases := []struct {
		draft string
		caret int
		tok   string
		pref  string
		dir   string
		start int
		ok    bool
	}{
		{"", 0, "", "", "", 0, false},
		{"cat ", 4, "", "", "", 0, false},
		{"cat README", 10, "README", "README", "", 4, true},
		{"cd src/ma", 9, "src/ma", "ma", "src", 7, true},
		{"cd src/", 7, "src/", "", "src", 7, true},
		{"open @src/ma", 12, "src/ma", "ma", "src", 10, true},
		{"cat \"src/ma", 11, "src/ma", "ma", "src", 9, true},
		{"ls src/ma more", 9, "src/ma", "ma", "src", 7, true},
	}
	for _, c := range cases {
		tok, pref, dir, start, ok := token(c.draft, c.caret)
		if tok != c.tok || pref != c.pref || dir != c.dir || start != c.start || ok != c.ok {
			t.Errorf("token(%q, %d) = %q %q %q %d %v, want %q %q %q %d %v",
				c.draft, c.caret, tok, pref, dir, start, ok, c.tok, c.pref, c.dir, c.start, c.ok)
		}
	}
}

func TestChangedListsTheDirectoryOfThePath(t *testing.T) {
	var st State
	h := &fakeHost{}
	s := boxSettings()
	b := st.Box("p")
	b.Draft, b.Caret = "cat src/ma", 10
	st.Changed(h, "p", s)
	if len(h.lists) != 1 || h.lists[0] != "src" {
		t.Fatalf("lists = %q, want [src]", h.lists)
	}
	// The listing comes back, and the box offers what matches, folders
	// first.
	st.Listed("p", b.Gen, []Entry{
		{Name: "main.go"},
		{Name: "make"},
		{Name: "made", Dir: true},
		{Name: "notes.txt"},
	}, "")
	it := st.Offers("p")
	if len(it) == 0 {
		t.Fatal("Offers = none, want the matching entries")
	}
	if !it[0].Dir || it[0].Name != "made" {
		t.Fatalf("first offer = %+v, want the folder made", it[0])
	}
	for _, x := range it {
		if !strings.HasPrefix(strings.ToLower(x.Name), "ma") {
			t.Errorf("offer %q does not match the prefix ma", x.Name)
		}
	}
}

func TestListedSortsFoldersFirst(t *testing.T) {
	var st State
	b := st.Box("p")
	b.Token, b.Prefix, b.Start, b.Gen = "src/", "", 4, 1
	st.Listed("p", 1, []Entry{
		{Name: "zeta.go"},
		{Name: "alpha"},
		{Name: "beta", Dir: true},
	}, "")
	it := st.Offers("p")
	if len(it) != 3 {
		t.Fatalf("Offers = %d items, want 3", len(it))
	}
	if !it[0].Dir {
		t.Fatalf("first offer = %+v, want a folder", it[0])
	}
}

func TestStaleListingIsIgnored(t *testing.T) {
	var st State
	b := st.Box("p")
	b.Token, b.Gen = "a", 3
	st.Listed("p", 2, []Entry{{Name: "old"}}, "")
	if len(st.Offers("p")) != 0 {
		t.Fatalf("Offers = %+v, want none: the listing is stale", st.Offers("p"))
	}
}

func TestTakeReplacesThePrefix(t *testing.T) {
	var st State
	b := st.Box("p")
	b.Draft, b.Caret = "cat src/ma", 10
	b.Token, b.Prefix, b.Start, b.Gen = "src/ma", "ma", 8, 1
	st.Listed("p", 1, []Entry{{Name: "main.go"}, {Name: "made", Dir: true}}, "")
	it := st.Offers("p")
	if len(it) != 2 || !it[0].Dir {
		t.Fatalf("Offers = %+v", it)
	}
	// The folder is taken, and the box goes on offering inside it.
	again, took := st.Take("p", 0)
	if !took || !again {
		t.Fatalf("Take(folder) = again %v took %v, want true true", again, took)
	}
	if b.Draft != "cat src/made/" {
		t.Fatalf("draft after Take = %q, want %q", b.Draft, "cat src/made/")
	}
	if b.WantCaret != len("cat src/made/") {
		t.Fatalf("WantCaret = %d, want %d", b.WantCaret, len("cat src/made/"))
	}
}

func TestSendOneLineAndPasteOfMany(t *testing.T) {
	var st State
	b := st.Box("p")
	h := &fakeHost{takes: true}
	b.Draft = "ls -la"
	if !st.Send(h, "p") {
		t.Fatal("Send(one line) = false, want true")
	}
	if len(h.keys) != 1 || h.keys[0] != "ls -la\r" {
		t.Fatalf("keys = %q, want one line and a return", h.keys)
	}
	if b.Draft != "" {
		t.Fatalf("draft = %q, want cleared", b.Draft)
	}
	b.Draft = "echo one\necho two"
	if !st.Send(h, "p") {
		t.Fatal("Send(many lines) = false, want true")
	}
	if got, want := h.keys[1], "\x1b[200~echo one\necho two\x1b[201~\r"; got != want {
		t.Fatalf("keys = %q, want %q", got, want)
	}
}

func TestSendKeepsTheDraftWhenThePaneTookNothing(t *testing.T) {
	var st State
	b := st.Box("p")
	h := &fakeHost{takes: false}
	b.Draft = "rm -rf /"
	if st.Send(h, "p") {
		t.Fatal("Send = true, want false")
	}
	if b.Draft != "rm -rf /" {
		t.Fatalf("draft = %q, want it kept", b.Draft)
	}
}

func TestSendIgnoresAnEmptyDraft(t *testing.T) {
	var st State
	st.Box("p").Draft = "   "
	h := &fakeHost{takes: true}
	if st.Send(h, "p") {
		t.Fatal("Send(blank) = true, want false")
	}
	if len(h.keys) != 0 {
		t.Fatalf("keys = %q, want none", h.keys)
	}
}

func TestStaleSuggestionIsIgnored(t *testing.T) {
	var st State
	b := st.Box("p")
	b.Draft, b.SuggestGen = "git ", 2
	// An answer for another ask, and one for a draft the user left.
	st.Asked("p", 1, "git ", " status", "")
	st.Asked("p", 2, "git l", "og", "")
	if b.Suggest != "" {
		t.Fatalf("Suggest = %q, want it ignored", b.Suggest)
	}
	st.Asked("p", 2, "git ", " status", "")
	if b.Suggest != " status" {
		t.Fatalf("Suggest = %q, want %q", b.Suggest, " status")
	}
	if off := st.Offers("p"); len(off) != 1 || !off[0].Suggest {
		t.Fatalf("Offers = %+v, want the suggestion first", off)
	}
}

func TestAskNowNeedsAnEndpoint(t *testing.T) {
	var st State
	h := &fakeHost{}
	st.Box("p").Draft = "git "
	s := boxSettings()
	st.AskNow(h, "p", s)
	if len(h.toasts) != 1 {
		t.Fatalf("toasts = %q, want one about the missing endpoint", h.toasts)
	}
	if len(h.asks) != 0 {
		t.Fatalf("asks = %q, want none", h.asks)
	}
}

func TestAskNowAsksWhenConfigured(t *testing.T) {
	var st State
	h := &fakeHost{}
	b := st.Box("p")
	b.Draft = "git "
	s := boxSettings()
	s.PromptSuggest = true
	s.PromptSuggestURL = "https://example.test/v1"
	s.PromptSuggestModel = "gpt"
	st.AskNow(h, "p", s)
	if len(h.asks) != 1 || h.asks[0] != "git " {
		t.Fatalf("asks = %q, want [git ]", h.asks)
	}
	if !b.Asking {
		t.Fatal("Asking = false, want true while the model is asked")
	}
}

func TestShowWaitsForAPrompt(t *testing.T) {
	var st State
	s := boxSettings()
	p := &proto.Pane{ID: "p"}
	if !st.Show(p, s, true) {
		t.Fatal("Show(idle shell) = false, want true")
	}
	if st.Show(p, s, false) {
		t.Fatal("Show(unfocused) = true, want false")
	}
	off := s
	off.PromptBox = false
	if st.Show(p, off, true) {
		t.Fatal("Show(no prompt box) = true, want false")
	}
	busy := &proto.Pane{ID: "p", Process: "vim"}
	if st.Show(busy, s, true) {
		t.Fatal("Show(foreground program) = true, want false")
	}
	echoing := &proto.Pane{ID: "p", NoEcho: true}
	if st.Show(echoing, s, true) {
		t.Fatal("Show(no echo) = true, want false")
	}
	exited := &proto.Pane{ID: "p", Status: proto.Exited}
	if st.Show(exited, s, true) {
		t.Fatal("Show(exited) = true, want false")
	}
}

func TestDismissHidesTheBoxForOnePrompt(t *testing.T) {
	var st State
	s := boxSettings()
	p := &proto.Pane{ID: "p"}
	st.Dismiss("p")
	if st.Show(p, s, true) {
		t.Fatal("Show(dismissed) = true, want false")
	}
	// The shell runs something, and the box's way back is open again.
	busy := &proto.Pane{ID: "p", Process: "make"}
	if st.Show(busy, s, true) {
		t.Fatal("Show(busy) = true, want false")
	}
	if !st.Show(p, s, true) {
		t.Fatal("Show(after the shell ran) = false, want the box back")
	}
}

func TestToggleBringsTheBoxBack(t *testing.T) {
	var st State
	p := &proto.Pane{ID: "p"}
	s := boxSettings()
	st.Toggle("p")
	if st.Show(p, s, true) {
		t.Fatal("Show(after one toggle) = true, want false")
	}
	st.Toggle("p")
	if !st.Show(p, s, true) {
		t.Fatal("Show(after two toggles) = false, want true")
	}
	if !st.Box("p").WantFocus {
		t.Fatal("WantFocus = false, want the box to take the keyboard")
	}
}

func TestStopEndsTheWaits(t *testing.T) {
	var st State
	h := &fakeHost{}
	s := boxSettings()
	s.PromptSuggest = true
	s.PromptSuggestURL = "https://example.test/v1"
	s.PromptSuggestModel = "gpt"
	b := st.Box("p")
	b.Draft = "git st"
	st.Changed(h, "p", s) // arms the wait for the typing to stop
	st.Stop()
	if len(h.asks) != 0 {
		t.Fatalf("asks = %q, want none after Stop", h.asks)
	}
}
