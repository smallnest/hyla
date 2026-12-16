package filepane

import (
	"hyla/internal/appdir"

	"encoding/json"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/editor"

	"hyla/internal/client"
	"hyla/internal/proto"
)

// readHost is a hylad that answers a file pane's calls with text, and a
// save with an error while refuse holds.
func readHost(t *testing.T, text string, refuse *atomic.Bool) *client.Client {
	t.Helper()
	t.Setenv("HYLA_HOME", t.TempDir())
	t.Setenv("HYLA_SOCKET", "")
	listener, err := net.Listen("unix", appdir.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		dec := json.NewDecoder(conn)
		enc := json.NewEncoder(conn)
		var hello proto.Hello
		if err := dec.Decode(&hello); err != nil {
			return
		}
		if err := enc.Encode(proto.Welcome{Version: proto.Version}); err != nil {
			return
		}
		for {
			var req struct {
				ID     int64           `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := dec.Decode(&req); err != nil {
				return
			}
			var result any
			var errText string
			switch req.Method {
			case "fs.stat":
				result = proto.FSStat{Exists: true, Size: int64(len(text))}
			case "fs.read":
				result = proto.FSRead{Data: []byte(text)}
			case "fs.write":
				if refuse.Load() {
					errText = "no room on the host"
				}
			default:
				errText = "unexpected method " + req.Method
			}
			msg := proto.Message{ID: req.ID, Result: result, Error: errText}
			if err := enc.Encode(msg); err != nil {
				return
			}
		}
	}()
	cl, err := client.Connect(true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cl.Close()
		<-done
	})
	return cl
}

// loop is the main thread, on another goroutine as a window's is: an
// update it runs is done when it tells done, and a call of the test starts
// as done stays open.
type loop struct {
	mu      sync.Mutex
	steps   int
	updated chan struct{}
}

func newLoop() *loop { return &loop{updated: make(chan struct{}, 16)} }

// update runs fn as the main thread would, at once.
func (l *loop) update(fn func()) {
	l.mu.Lock()
	fn()
	l.steps--
	l.mu.Unlock()
	l.updated <- struct{}{}
}

// done tells whether the steps so far have their updates.
func (l *loop) done() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.steps == 0
}

// call adds a step of the test's, which its update ends., being the calls it makes and their
// answers, which the test ends when the step's update ran.
func (l *loop) call() {
	l.mu.Lock()
	l.steps++
	l.mu.Unlock()
}

// settled waits for the updates of the steps so far to have run, then
// reads what they made: a call in its last answer comes at once.
func (l *loop) settled() {
	want := 0
	for i := 0; i < 10000; i++ {
		l.mu.Lock()
		want = l.steps
		l.mu.Unlock()
		more := false
		for got := 0; got < want; {
			select {
			case <-l.updated:
				got++
			default:
				more = true
			}
		}
		if more {
			time.Sleep(time.Millisecond)
			continue
		}
		if done := l.done(); done {
			return
		}
	}
	panic("the calls did not settle")
}

// A read shows the file's text as saved, and a save writes the text, which
// the host's answer marks saved; a refused save says so and leaves the
// text unsaved.
func TestReadAndSave(t *testing.T) {
	var refuse atomic.Bool
	cl := readHost(t, "one\n", &refuse)
	var ps Panes
	f := ps.Of("p", nil, "/tmp/notes.md")
	say := func(err error) string { return err.Error() }
	l := newLoop()
	l.call()
	Read(f, cl, l.update, say)
	l.settled()
	if f.Err != "" || f.St == nil || f.St.Buffer.String() != "one\n" || f.Modified() {
		t.Fatalf("the read made %+v", f)
	}
	f.St.Buffer.Edit(editor.Edit{Start: 0, End: 3, Text: "two"})
	if !f.Modified() {
		t.Fatal("an edit left the text saved")
	}
	l.call()
	Save(f, cl, l.update, say)
	l.settled()
	if f.St.Buffer.String() != "two\n" || f.Modified() || f.SaveErr != "" {
		t.Fatalf("the save left %q, unsaved %v, %q", f.St.Buffer.String(), f.Modified(), f.SaveErr)
	}
	refuse.Store(true)
	f.St.Buffer.Edit(editor.Edit{Start: 0, End: 0, Text: "x"})
	l.call()
	Save(f, cl, l.update, say)
	l.settled()
	if f.SaveErr != "no room on the host" || !f.Modified() {
		t.Errorf("the refused save left %q, unsaved %v", f.SaveErr, f.Modified())
	}
}

// A save of saved text calls nothing.
func TestSaveNothing(t *testing.T) {
	cl := readHost(t, "one\n", new(atomic.Bool))
	var ps Panes
	f := ps.Of("p", nil, "/tmp/notes.md")
	l := newLoop()
	saved := false
	Save(f, cl, l.update, func(err error) string { saved = true; return err.Error() })
	if saved || f.Saving {
		t.Error("a text never read was saved")
	}
	saved = false
	f.St, f.Large = &editor.State{Buffer: editor.NewBuffer("big")}, true
	Save(f, cl, l.update, func(err error) string { saved = true; return err.Error() })
	if saved || f.Saving {
		t.Error("a file too large was saved")
	}
}
