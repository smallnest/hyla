package daemon

import (
	"hyla/internal/appdir"

	"bufio"
	"context"
	"crypto/subtle"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"hyla/internal/proto"
	"hyla/internal/remote"
	"hyla/internal/remotedesktop"
	"hyla/internal/settings"
)

// listeners are hylad's network listeners (Options.Listen, else the
// configuration's listen key, which they follow as it changes), which
// take remote connections over tailcat, admitted by a pair code. They are
// off unless asked for.
type listeners struct {
	d *Daemon

	mu sync.Mutex
	// on are the listeners asked for, by what the configuration calls
	// them.
	on     map[string]*listener
	closed bool
	// tcpConns is how many connections the tcp:// listeners serve now.
	tcpConns int
	// pocket is HylaPocket's server, which a tailcat listener answers
	// beside hylad's, under HylaPocket's own paths.
	pocket PocketServer
}

// listener is one of the listeners, which stops, and drops the
// connections it took, as its context ends.
type listener struct {
	spec        remote.Listen
	ctx         context.Context
	cancel      context.CancelFunc
	servers     []*http.Server // listeners.mu's
	socket      string
	tailcat     *remote.TailcatRelay     // tailcat's
	beacontower *remote.BeaconTowerRelay // beacontower's
	tcp         net.Listener             // a tcp::// listener's
}

// listen starts the network listeners.
func (d *Daemon) listen() *listeners {
	l := &listeners{d: d, on: map[string]*listener{}, pocket: NewPocket(d, d.log)}
	set := settings.Load()
	remote.SetRelay(set.TailcatRelay)
	specs := d.opts.Listen
	if specs != nil {
		l.set(specs)
		return l
	}
	// The others, after hylad answers: a relay takes a while to join, and
	// the socket a client waits on answers at once.
	l.set(nil)
	go func() {
		l.set(set.Listen)
		l.follow(set)
	}()
	return l
}

// follow applies the configuration's listen as it changes, as Settings ›
// Hosts turns this machine's listener on and off.
func (l *listeners) follow(last settings.Settings) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-l.d.quit:
			return
		case <-t.C:
		}
		set := settings.Load()
		tailcatChanged := set.TailcatRelay != last.TailcatRelay || set.TailcatRotate != last.TailcatRotate
		beaconChanged := set.BeaconTowerRelay != last.BeaconTowerRelay || set.BeaconTowerToken != last.BeaconTowerToken || set.BeaconTowerRotate != last.BeaconTowerRotate
		if slices.Equal(set.Listen, last.Listen) && !tailcatChanged && !beaconChanged {
			continue
		}
		remote.SetRelay(set.TailcatRelay)
		last = set
		// Reload listeners whose relay configuration or rotated keys changed.
		for _, s := range set.Listen {
			spec, err := remote.ParseListen(s)
			if err != nil {
				continue
			}
			if (spec.Kind == "tailcat" && tailcatChanged) || (spec.Kind == "beacontower" && beaconChanged) {
				l.drop(spec.String())
			}
		}
		l.set(set.Listen)
	}
}

// set makes the listeners those of specs, stopping the others.
func (l *listeners) set(specs []string) {
	want := map[string]remote.Listen{}
	for _, s := range specs {
		spec, err := remote.ParseListen(s)
		if err != nil {
			l.d.log.Printf("listen: %v", err)
			continue
		}
		want[spec.String()] = spec
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return
	}
	for name, ln := range l.on {
		if _, ok := want[name]; !ok {
			l.d.log.Printf("no longer listening on %s", name)
			ln.stop()
			delete(l.on, name)
		}
	}
	for name, spec := range want {
		if l.on[name] != nil {
			continue
		}
		ln := &listener{spec: spec}
		ln.ctx, ln.cancel = context.WithCancel(context.Background())
		l.on[name] = ln
		if spec.Kind == "tcp" {
			go l.tcpListener(ln)
			continue
		}
		if spec.Kind == "beacontower" {
			go l.beaconTowerListener(ln)
			continue
		}
		go l.tailcatListener(ln)
	}
}

// drop stops the listener named name, which set starts again as it
// starts one a configuration adds.
func (l *listeners) drop(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if ln := l.on[name]; ln != nil {
		ln.stop()
		delete(l.on, name)
	}
}

// active reports whether hylad listens on the network, for remote clients
// to find it there: it then never exits for being idle.
func (l *listeners) active() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.on) > 0
}

