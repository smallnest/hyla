package sck

import (
	"testing"
	"unsafe"
)

func TestLayoutSizesAndConstants(t *testing.T) {
	if got := unsafe.Sizeof(CMTime{}); got != 24 {
		t.Fatalf("CMTime size = %d, want 24", got)
	}
	if got := unsafe.Sizeof(CGPoint{}); got != 16 {
		t.Fatalf("CGPoint size = %d, want 16", got)
	}
	if got := unsafe.Sizeof(CGSize{}); got != 16 {
		t.Fatalf("CGSize size = %d, want 16", got)
	}
	if got := unsafe.Sizeof(CGRect{}); got != 32 {
		t.Fatalf("CGRect size = %d, want 32", got)
	}
	if PixelFormatBGRA != 0x42475241 {
		t.Fatalf("PixelFormatBGRA = %#x, want 0x42475241", PixelFormatBGRA)
	}
	if OutputTypeScreen != 0 || OutputTypeAudio != 1 || OutputTypeMicrophone != 2 {
		t.Fatalf("unexpected output types: %d %d %d", OutputTypeScreen, OutputTypeAudio, OutputTypeMicrophone)
	}
}
