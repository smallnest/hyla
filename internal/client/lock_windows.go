package client

import (
	"errors"
	"os"
	"strconv"

	"golang.org/x/sys/windows"
)

// lockOffset matches daemon.lockOffset: past the pid written at offset 0
// of hylad.lock so Windows mandatory byte-range locks do not block
// LockedPID from reading the pid.
const lockOffset = 0x1000

// lockFile takes the lock of f without waiting, failing when another
// process has it: the daemon's (daemon.lockFile), at lockOffset, or an
// earlier version's, which locked byte 0 (legacyHeld).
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

// legacyHeld fails when a hylad of an earlier version holds byte 0, as
// daemon.legacyHeld: byte 0 is only probed, and let go at once.
func legacyHeld(h windows.Handle) error {
	var o windows.Overlapped
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &o); err != nil {
		return err
	}
	return windows.UnlockFileEx(h, 0, 1, 0, &o)
}

// UnlockFile lets go of f's lock.
func UnlockFile(f *os.File) {
	o := windows.Overlapped{Offset: lockOffset}
	windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &o)
}

// Terminate asks the process of pid to stop as hylad does when it is
// restarted, saving its sessions: it fails, as hylad stops on the
// signals Windows gives none of.
func Terminate(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return errors.New("a hylad on Windows does not stop on a signal (pid " + strconv.Itoa(p.Pid) + ")")
}

// Running reports whether the process of pid exists.
func Running(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return true // another user's, or the system's: it is running
	}
	if err != nil {
		return false // ERROR_INVALID_PARAMETER: no such process
	}
	defer windows.CloseHandle(h)
	ev, err := windows.WaitForSingleObject(h, 0)
	return err != nil || ev == uint32(windows.WAIT_TIMEOUT)
}

// namedByHylad tells whether the process of pid is hylad. ps is Unix's,
// which Windows has none of: here the lock names it, for the lock is
// Hyla's own file in its own directory, and only hylad writes its pid
// into it, as it takes it. A lock that still names a pid that runs is
// that hylad's, which a stop that gets no answer has to know before it
// kills it.
func namedByHylad(pid int) bool {
	if pid <= 0 || !Running(pid) {
		return false
	}
	held, err := LockedPID()
	return err == nil && held == pid
}
