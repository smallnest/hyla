//go:build !windows

package daemon

import (
	"syscall"
	"testing"
)

// zeroUmask clears the process umask for a test, restoring it afterwards.
func zeroUmask(t *testing.T) {
	t.Helper()
	old := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(old) })
}
