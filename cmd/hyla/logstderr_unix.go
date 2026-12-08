//go:build unix

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// stderrTo makes the program's standard error the file, where the runtime's
// panic trace goes.
func stderrTo(f *os.File) bool { return unix.Dup2(int(f.Fd()), 2) == nil }
