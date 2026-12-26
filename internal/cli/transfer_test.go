package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestWormholeRoundTrip(t *testing.T) {
	repo, _ := newDreamRepo(t)
	pkg := filepath.Join(t.TempDir(), "package")
	dest := filepath.Join(t.TempDir(), "copy")
	writeFile(t, repo, "data", "staged")
	if _, err := travelGit(repo, nil, "add", "data"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, repo, "data", "edited")
	writeFile(t, repo, "extra", "\x00\xff")
	if err := packWork(repo, pkg, travelContext{Task: "finish"}); err != nil {
		t.Fatal(err)
	}
	if err := unpackWork(pkg, dest); err != nil {
		t.Fatal(err)
	}
	if err := unpackWork(pkg, dest); err == nil {
		t.Fatal("overwrote directory")
	}
	for _, args := range [][]string{{"status", "--porcelain"}, {"show", ":data"}, {"diff", "--binary"}} {
		a, e := travelGit(repo, nil, args...)
		b, f := travelGit(dest, nil, args...)
		if e != nil || f != nil || !bytes.Equal(a, b) {
			t.Fatal(args, e, f, string(a), string(b))
		}
	}
	if b, e := os.ReadFile(filepath.Join(dest, "extra")); e != nil || string(b) != "\x00\xff" {
		t.Fatal(e, b)
	}
}
