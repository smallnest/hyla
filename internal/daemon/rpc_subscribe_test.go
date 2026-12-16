package daemon

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	"hyla/internal/proto"
)

// Malformed params passed to subscribe or watch must return an error without
// leaving d.mu locked (which would permanently deadlock the daemon).
func TestCallSubscribeWatchDecodeErrorDoesNotLeakLock(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	// Drain writes so any future event send cannot block on the pipe.
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := a.Read(buf); err != nil {
				return
			}
		}
	}()

	d := &Daemon{
		subs:     map[*controlConn]struct{}{},
		watchers: map[*controlConn]struct{}{},
		panes:    map[string]*pane{},
		idleAt:   time.Now(),
	}
	empty := ""
	d.viewed.Store(&empty)
	c := &controlConn{conn: b, out: make(chan proto.Message, 8), done: make(chan struct{})}
	defer close(c.done)

	for _, method := range []string{"subscribe", "watch"} {
		if _, err := d.call(c, method, json.RawMessage(`{"stay":"not-a-bool"}`)); err == nil {
			t.Fatalf("%s with malformed JSON unexpectedly succeeded", method)
		}
		done := make(chan struct{})
		go func() {
			_, _ = d.call(c, "state", nil)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatalf("%s leaked d.mu lock after decode error; subsequent RPC deadlocked", method)
		}
	}
}
