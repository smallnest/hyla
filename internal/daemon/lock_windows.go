package daemon

import (
	"os"

	"golang.org/x/sys/windows"

	"hyla/internal/proto"
)

// lockOffset is past the pid written at offset 0 of hylad.lock: Windows
// LockFileEx locks are mandatory, so locking byte 0 prevents other
// processes (such as client.LockedPID) from reading the pid. Must match
// client.lockOffset.
const lockOffset = 0x1000

// lockFile takes an exclusive lock of f, failing when another process has
// it: a hylad of this version, at lockOffset, or one of an earlier
// version, which locked byte 0 (legacyHeld).
func lockFile(f *os.File) error {
	h := windows.Handle(f.Fd())
	o := windows.Overlapped{Offset: lockOffset}
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &o); err != nil {
		return err
	}
	if err := legacyHeld(h); err != nil {
		windows.UnlockFileEx(h, 0, 1, 0, &o)
		return err
	}
	return nil
}

// legacyHeld fails when a hylad of an earlier version holds byte 0, as it
// locked it: such a hylad, during an upgrade, does not see a lock at
// lockOffset, nor this one its. Byte 0 is only probed, and let go at
// once, as holding it would keep others from reading the pid there.
func legacyHeld(h windows.Handle) error {
	var o windows.Overlapped
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &o); err != nil {
		return err
	}
	return windows.UnlockFileEx(h, 0, 1, 0, &o)
}

// notifyStop sends to ch when someone asks the daemon to stop: Windows
// has no signals for a process without a console, so the CLI sets an
// event of the daemon's (proto.StopEvent).
func notifyStop(ch chan<- os.Signal) {
	name, err := windows.UTF16PtrFromString(proto.StopEvent(os.Getpid()))
	if err != nil {
		return
	}
	ev, err := windows.CreateEvent(nil, 1, 0, name)
	if err != nil {
		return
	}
	go func() {
		windows.WaitForSingleObject(ev, windows.INFINITE)
		ch <- os.Interrupt
	}()
}
