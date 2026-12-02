//go:build darwin && !ios

package winrec

import "testing"

func TestDarwinScreenCaptureKitLoad(t *testing.T) {
	if err := loadSCK(); err != nil {
		t.Fatalf("loadSCK failed: %v", err)
	}
	if err := loadDelegateClass(); err != nil {
		t.Fatalf("loadDelegateClass failed: %v", err)
	}
	if !Supported() {
		t.Fatal("expected Supported() == true on darwin")
	}
	_ = HasPermission()
	if _, _, err := WindowInfo(0); err == nil {
		t.Fatal("expected WindowInfo(0) to return an error")
	}
}
