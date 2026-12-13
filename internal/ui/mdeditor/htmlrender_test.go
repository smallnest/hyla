package mdeditor

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hyla/internal/ui/theme"
)

func TestRenderHTMLRawHTMLBlocks(t *testing.T) {
	src := `<p align="center">
  <img src="resources/icon.png" width="128" height="128" alt="Hyla">
</p>

<h1 align="center">Hyla</h1>

<p align="center">
  <b>A terminal for coding agents, on macOS, Windows and Linux.</b><br>
  Sessions that outlive the window. Agents that work in parallel.<br>
  Guardrails that keep parallel work safe.
</p>

<p align="center">
  <img src="docs/images/readme/hero.jpg" alt="Hyla: the session sidebar on the left, a Claude Code session in the middle, the Files panel on the right">
</p>

## Getting Started

Press <kbd>⌘S</kbd> to save **changes** and visit [Hyla](https://example.com).
`
	got := RenderHTML(src)

	for _, want := range []string{
		`<p align="center">`,
		`<img src="resources/icon.png" width="128" height="128" alt="Hyla">`,
		`<h1 align="center">Hyla</h1>`,
		`<b>A terminal for coding agents, on macOS, Windows and Linux.</b><br>`,
		`<img src="docs/images/readme/hero.jpg"`,
		`<h2 id="getting-started">Getting Started</h2>`,
		`<kbd>⌘S</kbd>`,
		`<strong>changes</strong>`,
		`<a href="https://example.com">Hyla</a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("RenderHTML missing %q\nfull output:\n%s", want, got)
		}
	}
	if strings.Contains(got, "&lt;p align=") || strings.Contains(got, "&lt;img ") {
		t.Errorf("raw HTML was escaped instead of rendered:\n%s", got)
	}
}

func TestRenderHTMLGFMAndSanitization(t *testing.T) {
	src := "```go\nfmt.Println(\"<ok>\")\n```\n\n" +
		"| Name | Score |\n| :--- | ---: |\n| A | 10 |\n\n" +
		"- [x] Done\n- [ ] Todo\n\n" +
		"<script>alert(1)</script>\n" +
		`<div onclick="evil()"><a href="javascript:alert(2)">click</a></div>` + "\n"

	got := RenderHTML(src)
	for _, want := range []string{
		`<pre><code class="language-go">fmt.Println(&#34;&lt;ok&gt;&#34;)</code></pre>`,
		`<th align="left">Name</th><th align="right">Score</th>`,
		`<td align="left">A</td><td align="right">10</td>`,
		`<input type="checkbox" disabled checked> Done`,
		`<input type="checkbox" disabled> Todo`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, bad := range []string{"<script", "alert(1)", "onclick=", "javascript:alert"} {
		if strings.Contains(strings.ToLower(got), bad) {
			t.Errorf("unsanitized %q remained in:\n%s", bad, got)
		}
	}
}

func TestServePreviewHTTPAndRelativeAssets(t *testing.T) {
	dir := t.TempDir()
	imgDir := filepath.Join(dir, "resources")
	if err := os.MkdirAll(imgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pngBytes := []byte("\x89PNG\r\n\x1a\nfake-png-data")
	if err := os.WriteFile(filepath.Join(imgDir, "icon.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	doc := newPreviewDoc(filepath.Join(dir, "README.md"), false)
	defer (&webPreview{doc: doc}).close()

	doc.mu.Lock()
	doc.html = RenderHTML(`<p align="center"><img src="resources/icon.png" width="128"></p>`)
	doc.css = previewThemeCSS(&theme.Dark, 14)
	doc.mu.Unlock()

	// 1. Main HTML document.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, PreviewScheme+"://"+doc.id+"/", nil)
	servePreviewHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `<base href="`+PreviewScheme+`://`+doc.id+`/">`) {
		t.Errorf("HTML missing base href:\n%s", body)
	}
	if !strings.Contains(body, `<img src="resources/icon.png" width="128">`) {
		t.Errorf("HTML missing embedded img tag:\n%s", body)
	}

	// 2. Relative image asset.
	recImg := httptest.NewRecorder()
	reqImg := httptest.NewRequest(http.MethodGet, PreviewScheme+"://"+doc.id+"/resources/icon.png", nil)
	servePreviewHTTP(recImg, reqImg)
	if recImg.Code != http.StatusOK {
		t.Fatalf("GET /resources/icon.png status = %d, want 200", recImg.Code)
	}
	if ct := recImg.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if recImg.Body.String() != string(pngBytes) {
		t.Errorf("image bytes mismatch")
	}
}
