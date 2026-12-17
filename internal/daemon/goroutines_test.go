package daemon

import (
	"bufio"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"hyla/internal/proto"
)

// goroutineDump is every goroutine's stack, as a hylad's dump tells them.
func TestGoroutineDump(t *testing.T) {
	out := goroutineDump()
	if !strings.Contains(out, "goroutine ") || !strings.Contains(out, "goroutineDump") {
		t.Errorf("dump is not a goroutine dump:\n%s", out[:min(len(out), 400)])
	}
}

// The goroutine dump takes no lock of the daemon's: a hylad stuck holding
// its lock still answers it.
func TestGoroutinesRPCWithoutDaemonLock(t *testing.T) {
	d := testDaemon(t)
	d.mu.Lock()
	defer d.mu.Unlock()
	type res struct {
		out string
		err error
	}
	ch := make(chan res, 1)
	go func() {
		v, err := d.call(nil, "daemon.goroutines", nil)
		s, _ := v.(string)
		ch <- res{s, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil || !strings.Contains(r.out, "goroutine ") {
			t.Errorf("daemon.goroutines = %q, %v", r.out[:min(len(r.out), 200)], r.err)
		}
	case <-time.After(time.Second):
		t.Fatal("daemon.goroutines waited for the daemon's lock")
	}
}

// A control connection's welcome goes out before the daemon's lock: a
// hylad stuck holding it still says which hylad answered, and serves a
// request that takes no lock.
func TestServeHelloWelcomeBeforeDaemonLock(t *testing.T) {
	d := testDaemon(t)
	d.clients = map[*proto.ClientInfo]struct{}{}
	d.mu.Lock()

	a, b := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.serveHello(b, bufio.NewReader(b), []byte(`{"kind":"control","version":`+itoa(proto.Version)+`}`), identity{via: "unix"})
	}()
	a.SetReadDeadline(time.Now().Add(time.Second))
	var w proto.Welcome
	if err := json.NewDecoder(a).Decode(&w); err != nil {
		d.mu.Unlock()
		t.Fatalf("no welcome while the daemon's lock is held: %v", err)
	}
	if w.Version != proto.Version {
		t.Errorf("welcome speaks protocol %d, want %d", w.Version, proto.Version)
	}
	a.Close()
	// The connection's cleanup waits for the lock; the welcome was the
	// question.
	d.mu.Unlock()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("serveHello did not return when the lock was freed")
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