func (l *listeners) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	for _, ln := range l.on {
		ln.stop()
	}
	if l.pocket != nil {
		l.pocket.Close()
	}
}

// stop stops a listener, and the connections it took; listeners.mu is
// held.
func (ln *listener) stop() {
	ln.cancel()
	for _, s := range ln.servers {
		s.Close()
	}

	if ln.tailcat != nil {
		ln.tailcat.Close()
	}
	if ln.beacontower != nil {
		ln.beacontower.Close()
	}
	if ln.socket != "" {
		os.Remove(ln.socket)
	}
	if ln.tcp != nil {
		ln.tcp.Close()
	}
}

// tailcatListener listens through a tailcat relay, whose pair code is the
// listener's address: the key that makes it stays in hyla's directory, as
// the code is. A relay that cannot be joined, as one the network had not
// reached when hylad started, is tried again, with a longer wait each
// time, so that a listener the user turned on does not stay off until the
// settings change again.
func (l *listeners) tailcatListener(lis *listener) {
	wait := time.Second
	for {
		err := l.joinTailcat(lis)
		if err == nil || lis.ctx.Err() != nil {
			return
		}
		l.d.log.Printf("listen %s: %v: trying again in %s", lis.spec, err, wait)
		select {
		case <-lis.ctx.Done():
			return
		case <-time.After(wait):
		}
		if wait < time.Minute {
			wait *= 2
		}
	}
}

// joinTailcat starts the listener's relay, once, and keeps it.
func (l *listeners) joinTailcat(lis *listener) error {
	ctx, cancel := context.WithTimeout(lis.ctx, time.Minute)
	defer cancel()
	// HylaPocket is the server's other port: a phone opens one beside
	// Hyla's own connection, and the pair code admitted it (pocket.go).
	if l.pocket != nil {
		mux := http.NewServeMux()
		mux.Handle(l.pocket.PocketPath(), l.pocket)
		remote.ServePocket(lis.spec.PocketPort, mux)
	}
	r, err := remote.ListenTailcat(ctx, filepath.Join(appdir.Dir(), "tailcat.json"), lis.spec.Port)
	if err != nil {
		return err
	}
	l.mu.Lock()
	if lis.ctx.Err() != nil {
		l.mu.Unlock()
		r.Close()
		return nil
	}
	lis.tailcat = r
	lis.spec.Tailcat = strings.TrimPrefix(r.PairCode, "tailcat://")
	l.mu.Unlock()
	l.d.log.Printf("listening on %s (tailcat)", r.PairCode)
	// Hyla reaches this machine on the listener's own port, which the pair
	// code admitted: the connections carry its protocol, as the socket's.
	go l.serveTailcat(r)
	return nil
}

// serveTailcat serves Hyla's own connections to a tailcat listener, whose
// port is the listener's: the pair code is all that admits them.
func (l *listeners) serveTailcat(r *remote.TailcatRelay) {
	for {
		c, err := r.Accept()
		if err != nil {
			return
		}
		go l.d.serve(c, identity{peer: "the pair code", via: "tailcat"})
	}
}

// beaconTowerListener registers with the user's configured BeaconTower relay
// and retries with exponential backoff until stopped.
func (l *listeners) beaconTowerListener(lis *listener) {
	wait := time.Second
	for {
		err := l.joinBeaconTower(lis)
		if err == nil || lis.ctx.Err() != nil {
			return
		}
		l.d.log.Printf("listen %s: %v: trying again in %s", lis.spec, err, wait)
		select {
		case <-lis.ctx.Done():
			return
		case <-time.After(wait):
		}
		if wait < time.Minute {
			wait *= 2
		}
	}
}

func (l *listeners) joinBeaconTower(lis *listener) error {
	set := settings.Load()
	relayAddr := strings.TrimSpace(set.BeaconTowerRelay)
	if relayAddr == "" {
		l.d.log.Printf("listen %s: beacontower-relay is not configured", lis.spec)
		return nil
	}
	if l.pocket != nil {
		mux := http.NewServeMux()
		mux.Handle(l.pocket.PocketPath(), l.pocket)
		remote.ServePocket(lis.spec.PocketPort, mux)
	}
	remote.ServeDesktop(serveDesktop)
	r, err := remote.ListenBeaconTower(lis.ctx, remote.BeaconTowerKeyPath(), relayAddr, set.BeaconTowerToken)
	if err != nil {
		return err
	}
	l.mu.Lock()
	if lis.ctx.Err() != nil {
		l.mu.Unlock()
		r.Close()
		return nil
	}
	lis.beacontower = r
	l.mu.Unlock()
	l.d.log.Printf("listening on %s (beacontower)", r.PairCode)
	go l.serveBeaconTower(r)
	return nil
}

