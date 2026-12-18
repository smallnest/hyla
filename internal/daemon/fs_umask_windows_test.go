//go:build windows

package daemon

import "testing"

// zeroUmask is a no-op on Windows, which has no umask.
func zeroUmask(*testing.T) {}
