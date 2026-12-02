//go:build unix

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

func termGeometry(f *os.File) viewTermSize {
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 {
		return defaultTermSize()
	}
	ts := viewTermSize{
		cols: int(ws.Col),
		rows: int(ws.Row),
	}
	if ws.Xpixel > 0 && ws.Ypixel > 0 {
		ts.cellW = float64(ws.Xpixel) / float64(ws.Col)
		ts.cellH = float64(ws.Ypixel) / float64(ws.Row)
		ts.hasPixels = true
	}
	return ts
}
