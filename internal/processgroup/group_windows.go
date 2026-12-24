package processgroup

import (
	"context"
	"golang.org/x/sys/windows"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func Attr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func Kill(cmd *exec.Cmd) error {
	if dir, err := windows.GetSystemDirectory(); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if exec.CommandContext(ctx, filepath.Join(dir, "taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run() == nil {
			return nil
		}
	}
	return cmd.Process.Kill()
}
