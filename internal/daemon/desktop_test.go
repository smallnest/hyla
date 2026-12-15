package daemon

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// While the configuration does not allow remote desktop, serveDesktop
// closes the stream at once, with no session started.
func TestServeDesktopRefusedWhenOff(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HYLA_HOME", dir)
	t.Setenv("HYLA_CONFIG", filepath.Join(dir, "config"))
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte("remote-desktop = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	defer b.Close()
	done := make(chan struct{})
	go func() {
		serveDesktop(a)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("serveDesktop did not refuse the stream")
	}
	b.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := b.Read(make([]byte, 1)); err == nil {
		t.Fatal("stream not closed")
	}
}
