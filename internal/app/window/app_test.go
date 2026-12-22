package window

import (
	"bufio"
	"encoding/json"
	"errors"
	"hyla/internal/app/host"
	"hyla/internal/app/terms"
	"hyla/internal/client"
	"hyla/internal/proto"
	"io"
	"net"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// Split Right creates a session when there is no pane to split, and
// splits the selected session otherwise.
func TestSplitRightWithoutSessionStartsOne(t *testing.T) {
	a := testApp(t)
	a.St.Sessions, a.Selected = nil, ""
	a.Local().Conn = host.StateReady
	calls := make(chan string, 2)
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "create":
			var p proto.CreateParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			calls <- method
			return proto.Session{ID: "s2", Project: p.Project}, nil
		case "split":
			var p proto.CreateParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			calls <- method
			return proto.Session{ID: "s1"}, nil
		default:
			return nil, errors.New("unexpected method " + method)
		}
	})
	a.Local().Client = cl
	defer stop()

	a.run("pane.split.right", nil)
	select {
	case got := <-calls:
		if got != "create" {
			t.Fatalf("Split Right called %q with no session, want create", got)
		}
	case <-time.After(time.Second):
		t.Fatal("Split Right did not create a session")
	}

	a.St.Sessions = []proto.Session{{ID: "s1"}}
	a.Selected = "s1"
	a.Focus["s1"] = "a"
	a.run("pane.split.right", nil)
	select {
	case got := <-calls:
		if got != "split" {
			t.Fatalf("Split Right called %q with a session, want split", got)
		}
	case <-time.After(time.Second):
		t.Fatal("Split Right did not split the session")
	}
}

type connDialer struct{ conn net.Conn }

func (d connDialer) Dial() (net.Conn, error) { return d.conn, nil }

