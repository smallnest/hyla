//go:build darwin && !ios

package winrec

import (
	"sync"
	"testing"
	"time"

	"github.com/ebitengine/purego"

	"hyla/internal/sck"
)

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

func TestDarwinAutoreleasePoolPinsOSThread(t *testing.T) {
	if err := loadSCK(); err != nil {
		t.Fatalf("loadSCK failed: %v", err)
	}
	sysLib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatalf("dlopen libSystem failed: %v", err)
	}
	var pthreadSelf func() uintptr
	purego.RegisterLibFunc(&pthreadSelf, sysLib, "pthread_self")

	const workers = 16
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			defer sck.EnterAutoreleasePool()()

			tidBefore := pthreadSelf()
			_ = sck.NSDict(sck.NSString("winrec-pool-test"), sck.NSInt(42))

			done := make(chan struct{})
			go func() {
				time.Sleep(time.Millisecond)
				close(done)
			}()
			<-done

			if tidAfter := pthreadSelf(); tidAfter != tidBefore {
				t.Errorf("OS thread changed inside autorelease pool: before=%#x after=%#x", tidBefore, tidAfter)
			}
		}()
	}
	wg.Wait()
}
