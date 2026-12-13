package mdeditor

import (
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode"
)

// RenderHTML converts CommonMark/GFM Markdown (including embedded raw HTML
// blocks and inline HTML fragments) into HTML suitable for rendering in a
// WebView. Script tags and javascript: URLs are stripped for safety.
func RenderHTML(src string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(src, "\n")
	var b strings.Builder
	renderBlocks(&b, lines)
	return b.String()
}

var (
	reHeading      = regexp.MustCompile(`^(#{1,6})(?:[ \t]+(.*?))?[ \t]*#*[ \t]*$`)
	reFence        = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})([^`]*)$")
	reHR           = regexp.MustCompile(`^ {0,3}(?:(\*[ \t]*){3,}|(-[ \t]*){3,}|(_[ \t]*){3,})$`)
	reULItem       = regexp.MustCompile(`^( {0,3})([-*+])[ \t]+(.*)$`)
	reOLItem       = regexp.MustCompile(`^( {0,3})(\d{1,9})([.)])[ \t]+(.*)$`)
	reTaskPrefix   = regexp.MustCompile(`^\[([ xX])\][ \t]+(.*)$`)
	reTableSepCell = regexp.MustCompile(`^:?-{1,}:?$`)
	reHTMLComment  = regexp.MustCompile(`^ {0,3}<!--`)
	reHTMLTagLine  = regexp.MustCompile(`^ {0,3}</?([a-zA-Z][a-zA-Z0-9-]*)(\s[^>]*)?/?>`)
	reScriptBlock  = regexp.MustCompile(`(?is)<\s*script\b[^>]*>.*?<\s*/\s*script\s*>`)
	reScriptTag    = regexp.MustCompile(`(?is)</?\s*script\b[^>]*>`)
	reEventAttr    = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
	reJSAttrURL    = regexp.MustCompile(`(?i)(href|src)\s*=\s*(?:"\s*javascript:[^"]*"|'\s*javascript:[^']*')`)
	reAlertPrefix  = regexp.MustCompile(`^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*$`)
)

// htmlBlockTags are block-level HTML tags that start a raw HTML block in
// CommonMark (Type 1 & Type 6) plus common README container elements.
var htmlBlockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "base": true, "basefont": true,
	"blockquote": true, "body": true, "caption": true, "center": true, "col": true,
	"colgroup": true, "dd": true, "details": true, "dialog": true, "dir": true,
	"div": true, "dl": true, "dt": true, "fieldset": true, "figcaption": true,
	"figure": true, "footer": true, "form": true, "frame": true, "frameset": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"head": true, "header": true, "hr": true, "html": true, "iframe": true,
	"legend": true, "li": true, "link": true, "main": true, "menu": true,
	"menuitem": true, "nav": true, "noframes": true, "ol": true, "optgroup": true,
	"option": true, "p": true, "param": true, "picture": true, "pre": true, "script": true,
	"section": true, "source": true, "style": true, "summary": true, "table": true,
	"tbody": true, "td": true, "tfoot": true, "th": true, "thead": true,
	"title": true, "tr": true, "track": true, "ul": true, "video": true, "audio": true,
	"img": true, "br": true, "a": true,
}