// serveDesktop takes a BeaconTower "desktop" stream: refused while the
// configuration does not allow remote desktop, as the settings' toggle
// turns it.
func serveDesktop(c net.Conn) {
	if !settings.Load().RemoteDesktop {
		_ = c.Close()
		return
	}
	remotedesktop.ServeConn(c)
}

func (l *listeners) serveBeaconTower(r *remote.BeaconTowerRelay) {
	for {
		c, err := r.Accept()
		if err != nil {
			return
		}
		go l.d.serve(c, identity{peer: "beacontower", via: "beacontower"})
	}
}

// tcpListener listens on this machine's network, at the address the
// configuration names: the password of its listeners admits every
// connection, which Hyla and HylaPocket ask for by the address alone.
func (l *listeners) tcpListener(lis *listener) {
	addr := net.JoinHostPort(lis.spec.Host, lis.spec.Port)
	var ln net.Listener
	var err error
	// A port another program took may be free a moment later, as after a
	// restart: this machine's listener asks again, as the tailcat one does.
	for wait := time.Second; ; wait = min(wait*2, time.Minute) {
		ln, err = net.Listen("tcp", addr)
		if err == nil {
			break
		}
		l.d.log.Printf("listen %s: %v: trying again in %s", lis.spec, err, wait)
		select {
		case <-lis.ctx.Done():
			return
		case <-time.After(wait):
		}
	}
	l.mu.Lock()
	if lis.ctx.Err() != nil {
		l.mu.Unlock()
		ln.Close()
		return
	}
	lis.tcp = ln
	l.tcpConns = 0 // the connections it took before are gone
	l.mu.Unlock()
	l.d.log.Printf("listening on %s (tcp)", addr)
	for {
		c, err := ln.Accept()
		if err != nil {
			if lis.ctx.Err() != nil {
				// A connection that reached the port as its listener ended
				// is served, rather than reset, as the port's clients ask
				// again then.
				served := 0
				for {
					c, err := ln.Accept()
					if err != nil || served == maxTCPConns {
						return
					}
					served++
					go l.serveTCPUncounted(c)
				}
			}
			// The port went, as another program took it: the listener starts
			// again, once its port is free, as the first try does.
			l.d.log.Printf("listen %s: %v: listening again", lis.spec, err)
			l.mu.Lock()
			lis.tcp = nil
			l.mu.Unlock()
			go l.tcpListener(lis)
			return
		}
		if !l.admitTCP() {
			// The listener has as many connections as it takes: the one
			// over is closed, and the client asks again, as it does after
			// a listener restarts.
			l.d.log.Printf("listen %s: %d connections: refused %s", lis.spec, maxTCPConns, c.RemoteAddr())
			c.Close()
			continue
		}
		go func() {
			defer l.endTCP()
			l.serveTCP(c)
		}()
	}
}

// serveTCPUncounted serves a connection whose listener ended as it came,
// closed once it says its Hello.
func (l *listeners) serveTCPUncounted(c net.Conn) {
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _ = bufio.NewReaderSize(c, 64<<10).ReadString('\n')
	c.Close()
}

// maxTCPConns is how many connections a tcp:// listener serves at once:
// enough for this machine's clients, its many panes' streams, and a
// few other machines', and few enough that a flood of connections, which
// the password has not admitted yet, cannot take this daemon's memory, or
// the clients' places.
const maxTCPConns = 256

// admitTCP takes a place among a tcp:// listener's connections, unless
// there is none.
func (l *listeners) admitTCP() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tcpConns >= maxTCPConns {
		return false
	}
	l.tcpConns++
	return true
}

// endTCP gives up a place among a tcp:// listener's connections.
func (l *listeners) endTCP() {
	l.mu.Lock()
	l.tcpConns--
	l.mu.Unlock()
}

