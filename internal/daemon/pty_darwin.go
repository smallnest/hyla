package daemon

import (
	"bytes"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// NoEcho reports whether the terminal reads the keys without echoing them,
// as a password prompt does (sudo, ssh, read -s). Its line discipline is
// canonical and its echo is off; an interactive line editor as ZLE clears
// both, which keeps its redraws from reading as a password.
func (p *ptyProc) NoEcho() bool {
	if p == nil || p.master == nil {
		return false
	}
	t, err := unix.IoctlGetTermios(int(p.master.Fd()), unix.TIOCGETA)
	if err != nil {
		return false
	}
	return t.Lflag&unix.ICANON != 0 && t.Lflag&unix.ECHO == 0
}

// The ioctls of grantpt, unlockpt and ptsname on macOS (sys/ttycom.h).
const (
	tiocptygrant = 0x20007454
	tiocptyunlk  = 0x20007452
	tiocptygname = 0x40807453
)

func openMaster() (*os.File, string, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", fmt.Errorf("pty: %w", err)
	}
	var name [128]byte
	for _, step := range []struct {
		req uintptr
		arg unsafe.Pointer
	}{{tiocptygrant, nil}, {tiocptyunlk, nil}, {tiocptygname, unsafe.Pointer(&name[0])}} {
		if err := ioctl(master, step.req, step.arg); err != nil {
			master.Close()
			return nil, "", fmt.Errorf("pty: %w", err)
		}
	}
	n := bytes.IndexByte(name[:], 0)
	if n < 0 {
		n = len(name)
	}
	return master, string(name[:n]), nil
}
