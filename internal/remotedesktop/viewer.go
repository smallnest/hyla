package remotedesktop

import (
	_ "embed"
	"encoding/json"
	"html"
	"strings"
)

//go:embed viewer.html
var viewerHTMLTemplate string

// ViewerOptions configures the self-contained HTML5 remote desktop viewer page.
type ViewerOptions struct {
	Title    string // Page and HUD title (e.g. "mac-studio · Remote Desktop")
	WSPath   string // Relative or absolute WebSocket path (e.g. "/ws?token=..." or "/pocket/api/desktop/ws")
	Subtitle string // Transport badge label (e.g. "BeaconTower E2EE" or "Hyla Pocket")
	BackURL  string // Optional URL for a back link
}

// ViewerHTML returns a self-contained HTML5 remote desktop viewer that supports
// WebCodecs H.264 decoding with automatic Canvas JPEG fallback, full mouse/touch/
// keyboard forwarding, clipboard sync, display switching, and quality controls.
func ViewerHTML(opts ViewerOptions) string {
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = "Hyla Remote Desktop"
	}
	subtitle := strings.TrimSpace(opts.Subtitle)
	if subtitle == "" {
		subtitle = "BeaconTower E2EE"
	}
	wsPath := opts.WSPath
	if wsPath == "" {
		wsPath = "/ws"
	}

	cfgJSON, _ := json.Marshal(struct {
		Title    string `json:"title"`
		WSPath   string `json:"wsPath"`
		Subtitle string `json:"subtitle"`
		BackURL  string `json:"backUrl"`
	}{
		Title:    title,
		WSPath:   wsPath,
		Subtitle: subtitle,
		BackURL:  opts.BackURL,
	})

	repl := strings.NewReplacer(
		"__TITLE__", html.EscapeString(title),
		"__SUBTITLE__", html.EscapeString(subtitle),
		"__CONFIG_JSON__", string(cfgJSON),
	)
	return repl.Replace(viewerHTMLTemplate)
}
