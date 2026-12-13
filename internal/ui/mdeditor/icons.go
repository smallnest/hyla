package mdeditor

import (
	"github.com/egoist/mygo/ui"

	"hyla/internal/ui/glyph"
)

// Toolbar and status-bar icons for the Markdown editor, drawn on a 16x16
// grid in Hyla's stroke style.
var (
	iconOutline    = glyph.Drawn(`<rect x="2" y="2.5" width="12" height="11" rx="2"/><path d="M6 2.5v11M8.5 6h3.5M8.5 9h2.5"/>`)
	iconBold       = glyph.Drawn(`<path d="M4.5 3.2h4a2.4 2.4 0 0 1 0 4.8h-4z"/><path d="M4.5 8h4.6a2.4 2.4 0 0 1 0 4.8H4.5z"/>`)
	iconItalic     = glyph.Drawn(`<path d="M6.8 3.2h5M4.2 12.8h5M9.3 3.2 6.7 12.8"/>`)
	iconStrike     = glyph.Drawn(`<path d="M2.5 8h11"/><path d="M11 5.2c0-1.2-1.3-2-3-2s-3 .8-3 2c0 1 .9 1.6 2.2 1.9M5 10.8c0 1.2 1.3 2 3 2s3-.8 3-2c0-.6-.3-1.1-.9-1.5"/>`)
	iconInlineCode = glyph.Drawn(`<path d="M5.5 4.8 2.3 8l3.2 3.2M10.5 4.8 13.7 8l-3.2 3.2"/>`)
	iconLink       = glyph.Drawn(`<path d="M6.5 9.5 9.5 6.5"/><path d="M8.8 11.2 7.3 12.7a2.6 2.6 0 0 1-3.7-3.7l1.5-1.5M7.2 4.8l1.5-1.5a2.6 2.6 0 0 1 3.7 3.7l-1.5 1.5"/>`)
	iconBulletList = glyph.Drawn(`<circle cx="3.2" cy="4.2" r="1" fill="currentColor" stroke="none"/><circle cx="3.2" cy="8" r="1" fill="currentColor" stroke="none"/><circle cx="3.2" cy="11.8" r="1" fill="currentColor" stroke="none"/><path d="M6 4.2h7.5M6 8h7.5M6 11.8h7.5"/>`)
	iconOrderList  = glyph.Drawn(`<path d="M2.8 3.2h1v3M2.5 10.2h2.2l-2.2 2.4h2.2"/><path d="M7 4.2h6.5M7 8h6.5M7 11.8h6.5"/>`)
	iconTaskList   = glyph.Drawn(`<rect x="2.2" y="3" width="3.8" height="3.8" rx="0.9"/><path d="M3.1 4.9l.8.8 1.5-1.6"/><rect x="2.2" y="9.2" width="3.8" height="3.8" rx="0.9"/><path d="M8 4.9h5.8M8 11.1h5.8"/>`)
	iconQuote      = glyph.Drawn(`<path d="M3 3.5v9"/><path d="M6.2 5h7M6.2 8h5.5M6.2 11h6.2"/>`)
	iconCodeBlock  = glyph.Drawn(`<rect x="2" y="2.5" width="12" height="11" rx="2"/><path d="M6.2 6 4.4 8l1.8 2M9.8 6l1.8 2-1.8 2"/>`)
	iconTable      = glyph.Drawn(`<rect x="2" y="2.8" width="12" height="10.4" rx="1.6"/><path d="M2 6.3h12M2 9.8h12M6.2 2.8v10.4M10 2.8v10.4"/>`)
	iconFocus      = glyph.Drawn(`<path d="M2.5 6V3.5a1 1 0 0 1 1-1H6M10 2.5h2.5a1 1 0 0 1 1 1V6M13.5 10v2.5a1 1 0 0 1-1 1H10M6 13.5H3.5a1 1 0 0 1-1-1V10"/>`)
	iconExitFocus  = glyph.Drawn(`<path d="M6 2.5V5a1 1 0 0 1-1 1H2.5M13.5 6H11a1 1 0 0 1-1-1V2.5M10 13.5V11a1 1 0 0 1 1-1h2.5M2.5 10H5a1 1 0 0 1 1 1v2.5"/>`)
	iconSource     = glyph.Drawn(`<path d="M5 4.5 1.8 8 5 11.5M11 4.5 14.2 8 11 11.5M9.2 3.2 6.8 12.8"/>`)
	iconWriting    = glyph.Drawn(`<path d="M11.6 2.6a1.5 1.5 0 0 1 2.1 2.1L6.2 12.2l-3 .9.9-3z"/><path d="M3 13.8h10"/>`)
	iconReplace    = glyph.Drawn(`<path d="M3 5.5h7.5M8.5 3.5l2 2-2 2M13 10.5H5.5M7.5 8.5l-2 2 2 2"/>`)
)

func headingLabel(level int) string {
	switch level {
	case 1:
		return "H1"
	case 2:
		return "H2"
	case 3:
		return "H3"
	default:
		return "H"
	}
}

// Keep ui import referenced if icons change.
var _ *ui.SVG = iconOutline
