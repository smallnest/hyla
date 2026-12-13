package mdeditor

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// ToggleWrap wraps or unwraps the current selection with prefix and suffix
// (e.g., "**" for bold, "*" for italic, "~~" for strikethrough, "`" for code).
func (s *State) ToggleWrap(prefix, suffix string) {
	if s.Source == nil || s.Source.Buffer == nil {
		return
	}
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	buf := s.Source.Buffer
	text := buf.String()
	a, b := s.selectionBytes()

	// Unwrap if the surrounding text already has prefix/suffix.
	if a >= len(prefix) && b+len(suffix) <= len(text) &&
		text[a-len(prefix):a] == prefix && text[b:b+len(suffix)] == suffix {
		buf.Edit(editor.Edit{
			Start: a - len(prefix),
			End:   b + len(suffix),
			Text:  text[a:b],
		})
		s.Source.Select(a-len(prefix), b-len(prefix))
		return
	}

	// Unwrap if the selection itself starts/ends with prefix/suffix.
	sel := text[a:b]
	if len(sel) >= len(prefix)+len(suffix) &&
		strings.HasPrefix(sel, prefix) && strings.HasSuffix(sel, suffix) {
		inner := sel[len(prefix) : len(sel)-len(suffix)]
		buf.Edit(editor.Edit{Start: a, End: b, Text: inner})
		s.Source.Select(a, a+len(inner))
		return
	}

	if a == b {
		buf.Edit(editor.Edit{Start: a, End: b, Text: prefix + suffix})
		s.Source.Select(a+len(prefix), a+len(prefix))
		return
	}
	buf.Edit(editor.Edit{Start: a, End: b, Text: prefix + sel + suffix})
	s.Source.Select(a+len(prefix), b+len(prefix))
}

// ToggleHeading sets or toggles an ATX heading prefix ("# ", "## ", "### ")
// on the current line.
func (s *State) ToggleHeading(level int) {
	if level < 1 || level > 6 || s.Source == nil || s.Source.Buffer == nil {
		return
	}
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	buf := s.Source.Buffer
	text := buf.String()
	ls, le := s.currentLineBounds(text)
	line := text[ls:le]

	want := strings.Repeat("#", level) + " "
	// Strip any existing ATX heading prefix.
	trimmed := line
	hashes := 0
	for hashes < len(trimmed) && hashes < 6 && trimmed[hashes] == '#' {
		hashes++
	}
	if hashes > 0 && hashes < len(trimmed) && trimmed[hashes] == ' ' {
		trimmed = trimmed[hashes+1:]
	}

	var replacement string
	if hashes == level && strings.HasPrefix(line, want) {
		replacement = trimmed
	} else {
		replacement = want + trimmed
	}
	buf.Edit(editor.Edit{Start: ls, End: le, Text: replacement})
	s.Source.Select(ls+len(replacement), ls+len(replacement))
}

// ToggleLinePrefix toggles a Markdown block prefix (such as "- ", "1. ",
// "- [ ] ", or "> ") on every line intersecting the current selection.
func (s *State) ToggleLinePrefix(prefix string) {
	if s.Source == nil || s.Source.Buffer == nil {
		return
	}
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	buf := s.Source.Buffer
	text := buf.String()
	a, b := s.selectionBytes()

	start := strings.LastIndexByte(text[:a], '\n') + 1
	end := b
	if nl := strings.IndexByte(text[b:], '\n'); nl >= 0 {
		end = b + nl
	} else {
		end = len(text)
	}

	lines := strings.Split(text[start:end], "\n")
	allHave := true
	for _, l := range lines {
		if !strings.HasPrefix(l, prefix) {
			allHave = false
			break
		}
	}
	for i, l := range lines {
		if allHave {
			lines[i] = strings.TrimPrefix(l, prefix)
		} else if !strings.HasPrefix(l, prefix) {
			lines[i] = prefix + l
		}
	}
	replaced := strings.Join(lines, "\n")
	buf.Edit(editor.Edit{Start: start, End: end, Text: replaced})
	s.Source.Select(start, start+len(replaced))
}

// InsertCodeBlock wraps the selection in a fenced code block or inserts an
// empty fenced block at the cursor.
func (s *State) InsertCodeBlock() {
	if s.Source == nil || s.Source.Buffer == nil {
		return
	}
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	buf := s.Source.Buffer
	text := buf.String()
	a, b := s.selectionBytes()
	sel := text[a:b]

	lead := ""
	if a > 0 && text[a-1] != '\n' {
		lead = "\n"
	}
	trail := "\n"
	if b < len(text) && text[b] == '\n' {
		trail = ""
	}
	block := lead + "```\n" + sel + "\n```" + trail
	buf.Edit(editor.Edit{Start: a, End: b, Text: block})
	caret := a + len(lead) + len("```\n") + len(sel)
	s.Source.Select(caret, caret)
}

// InsertTable inserts a starter 2-column GFM Markdown table at the cursor.
func (s *State) InsertTable() {
	if s.Source == nil || s.Source.Buffer == nil {
		return
	}
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	const starter = "| Column 1 | Column 2 |\n| --- | --- |\n| Value 1 | Value 2 |"
	buf := s.Source.Buffer
	text := buf.String()
	a, b := s.selectionBytes()
	lead := ""
	if a > 0 && text[a-1] != '\n' {
		lead = "\n\n"
	}
	ins := lead + starter + "\n"
	buf.Edit(editor.Edit{Start: a, End: b, Text: ins})
	caret := a + len(ins)
	s.Source.Select(caret, caret)
}

// OpenLink opens the link input bar.
func (s *State) OpenLink() {
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	s.LinkOpen = true
	if s.LinkURL == "" {
		s.LinkURL = "https://"
	}
}

// ApplyLink inserts a Markdown link using s.LinkURL around the current
// selection (or using the URL as the label when nothing is selected).
func (s *State) ApplyLink() {
	if s.Source == nil || s.Source.Buffer == nil {
		s.LinkOpen = false
		return
	}
	url := strings.TrimSpace(s.LinkURL)
	if url == "" {
		s.LinkOpen = false
		return
	}
	buf := s.Source.Buffer
	text := buf.String()
	a, b := s.selectionBytes()
	label := text[a:b]
	if label == "" {
		label = url
	}
	ins := "[" + label + "](" + url + ")"
	buf.Edit(editor.Edit{Start: a, End: b, Text: ins})
	s.Source.Select(a+len(ins), a+len(ins))
	s.LinkURL = ""
	s.LinkOpen = false
}

// CloseLink closes the link bar without modifying the document.
func (s *State) CloseLink() {
	s.LinkOpen = false
}

func (s *State) selectionBytes() (int, int) {
	sel := s.Source.Selection()
	a, b := sel.Anchor, sel.Head
	if a > b {
		a, b = b, a
	}
	n := len(s.Source.Buffer.String())
	if a < 0 {
		a = 0
	}
	if b > n {
		b = n
	}
	if a > b {
		a = b
	}
	return a, b
}

func (s *State) currentLineBounds(text string) (int, int) {
	a, _ := s.selectionBytes()
	start := strings.LastIndexByte(text[:a], '\n') + 1
	end := len(text)
	if nl := strings.IndexByte(text[start:], '\n'); nl >= 0 {
		end = start + nl
	}
	return start, end
}
