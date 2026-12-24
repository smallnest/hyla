//go:build unix

package daemon

import (
	"os/exec"
	"syscall"

	"hyla/internal/processgroup"
)

func groupAttr() *syscall.SysProcAttr { return processgroup.Attr() }
func killProcessGroup(cmd *exec.Cmd)  { _ = processgroup.Kill(cmd) }
