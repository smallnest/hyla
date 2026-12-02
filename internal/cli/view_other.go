//go:build !unix

package cli

import (
	"os"

	"golang.org/x/term"
)

func termGeometry(f *os.File) viewTermSize {
	cols, rows, err := term.GetSize(int(f.Fd()))
	if err != nil || cols <= 0 || rows <= 0 {
		return defaultTermSize()
	}
	return viewTermSize{cols: cols, rows: rows}
}
