package uihost

import "testing"

func TestAllowPluginCapture(t *testing.T) {
	const id = "hyla.camera"
	cases := []struct {
		name   string
		id     string
		origin string
		kinds  []string
		want   bool
	}{
		{"camera", id, "hylaplugin://hyla.camera", []string{"camera"}, true},
		{"microphone", id, "hylaplugin://hyla.camera", []string{"microphone"}, true},
		{"both", id, "hylaplugin://hyla.camera", []string{"camera", "microphone"}, true},
		{"host case", id, "hylaplugin://Hyla.Camera", []string{"camera"}, true},
		{"scheme case", id, "HYLAPLUGIN://hyla.camera", []string{"camera"}, true},
		{"empty kinds", id, "hylaplugin://hyla.camera", nil, false},
		{"geolocation", id, "hylaplugin://hyla.camera", []string{"geolocation"}, false},
		{"camera and geolocation", id, "hylaplugin://hyla.camera", []string{"camera", "geolocation"}, false},
		{"https", id, "https://evil.example", []string{"camera"}, false},
		{"other plugin", id, "hylaplugin://hyla.other", []string{"camera"}, false},
		{"port", id, "hylaplugin://hyla.camera:443", []string{"camera"}, false},
		{"other scheme", id, "https://hyla.camera", []string{"camera"}, false},
		{"empty plugin", "", "hylaplugin://hyla.camera", []string{"camera"}, false},
		{"empty origin", id, "", []string{"camera"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowPluginCapture(tc.id, tc.origin, tc.kinds); got != tc.want {
				t.Fatalf("allowPluginCapture(%q, %q, %v) = %v, want %v", tc.id, tc.origin, tc.kinds, got, tc.want)
			}
		})
	}
}

func TestAllowPluginDownload(t *testing.T) {
	const id = "hyla.camera"
	cases := []struct {
		name string
		id   string
		url  string
		want bool
	}{
		{"blob", id, "blob:hylaplugin://hyla.camera/clip", true},
		{"blob host case", id, "blob:hylaplugin://Hyla.Camera/clip", true},
		{"blob null origin", id, "blob:null/uuid-123", true},
		{"blob https rejected", id, "blob:https://example.com/uuid", false},
		{"blob other plugin rejected", id, "blob:hylaplugin://hyla.other/clip", false},
		{"blob port rejected", id, "blob:hylaplugin://hyla.camera:443/clip", false},
		{"blob bare rejected", id, "blob:abc", false},
		{"own file", id, "hylaplugin://hyla.camera/clip.webm", true},
		{"own file case", id, "hylaplugin://Hyla.Camera/clip.webm", true},
		{"https", id, "https://evil.example/clip.webm", false},
		{"file", id, "file:///tmp/clip.webm", false},
		{"other plugin", id, "hylaplugin://hyla.other/x", false},
		{"port", id, "hylaplugin://hyla.camera:443/x", false},
		{"empty plugin", "", "blob:hylaplugin://hyla.camera/clip", false},
		{"empty url", id, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowPluginDownload(tc.id, tc.url); got != tc.want {
				t.Fatalf("allowPluginDownload(%q, %q) = %v, want %v", tc.id, tc.url, got, tc.want)
			}
		})
	}
}
