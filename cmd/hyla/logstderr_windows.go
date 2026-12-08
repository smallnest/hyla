//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// stderrTo makes the program's standard error handle the file, where the
// runtime's panic trace goes.
func stderrTo(f *os.File) bool {
	return windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd())) == nil
}
