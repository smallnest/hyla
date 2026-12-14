//go:build !windows

package window

import (
	"os"
	"path/filepath"
	"testing"
)

// A link is what an install made, and installing again over it keeps the
// new target: a command that already runs this executable is left as it is.
func TestLinkTheCommand(t *testing.T) {
	dir := t.TempDir()
	// Names apart by more than their case: macOS's volumes are case
	// insensitive, and "Hyla" would be the file "hyla" looks for.
	target := filepath.Join(dir, "hyla-app")
	other := filepath.Join(dir, "other-app")
	for _, p := range []string{target, other} {
		if err := os.WriteFile(p, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "hyla")

	if sameLink(link, target) {
		t.Error("a link that is not there counts as one")
	}
	if err := replaceLink(link, target); err != nil {
		t.Fatal(err)
	}
	if !sameLink(link, target) {
		t.Error("the link does not lead to what it was made for")
	}
	if err := replaceLink(link, other); err != nil {
		t.Fatal(err)
	}
	if !sameLink(link, other) || sameLink(link, target) {
		t.Error("replacing the link kept the old target")
	}
	// The executable itself counts as installed: an install that ran
	// before left the file where the link would go.
	if !sameLink(target, target) {
		t.Error("the executable itself does not count as linked to it")
	}
}

// Whatever PATH order, a link already leading to this executable is the
// one an install keeps, before any writable directory is chosen.
func TestPreferExistingLink(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hyla-app")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	existing, other := filepath.Join(dir, "existing"), filepath.Join(dir, "other")
	for _, d := range []string{existing, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(existing, "hyla")
	if err := replaceLink(link, exe); err != nil {
		t.Fatal(err)
	}
	got := pickLink(exe, []string{filepath.Join(other, "hyla"), link})
	if got != link {
		t.Errorf("picked %q, want the existing link %q", got, link)
	}
	if got := pickLink(exe, []string{filepath.Join(other, "hyla")}); got != filepath.Join(other, "hyla") {
		t.Errorf("picked %q, want a writable directory", got)
	}
	if dirWritable(filepath.Join(dir, "missing")) {
		t.Error("a missing directory counts as writable")
	}
}
