//go:build !windows

package window

import (
	"hyla/internal/paths"

	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"hyla/locales"
)

// cliLinks are where installCLI puts the hyla command, and where Settings
// looks for it, in the order installCLI tries them.
func cliLinks() []string {
	return []string{"/opt/homebrew/bin/hyla", "/usr/local/bin/hyla", filepath.Join(paths.Home(), ".local/bin/hyla")}
}

// dirWritable tells whether this process can create files in dir, without
// running as root: a directory owned by another user is not, though the
// mode bits allow it.
func dirWritable(dir string) bool {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return false
	}
	f, err := os.CreateTemp(dir, ".hyla-link-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// pickLink is where an install on macOS puts the link: a place that
// already leads to exe, then the first place it can write without a
// password, and /usr/local/bin otherwise, which the install asks for an
// administrator's password to write.
func pickLink(exe string, places []string) string {
	for _, l := range places {
		if sameLink(l, exe) {
			return l
		}
	}
	for _, l := range places {
		if dirWritable(filepath.Dir(l)) {
			return l
		}
	}
	return "/usr/local/bin/hyla"
}

// installCLI links the hyla command to this executable. On macOS it picks
// the first of cliLinks it can write, which needs no password: Homebrew's
// bin on Apple Silicon, /usr/local/bin when its owner allows it. Only when
// none is writable does it fall back to /usr/local/bin with an
// administrator's password. On Linux it is ~/.local/bin, which needs none.
func (a *App) installCLI() {
	exe, err := os.Executable()
	if err != nil {
		a.toast(err.Error())
		return
	}
	go func() {
		link := filepath.Join(paths.Home(), ".local/bin/hyla")
		if runtime.GOOS == "darwin" {
			link = pickLink(exe, cliLinks())
		} else {
			os.MkdirAll(filepath.Dir(link), 0o755)
		}
		// A command that already runs this executable needs nothing, and
		// asks for no password: /usr/local/bin's belongs to root, and a
		// link left there by an earlier install cannot be replaced by the
		// user alone.
		err := error(nil)
		if !sameLink(link, exe) {
			err = replaceLink(link, exe)
		}
		if err != nil && runtime.GOOS == "darwin" {
			link = "/usr/local/bin/hyla"
			// The paths go in as arguments, quoted by AppleScript itself,
			// so no app location can break the script.
			err = exec.Command("/usr/bin/osascript",
				"-e", "on run argv",
				"-e", `do shell script "mkdir -p /usr/local/bin && ln -sf " & quoted form of item 1 of argv & " " & quoted form of item 2 of argv & " with administrator privileges`,
				"-e", "end run",
				exe, link).Run()
		}
		a.UpdateNow(func() {
			if err != nil {
				// Why it failed, not only that it did: a password put off,
				// a directory of another owner, a dialog that never showed.
				a.toast(locales.CliInstallFailed(err.Error()))
				return
			}
			a.toast(locales.CliInstalledIn(paths.ShortDir(filepath.Dir(link))))
		})
	}()
}

// sameLink tells whether path leads to target: a link to it, or the file
// itself, which an install that ran before left there.
func sameLink(path, target string) bool {
	if t, err := os.Readlink(path); err == nil {
		return t == target
	}
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	ts, err := os.Stat(target)
	return err == nil && os.SameFile(st, ts)
}

// replaceLink points path at target, replacing what is there.
func replaceLink(path, target string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Symlink(target, path)
}

// cliInstalled returns where the hyla command is installed, and what it
// runs, "" when it is nowhere.
func cliInstalled() string {
	for _, p := range cliLinks() {
		if t, err := os.Readlink(p); err == nil {
			return p + " → " + paths.ShortDir(t)
		}
	}
	return ""
}
