package daemon

import (
	"fmt"
	"os"
	"strconv"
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
	t, err := unix.IoctlGetTermios(int(p.master.Fd()), unix.TCGETS)
	if err != nil {
		return false
	}
	return t.Lflag&unix.ICANON != 0 && t.Lflag&unix.ECHO == 0
}

func openMaster() (*os.File, string, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", fmt.Errorf("pty: %w", err)
	}
	var unlock int32
	if err := ioctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err != nil {
		master.Close()
		return nil, "", fmt.Errorf("pty: %w", err)
	}
	var n uint32
	if err := ioctl(master, syscall.TIOCGPTN, unsafe.Pointer(&n)); err != nil {
		master.Close()
		return nil, "", fmt.Errorf("pty: %w", err)
	}
	return master, "/dev/pts/" + strconv.Itoa(int(n)), nil
}
