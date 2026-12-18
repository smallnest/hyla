// Package service runs hylad as a service of the user's: a systemd user
// unit on Linux, which lingering starts with the machine and keeps running
// with no one logged in, a launchd agent on macOS, which runs while the
// user is logged in, and a task of Task Scheduler on Windows, which does
// too. `hyla daemon install-service` installs it, as a server wants: it
// runs `hyla daemon serve`, which never exits for being idle, with
// HYLA_SERVICE=1 under systemd and launchd, which tells hylad a manager
// starts it again as it exits; Task Scheduler does not.
package service

import (
	"hyla/internal/appdir"

	"errors"
	"html"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrUnsupported: the system runs no services of a user's that Hyla knows.
var ErrUnsupported = errors.New("hyla runs hylad as a service with systemd (Linux), launchd (macOS) or Task Scheduler (Windows)")

// Name is the service's name: hylad, or hylad-dev for a development
// build (appdir.Name), whose hylad is of its own.
func Name() string { return strings.Replace(appdir.Name(), "hyla", "hylad", 1) }

// Status is how the service stands.
type Status struct {
	Installed bool
	Running   bool
	// File is the unit or the agent's property list; Detail what the
	// system says of it, as systemctl's "active".
	File   string
	Detail string
	// Linger: systemd keeps the user's services running while they are
	// logged out.
	Linger bool
}

// Installed reports whether hylad runs as a service.
func Installed() bool {
	f := file()
	if f == "" {
		return false
	}
	_, err := os.Stat(f)
	return err == nil
}

// Executable returns the executable an installed service runs, "" when
// there is none or its unit does not name one Hyla can read.
// Sync updates an installed service that runs another executable, so that
// the service starts this one's hylad.
func Sync(exe string) error {
	if !Installed() || exe == "" {
		return nil
	}
	cur := Executable()
	if cur == "" || sameFile(cur, exe) {
		return nil
	}
	return Install(exe, nil)
}

func sameFile(a, b string) bool {
	if same, err := os.Stat(a); err == nil {
		if other, err := os.Stat(b); err == nil && os.SameFile(same, other) {
			return true
		}
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA == nil {
		a = ra
	}
	if errB == nil {
		b = rb
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || (runtime.GOOS == "windows" && strings.EqualFold(a, b))
}

// plistProgram returns the first argument of a launchd agent's
// ProgramArguments array.
func plistProgram(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) != "<key>ProgramArguments</key>" {
			continue
		}
		for _, v := range lines[i+1:] {
			v = strings.TrimSpace(v)
			if strings.Contains(v, "</array>") {
				return ""
			}
			if strings.HasPrefix(v, "<string>") && strings.HasSuffix(v, "</string>") {
				return html.UnescapeString(strings.TrimSuffix(strings.TrimPrefix(v, "<string>"), "</string>"))
			}
		}
	}
	return ""
}

// unitProgram returns the executable of a systemd unit's ExecStart.
func unitProgram(s string) string {
	for _, l := range strings.Split(s, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(l), "ExecStart=")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if !strings.HasPrefix(rest, `"`) {
			if i := strings.IndexAny(rest, " \t"); i >= 0 {
				rest = rest[:i]
			}
			return rest
		}
		var b strings.Builder
		for i := 1; i < len(rest); i++ {
			c := rest[i]
			switch {
			case c == '"':
				return b.String()
			case c == '\\' && i+1 < len(rest):
				i++
				b.WriteByte(rest[i])
			case strings.HasPrefix(rest[i:], "%%"):
				b.WriteByte('%')
				i++
			case strings.HasPrefix(rest[i:], "$$"):
				b.WriteByte('$')
				i++
			default:
				b.WriteByte(c)
			}
		}
		return b.String()
	}
	return ""
}
