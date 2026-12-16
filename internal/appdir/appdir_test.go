package appdir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDirAndSocketPathFollowHomeAndEnv(t *testing.T) {
	home, err := os.MkdirTemp("", "hyla-dir-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("HYLA_HOME", home)
	t.Setenv("HYLA_SOCKET", "")
	if got := Dir(); got != home {
		t.Fatalf("Dir() = %q, want %q", got, home)
	}
	want := filepath.Join(home, "hylad.sock")
	if got := SocketPath(); got != want {
		t.Fatalf("SocketPath() = %q, want %q", got, want)
	}
	explicit := filepath.Join(t.TempDir(), "custom.sock")
	t.Setenv("HYLA_SOCKET", explicit)
	if got := SocketPath(); got != explicit {
		t.Fatalf("SocketPath() = %q, want %q", got, explicit)
	}
}

func TestDirWithoutHomeUsesApplicationName(t *testing.T) {
	t.Setenv("HYLA_HOME", "")
	t.Setenv("MYGO_ENV", "production")
	base, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	if got, want := Dir(), filepath.Join(base, Name()); got != want {
		t.Fatalf("Dir() = %q, want %q", got, want)
	}
	if Name() != "hyla" && Name() != "hyla-dev" {
		t.Fatalf("Name() = %q", Name())
	}
	if strings.ContainsAny(SocketPath(), "\x00") {
		t.Fatal("SocketPath contains NUL")
	}
}
