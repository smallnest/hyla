//go:build unix

package processgroup

import (
	"os/exec"
	"syscall"
)

// Attr is the command's process attributes: a session of its own,
// whose group a stop ends.
func Attr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// Kill ends the command and what it started: its process
// group, which Attr makes, or the command alone.
func Kill(cmd *exec.Cmd) error {
	if syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) != nil {
		return cmd.Process.Kill()
	}
	return nil
}
