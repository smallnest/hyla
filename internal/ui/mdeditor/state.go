package mdeditor

import (
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui/editor"
)

// Mode selects how the Markdown document is displayed.
type Mode int

const (
	// ModeSplit shows the Markdown source editor alongside a live rendered
	// preview.
	ModeSplit Mode = iota
	// ModeSource shows only the raw Markdown editor.
	ModeSource
	// ModePreview shows only the rendered Markdown reading view.
	ModePreview
)

// State holds the editing and UI state of a single Markdown document.
type State struct {
	Path string

	Source      *editor.State
	Mode        Mode
	LastNonSrc  Mode
	Frontmatter bool

	ShowOutline bool
	FocusMode   bool

	SearchOpen   bool
	ReplaceOpen  bool
	SearchQuery  string
	ReplaceQuery string
	SearchIdx    int

	LinkOpen bool
	LinkURL  string

	savedText string
	notice    string
	noticeAt  time.Time
	preview   *webPreview
}

// Close releases any native resources (such as the preview WebView) held by
// the editor state.
func (s *State) Close() {
	if s == nil {
		return
	}
	if s.preview != nil {
		s.preview.close()
		s.preview = nil
	}
}

// New creates a Markdown editor state initialized with text.
// Documents starting with YAML frontmatter open in Source mode by default so
// frontmatter is visible and preserved verbatim.
func New(p, text string) *State {
	text = normalizeNewlines(text)
	fm := hasFrontmatter(text)
	buf := editor.NewBuffer(text)
	buf.SetLanguage(editor.LanguageFor(filepath.Base(p)))
	buf.MarkSaved()

	mode := ModeSplit
	if fm {
		mode = ModeSource
	}

	return &State{
		Path:        p,
		Source:      &editor.State{Buffer: buf, SoftWrap: true},
		Mode:        mode,
		LastNonSrc:  ModeSplit,
		Frontmatter: fm,
		savedText:   text,
	}
}

// Attach creates a Markdown editor state backed by an existing editor.State
// (for example, one owned by a file pane).
func Attach(p string, src *editor.State) *State {
	text := ""
	if src != nil && src.Buffer != nil {
		text = src.Buffer.String()
		src.SoftWrap = true
	}
	fm := hasFrontmatter(text)
	mode := ModeSplit
	if fm {
		mode = ModeSource
	}
	return &State{
		Path:        p,
		Source:      src,
		Mode:        mode,
		LastNonSrc:  ModeSplit,
		Frontmatter: fm,
		savedText:   text,
	}
}

// SyncSource keeps an attached State bound to src and refreshes its clean
// snapshot whenever the host reports no unsaved modifications.
func (s *State) SyncSource(src *editor.State, modified bool) {
	if s == nil {
		return
	}
	if s.Source != src {
		s.Source = src
	}
	if src != nil {
		src.SoftWrap = true
		if !modified && src.Buffer != nil {
			text := src.Buffer.String()
			s.savedText = text
			s.Frontmatter = hasFrontmatter(text)
		}
	}
}

// Reset replaces the document content with text from disk and marks it clean.
func (s *State) Reset(text string) {
	text = normalizeNewlines(text)
	s.Frontmatter = hasFrontmatter(text)
	s.savedText = text

	if s.Source == nil || s.Source.Buffer == nil {
		buf := editor.NewBuffer(text)
		buf.SetLanguage(editor.LanguageFor(filepath.Base(s.Path)))
		s.Source = &editor.State{Buffer: buf}
	} else if s.Source.Buffer.String() != text {
		s.Source.Buffer.Reset(text)
	}
	s.Source.Buffer.MarkSaved()
}

// Value returns the current Markdown text.
func (s *State) Value() string {
	if s == nil {
		return ""
	}
	if s.Source != nil && s.Source.Buffer != nil {
		return s.Source.Buffer.String()
	}
	return s.savedText
}

// Dirty reports whether the document has unsaved edits.
func (s *State) Dirty() bool {
	if s == nil {
		return false
	}
	return s.Value() != s.savedText
}

// MarkSaved records that text was written to disk.
func (s *State) MarkSaved(text string) {
	text = normalizeNewlines(text)
	s.savedText = text
	s.Frontmatter = hasFrontmatter(text)
	if s.Source != nil && s.Source.Buffer != nil {
		s.Source.Buffer.MarkSaved()
	}
	s.SetNotice("Saved")
}

// SetNotice displays a transient message in the status bar.
func (s *State) SetNotice(msg string) {
	s.notice = msg
	s.noticeAt = time.Now()
}

// Notice returns the active transient status message, or empty if expired.
func (s *State) Notice() string {
	if s.notice == "" || time.Since(s.noticeAt) > 2500*time.Millisecond {
		return ""
	}
	return s.notice
}

// SetMode switches the active display mode.
func (s *State) SetMode(m Mode) {
	if m != ModeSource {
		s.LastNonSrc = m
	}
	s.Mode = m
	if m == ModePreview {
		s.LinkOpen = false
	}
}

// ToggleSource toggles between Source mode and the last non-source mode
// (Split or Preview), matching Jimo's Cmd+/ shortcut.
func (s *State) ToggleSource() {
	if s.Mode == ModeSource {
		target := s.LastNonSrc
		if target == ModeSource {
			target = ModeSplit
		}
		s.SetMode(target)
		return
	}
	s.LastNonSrc = s.Mode
	s.SetMode(ModeSource)
}

// ToggleOutline toggles the collapsible document outline sidebar.
func (s *State) ToggleOutline() {
	s.ShowOutline = !s.ShowOutline
}

// ToggleFocus toggles distraction-free focus mode.
func (s *State) ToggleFocus() {
	s.FocusMode = !s.FocusMode
}

// Stats returns non-whitespace character count, word count, and line count.
func (s *State) Stats() (chars, words, lines int) {
	text := s.Value()
	if text == "" {
		return 0, 0, 1
	}
	lines = 1
	inWord := false
	for _, r := range text {
		if r == '\n' {
			lines++
		}
		if unicode.IsSpace(r) {
			inWord = false
		} else {
			chars++
			if !inWord {
				words++
				inWord = true
			}
		}
	}
	return chars, words, lines
}

// previewBody strips leading YAML frontmatter so the rendered preview shows
// clean document prose without raw frontmatter delimiters.
func (s *State) previewBody() string {
	text := s.Value()
	if !hasFrontmatter(text) {
		return text
	}
	rest := text[4:]
	off := 4
	for _, line := range strings.Split(rest, "\n") {
		off += len(line) + 1
		if line == "---" || line == "..." {
			if off >= len(text) {
				return ""
			}
			return strings.TrimLeft(text[off:], "\n")
		}
	}
	return text
}

func normalizeNewlines(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// hasFrontmatter reports whether text begins with a closed YAML frontmatter
// block ("---\n...\n---").
func hasFrontmatter(text string) bool {
	if !strings.HasPrefix(text, "---\n") {
		return false
	}
	for _, line := range strings.Split(text[4:], "\n") {
		if line == "---" || line == "..." {
			return true
		}
	}
	return false
}
