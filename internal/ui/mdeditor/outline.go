package mdeditor

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// Heading represents a Markdown heading in the document outline.
type Heading struct {
	Level  int
	Text   string
	Offset int // byte offset in the source buffer
	Line   int // 0-based line number
}

// Headings returns the document's ATX headings for the outline sidebar,
// skipping YAML frontmatter and fenced code blocks.
func (s *State) Headings() []Heading {
	text := s.Value()
	lines := strings.Split(text, "\n")

	startLine := 0
	byteOff := 0
	if hasFrontmatter(text) {
		for i := 1; i < len(lines); i++ {
			if lines[i] == "---" || lines[i] == "..." {
				for j := 0; j <= i; j++ {
					byteOff += len(lines[j]) + 1
				}
				startLine = i + 1
				break
			}
		}
	}

	var out []Heading
	inFence := false
	for i := startLine; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
		} else if !inFence {
			level := 0
			for level < len(line) && level < 6 && line[level] == '#' {
				level++
			}
			if level > 0 && level < len(line) && line[level] == ' ' {
				txt := strings.TrimSpace(line[level+1:])
				txt = strings.TrimRight(txt, "# ")
				if txt != "" {
					out = append(out, Heading{
						Level:  level,
						Text:   txt,
						Offset: byteOff,
						Line:   i,
					})
				}
			}
		}
		byteOff += len(line) + 1
	}
	return out
}

// ActiveHeading returns the index of the heading enclosing the current cursor,
// or -1 if the cursor is before the first heading.
func (s *State) ActiveHeading(headings []Heading) int {
	if len(headings) == 0 || s.Source == nil {
		return -1
	}
	line := s.Source.CursorPos().Line
	active := -1
	for i, h := range headings {
		if h.Line <= line {
			active = i
		} else {
			break
		}
	}
	return active
}

// JumpToHeading moves the cursor to the given heading and scrolls it into view.
func (s *State) JumpToHeading(h Heading) {
	if s.Source == nil {
		return
	}
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	s.Source.GoTo(editor.Pos{Line: h.Line, Col: 0})
	s.Source.ScrollTo(h.Line)
}
