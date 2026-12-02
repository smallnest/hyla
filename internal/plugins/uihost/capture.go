package uihost

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// allowPluginCapture reports whether a plugin page may use the devices it
// asked for. The origin must be that plugin's own hylaplugin:// page, and
// every device must be the camera or the microphone.
func allowPluginCapture(pluginID, origin string, kinds []string) bool {
	if pluginID == "" || len(kinds) == 0 {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Port() != "" {
		return false
	}
	if !strings.EqualFold(u.Scheme, WebScheme) || !strings.EqualFold(u.Hostname(), pluginID) {
		return false
	}
	for _, k := range kinds {
		if k != "camera" && k != "microphone" {
			return false
		}
	}
	return true
}

// allowPluginDownload reports whether a plugin page may save a file.
// A recording is a blob URL rooted at this plugin's own origin (or opaque
// null/ origin emitted by some WebViews for custom schemes), or a file served
// by the plugin itself. Any other origin is denied.
func allowPluginDownload(pluginID, downloadURL string) bool {
	if pluginID == "" {
		return false
	}
	u, err := url.Parse(downloadURL)
	if err != nil || u.User != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "blob":
		inner := u.Opaque
		if inner == "" {
			inner = strings.TrimPrefix(downloadURL, "blob:")
		}
		if strings.HasPrefix(strings.ToLower(inner), "null/") {
			return len(inner) > len("null/")
		}
		iu, err := url.Parse(inner)
		if err != nil || iu.User != nil || iu.Port() != "" {
			return false
		}
		return strings.EqualFold(iu.Scheme, WebScheme) && strings.EqualFold(iu.Hostname(), pluginID)
	case WebScheme:
		return u.Port() == "" && strings.EqualFold(u.Hostname(), pluginID)
	default:
		return false
	}
}

// grantMediaCapture lets one plugin page use the camera and microphone,
// save a recording into Downloads, and receive download.done notices.
// Other permissions and other downloads stay denied.
func grantMediaCapture(pg *mygo.Page, pluginID, slotID string, emitFn func(*mygo.Page, WebEventPayload) error) {
	if emitFn == nil {
		emitFn = PluginWebEvent.EmitPage
	}
	pg.SetPermissionHandler(func(req mygo.PermissionRequest) bool {
		kinds := make([]string, len(req.Permissions))
		for i, perm := range req.Permissions {
			kinds[i] = string(perm)
		}
		return allowPluginCapture(pluginID, req.Origin, kinds)
	})
	pg.OnWillDownload(func(e *mygo.DownloadEvent) {
		if !allowPluginDownload(pluginID, e.URL) {
			e.PreventDefault()
		}
	})
	pg.OnDownloadDone(func(d *mygo.Download) {
		if d == nil {
			return
		}
		name := ""
		if d.Path != "" {
			name = filepath.Base(d.Path)
		}
		errText := ""
		if d.Err != nil {
			errText = d.Err.Error()
		}
		raw, _ := json.Marshal(map[string]any{
			"url":   d.URL,
			"name":  name,
			"ok":    d.Err == nil,
			"error": errText,
		})
		_ = emitFn(pg, WebEventPayload{
			Event:  "download.done",
			SlotID: slotID,
			Data:   string(raw),
		})
	})
}
