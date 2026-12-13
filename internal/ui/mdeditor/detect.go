package mdeditor

import (
	"path/filepath"
	"strings"
)

// IsMarkdown reports whether p has a Markdown file extension.
func IsMarkdown(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".md", ".markdown", ".mdown", ".mkd":
		return true
	default:
		return false
	}
}
