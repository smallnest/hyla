package mdeditor

import (
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/ui/theme"
)

// PreviewScheme is the custom mygo protocol scheme used to render Markdown
// previews (including embedded HTML fragments and relative local images) in
// an isolated WebView.
const (
	PreviewScheme    = "hylamd"
	previewEventName = "hyla:mdpreview"
)

type mdPreviewPayload struct {
	HTML string `json:"html"`
	CSS  string `json:"css"`
}

var (
	mdPreviewEvent = mygo.NewEvent[mdPreviewPayload](previewEventName)

	previewProtoOnce sync.Once
	previewProtoErr  error

	previewDocsMu sync.RWMutex
	previewDocs   = map[string]*previewDoc{}
	previewDocSeq atomic.Uint64
)

type previewDoc struct {
	mu      sync.RWMutex
	id      string
	baseDir string
	remote  bool
	html    string
	css     string
}

type webPreview struct {
	doc          *previewDoc
	view         *mygo.WebView
	err          string
	lastBody     string
	lastThemeKey string
	loaded       atomic.Bool
}

// RegisterProtocol registers the global hylamd:// scheme handler with mygo.
// Call this once before mygo.NewWindow so Markdown preview WebViews can load
// rendered HTML and relative local assets.
func RegisterProtocol() error {
	previewProtoOnce.Do(func() {
		previewProtoErr = mygo.Protocol.HandleFunc(PreviewScheme, servePreviewHTTP)
	})
	return previewProtoErr
}

func newPreviewDoc(filePath string, remote bool) *previewDoc {
	id := fmt.Sprintf("doc-%d", previewDocSeq.Add(1))
	baseDir := ""
	if filePath != "" {
		baseDir = filepath.Dir(filePath)
	}
	doc := &previewDoc{
		id:      id,
		baseDir: baseDir,
		remote:  remote,
	}
	previewDocsMu.Lock()
	previewDocs[id] = doc
	previewDocsMu.Unlock()
	return doc
}

func (wp *webPreview) close() {
	if wp == nil {
		return
	}
	if wp.doc != nil {
		previewDocsMu.Lock()
		delete(previewDocs, wp.doc.id)
		previewDocsMu.Unlock()
	}
	if wp.view != nil && !wp.view.IsDestroyed() {
		wp.view.Destroy()
	}
	wp.view = nil
}

// ensureWebPreview creates (if needed) and syncs the WebView backing a
// Markdown editor's rendered preview. Returns nil if no native Window is
// available (e.g. headless unit tests) or WebView creation fails.
func ensureWebPreview(st *State, opt Options, pal *theme.Palette, fontSize float32, body string) *mygo.WebView {
	if opt.Window == nil {
		return nil
	}
	if st.preview == nil {
		st.preview = &webPreview{
			doc: newPreviewDoc(st.Path, opt.Remote),
		}
	}
	wp := st.preview
	wp.doc.mu.Lock()
	if st.Path != "" {
		wp.doc.baseDir = filepath.Dir(st.Path)
	}
	wp.doc.remote = opt.Remote
	wp.doc.mu.Unlock()

	themeKey := previewThemeKey(pal, fontSize)
	changed := body != wp.lastBody || themeKey != wp.lastThemeKey
	if changed || wp.doc.html == "" {
		rendered := renderPreviewFragment(body)
		css := previewThemeCSS(pal, fontSize)
		wp.lastBody = body
		wp.lastThemeKey = themeKey
		wp.doc.mu.Lock()
		wp.doc.html = rendered
		wp.doc.css = css
		wp.doc.mu.Unlock()
		if wp.view != nil && !wp.view.IsDestroyed() && wp.loaded.Load() {
			_ = mdPreviewEvent.EmitPage(wp.view.Page(), mdPreviewPayload{
				HTML: rendered,
				CSS:  css,
			})
		}
	}

	if wp.view != nil && !wp.view.IsDestroyed() {
		return wp.view
	}
	if wp.err != "" {
		return nil
	}

	wv, err := opt.Window.NewWebView(mygo.WebViewOptions{
		Page: mygo.PageOptions{
			Untrusted: true,
			DevTools:  mygo.DevToolsEnabled,
		},
	})
	if err != nil {
		wp.err = err.Error()
		return nil
	}
	wp.view = wv
	pg := wv.Page()
	doc := wp.doc

	pg.OnDidFinishLoad(func() {
		wp.loaded.Store(true)
		doc.mu.RLock()
		h, css := doc.html, doc.css
		doc.mu.RUnlock()
		_ = mdPreviewEvent.EmitPage(pg, mdPreviewPayload{HTML: h, CSS: css})
	})

	pg.OnWillNavigate(func(e *mygo.NavigateEvent) {
		u, perr := url.Parse(e.URL)
		if perr == nil && u.Scheme == PreviewScheme && u.Host == doc.id {
			return
		}
		e.PreventDefault()
		if e.UserInitiated && perr == nil && isExternalScheme(u.Scheme) {
			_ = mygo.Shell.OpenExternal(e.URL)
		}
	})

	pg.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if req.UserInitiated {
			if u, perr := url.Parse(req.URL); perr == nil && isExternalScheme(u.Scheme) {
				_ = mygo.Shell.OpenExternal(req.URL)
			}
		}
		return nil
	})

	_ = pg.LoadURL(fmt.Sprintf("%s://%s/", PreviewScheme, doc.id))
	return wp.view
}

