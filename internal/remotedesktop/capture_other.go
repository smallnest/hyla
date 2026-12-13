//go:build !darwin || ios

package remotedesktop

// CaptureConfig configures a native screen capture session.
type CaptureConfig struct {
	DisplayIndex int
	FPS          int
	Bitrate      int
	JPEGQuality  int
	MaxWidth     int
	Codec        string // "h264" or "jpeg"
	OnFrame      func(typ byte, ptsUs uint64, data []byte)
	OnConfig     func(spsPPS []byte)
	OnError      func(err error)
}

// Session represents a running native screen capture & encoding session.
type Session struct{}

// ListDisplays returns available displays on this host.
func ListDisplays() ([]DisplayInfo, error) { return nil, ErrUnsupportedPlatform }

// HasScreenPermission reports whether screen recording permission is granted.
func HasScreenPermission() bool { return false }

// HasInputPermission reports whether accessibility/input injection permission is granted.
func HasInputPermission() bool { return false }

// StartCapture starts a native screen capture session.
func StartCapture(cfg CaptureConfig) (*Session, HelloPayload, error) {
	return nil, HelloPayload{}, ErrUnsupportedPlatform
}

// RequestKeyFrame asks the video encoder to emit a keyframe on the next frame.
func (s *Session) RequestKeyFrame() {}

// Close stops the capture session and releases resources.
func (s *Session) Close() {}

// InjectMouseMove moves the cursor to normalized coordinates within the active display.
func InjectMouseMove(display DisplayInfo, m MouseMove) {}

// InjectMouseButton injects a mouse button press or release.
func InjectMouseButton(display DisplayInfo, b MouseButton) {}

// InjectMouseWheel injects a scroll wheel event.
func InjectMouseWheel(display DisplayInfo, w MouseWheel) {}

// InjectKey injects a keyboard key press or release.
func InjectKey(k KeyEvent) {}

// InjectText types a UTF-8 string into the active application.
func InjectText(text string) {}

// ReadClipboard returns the current host clipboard text.
func ReadClipboard() string { return "" }

// WriteClipboard writes UTF-8 text to the host clipboard.
func WriteClipboard(text string) {}
