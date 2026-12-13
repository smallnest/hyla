// Package remotedesktop implements a lightweight, hardware-accelerated remote
// desktop host and browser viewer designed to run over Hyla's BeaconTower E2EE
// multiplexed streams ("desktop" service) and HylaPocket's web interface.
package remotedesktop

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Frame types exchanged on the binary remote desktop stream.
// Host -> Viewer: 0x01..0x0F. Viewer -> Host: 0x10..0x1F.
const (
	FrameHello         byte = 0x01 // JSON HelloPayload
	FrameVideoConfig   byte = 0x02 // H.264 Annex-B SPS/PPS parameter sets
	FrameVideoKeyframe byte = 0x03 // [8B uint64 ptsUs][Annex-B H.264 IDR payload]
	FrameVideoDelta    byte = 0x04 // [8B uint64 ptsUs][Annex-B H.264 delta payload]
	FrameVideoJPEG     byte = 0x05 // [8B uint64 ptsUs][JPEG image bytes]
	FrameClipboard     byte = 0x06 // UTF-8 clipboard text
	FrameError         byte = 0x07 // UTF-8 error message
	FramePong          byte = 0x08 // [8B uint64 client timestamp ms]

	CtrlMouseMove       byte = 0x10 // JSON MouseMove
	CtrlMouseButton     byte = 0x11 // JSON MouseButton
	CtrlMouseWheel      byte = 0x12 // JSON MouseWheel
	CtrlKey             byte = 0x13 // JSON KeyEvent
	CtrlText            byte = 0x14 // UTF-8 text to type
	CtrlClipboard       byte = 0x15 // UTF-8 clipboard text to set on host
	CtrlRequestKeyFrame byte = 0x16 // empty payload
	CtrlConfig          byte = 0x17 // JSON ClientConfig
	CtrlPing            byte = 0x18 // [8B uint64 client timestamp ms]
)

// MaxFramePayload caps a single binary frame payload at 16 MiB.
const MaxFramePayload = 16 << 20

// ErrUnsupportedPlatform is returned on platforms without native capture support.
var ErrUnsupportedPlatform = errors.New("remotedesktop: screen capture is not supported on this platform")

// DisplayInfo describes an available display on the host.
type DisplayInfo struct {
	Index  int     `json:"index"`
	ID     uint32  `json:"id"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Scale  float64 `json:"scale"`
}

// HelloPayload is sent by the host upon connection or display reconfiguration.
type HelloPayload struct {
	Hostname      string        `json:"hostname"`
	OS            string        `json:"os"`
	Width         int           `json:"width"`
	Height        int           `json:"height"`
	Scale         float64       `json:"scale"`
	FPS           int           `json:"fps"`
	Codec         string        `json:"codec"` // "h264" or "jpeg"
	DisplayIndex  int           `json:"displayIndex"`
	Displays      []DisplayInfo `json:"displays,omitempty"`
	HasScreenPerm bool          `json:"hasScreenPerm"`
	HasInputPerm  bool          `json:"hasInputPerm"`
}

// ClientConfig is sent by the viewer to negotiate codec, frame rate, quality, or display.
type ClientConfig struct {
	Codec        string `json:"codec,omitempty"`        // "h264" or "jpeg"
	FPS          int    `json:"fps,omitempty"`          // 1..60
	Bitrate      int    `json:"bitrate,omitempty"`      // bits/sec for H.264
	JPEGQuality  int    `json:"jpegQuality,omitempty"`  // 20..95 for JPEG
	MaxWidth     int    `json:"maxWidth,omitempty"`     // optional cap for bandwidth
	DisplayIndex *int   `json:"displayIndex,omitempty"` // optional display switch
}

// MouseMove carries normalized [0,1] cursor coordinates.
type MouseMove struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// MouseButton carries a normalized mouse press/release event.
type MouseButton struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Button int     `json:"button"` // 0=left, 1=middle, 2=right
	Down   bool    `json:"down"`
	Clicks int     `json:"clicks,omitempty"`
}

// MouseWheel carries a scroll wheel event at normalized coordinates.
type MouseWheel struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
}

// KeyEvent carries a keyboard press/release event using browser KeyboardEvent.code.
type KeyEvent struct {
	Code  string `json:"code"`
	Key   string `json:"key,omitempty"`
	Down  bool   `json:"down"`
	Shift bool   `json:"shift,omitempty"`
	Ctrl  bool   `json:"ctrl,omitempty"`
	Alt   bool   `json:"alt,omitempty"`
	Meta  bool   `json:"meta,omitempty"`
}

// Frame is a single length-prefixed message on the remote desktop wire.
type Frame struct {
	Type    byte
	Payload []byte
}

// EncodeFrame packs typ and payload into [1B type][4B big-endian len][payload].
func EncodeFrame(typ byte, payload []byte) []byte {
	out := make([]byte, 5+len(payload))
	out[0] = typ
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	copy(out[5:], payload)
	return out
}

// DecodeFrame unpacks a binary message produced by EncodeFrame.
func DecodeFrame(raw []byte) (Frame, error) {
	if len(raw) < 5 {
		return Frame{}, io.ErrUnexpectedEOF
	}
	n := binary.BigEndian.Uint32(raw[1:5])
	if int(n) > MaxFramePayload {
		return Frame{}, fmt.Errorf("remotedesktop: frame payload %d exceeds limit", n)
	}
	if len(raw) < 5+int(n) {
		return Frame{}, io.ErrUnexpectedEOF
	}
	payload := make([]byte, n)
	copy(payload, raw[5:5+int(n)])
	return Frame{Type: raw[0], Payload: payload}, nil
}

// WriteFrame writes a single framed message to w.
func WriteFrame(w io.Writer, typ byte, payload []byte) error {
	if len(payload) > MaxFramePayload {
		return fmt.Errorf("remotedesktop: frame payload %d exceeds limit", len(payload))
	}
	var hdr [5]byte
	hdr[0] = typ
	binary.BigEndian.PutUint32(hdr[1:5], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

// ReadFrame reads a single framed message from r.
func ReadFrame(r io.Reader) (Frame, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint32(hdr[1:5])
	if int(n) > MaxFramePayload {
		return Frame{}, fmt.Errorf("remotedesktop: frame payload %d exceeds limit", n)
	}
	var payload []byte
	if n > 0 {
		payload = make([]byte, n)
		if _, err := io.ReadFull(r, payload); err != nil {
			return Frame{}, err
		}
	}
	return Frame{Type: hdr[0], Payload: payload}, nil
}

// EncodeVideoPayload prefixes a video frame payload with its 8-byte microsecond PTS.
func EncodeVideoPayload(ptsUs uint64, data []byte) []byte {
	out := make([]byte, 8+len(data))
	binary.BigEndian.PutUint64(out[:8], ptsUs)
	copy(out[8:], data)
	return out
}

// MarshalJSONFrame encodes v as JSON for use as a frame payload.
func MarshalJSONFrame(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