func isExternalScheme(scheme string) bool {
	switch strings.ToLower(scheme) {
	case "http", "https", "mailto":
		return true
	default:
		return false
	}
}

func renderPreviewFragment(body string) string {
	if strings.TrimSpace(body) == "" {
		return `<p class="md-empty">Empty document</p>`
	}
	return RenderHTML(body)
}

func servePreviewHTTP(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Host)
	previewDocsMu.RLock()
	doc := previewDocs[id]
	previewDocsMu.RUnlock()
	if doc == nil {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")

	cleanPath := path.Clean("/" + r.URL.Path)
	if cleanPath == "/" {
		doc.mu.RLock()
		bodyHTML := doc.html
		themeCSS := doc.css
		doc.mu.RUnlock()

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' https: http: data: blob:; media-src 'self' https: http: data: blob:; font-src 'self' data:; object-src 'none'")
		_, _ = w.Write([]byte(buildPreviewDocument(doc.id, themeCSS, bodyHTML)))
		return
	}

	// Serve local files referenced by relative paths (e.g. resources/icon.png,
	// docs/images/readme/hero.jpg).
	doc.mu.RLock()
	baseDir := doc.baseDir
	remote := doc.remote
	doc.mu.RUnlock()
	if remote || baseDir == "" {
		http.NotFound(w, r)
		return
	}

	rel := strings.TrimPrefix(cleanPath, "/")
	target := filepath.Join(baseDir, filepath.FromSlash(rel))
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(target)
	if err != nil {
		http.Error(w, "failed reading asset", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", detectAssetMIME(target, data))
	_, _ = w.Write(data)
}

func detectAssetMIME(filePath string, data []byte) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".ico":
		return "image/x-icon"
	case ".bmp":
		return "image/bmp"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	}
	if ct := mime.TypeByExtension(filepath.Ext(filePath)); ct != "" {
		return ct
	}
	return http.DetectContentType(data)
}

func previewThemeKey(pal *theme.Palette, fontSize float32) string {
	if pal == nil {
		pal = &theme.Light
	}
	return fmt.Sprintf("%v|%v|%v|%v|%v|%.1f", pal.Dark, pal.Card, pal.Text, pal.Accent, pal.Divider, fontSize)
}

func cssRGBA(c ui.Color) string {
	return fmt.Sprintf("rgba(%d, %d, %d, %.3f)", c.R, c.G, c.B, float64(c.A)/255)
}

func previewThemeCSS(pal *theme.Palette, fontSize float32) string {
	if pal == nil {
		pal = &theme.Light
	}
	scheme := "light"
	codeBg := "rgba(0, 0, 0, 0.05)"
	if pal.Dark {
		scheme = "dark"
		codeBg = "rgba(255, 255, 255, 0.07)"
	}
	sz := max(fontSize, 14)
	return fmt.Sprintf(`:root {
  color-scheme: %s;
  --md-bg: %s;
  --md-text: %s;
  --md-muted: %s;
  --md-faint: %s;
  --md-accent: %s;
  --md-border: %s;
  --md-code-bg: %s;
  --md-font-size: %.1fpx;
}`,
		scheme,
		cssRGBA(pal.Card),
		cssRGBA(pal.Text),
		cssRGBA(pal.TextMuted),
		cssRGBA(pal.TextFaint),
		cssRGBA(pal.Accent),
		cssRGBA(pal.Divider),
		codeBg,
		sz,
	)
}

