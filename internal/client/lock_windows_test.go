package client

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/sys/windows"

	"hyla/internal/appdir"
)

// A hylad of an earlier version locked byte 0 of hylad.lock: during an
// upgrade, the lock of this version must not be taken beside it, or two
// hylads would run.
func TestLegacyLockHeld(t *testing.T) {
	t.Setenv("HYLA_HOME", t.TempDir())
	lock := filepath.Join(appdir.Dir(), "hylad.lock")
	legacy, err := os.OpenFile(lock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	var o windows.Overlapped
	if err := windows.LockFileEx(windows.Handle(legacy.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &o); err != nil {
		t.Fatal(err)
	}

	f, err := os.OpenFile(lock, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := lockFile(f); err == nil {
		t.Fatal("lockFile succeeded while an earlier hylad holds byte 0")
	}

	// Its lock at lockOffset was let go: once the earlier hylad goes,
	// the lock is free.
	windows.UnlockFileEx(windows.Handle(legacy.Fd()), 0, 1, 0, &o)
	if err := lockFile(f); err != nil {
		t.Fatalf("lockFile after the earlier hylad let go: %v", err)
	}
	UnlockFile(f)
}

// On Windows LockFileEx is mandatory: holding the daemon lock must not
// prevent LockedPID or namedByHylad from reading the pid written at
// offset 0 of hylad.lock.
func TestLockedPIDWhileLocked(t *testing.T) {
	t.Setenv("HYLA_HOME", t.TempDir())
	lock := filepath.Join(appdir.Dir(), "hylad.lock")
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockFile(f); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0); err != nil {
		f.Close()
		t.Fatal(err)
	}

	got, err := LockedPID()
	if err != nil {
		f.Close()
		t.Fatalf("LockedPID while locked: %v", err)
	}
	if got != os.Getpid() {
		f.Close()
		t.Fatalf("LockedPID = %d, want %d", got, os.Getpid())
	}
	if !namedByHylad(os.Getpid()) {
		f.Close()
		t.Errorf("namedByHylad(%d) = false, want true", os.Getpid())
	}

	UnlockFile(f)
	f.Close()

	got, err = LockedPID()
	if err != nil {
		t.Fatalf("LockedPID after unlock: %v", err)
	}
	if got != 0 {
		t.Errorf("LockedPID after unlock = %d, want 0", got)
	}
}
