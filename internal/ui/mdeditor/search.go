package mdeditor

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// Match represents a case-insensitive search match in the source buffer.
type Match struct {
	Start int // byte offset
	End   int // byte offset
}

// OpenSearch opens the find bar, optionally revealing the replace row.
func (s *State) OpenSearch(replace bool) {
	s.SearchOpen = true
	if replace {
		s.ReplaceOpen = true
	}
}

// CloseSearch closes the find and replace bar.
func (s *State) CloseSearch() {
	s.SearchOpen = false
	s.ReplaceOpen = false
}

// Matches returns all case-insensitive occurrences of s.SearchQuery.
func (s *State) Matches() []Match {
	q := s.SearchQuery
	if q == "" {
		return nil
	}
	text := s.Value()
	lowerText := strings.ToLower(text)
	lowerQuery := strings.ToLower(q)
	if len(lowerText) < len(lowerQuery) {
		return nil
	}
	var out []Match
	pos := 0
	for {
		idx := strings.Index(lowerText[pos:], lowerQuery)
		if idx < 0 {
			break
		}
		bStart := pos + idx
		bEnd := bStart + len(lowerQuery)
		out = append(out, Match{Start: bStart, End: bEnd})
		pos = bEnd
	}
	return out
}

// FindNext selects the next (or previous if backward) match and returns its
// 0-based index and total match count.
func (s *State) FindNext(backward bool) (int, int) {
	matches := s.Matches()
	if len(matches) == 0 {
		s.SearchIdx = 0
		return -1, 0
	}
	if backward {
		s.SearchIdx--
		if s.SearchIdx < 0 {
			s.SearchIdx = len(matches) - 1
		}
	} else {
		if s.SearchIdx < 0 || s.SearchIdx >= len(matches) {
			s.SearchIdx = 0
		} else {
			s.SearchIdx = (s.SearchIdx + 1) % len(matches)
		}
	}
	s.selectMatch(matches[s.SearchIdx])
	return s.SearchIdx, len(matches)
}

// SelectCurrentMatch selects the match at s.SearchIdx (clamped) without advancing.
func (s *State) SelectCurrentMatch() (int, int) {
	matches := s.Matches()
	if len(matches) == 0 {
		s.SearchIdx = 0
		return -1, 0
	}
	if s.SearchIdx < 0 || s.SearchIdx >= len(matches) {
		s.SearchIdx = 0
	}
	s.selectMatch(matches[s.SearchIdx])
	return s.SearchIdx, len(matches)
}

func (s *State) selectMatch(m Match) {
	if s.Source == nil || s.Source.Buffer == nil {
		return
	}
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	s.Source.Select(m.Start, m.End)
	pos := s.Source.Buffer.Pos(m.Start)
	s.Source.ScrollTo(pos.Line)
}

// Replace replaces the current match (or all matches when all is true) and
// returns the number of replacements performed.
func (s *State) Replace(all bool) int {
	matches := s.Matches()
	if len(matches) == 0 || s.Source == nil || s.Source.Buffer == nil {
		return 0
	}
	if s.Mode == ModePreview {
		s.SetMode(ModeSplit)
	}
	repl := s.ReplaceQuery
	if all {
		s.Source.Buffer.Transact(func() {
			for i := len(matches) - 1; i >= 0; i-- {
				m := matches[i]
				s.Source.Buffer.Edit(editor.Edit{Start: m.Start, End: m.End, Text: repl})
			}
		})
		s.SearchIdx = 0
		return len(matches)
	}
	if s.SearchIdx < 0 || s.SearchIdx >= len(matches) {
		s.SearchIdx = 0
	}
	m := matches[s.SearchIdx]
	s.Source.Buffer.Edit(editor.Edit{Start: m.Start, End: m.End, Text: repl})
	s.SelectCurrentMatch()
	return 1
}