func renderBlocks(b *strings.Builder, lines []string) {
	n := len(lines)
	i := 0
	for i < n {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}

		// 1. Fenced code block.
		if m := reFence.FindStringSubmatch(line); m != nil {
			fenceChar := m[1][0]
			fenceLen := len(m[1])
			lang := strings.TrimSpace(strings.Fields(m[2] + " ")[0])
			if strings.TrimSpace(m[2]) == "" {
				lang = ""
			}
			i++
			var codeLines []string
			for i < n {
				if isClosingFence(lines[i], fenceChar, fenceLen) {
					i++
					break
				}
				codeLines = append(codeLines, lines[i])
				i++
			}
			if lang != "" {
				fmt.Fprintf(b, `<pre><code class="language-%s">%s</code></pre>`+"\n",
					html.EscapeString(lang), html.EscapeString(strings.Join(codeLines, "\n")))
			} else {
				fmt.Fprintf(b, "<pre><code>%s</code></pre>\n",
					html.EscapeString(strings.Join(codeLines, "\n")))
			}
			continue
		}

		// 2. HTML comment block.
		if reHTMLComment.MatchString(line) {
			var raw []string
			for i < n {
				raw = append(raw, lines[i])
				if strings.Contains(lines[i], "-->") {
					i++
					break
				}
				i++
			}
			b.WriteString(sanitizeRawHTML(strings.Join(raw, "\n")))
			b.WriteByte('\n')
			continue
		}

		// 3. Raw HTML block (e.g. <p align="center">...</p>, <h1 align="center">...</h1>, <div>, <table>, <details>, <img ...>).
		if isHTMLBlockStart(line) {
			var raw []string
			for i < n && strings.TrimSpace(lines[i]) != "" {
				raw = append(raw, lines[i])
				i++
			}
			b.WriteString(sanitizeRawHTML(strings.Join(raw, "\n")))
			b.WriteByte('\n')
			continue
		}

		// 4. ATX Heading (# .. ######).
		if m := reHeading.FindStringSubmatch(line); m != nil {
			lvl := len(m[1])
			txt := strings.TrimSpace(m[2])
			id := slugify(txt)
			fmt.Fprintf(b, `<h%d id="%s">%s</h%d>`+"\n", lvl, html.EscapeString(id), renderInline(txt), lvl)
			i++
			continue
		}

		// 5. Horizontal rule.
		if reHR.MatchString(line) {
			b.WriteString("<hr>\n")
			i++
			continue
		}

		// 6. Blockquote (with GitHub alert support).
		if strings.HasPrefix(strings.TrimLeft(line, " "), ">") && leadingSpaces(line) <= 3 {
			var qLines []string
			for i < n {
				l := lines[i]
				if strings.HasPrefix(strings.TrimLeft(l, " "), ">") && leadingSpaces(l) <= 3 {
					rest := strings.TrimPrefix(strings.TrimLeft(l, " "), ">")
					rest = strings.TrimPrefix(rest, " ")
					qLines = append(qLines, rest)
					i++
				} else if strings.TrimSpace(l) == "" {
					break
				} else {
					qLines = append(qLines, l)
					i++
				}
			}
			if len(qLines) > 0 {
				if am := reAlertPrefix.FindStringSubmatch(strings.TrimSpace(qLines[0])); am != nil {
					kind := strings.ToLower(am[1])
					title := strings.ToUpper(kind[:1]) + kind[1:]
					fmt.Fprintf(b, `<div class="md-alert md-alert-%s"><div class="md-alert-title">%s</div>`, kind, title)
					renderBlocks(b, qLines[1:])
					b.WriteString("</div>\n")
					continue
				}
			}
			b.WriteString("<blockquote>\n")
			renderBlocks(b, qLines)
			b.WriteString("</blockquote>\n")
			continue
		}

		// 7. GFM Table (header row + separator row).
		if i+1 < n && isTableHeader(line, lines[i+1]) {
			aligns := parseTableAligns(lines[i+1])
			headers := splitTableRow(line)
			i += 2
			var rows [][]string
			for i < n && strings.TrimSpace(lines[i]) != "" && strings.Contains(lines[i], "|") {
				rows = append(rows, splitTableRow(lines[i]))
				i++
			}
			renderTable(b, headers, aligns, rows)
			continue
		}

		// 8. Unordered or ordered list.
		if reULItem.MatchString(line) || reOLItem.MatchString(line) {
			i = renderList(b, lines, i)
			continue
		}

		// 9. Indented code block (4 spaces or tab).
		if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			var codeLines []string
			for i < n {
				l := lines[i]
				if strings.HasPrefix(l, "    ") {
					codeLines = append(codeLines, l[4:])
					i++
				} else if strings.HasPrefix(l, "\t") {
					codeLines = append(codeLines, l[1:])
					i++
				} else if strings.TrimSpace(l) == "" {
					codeLines = append(codeLines, "")
					i++
				} else {
					break
				}
			}
			for len(codeLines) > 0 && codeLines[len(codeLines)-1] == "" {
				codeLines = codeLines[:len(codeLines)-1]
			}
			fmt.Fprintf(b, "<pre><code>%s</code></pre>\n", html.EscapeString(strings.Join(codeLines, "\n")))
			continue
		}

		// 10. Setext heading (paragraph line followed by === or ---) or regular paragraph.
		var pLines []string
		for i < n {
			l := lines[i]
			if strings.TrimSpace(l) == "" {
				break
			}
			if len(pLines) > 0 {
				if isSetextUnderline(l, '=') {
					txt := strings.TrimSpace(strings.Join(pLines, " "))
					fmt.Fprintf(b, `<h1 id="%s">%s</h1>`+"\n", html.EscapeString(slugify(txt)), renderInline(txt))
					pLines = nil
					i++
					break
				}
				if isSetextUnderline(l, '-') {
					txt := strings.TrimSpace(strings.Join(pLines, " "))
					fmt.Fprintf(b, `<h2 id="%s">%s</h2>`+"\n", html.EscapeString(slugify(txt)), renderInline(txt))
					pLines = nil
					i++
					break
				}
				if startsBlock(l) {
					break
				}
			}
			pLines = append(pLines, l)
			i++
		}
		if len(pLines) > 0 {
			b.WriteString("<p>")
			for idx, pl := range pLines {
				if idx > 0 {
					prev := pLines[idx-1]
					if strings.HasSuffix(prev, "  ") || strings.HasSuffix(prev, `\`) {
						b.WriteString("<br>\n")
					} else {
						b.WriteByte('\n')
					}
				}
				clean := pl
				if idx < len(pLines)-1 && strings.HasSuffix(clean, `\`) {
					clean = strings.TrimSuffix(clean, `\`)
				}
				b.WriteString(renderInline(strings.TrimRight(clean, " ")))
			}
			b.WriteString("</p>\n")
		}
	}
}

func isHTMLBlockStart(line string) bool {
	m := reHTMLTagLine.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	tag := strings.ToLower(m[1])
	if !htmlBlockTags[tag] {
		return false
	}
	// For inline-capable tags like <a> or <img> or <br>, only treat as an HTML
	// block if the line consists purely of HTML tags (e.g. a standalone badge
	// link `<a href="..."><img ...></a>`), not prose starting with `<a href`.
	if tag == "a" || tag == "img" || tag == "br" {
		trimmed := strings.TrimSpace(line)
		return strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">")
	}
	return true
}

func startsBlock(line string) bool {
	return reFence.MatchString(line) ||
		reHeading.MatchString(line) ||
		reHR.MatchString(line) ||
		reULItem.MatchString(line) ||
		reOLItem.MatchString(line) ||
		reHTMLComment.MatchString(line) ||
		isHTMLBlockStart(line) ||
		(strings.HasPrefix(strings.TrimLeft(line, " "), ">") && leadingSpaces(line) <= 3)
}

func isClosingFence(line string, ch byte, minLen int) bool {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < minLen {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != ch {
			return false
		}
	}
	return true
}

func isSetextUnderline(line string, ch byte) bool {
	if leadingSpaces(line) > 3 {
		return false
	}
	t := strings.TrimSpace(line)
	if len(t) == 0 {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != ch {
			return false
		}
	}
	return true
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func isTableHeader(headerLine, sepLine string) bool {
	if !strings.Contains(headerLine, "|") || !strings.Contains(sepLine, "|") {
		return false
	}
	sepCells := splitTableRow(sepLine)
	if len(sepCells) == 0 {
		return false
	}
	for _, c := range sepCells {
		if !reTableSepCell.MatchString(strings.TrimSpace(c)) {
			return false
		}
	}
	return true
}

func splitTableRow(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	var cells []string
	var cur strings.Builder
	escaped := false
	for i := 0; i < len(t); i++ {
		ch := t[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

func parseTableAligns(sepLine string) []string {
	cells := splitTableRow(sepLine)
	aligns := make([]string, len(cells))
	for i, c := range cells {
		c = strings.TrimSpace(c)
		left := strings.HasPrefix(c, ":")
		right := strings.HasSuffix(c, ":")
		switch {
		case left && right:
			aligns[i] = "center"
		case right:
			aligns[i] = "right"
		case left:
			aligns[i] = "left"
		}
	}
	return aligns
}

func renderTable(b *strings.Builder, headers, aligns []string, rows [][]string) {
	b.WriteString("<table>\n<thead>\n<tr>")
	for i, h := range headers {
		if i < len(aligns) && aligns[i] != "" {
			fmt.Fprintf(b, `<th align="%s">%s</th>`, aligns[i], renderInline(h))
		} else {
			fmt.Fprintf(b, "<th>%s</th>", renderInline(h))
		}
	}
	b.WriteString("</tr>\n</thead>\n<tbody>\n")
	for _, row := range rows {
		b.WriteString("<tr>")
		cols := max(len(headers), len(row))
		for i := 0; i < cols; i++ {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			if i < len(aligns) && aligns[i] != "" {
				fmt.Fprintf(b, `<td align="%s">%s</td>`, aligns[i], renderInline(cell))
			} else {
				fmt.Fprintf(b, "<td>%s</td>", renderInline(cell))
			}
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</tbody>\n</table>\n")
}

func renderList(b *strings.Builder, lines []string, start int) int {
	ordered := reOLItem.MatchString(lines[start])
	tag := "ul"
	if ordered {
		tag = "ol"
	}
	fmt.Fprintf(b, "<%s>\n", tag)
	i := start
	n := len(lines)
	for i < n {
		line := lines[i]
		var body string
		var baseIndent int
		if ordered {
			m := reOLItem.FindStringSubmatch(line)
			if m == nil {
				break
			}
			baseIndent = len(m[1]) + len(m[2]) + len(m[3]) + 1
			body = m[4]
		} else {
			m := reULItem.FindStringSubmatch(line)
			if m == nil {
				break
			}
			baseIndent = len(m[1]) + 2
			body = m[3]
		}
		i++
		var itemLines []string
		itemLines = append(itemLines, body)
		for i < n {
			l := lines[i]
			if strings.TrimSpace(l) == "" {
				// Look ahead: if next non-empty line is indented >= baseIndent, keep in item.
				if i+1 < n && leadingSpaces(lines[i+1]) >= baseIndent {
					itemLines = append(itemLines, "")
					i++
					continue
				}
				break
			}
			if leadingSpaces(l) >= baseIndent {
				itemLines = append(itemLines, l[min(baseIndent, len(l)):])
				i++
				continue
			}
			if (ordered && reOLItem.MatchString(l)) || (!ordered && reULItem.MatchString(l)) {
				break
			}
			if startsBlock(l) {
				break
			}
			itemLines = append(itemLines, strings.TrimSpace(l))
			i++
		}

		// Task list checkbox check.
		isTask := false
		checked := false
		if !ordered && len(itemLines) > 0 {
			if tm := reTaskPrefix.FindStringSubmatch(itemLines[0]); tm != nil {
				isTask = true
				checked = tm[1] == "x" || tm[1] == "X"
				itemLines[0] = tm[2]
			}
		}

		if isTask {
			b.WriteString(`<li class="task-list-item"><input type="checkbox" disabled`)
			if checked {
				b.WriteString(" checked")
			}
			b.WriteString("> ")
		} else {
			b.WriteString("<li>")
		}

		// Check if the item has nested blocks (sublists, blank lines, etc.).
		hasSub := false
		for _, il := range itemLines[1:] {
			if strings.TrimSpace(il) == "" || startsBlock(il) {
				hasSub = true
				break
			}
		}
		if hasSub {
			b.WriteString(renderInline(itemLines[0]))
			b.WriteByte('\n')
			renderBlocks(b, itemLines[1:])
		} else {
			b.WriteString(renderInline(strings.Join(itemLines, " ")))
		}
		b.WriteString("</li>\n")

		// Skip a single blank line between loose list items of the same list.
		if i < n && strings.TrimSpace(lines[i]) == "" && i+1 < n {
			if (ordered && reOLItem.MatchString(lines[i+1])) || (!ordered && reULItem.MatchString(lines[i+1])) {
				i++
			}
		}
	}
	fmt.Fprintf(b, "</%s>\n", tag)
	return i
}

// renderInline converts inline Markdown (code spans, images, links, bold,
// italic, strikethrough, autolinks, and inline raw HTML) into HTML.
func renderInline(s string) string {
	var b strings.Builder
	n := len(s)
	i := 0
	for i < n {
		ch := s[i]

		// Backslash escape for ASCII punctuation.
		if ch == '\\' && i+1 < n && isASCIIPunct(s[i+1]) {
			b.WriteString(html.EscapeString(string(s[i+1])))
			i += 2
			continue
		}

		// Inline code span (`...` or ``...``).
		if ch == '`' {
			ticks := 0
			for i+ticks < n && s[i+ticks] == '`' {
				ticks++
			}
			delim := s[i : i+ticks]
			if end := strings.Index(s[i+ticks:], delim); end >= 0 {
				code := s[i+ticks : i+ticks+end]
				if len(code) >= 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
					code = code[1 : len(code)-1]
				}
				b.WriteString("<code>")
				b.WriteString(html.EscapeString(code))
				b.WriteString("</code>")
				i += ticks + end + ticks
				continue
			}
			b.WriteString(delim)
			i += ticks
			continue
		}

		// Inline HTML tag or autolink (<...>).
		if ch == '<' {
			if end := strings.IndexByte(s[i:], '>'); end > 1 {
				inside := s[i+1 : i+end]
				// Autolink: <https://...> or <http://...> or <mailto:...>
				if strings.HasPrefix(inside, "http://") || strings.HasPrefix(inside, "https://") {
					u := html.EscapeString(inside)
					fmt.Fprintf(&b, `<a href="%s">%s</a>`, u, u)
					i += end + 1
					continue
				}
				if strings.HasPrefix(inside, "mailto:") {
					u := html.EscapeString(inside)
					label := html.EscapeString(strings.TrimPrefix(inside, "mailto:"))
					fmt.Fprintf(&b, `<a href="%s">%s</a>`, u, label)
					i += end + 1
					continue
				}
				// Inline raw HTML tag or comment.
				if looksLikeHTMLTag(inside) {
					b.WriteString(sanitizeRawHTML(s[i : i+end+1]))
					i += end + 1
					continue
				}
			}
		}

		// Image ![alt](src "title").
		if ch == '!' && i+1 < n && s[i+1] == '[' {
			if alt, dest, title, nextIdx, ok := parseLinkOrImage(s, i+1); ok {
				if isSafeURL(dest) {
					fmt.Fprintf(&b, `<img src="%s" alt="%s"`, html.EscapeString(dest), html.EscapeString(alt))
					if title != "" {
						fmt.Fprintf(&b, ` title="%s"`, html.EscapeString(title))
					}
					b.WriteByte('>')
				}
				i = nextIdx
				continue
			}
		}

		// Link [text](href "title").
		if ch == '[' {
			if label, dest, title, nextIdx, ok := parseLinkOrImage(s, i); ok {
				if isSafeURL(dest) {
					fmt.Fprintf(&b, `<a href="%s"`, html.EscapeString(dest))
					if title != "" {
						fmt.Fprintf(&b, ` title="%s"`, html.EscapeString(title))
					}
					fmt.Fprintf(&b, ">%s</a>", renderInline(label))
				} else {
					b.WriteString(renderInline(label))
				}
				i = nextIdx
				continue
			}
		}

		// Strikethrough ~~text~~.
		if ch == '~' && i+1 < n && s[i+1] == '~' {
			if end := strings.Index(s[i+2:], "~~"); end > 0 {
				b.WriteString("<del>")
				b.WriteString(renderInline(s[i+2 : i+2+end]))
				b.WriteString("</del>")
				i += 4 + end
				continue
			}
		}

		// Bold+Italic ***text*** or ___text___.
		if (ch == '*' || ch == '_') && i+2 < n && s[i+1] == ch && s[i+2] == ch {
			delim := s[i : i+3]
			if end := strings.Index(s[i+3:], delim); end > 0 {
				b.WriteString("<strong><em>")
				b.WriteString(renderInline(s[i+3 : i+3+end]))
				b.WriteString("</em></strong>")
				i += 6 + end
				continue
			}
		}

		// Bold **text** or __text__.
		if (ch == '*' || ch == '_') && i+1 < n && s[i+1] == ch {
			if ch == '_' && i > 0 && isWordByte(s[i-1]) {
				b.WriteByte(ch)
				i++
				continue
			}
			delim := s[i : i+2]
			if end := strings.Index(s[i+2:], delim); end > 0 {
				b.WriteString("<strong>")
				b.WriteString(renderInline(s[i+2 : i+2+end]))
				b.WriteString("</strong>")
				i += 4 + end
				continue
			}
		}

		// Italic *text* or _text_.
		if ch == '*' || ch == '_' {
			if ch == '_' && i > 0 && isWordByte(s[i-1]) {
				b.WriteByte(ch)
				i++
				continue
			}
			if i+1 < n && s[i+1] != ' ' && s[i+1] != ch {
				if end := findClosingEmphasis(s, i+1, ch); end > i+1 {
					b.WriteString("<em>")
					b.WriteString(renderInline(s[i+1 : end]))
					b.WriteString("</em>")
					i = end + 1
					continue
				}
			}
		}

		// Regular character (HTML-escaped).
		switch ch {
		case '&':
			// Preserve existing HTML entities like &amp;, &nbsp;, &#123;, &#x1F;.
			if entEnd := matchEntity(s[i:]); entEnd > 0 {
				b.WriteString(s[i : i+entEnd])
				i += entEnd
				continue
			}
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(ch)
		}
		i++
	}
	return b.String()
}

