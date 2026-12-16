// Package appdir resolves Hyla's application directories, sockets and
// development/production identity. It is separate from the wire protocol so
// internal/proto stays a pure protocol package.
package appdir

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

	"hyla/internal/paths"
)

// IsDev reports whether the process runs as a development build.
func IsDev() bool { return mygo.IsDev() }

// Name names hyla's directories: "hyla", or "hyla-dev" for a development
// build, so that it runs a daemon, sessions and settings of its own beside
// the installed Hyla.
func Name() string {
	if IsDev() {
		return "hyla-dev"
	}
	return "hyla"
}

// Dir returns hyla's directory: $HYLA_HOME, else
// ~/Library/Application Support/hyla (~/.config/hyla on Linux,
// %AppData%\hyla on Windows), of Name.
func Dir() string {
	if d := os.Getenv("HYLA_HOME"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = filepath.Join(paths.Home(), ".config")
	}
	return filepath.Join(base, Name())
}

// SocketPath returns the daemon's socket: $HYLA_SOCKET, else hylad.sock in
// Dir.
func SocketPath() string {
	if s := os.Getenv("HYLA_SOCKET"); s != "" {
		return s
	}
	p := filepath.Join(Dir(), "hylad.sock")
	if len(p) > 100 {
		h := fnv.New32a()
		h.Write([]byte(Dir()))
		if runtime.GOOS == "windows" {
			return filepath.Join(os.TempDir(), fmt.Sprintf("hyla-%08x.sock", h.Sum32()))
		}
		p = fmt.Sprintf("/tmp/hyla-%d-%08x.sock", os.Getuid(), h.Sum32())
	}
	return p
}
