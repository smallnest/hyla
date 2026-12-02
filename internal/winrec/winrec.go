// Package winrec captures a single application window (including embedded
// WebViews) to an MP4 file using native OS capture and encoding APIs.
package winrec

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Options configures a window recording session.
type Options struct {
	// WindowHandle is the native window pointer (NSWindow* on macOS) used to
	// resolve WindowID and backing Scale when WindowID is zero.
	WindowHandle uintptr
	// WindowID is the platform window ID (CGWindowID on macOS) resolved from
	// WindowHandle on the main thread before starting capture off-thread.
	WindowID uint32
	// Scale is the display backing scale factor (e.g. 2.0 on Retina).
	Scale float64
	// OutputPath is the destination MP4 path. When empty, DefaultOutputPath is used.
	OutputPath string
	// FPS is the target capture frame rate (defaults to 30 when <= 0).
	FPS int
	// WithMic enables microphone audio capture when supported and authorized.
	WithMic bool
	// WithAudio enables application audio capture when microphone capture is off.
	WithAudio bool
	// ShowCursor includes the mouse cursor in captured frames.
	ShowCursor bool
	// OnStop is called if the OS stops the stream unexpectedly (for example,
	// when the window closes or capture permission is revoked).
	OnStop func(error)
}

// Supported reports whether native window recording is supported on this OS.
func Supported() bool { return supported() }

// HasPermission reports whether screen recording permission is currently granted.
func HasPermission() bool { return hasPermission() }

// RequestPermission prompts the OS screen recording permission dialog if needed
// and reports whether access is granted.
func RequestPermission() bool { return requestPermission() }

// WindowInfo extracts the platform window ID and backing scale factor from a
// native window handle. On macOS this must be called on the main thread.
func WindowInfo(handle uintptr) (windowID uint32, scale float64, err error) {
	return windowInfo(handle)
}

// Start begins recording the target window to an MP4 file.
func Start(opts Options) (*Recorder, error) {
	return start(opts)
}

// Stop stops the recording, finalizes the MP4 file, and returns its path.
// Calling Stop multiple times is safe and returns the first result.
func (r *Recorder) Stop() (string, error) {
	return r.stop()
}

// OutputPath returns the destination MP4 file path.
func (r *Recorder) OutputPath() string {
	return r.outputPath()
}

// Elapsed returns the elapsed recording duration.
func (r *Recorder) Elapsed() time.Duration {
	return r.elapsed()
}

// HasMic reports whether microphone audio capture is active for this recording.
func (r *Recorder) HasMic() bool {
	return r.hasMic()
}

// DefaultOutputPath returns ~/Downloads/hyla-window-YYYYMMDD-HHMMSS.mp4, falling
// back to the home directory or os.TempDir() if Downloads does not exist.
func DefaultOutputPath(now time.Time) string {
	name := fmt.Sprintf("hyla-window-%s.mp4", now.Format("20060102-150405"))
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dl := filepath.Join(home, "Downloads")
		if st, err := os.Stat(dl); err == nil && st.IsDir() {
			return filepath.Join(dl, name)
		}
		return filepath.Join(home, name)
	}
	return filepath.Join(os.TempDir(), name)
}

// FormatElapsed formats a recording duration as MM:SS or HH:MM:SS.
func FormatElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// videoDimensions computes even pixel dimensions for H.264 encoding, capped at
// 3840x2160 while preserving aspect ratio and clamping to at least 64x64.
func videoDimensions(pointW, pointH, scale float64) (w, h int) {
	if scale <= 0 {
		scale = 2.0
	}
	pw := pointW * scale
	ph := pointH * scale
	if pw <= 0 || ph <= 0 {
		return 1280, 720
	}
	const maxW, maxH = 3840.0, 2160.0
	if pw > maxW || ph > maxH {
		ratio := min(maxW/pw, maxH/ph)
		pw *= ratio
		ph *= ratio
	}
	w = max(int(pw+0.5)&^1, 64)
	h = max(int(ph+0.5)&^1, 64)
	return w, h
}

// videoBitrate picks an H.264 target bitrate clamped to [4 Mbps, 20 Mbps].
func videoBitrate(w, h, fps int) int {
	if fps <= 0 {
		fps = 30
	}
	br := w * h * fps / 8
	return min(max(br, 4_000_000), 20_000_000)
}