func parseLinkOrImage(s string, openBracket int) (label, dest, title string, nextIdx int, ok bool) {
	depth := 0
	closeBracket := -1
	for i := openBracket; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '[' {
			depth++
		} else if s[i] == ']' {
			depth--
			if depth == 0 {
				closeBracket = i
				break
			}
		}
	}
	if closeBracket < 0 || closeBracket+1 >= len(s) || s[closeBracket+1] != '(' {
		return "", "", "", 0, false
	}
	label = s[openBracket+1 : closeBracket]
	pDepth := 0
	closeParen := -1
	for i := closeBracket + 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '(' {
			pDepth++
		} else if s[i] == ')' {
			pDepth--
			if pDepth == 0 {
				closeParen = i
				break
			}
		}
	}
	if closeParen < 0 {
		return "", "", "", 0, false
	}
	inner := strings.TrimSpace(s[closeBracket+2 : closeParen])
	dest, title = splitDestTitle(inner)
	return label, dest, title, closeParen + 1, true
}

func splitDestTitle(inner string) (dest, title string) {
	if inner == "" {
		return "", ""
	}
	if strings.HasPrefix(inner, "<") {
		if end := strings.IndexByte(inner, '>'); end > 0 {
			dest = inner[1:end]
			rest := strings.TrimSpace(inner[end+1:])
			title = unquoteTitle(rest)
			return dest, title
		}
	}
	for i := 0; i < len(inner); i++ {
		if inner[i] == ' ' || inner[i] == '\t' {
			dest = inner[:i]
			title = unquoteTitle(strings.TrimSpace(inner[i+1:]))
			return dest, title
		}
	}
	return inner, ""
}

