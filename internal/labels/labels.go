// Package labels holds pure text and time helpers shared by the protocol
// model, the daemon and the views: cleaning program titles, directory names
// and relative times.
package labels

import (
	"strings"
	"time"
	"unicode/utf8"
)

// CleanTitle strips the status glyphs agents put before their titles:
// spinners (braille, stars) and bullets.
func CleanTitle(t string) string {
	t = strings.TrimSpace(t)
	for {
		r, size := firstRune(t)
		if size == 0 || !isTitleGlyph(r) {
			break
		}
		t = strings.TrimSpace(t[size:])
	}
	return t
}

// TitleBusy reports whether a title shows a spinner, as agents' titles do
// while they work: a braille pattern, or a spinner's star.
func TitleBusy(t string) bool {
	r, _ := firstRune(strings.TrimSpace(t))
	return r > 0x2800 && r <= 0x28FF || strings.ContainsRune("◐◓◑◒", r)
}

func firstRune(s string) (rune, int) { return utf8.DecodeRuneInString(s) }

func isTitleGlyph(r rune) bool {
	switch {
	case r >= 0x2800 && r <= 0x28FF:
		return true
	case r >= 0x2700 && r <= 0x27BF:
		return true
	case r >= 0x25A0 && r <= 0x25FF:
		return true
	case r >= 0x2600 && r <= 0x26FF:
		return true
	case strings.ContainsRune("·•*✦✧⏺⏵>»", r):
		return true
	}
	return false
}

// DirName is a directory's last element, whichever system's it is.
func DirName(dir string) string {
	t := strings.TrimRight(dir, `/\`)
	if i := strings.LastIndexAny(t, `/\`); i >= 0 && i < len(t)-1 && !strings.HasSuffix(t, ":") {
		return t[i+1:]
	}
	if t != "" && !strings.HasSuffix(t, ":") {
		return t
	}
	return dir
}

// ProgramTitle is a pane title a program set, or "" for one that is only a
// path.
func ProgramTitle(t string) string {
	if t = CleanTitle(t); !LooksLikePath(t) {
		return t
	}
	return ""
}

// LooksLikePath reports whether t is a path or shell title rather than a
// program title.
func LooksLikePath(t string) bool {
	return strings.HasPrefix(t, "/") || strings.HasPrefix(t, "~") || strings.Contains(t, "@") && strings.Contains(t, ":") ||
		windowsPath(t) || consoleTitle(t)
}

func windowsPath(t string) bool {
	return len(t) > 2 && t[1] == ':' && (t[2] == '\\' || t[2] == '/')
}

func consoleTitle(t string) bool {
	i := strings.Index(t, `:\`)
	if i < 1 || !windowsPath(t[i-1:]) {
		return false
	}
	if prefix := strings.TrimSpace(t[:i-1]); prefix != "" && !strings.HasSuffix(prefix, ":") {
		return false
	}
	exe, _, _ := strings.Cut(t[i-1:], " - ")
	return strings.HasSuffix(strings.ToLower(exe), ".exe")
}

// Ago writes how long ago a time was: "now", "4m", "2h", "3d", "2w".
func Ago(ms int64, now time.Time) string {
	if ms == 0 {
		return ""
	}
	d := now.Sub(time.UnixMilli(ms))
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return itoa(int(d/time.Minute)) + "m"
	case d < 24*time.Hour:
		return itoa(int(d/time.Hour)) + "h"
	case d < 7*24*time.Hour:
		return itoa(int(d/(24*time.Hour))) + "d"
	}
	return itoa(int(d/(7*24*time.Hour))) + "w"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
