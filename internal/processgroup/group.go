// Package processgroup stops commands and their children on context cancellation.
package processgroup

import (
	"os/exec"
	"time"
)

// Configure prepares an exec.CommandContext before Start.
func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = Attr()
	cmd.Cancel = func() error { return Kill(cmd) }
	cmd.WaitDelay = 2 * time.Second
}
