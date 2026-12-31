package client

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"hyla/internal/appdir"
)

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
