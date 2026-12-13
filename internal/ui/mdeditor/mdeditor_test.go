package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"hyla/internal/ui/theme"
)

func TestIsMarkdown(t *testing.T) {
	yes := []string{"README.md", "docs/guide.MD", "notes.markdown", "a.mdown", "b.mkd"}
	for _, p := range yes {
		if !IsMarkdown(p) {
			t.Errorf("IsMarkdown(%q) = false, want true", p)
		}
	}
	no := []string{"main.go", "image.png", "mdx.mdx", "README", "notes.txt"}
	for _, p := range no {
		if IsMarkdown(p) {
			t.Errorf("IsMarkdown(%q) = true, want false", p)
		}
	}
}

func TestFrontmatterOpensInSourceMode(t *testing.T) {
	raw := "---\ntitle: Hello\ntags: [a, b]\n---\n\n# Intro\n\nBody text.\n"
	st := New("post.md", raw)
	if !st.Frontmatter {
		t.Fatal("expected Frontmatter = true")
	}
	if st.Mode != ModeSource {
		t.Fatalf("mode = %v, want ModeSource", st.Mode)
	}
	if got := st.Value(); got != raw {
		t.Fatalf("Value() = %q, want %q", got, raw)
	}
	if got := st.previewBody(); got != "# Intro\n\nBody text.\n" {
		t.Fatalf("previewBody() = %q", got)
	}
	st.ToggleSource()
	if st.Mode != ModeSplit {
		t.Fatalf("after ToggleSource, mode = %v, want ModeSplit", st.Mode)
	}
	st.ToggleSource()
	if st.Mode != ModeSource {
		t.Fatalf("after second ToggleSource, mode = %v, want ModeSource", st.Mode)
	}
}

func TestFormattingCommands(t *testing.T) {
	st := New("notes.md", "hello world\n")
	if st.Mode != ModeSplit {
		t.Fatalf("default mode = %v, want ModeSplit", st.Mode)
	}

	// Bold wrap and unwrap.
	st.Source.Select(6, 11) // "world"
	st.ToggleWrap("**", "**")
	if got := st.Value(); got != "hello **world**\n" {
		t.Fatalf("after bold: %q", got)
	}
	st.ToggleWrap("**", "**")
	if got := st.Value(); got != "hello world\n" {
		t.Fatalf("after bold unwrap: %q", got)
	}

	// Heading set, change level, toggle off.
	st.Source.Select(0, 0)
	st.ToggleHeading(1)
	if got := st.Value(); got != "# hello world\n" {
		t.Fatalf("after H1: %q", got)
	}
	st.ToggleHeading(2)
	if got := st.Value(); got != "## hello world\n" {
		t.Fatalf("after H2: %q", got)
	}
	st.ToggleHeading(2)
	if got := st.Value(); got != "hello world\n" {
		t.Fatalf("after H2 toggle off: %q", got)
	}

	// Line prefix toggle.
	st.ToggleLinePrefix("- [ ] ")
	if got := st.Value(); got != "- [ ] hello world\n" {
		t.Fatalf("after task list: %q", got)
	}
	st.ToggleLinePrefix("- [ ] ")
	if got := st.Value(); got != "hello world\n" {
		t.Fatalf("after task list off: %q", got)
	}

	// Link wrap.
	st.Source.Select(0, 5)
	st.LinkURL = "https://example.com"
	st.ApplyLink()
	if got := st.Value(); got != "[hello](https://example.com) world\n" {
		t.Fatalf("after ApplyLink: %q", got)
	}

	// Table insertion.
	st.Source.Select(len(st.Value()), len(st.Value()))
	st.InsertTable()
	if !strings.Contains(st.Value(), "| Column 1 | Column 2 |") {
		t.Fatalf("table not inserted: %q", st.Value())
	}

	// Code block insertion.
	st.Source.Select(len(st.Value()), len(st.Value()))
	st.InsertCodeBlock()
	if !strings.Contains(st.Value(), "```\n\n```") {
		t.Fatalf("code block not inserted: %q", st.Value())
	}
}

func TestOutlineAndJump(t *testing.T) {
	doc := "---\ntitle: Doc\n---\n# Title\n\n```md\n# Not A Heading\n```\n\n## Section A\n\nText.\n\n### Sub\n"
	st := New("guide.md", doc)
	hs := st.Headings()
	if len(hs) != 3 {
		t.Fatalf("got %d headings: %+v", len(hs), hs)
	}
	if hs[0].Level != 1 || hs[0].Text != "Title" {
		t.Errorf("heading 0 = %+v", hs[0])
	}
	if hs[1].Level != 2 || hs[1].Text != "Section A" {
		t.Errorf("heading 1 = %+v", hs[1])
	}
	if hs[2].Level != 3 || hs[2].Text != "Sub" {
		t.Errorf("heading 2 = %+v", hs[2])
	}

	st.JumpToHeading(hs[1])
	if got := st.Source.CursorPos().Line; got != hs[1].Line {
		t.Errorf("cursor line = %d, want %d", got, hs[1].Line)
	}
	if active := st.ActiveHeading(hs); active != 1 {
		t.Errorf("ActiveHeading = %d, want 1", active)
	}
}