// serveTCP takes a connection of a tcp:// listener: the password first,
// then Hyla's own protocol, or, as a client of HylaPocket asks, HTTP.
func (l *listeners) serveTCP(c net.Conn) {
	r := bufio.NewReaderSize(c, 64<<10)
	// Not the server's ReadTimeout: HylaPocket's WebSocket reads the
	// pane's input for as long as it shows it.
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	line, err := r.ReadString('\n')
	if err != nil {
		c.Close()
		return
	}
	if looksHTTP(line) {
		c.SetReadDeadline(time.Time{})
		l.serveHTTP(c, r, line)
		return
	}
	if !l.password(strings.TrimSpace(line)) {
		l.d.log.Printf("refused %s: no password", c.RemoteAddr())
		c.Close()
		return
	}
	hello, err := proto.ReadLine(r, 64<<10)
	if err != nil {
		c.Close()
		return
	}
	l.d.serveHello(c, r, hello, identity{peer: "the password", via: "tcp"})
}

// password reports whether s is the password of the configuration's
// listeners, as listen-token sets it, in constant time.
func (l *listeners) password(s string) bool {
	want := settings.Load().ListenToken
	if want == "" || s == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(s), []byte(want)) == 1
}

// looksHTTP tells an HTTP request line, as HylaPocket's connections begin,
// from the password of Hyla's own protocol.
func looksHTTP(line string) bool {
	for _, m := range []string{"GET ", "POST ", "PUT ", "HEAD ", "OPTIONS ", "DELETE ", "PATCH "} {
		if strings.HasPrefix(line, m) {
			return true
		}
	}
	return false
}

// serveHTTP answers a connection of HylaPocket's, whose request line came
// first, line, with the password it carries.
func (l *listeners) serveHTTP(c net.Conn, r *bufio.Reader, line string) {
	conn := &readConn{Conn: c, r: io.MultiReader(strings.NewReader(line), r)}
	h := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		conn.stream = strings.HasPrefix(req.URL.Path, pocketPrefix)
		if !l.token(req) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="hyla"`)
			http.Error(w, "this is Hyla's: the password admits you", http.StatusUnauthorized)
			return
		}
		if l.pocket == nil || !strings.HasPrefix(req.URL.Path, l.pocket.PocketPath()) {
			http.NotFound(w, req)
			return
		}
		l.pocket.ServeHTTP(w, req)
	})
	one := &oneConn{conn: conn, addr: c.LocalAddr()}
	srv := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 15 * time.Second,
		// A client that stops reading ends, rather than holding its
		// connection and its goroutine for good. HylaPocket's stream
		// shows the pane as long as it runs, and keeps no write deadline
		// while it does, which would end it mid-stream.
		ReadTimeout:    40 * time.Second,
		WriteTimeout:   2 * time.Minute,
		MaxHeaderBytes: 1 << 20,
		ConnState: func(c net.Conn, st http.ConnState) {
			if st == http.StateActive {
				c.SetWriteDeadline(conn.deadline())
			}
		},
		ErrorLog: l.d.log,
	}
	srv.Serve(one)
}

// token reports whether a request carries the password, as HylaPocket
// sends it (Authorization: Bearer) or as a browser URL carries it (?token=).
func (l *listeners) token(r *http.Request) bool {
	const prefix = "Bearer "
	if h := r.Header.Get("Authorization"); len(h) > len(prefix) && strings.EqualFold(h[:len(prefix)], prefix) {
		if l.password(strings.TrimSpace(h[len(prefix):])) {
			return true
		}
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return l.password(q)
	}
	return false
}

// readConn is a connection whose first bytes were read already.
type readConn struct {
	net.Conn
	r io.Reader
	// mu guards r, which another read of the server's waiter takes once
	// this connection waits for its next request.
	mu sync.Mutex
	// stream tells that its request is HylaPocket's, which the handler
	// reads before the server sets the write deadline.
	stream bool
}

// deadline is when a write of the connection's request times out: never,
// for HylaPocket's stream.
func (c *readConn) deadline() time.Time {
	if c.stream {
		return time.Time{}
	}
	return time.Now().Add(2 * time.Minute)
}

func (c *readConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.r.Read(p)
}

// oneConn is a listener of one connection, for the HTTP server of a
// HylaPocket connection.
type oneConn struct {
	conn net.Conn
	addr net.Addr
}

func (o *oneConn) Accept() (net.Conn, error) {
	if o.conn == nil {
		return nil, io.EOF
	}
	c := o.conn
	o.conn = nil
	return c, nil
}

func (o *oneConn) Close() error   { return nil }
func (o *oneConn) Addr() net.Addr { return o.addr }
