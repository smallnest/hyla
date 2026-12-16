// Package sck holds shared macOS ScreenCaptureKit, CoreMedia, CoreGraphics,
// CoreFoundation, and Objective-C purego FFI primitives shared by winrec and
// remotedesktop.
package sck

import "structs"

// ScreenCaptureKit constants and pixel/time formats.
const (
	OutputTypeScreen     int64  = 0
	OutputTypeAudio      int64  = 1
	OutputTypeMicrophone int64  = 2

	FrameStatusComplete int = 0

	PixelFormatBGRA uint32 = 0x42475241 // kCVPixelFormatType_32BGRA ('BGRA')
	CMTimeValid     uint32 = 1
)

// CMTime mirrors CoreMedia's CMTime struct layout.
type CMTime struct {
	_         structs.HostLayout
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

// CGPoint mirrors CoreGraphics's CGPoint struct layout.
type CGPoint struct {
	_    structs.HostLayout
	X, Y float64
}

// CGSize mirrors CoreGraphics's CGSize struct layout.
type CGSize struct {
	_             structs.HostLayout
	Width, Height float64
}

// CGRect mirrors CoreGraphics's CGRect struct layout.
type CGRect struct {
	_      structs.HostLayout
	Origin CGPoint
	Size   CGSize
}