// projectClient speaks the real control protocol over an in-memory pipe
// without starting the user's daemon or binding a Unix socket.
func projectClient(t *testing.T, handle func(string, json.RawMessage) (any, error)) (*client.Client, func()) {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	// The pipe's reads deliver a write only whole: a Hello whose JSON lands
	// exactly on the decoder's read boundary would leave its last byte
	// unread and the handshake's write blocked for ever. A reader of its
	// own, bigger than any Hello, takes the write whole before the decoder
	// parses it.
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer serverConn.Close()
		dec := json.NewDecoder(bufio.NewReaderSize(serverConn, 1<<20))
		var hello proto.Hello
		if err := dec.Decode(&hello); err != nil {
			t.Error(err)
			return
		}
		if err := json.NewEncoder(serverConn).Encode(proto.Welcome{Version: proto.Version}); err != nil {
			t.Error(err)
			return
		}
		for {
			var req struct {
				ID     int64           `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := dec.Decode(&req); err != nil {
				// A client gone with an answer unread resets the
				// connection, which is no more an error than EOF.
				if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) && !errors.Is(err, net.ErrClosed) && !errors.Is(err, syscall.ECONNRESET) {
					t.Error(err)
				}
				return
			}
			result, err := handle(req.Method, req.Params)
			msg := proto.Message{ID: req.ID, Result: result}
			if err != nil {
				msg.Error = err.Error()
			}
			if err := json.NewEncoder(serverConn).Encode(msg); err != nil {
				return
			}
		}
	}()
	cl, err := client.ConnectVia(connDialer{conn: clientConn})
	if err != nil {
		serverConn.Close()
		t.Fatal(err)
	}
	stop := sync.OnceFunc(func() { cl.Close(); serverConn.Close(); <-done })
	t.Cleanup(stop)
	return cl, stop
}

func TestOpenProjectDirectories(t *testing.T) {
	a := testApp(t)
	first, second, alias, failed := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	invalid := filepath.Join(t.TempDir(), "file.txt")
	packaged := filepath.Join(t.TempDir(), "Application.app")
	var opened []string
	cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
		switch method {
		case "project.create":
			var p proto.ProjectParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			switch p.Dir {
			case first, alias:
				return proto.Project{ID: "first", Dir: first}, nil
			case second:
				return proto.Project{ID: "second", Dir: second}, nil
			case failed:
				return proto.Project{ID: "failed", Dir: failed}, nil
			case invalid:
				return nil, errors.New("not a directory")
			case packaged:
				return nil, errors.New("cannot open a file package as a project")
			default:
				t.Errorf("project.create received unsupported drop %q", p.Dir)
				return nil, errors.New("unsupported drop")
			}
		case "create":
			var p proto.CreateParams
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			if p.Project == "failed" {
				return nil, errors.New("shell could not start")
			}
			opened = append(opened, p.Dir)
			return proto.Session{ID: "session-" + p.Project, Project: p.Project, Dir: p.Dir}, nil
		default:
			t.Errorf("unexpected method %q", method)
			return nil, errors.New("unexpected method")
		}
	})
	a.Local().Client = cl
	a.openProjectDirs(a.Local(), cl, []string{first, invalid, alias, "", "relative", "file:///tmp/project", failed, packaged, second}, true)
	stop()
	if want := []string{first, second}; !slices.Equal(opened, want) {
		t.Errorf("sessions opened in %q, want %q", opened, want)
	}
}

func TestOpenProjectRemotePaths(t *testing.T) {
	for _, dir := range []string{`C:\Projects\日本語 project`, `/srv/project`} {
		t.Run(dir, func(t *testing.T) {
			a := testApp(t)
			var opened []string
			cl, stop := projectClient(t, func(method string, raw json.RawMessage) (any, error) {
				switch method {
				case "project.create":
					var p proto.ProjectParams
					if err := json.Unmarshal(raw, &p); err != nil {
						return nil, err
					}
					if p.Dir != dir {
						t.Errorf("remote directory = %q, want %q", p.Dir, dir)
					}
					return proto.Project{ID: "remote-project", Dir: p.Dir}, nil
				case "create":
					var p proto.CreateParams
					if err := json.Unmarshal(raw, &p); err != nil {
						return nil, err
					}
					opened = append(opened, p.Dir)
					return proto.Session{ID: "remote-session", Project: p.Project, Dir: p.Dir}, nil
				default:
					return nil, errors.New("unexpected method")
				}
			})
			h := &host.Host{Name: "remote", Client: cl, Conn: host.StateReady}
			a.Machines = append(a.Machines, h)
			a.openProjectDirs(h, cl, []string{dir}, false)
			stop()
			if !slices.Equal(opened, []string{dir}) {
				t.Errorf("remote sessions opened in %q, want [%q]", opened, dir)
			}
		})
	}
}

// The app's copy of a pane keeps the scrollback-limit, as hylad's does,
// not the terminal's default of 10 MB.
func TestTermScrollback(t *testing.T) {
	a := testApp(t)
	for _, c := range []struct{ mb, want int }{{4, 4 << 20}, {16, 16 << 20}, {0, -1}} {
		a.settingsIn.Scrollback = c.mb
		if got := a.Terms.TermOptions("a", nil).Scrollback; got != c.want {
			t.Errorf("scrollback-limit %d: the terminal keeps %d, want %d", c.mb, got, c.want)
		}
	}
}

// font-feature reaches the terminals after font-ligatures, and wins over
// it for the tags it names; the preview gets the same, as ui spells them.
func TestTermFontFeatures(t *testing.T) {
	a := testApp(t)
	for _, c := range []struct {
		liga bool
		user []string
		want []string
		ui   string
	}{
		{true, nil, nil, ""},
		{false, nil, []string{"-calt", "-liga", "-dlig"}, "calt=0,liga=0,dlig=0"},
		{true, []string{"ss01", "cv05=2"}, []string{"ss01", "cv05=2"}, "ss01,cv05=2"},
		{false, []string{"+calt", "ss02"}, []string{"-liga", "-dlig", "+calt", "ss02"}, "liga=0,dlig=0,calt,ss02"},
		{true, []string{"-calt"}, []string{"-calt"}, "calt=0"},
	} {
		a.settingsIn.Ligatures, a.settingsIn.FontFeatures = c.liga, c.user
		got := a.Terms.TermOptions("a", nil).Font.Features
		if !slices.Equal(got, c.want) {
			t.Errorf("ligatures %v, font-feature %q: the terminal has %q, want %q", c.liga, c.user, got, c.want)
		}
		if ui := terms.UIFeatures(got); ui != c.ui {
			t.Errorf("ligatures %v, font-feature %q: the preview has %q, want %q", c.liga, c.user, ui, c.ui)
		}
	}
}

// wheelClaimer counts the claims of a pane: the wheel's rest asks once, as
// many scrolls as a trackpad sends before it come to one.
type wheelClaimer struct{ claims atomic.Int32 }

func (w *wheelClaimer) Claim() error { w.claims.Add(1); return nil }

// A wheel's scrolls, a trackpad's by the hundred, make the pane claim the
// size once it rests, not once a scroll: each claim holds up the frames.
func TestWheelClaimsWhenRest(t *testing.T) {
	a := testApp(t)
	id := a.St.Sessions[0].ID
	a.Terms.Entries[id] = &terms.Entry{Started: time.Now()}
	w := &wheelClaimer{}
	for range 50 {
		a.Terms.ClaimWhenRest(id, w)
	}
	a.waitPump(t, 2*time.Second, func() bool { return w.claims.Load() == 1 })
	// The pane gone, its claim goes with it.
	a.Terms.Drop(id)
	a.Terms.ClaimWhenRest(id, w)
	time.Sleep(terms.ClaimRest * 2)
	a.drainPump()
	if n := w.claims.Load(); n != 1 {
		t.Errorf("a dropped pane claimed %d times, want 1", n)
	}
}
