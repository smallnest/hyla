//go:build darwin && !ios

package sck

import (
	"testing"
)

func TestDarwinLoadAndHelpers(t *testing.T) {
	if err := Load(); err != nil {
		t.Fatalf("sck.Load failed: %v", err)
	}
	if MsgSend() == 0 || LibCF() == 0 || LibCG() == 0 || LibCM() == 0 || LibSCK() == 0 {
		t.Fatal("expected non-zero framework handles and objc_msgSend pointer")
	}

	defer EnterAutoreleasePool()()

	s := NSString("hello-sck")
	if got := GoString(s); got != "hello-sck" {
		t.Fatalf("GoString = %q, want %q", got, "hello-sck")
	}
	if got := DescribeNSError(0); got != "unknown error" {
		t.Fatalf("DescribeNSError(0) = %q, want %q", got, "unknown error")
	}
	d := NSDict(NSString("k"), NSInt(42))
	if d == 0 {
		t.Fatal("NSDict returned nil ID")
	}
}

func TestStreamConfiguration(t *testing.T) {
	if err := Load(); err != nil {
		t.Fatalf("sck.Load failed: %v", err)
	}
	defer EnterAutoreleasePool()()
	cfg, err := NewStreamConfiguration(StreamConfig{Width: 640, Height: 360, FPS: 30, QueueDepth: 3, ShowCursor: true})
	if err != nil {
		t.Fatalf("NewStreamConfiguration: %v", err)
	}
	if cfg == 0 {
		t.Fatal("NewStreamConfiguration returned nil")
	}
	Send(cfg, "release")
}