func buildPreviewDocument(docID, themeCSS, bodyHTML string) string {
	return fmt.Sprintf(`<!doctype html>
<html>
<head>
<meta charset="utf-8">
<base href="%s://%s/">
<style id="hyla-md-theme">%s</style>
<style>
* { box-sizing: border-box; }
html, body {
  margin: 0;
  padding: 0;
  background: var(--md-bg);
  color: var(--md-text);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
  font-size: var(--md-font-size);
  line-height: 1.68;
  -webkit-font-smoothing: antialiased;
}
.markdown-body {
  max-width: 780px;
  margin: 0 auto;
  padding: 24px 28px 48px;
  word-wrap: break-word;
}
.markdown-body > :first-child { margin-top: 0; }
.markdown-body h1, .markdown-body h2, .markdown-body h3,
.markdown-body h4, .markdown-body h5, .markdown-body h6 {
  margin-top: 1.4em;
  margin-bottom: 0.6em;
  font-weight: 650;
  line-height: 1.28;
}
.markdown-body h1 { font-size: 1.9em; padding-bottom: 0.25em; border-bottom: 1px solid var(--md-border); }
.markdown-body h2 { font-size: 1.45em; padding-bottom: 0.2em; border-bottom: 1px solid var(--md-border); }
.markdown-body h3 { font-size: 1.2em; }
.markdown-body h4 { font-size: 1.05em; }
.markdown-body p { margin: 0 0 0.9em; }
.markdown-body a { color: var(--md-accent); text-decoration: none; }
.markdown-body a:hover { text-decoration: underline; }
.markdown-body img {
  max-width: 100%%;
  height: auto;
  border-radius: 6px;
}
.markdown-body p[align="center"] img,
.markdown-body div[align="center"] img {
  display: inline-block;
  vertical-align: middle;
}
.markdown-body code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 0.88em;
  background: var(--md-code-bg);
  padding: 0.15em 0.38em;
  border-radius: 4px;
}
.markdown-body pre {
  margin: 0 0 1em;
  padding: 12px 14px;
  background: var(--md-code-bg);
  border: 1px solid var(--md-border);
  border-radius: 8px;
  overflow-x: auto;
  line-height: 1.5;
}
.markdown-body pre code {
  background: transparent;
  padding: 0;
  font-size: 0.86em;
}
.markdown-body blockquote {
  margin: 0 0 1em;
  padding: 0.1em 1em;
  border-left: 3px solid var(--md-accent);
  color: var(--md-muted);
}
.markdown-body blockquote > :last-child { margin-bottom: 0; }
.markdown-body ul, .markdown-body ol {
  margin: 0 0 0.9em;
  padding-left: 1.6em;
}
.markdown-body li { margin: 0.25em 0; }
.markdown-body li.task-list-item { list-style: none; margin-left: -1.2em; }
.markdown-body li.task-list-item input { margin-right: 0.45em; vertical-align: middle; }
.markdown-body hr {
  border: 0;
  border-top: 1px solid var(--md-border);
  margin: 1.4em 0;
}
.markdown-body table {
  border-collapse: collapse;
  width: 100%%;
  margin: 0 0 1em;
  overflow: auto;
  display: block;
}
.markdown-body th, .markdown-body td {
  border: 1px solid var(--md-border);
  padding: 6px 12px;
}
.markdown-body th {
  background: var(--md-code-bg);
  font-weight: 600;
}
.markdown-body kbd {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.82em;
  padding: 2px 5px;
  border: 1px solid var(--md-border);
  border-radius: 4px;
  background: var(--md-code-bg);
}
.markdown-body details {
  margin: 0 0 0.9em;
  padding: 8px 12px;
  border: 1px solid var(--md-border);
  border-radius: 8px;
}
.markdown-body summary { cursor: pointer; font-weight: 600; }
.md-alert {
  margin: 0 0 1em;
  padding: 10px 14px;
  border-left: 3px solid var(--md-accent);
  border-radius: 6px;
  background: var(--md-code-bg);
}
.md-alert-title { font-weight: 650; margin-bottom: 4px; }
.md-empty { color: var(--md-faint); }
</style>
</head>
<body>
<article id="md-root" class="markdown-body">%s</article>
<script>
(() => {
  if (window.mygo && typeof window.mygo.on === "function") {
    window.mygo.on(%q, (payload) => {
      if (!payload) return;
      if (typeof payload.css === "string") {
        const st = document.getElementById("hyla-md-theme");
        if (st) st.textContent = payload.css;
      }
      if (typeof payload.html === "string") {
        const root = document.getElementById("md-root");
        if (root) root.innerHTML = payload.html;
      }
    });
  }
})();
</script>
</body>
</html>`, PreviewScheme, docID, themeCSS, bodyHTML, previewEventName)
}
