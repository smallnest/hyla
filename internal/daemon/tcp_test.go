package daemon

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	hylaclient "hyla/internal/client"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

// passDialer is a client of a tcp:// listener: the password, then Hyla's
// own protocol, as the app reaches another machine.
type passDialer struct {
	addr, token string
}

func (p passDialer) Dial() (net.Conn, error) {
	c, err := net.DialTimeout("tcp", p.addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	if _, err := c.Write([]byte(p.token + "\n")); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// tcpListenerFor starts a tcp:// listener on a port of loopback, with the
// password token, and returns its address.
func tcpListenerFor(t *testing.T, d *Daemon, token string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HYLA_HOME", home)
	t.Setenv("HYLA_CONFIG", filepath.Join(home, "config"))
	l := startListeners(t, d)
	if l.pocket == nil {
		l.pocket = d.pocket
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	set := settings.Load()
	set.Listen = []string{"tcp://" + addr}
	set.ListenToken = token
	if err := settings.Save(set); err != nil {
		t.Fatal(err)
	}
	settings.Reload()
	l.d = d
	l.set(set.Listen)
	for end := time.Now().Add(5 * time.Second); ; {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			c.Close()
			return addr
		}
		if time.Now().After(end) {
			t.Fatalf("listening on %s: %v", addr, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// startListeners is the listeners the tests of the tcp:// listener start,
// one daemon's, since a configuration's listeners are the process's.
var listenerForTest *listeners

func startListeners(t *testing.T, d *Daemon) *listeners {
	t.Helper()
	if listenerForTest == nil {
		listenerForTest = &listeners{d: d, on: map[string]*listener{}}
		t.Cleanup(listenerForTest.close)
		t.Cleanup(func() { listenerForTest = nil })
	}
	listenerForTest.d = d
	return listenerForTest
}

// A tcp:// listener takes Hyla's own protocol, with the password of the
// configuration, and refuses a connection without it.
func TestTCPListenerHyla(t *testing.T) {
	d := PocketForTest(log.New(io.Discard, "", 0))
	d.clients = map[*proto.ClientInfo]struct{}{}
	t.Cleanup(d.stop)
	addr := tcpListenerFor(t, d, "s3cret-pass")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := hylaclient.ConnectVia(passDialer{addr, "s3cret-pass"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Welcome.Version != proto.Version {
		t.Errorf("welcome %+v", c.Welcome)
	}
	var st proto.State
	if err := c.Call("state", nil, &st); err != nil {
		t.Fatal(err)
	}
	if _, err := hylaclient.AttachVia(passDialer{addr, "s3cret-pass"}, "nope"); err == nil {
		t.Error("a pane of no session attached")
	}
	_ = ctx

	// A password that is not the configuration's opens nothing.
	if _, err := hylaclient.ConnectVia(passDialer{addr, "wrong"}); err == nil {
		t.Error("a wrong password reached hylad")
	}
}

// pocketForTest is a daemon with a HylaPocket server that serves every
// path, as pocket does.
func pocketForTest() *Daemon {
	d := PocketForTest(log.New(io.Discard, "", 0))
	d.pocket = streamingPocket{}
	return d
}

// streamingPocket is HylaPocket's server, as a stream: it writes slowly,
// for longer than one answer could wait.
type streamingPocket struct{}

func (streamingPocket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	f, _ := w.(http.Flusher)
	for i := 0; i < 5; i++ {
		fmt.Fprintf(w, "a line of the pane\n")
		if f != nil {
			f.Flush()
		}
		time.Sleep(time.Second)
	}
}
func (streamingPocket) Close()             {}
func (streamingPocket) PocketPath() string { return pocketPrefix }

// A page opens the remote desktop: the pocket server gives it a viewer
// whose WebSocket carries the token of the page's URL, since a browser
// sends no header, and that path goes through the listener with the
// password when the probe carries it. A new connection of a tcp://
// listener takes the password on its first line, a WebSocket's upgrade
// included, so its query carries it.
// The remote desktop's own WebSocket takes a new connection of the
// listener, whose first line is the password, and its token in the query
// is the password the listener admittance took.
func TestTCPListenerDesktopViewerConnects(t *testing.T) {
	d := PocketForTest(log.New(io.Discard, "", 0))
	t.Cleanup(d.stop)
	addr := tcpListenerFor(t, d, "s3cret-pass")
	l := listenerForTest
	if l.pocket = NewPocket(d, log.New(io.Discard, "", 0)); l.pocket == nil {
		t.Skip("this build has no HylaPocket server")
	}

	// A page that asked for the viewer, as the browser does: the token
	// is in the page's own URL.
	resp, err := http.Get("http://" + addr + pocketPrefix + "desktop?token=s3cret-pass")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("desktop status = %d, want 200", resp.StatusCode)
	}
	m := regexp.MustCompile(`"wsPath":"([^"]+)"`).FindSubmatch(body)
	if m == nil {
		t.Fatalf("the viewer names no WebSocket path: %.400s", body)
	}
	if wsPath := string(m[1]); !strings.Contains(wsPath, "token=s3cret-pass") {
		t.Fatalf("the viewer's WebSocket path %q carries no password", wsPath)
	}

	// The viewer's WebSocket is the connection's second request, as a
	// browser's <script> starts it: the token in the query admits it,
	// the password the connection's first request carried.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws://"+addr+pocketPrefix+"desktop?token=s3cret-pass", nil)
	if err == nil {
		c.CloseNow()
		t.Fatalf("a WebSocket of the page's own path was admitted: not that path")
	}
	if _, _, err := websocket.Dial(ctx, "ws://"+addr+pocketPrefix+"api/desktop/ws?token=s3cret-pass", nil); err != nil {
		t.Fatalf("the viewer's WebSocket: %v", err)
	}
}

// HylaPocket answers on the same listener, by its HTTP paths, and only
// with the password in its Authorization header.
func TestTCPListenerPocket(t *testing.T) {
	d := pocketForTest()
	t.Cleanup(d.stop)
	addr := tcpListenerFor(t, d, "s3cret-pass")

	get := func(auth string) *http.Response {
		t.Helper()
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		req := "GET /pocket/api/control HTTP/1.1\r\nHost: " + addr + "\r\n"
		if auth != "" {
			req += "Authorization: Bearer " + auth + "\r\n"
		}
		req += "Connection: close\r\n\r\n"
		if _, err := c.Write([]byte(req)); err != nil {
			t.Fatal(err)
		}
		res, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := get(""); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("without the password: %d", res.StatusCode)
	}
	if res := get("wrong"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("a wrong password: %d", res.StatusCode)
	}
	// The password lets the request through to HylaPocket's own server,
	// which wants a WebSocket here: not what this test sends.
	if res := get("s3cret-pass"); res.StatusCode == http.StatusUnauthorized {
		t.Errorf("the password was refused: %d", res.StatusCode)
	}
	// A path of Hyla's own is no part of the pocket server.
	{
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		fmt.Fprintf(c, "GET /hyla/mux HTTP/1.1\r\nHost: %s\r\nAuthorization: Bearer s3cret-pass\r\nConnection: close\r\n\r\n", addr)
		res, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("a path of no pocket: %d", res.StatusCode)
		}
	}
}

// A tcp:// listener whose port another program holds takes the port once
// it is free, as the program exits, rather than staying off.
func TestTCPListenerWaitsForPort(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HYLA_HOME", home)
	t.Setenv("HYLA_CONFIG", filepath.Join(home, "config"))
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := held.Addr().String()
	set := settings.Load()
	set.Listen = []string{"tcp://" + addr}
	if err := settings.Save(set); err != nil {
		t.Fatal(err)
	}
	settings.Reload()
	l := &listeners{d: testDaemon(t), on: map[string]*listener{}}
	t.Cleanup(l.close)
	l.set(set.Listen)
	go func() {
		time.Sleep(500 * time.Millisecond)
		held.Close()
	}()
	for end := time.Now().Add(10 * time.Second); ; {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			c.Close()
			return
		}
		if time.Now().After(end) {
			t.Fatalf("listening on %s after the port was free: %v", addr, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A connection that starts as HTTP is HylaPocket's, and one that starts
// with a password is Hyla's.
func TestLooksHTTP(t *testing.T) {
	for line, want := range map[string]bool{
		"GET /pocket/api/control HTTP/1.1\r\n": true,
		"POST /x HTTP/1.0\r\n":                 true,
		"OPTIONS * HTTP/1.1\r\n":               true,
		"secret-password\n":                    false,
		"{\"kind\":\"control\"}\n":             false,
	} {
		if got := looksHTTP(line); got != want {
			t.Errorf("looksHTTP(%q) = %v", strings.TrimSpace(line), got)
		}
	}
}

// A tcp:// listener takes no more than maxTCPConns connections at once,
// and takes them again as they end.
func TestTCPListenerConnectionCap(t *testing.T) {
	d := pocketForTest()
	d.clients = map[*proto.ClientInfo]struct{}{}
	t.Cleanup(d.stop)
	addr := tcpListenerFor(t, d, "s3cret-pass")
	// ask is HylaPocket's request for the state: HTTP, with the password.
	ask := func() (int, error) {
		req, err := http.NewRequest("GET", "http://"+addr+pocketPrefix+"api/state", nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Authorization", "Bearer s3cret-pass")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err
		}
		resp.Body.Close()
		return resp.StatusCode, nil
	}
	var held []net.Conn
	defer func() {
		for _, c := range held {
			c.Close()
		}
	}()
	for range maxTCPConns {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
	}

	// One over is refused: closed, before it says anything.
	over, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer over.Close()
	over.SetReadDeadline(time.Now().Add(5 * time.Second))
	if b, err := io.ReadAll(over); err != nil || len(b) != 0 {
		t.Errorf("a connection over the cap read %q, %v", b, err)
	}

	// A place its client leaves is one another takes, at once. The
	// request over the cap asked again: none of their connections is its.
	held[len(held)-1].Close()
	held = held[:len(held)-1]
	for end := time.Now().Add(5 * time.Second); ; {
		if code, err := ask(); err == nil && code == 200 {
			return
		}
		if time.Now().After(end) {
			t.Fatal("a place a connection left is not taken again")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