func TestSearchAndReplace(t *testing.T) {
	st := New("doc.md", "Alpha beta alpha GAMMA alpha")
	st.OpenSearch(true)
	st.SearchQuery = "alpha"
	matches := st.Matches()
	if len(matches) != 3 {
		t.Fatalf("matches = %d, want 3", len(matches))
	}

	idx, total := st.SelectCurrentMatch()
	if idx != 0 || total != 3 {
		t.Fatalf("SelectCurrentMatch = (%d, %d), want (0, 3)", idx, total)
	}
	idx, _ = st.FindNext(false)
	if idx != 1 {
		t.Fatalf("FindNext = %d, want 1", idx)
	}
	idx, _ = st.FindNext(true)
	if idx != 0 {
		t.Fatalf("FindNext(backward) = %d, want 0", idx)
	}

	st.ReplaceQuery = "omega"
	if n := st.Replace(false); n != 1 {
		t.Fatalf("Replace(false) = %d, want 1", n)
	}
	if got := st.Value(); got != "omega beta alpha GAMMA alpha" {
		t.Fatalf("after single replace: %q", got)
	}
	if n := st.Replace(true); n != 2 {
		t.Fatalf("Replace(true) = %d, want 2", n)
	}
	if got := st.Value(); got != "omega beta omega GAMMA omega" {
		t.Fatalf("after replace all: %q", got)
	}
}

func TestDirtySaveAndStats(t *testing.T) {
	st := New("doc.md", "hello world\r\nsecond line")
	if st.Dirty() {
		t.Fatal("fresh doc should not be dirty")
	}
	chars, words, lines := st.Stats()
	if chars != 20 || words != 4 || lines != 2 {
		t.Fatalf("Stats = (%d, %d, %d), want (20, 4, 2)", chars, words, lines)
	}

	st.Source.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "# "})
	if !st.Dirty() {
		t.Fatal("edited doc should be dirty")
	}
	st.MarkSaved(st.Value())
	if st.Dirty() {
		t.Fatal("saved doc should not be dirty")
	}
	if st.Notice() != "Saved" {
		t.Errorf("Notice() = %q, want Saved", st.Notice())
	}

	st.Reset("reloaded")
	if st.Dirty() || st.Value() != "reloaded" {
		t.Fatalf("after Reset: dirty=%v value=%q", st.Dirty(), st.Value())
	}
}

func TestViewRenderAndInteractions(t *testing.T) {
	st := New("/tmp/README.md", "# Welcome\n\n## Details\n\nHello **Hyla**.\n")
	var saved string
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			View(c, st, Options{
				Palette:  &theme.Light,
				FontSize: 13,
				OnSave:   func(text string) { saved = text; st.MarkSaved(text) },
			})
		})
	}
	tt := ui.NewTester(view, 900, 600)
	tt.Frame()

	if !tt.HasText("Saved") || !tt.HasText("Split") || !tt.HasText("Source") || !tt.HasText("Preview") {
		t.Fatalf("missing status bar elements; texts: %q", tt.Texts())
	}

	// Toggle Outline and verify heading appears.
	st.ToggleOutline()
	tt.Frame()
	if !tt.HasText("OUTLINE") || !tt.HasText("Welcome") || !tt.HasText("Details") {
		t.Fatalf("outline missing headings; texts: %q", tt.Texts())
	}

	// Open Search & Replace bar.
	st.OpenSearch(true)
	st.SearchQuery = "Hyla"
	tt.Frame()
	if !tt.HasText("1/1") {
		t.Fatalf("search match count missing; texts: %q", tt.Texts())
	}
	st.CloseSearch()

	// Switch to Preview mode and Focus mode.
	st.SetMode(ModePreview)
	st.ToggleFocus()
	tt.Frame()
	if !tt.HasText("Exit Focus") {
		t.Fatalf("focus mode missing Exit Focus button; texts: %q", tt.Texts())
	}
	st.ToggleFocus()
	st.SetMode(ModeSource)
	tt.Frame()

	// Edit and click Save button via tooltip.
	st.Source.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "> Note\n\n"})
	tt.Frame()
	if !tt.HasText("Modified") {
		t.Fatalf("expected Modified status; texts: %q", tt.Texts())
	}
	if err := tt.Click("Save (⌘S)"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	tt.Frame()
	if saved == "" || !strings.HasPrefix(saved, "> Note") {
		t.Fatalf("OnSave received %q", saved)
	}
}
