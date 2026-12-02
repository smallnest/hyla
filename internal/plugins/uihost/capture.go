package uihost

import (
	"net/url"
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
// A recording is a blob URL. A file served by the plugin itself is allowed
// too. Any other origin is not.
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
		return true
	case WebScheme:
		return u.Port() == "" && strings.EqualFold(u.Hostname(), pluginID)
	default:
		return false
	}
}

// grantMediaCapture lets one plugin page use the camera and microphone,
// and save a recording into Downloads. Other permissions and other
// downloads stay denied.
func grantMediaCapture(pg *mygo.Page, pluginID string) {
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
}
