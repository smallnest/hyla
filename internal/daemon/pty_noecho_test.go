//go:build darwin || linux

package daemon

import (
	"os"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// The box belongs under a prompt, and a terminal that reads a secret
// without echoing it is not one: NoEcho reads the line discipline, so
// that a password prompt keeps the box away.
func TestNoEchoFollowsTheLineDiscipline(t *testing.T) {
	master, name, err := openMaster()
	if err != nil {
		t.Skipf("no pty to test: %v", err)
	}
	defer master.Close()
	slave, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer slave.Close()

	p := &ptyProc{master: master}
	set := func(canonical, echo bool) {
		t.Helper()
		tio, err := unix.IoctlGetTermios(int(slave.Fd()), getTermios)
		if err != nil {
			t.Fatalf("reading the termios: %v", err)
		}
		tio.Lflag &^= unix.ICANON | unix.ECHO
		if canonical {
			tio.Lflag |= unix.ICANON
		}
		if echo {
			tio.Lflag |= unix.ECHO
		}
		if err := unix.IoctlSetTermios(int(slave.Fd()), setTermios, tio); err != nil {
			t.Fatalf("setting the termios: %v", err)
		}
	}

	// A shell at a prompt: canonical, echoing.
	set(true, true)
	if p.NoEcho() {
		t.Error("NoEcho(echoing) = true, want false")
	}
	// A password prompt: canonical, no echo.
	set(true, false)
	if !p.NoEcho() {
		t.Error("NoEcho(no echo) = false, want true")
	}
	// An interactive line editor: neither, which is not a prompt to
	// write at.
	set(false, false)
	if p.NoEcho() {
		t.Error("NoEcho(raw, no echo) = true, want false: an editor is not a prompt")
	}
}

func TestNoEchoWithoutATerminal(t *testing.T) {
	var p *ptyProc
	if p.NoEcho() {
		t.Error("NoEcho(nil) = true, want false")
	}
}
