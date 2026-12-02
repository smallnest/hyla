package winrec

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVideoDimensions(t *testing.T) {
	tests := []struct {
		name           string
		pw, ph, scale  float64
		wantW, wantH   int
	}{
		{"retina standard", 1180, 760, 2, 2360, 1520},
		{"odd points rounded even", 801, 501, 1, 800, 500},
		{"default scale when zero", 1000, 500, 0, 2000, 1000},
		{"capped at 4K keeping aspect", 3000, 2000, 2, 3240, 2160},
		{"ultra wide capped at 3840", 2560, 1000, 2, 3840, 1500},
		{"minimum clamped to 64", 10, 12, 1, 64, 64},
		{"zero dimensions fallback", 0, 0, 2, 1280, 720},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w, h := videoDimensions(tc.pw, tc.ph, tc.scale)
			if w != tc.wantW || h != tc.wantH {
				t.Fatalf("videoDimensions(%v, %v, %v) = (%d, %d), want (%d, %d)",
					tc.pw, tc.ph, tc.scale, w, h, tc.wantW, tc.wantH)
			}
			if w%2 != 0 || h%2 != 0 {
				t.Fatalf("expected even dimensions, got (%d, %d)", w, h)
			}
		})
	}
}

func TestVideoBitrate(t *testing.T) {
	if got := videoBitrate(640, 480, 30); got != 4_000_000 {
		t.Fatalf("small resolution bitrate = %d, want 4000000", got)
	}
	if got := videoBitrate(3840, 2160, 60); got != 20_000_000 {
		t.Fatalf("4K60 bitrate = %d, want 20000000", got)
	}
	if got := videoBitrate(1920, 1080, 30); got != 7_776_000 {
		t.Fatalf("1080p30 bitrate = %d, want 7776000", got)
	}
}

func TestFormatElapsed(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{-2 * time.Second, "00:00"},
		{0, "00:00"},
		{9 * time.Second, "00:09"},
		{65 * time.Second, "01:05"},
		{3661 * time.Second, "01:01:01"},
	}
	for _, tc := range tests {
		if got := FormatElapsed(tc.d); got != tc.want {
			t.Errorf("FormatElapsed(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestDefaultOutputPath(t *testing.T) {
	ts := time.Date(2026, 12, 2, 12, 34, 56, 0, time.Local)
	p := DefaultOutputPath(ts)
	if filepath.Base(p) != "hyla-window-20261202-123456.mp4" {
		t.Fatalf("unexpected filename: %q", p)
	}
	if !strings.HasSuffix(p, ".mp4") {
		t.Fatalf("expected .mp4 suffix, got %q", p)
	}
}