func unquoteTitle(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func findClosingEmphasis(s string, from int, ch byte) int {
	for i := from; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == ch && s[i-1] != ' ' {
			if ch == '_' && i+1 < len(s) && isWordByte(s[i+1]) {
				continue
			}
			return i
		}
	}
	return -1
}

func looksLikeHTMLTag(inside string) bool {
	if inside == "" {
		return false
	}
	if strings.HasPrefix(inside, "!--") && strings.HasSuffix(inside, "--") {
		return true
	}
	idx := 0
	if inside[0] == '/' {
		idx = 1
	}
	if idx >= len(inside) {
		return false
	}
	c := inside[idx]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func sanitizeRawHTML(raw string) string {
	s := reScriptBlock.ReplaceAllString(raw, "")
	s = reScriptTag.ReplaceAllString(s, "")
	s = reEventAttr.ReplaceAllString(s, "")
	s = reJSAttrURL.ReplaceAllString(s, `$1="#"`)
	return s
}

func isSafeURL(u string) bool {
	low := strings.ToLower(strings.TrimSpace(u))
	return !strings.HasPrefix(low, "javascript:") && !strings.HasPrefix(low, "vbscript:")
}

func matchEntity(s string) int {
	if len(s) < 3 || s[0] != '&' {
		return 0
	}
	for i := 1; i < len(s) && i <= 12; i++ {
		if s[i] == ';' {
			if i >= 2 {
				return i + 1
			}
			return 0
		}
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '#') {
			return 0
		}
	}
	return 0
}

func isASCIIPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

func isWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func slugify(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevDash = false
		case r == ' ' || r == '-' || r == '_':
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.TrimRight(b.String(), "-")
}
