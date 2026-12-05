package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/tailscale/tailcat"
)

// A tailcat listener (tailcat.go) for hylad: a Tailcat server that hylad's
// remote server answers the clients of, as it answers an http(s)://
// listener's, at the listener's pair code as its address.

// TailcatRelay is hylad's tailcat listener.
type TailcatRelay struct {
	*TailcatServer
	ln net.Listener
}

// TailcatServer is a Tailcat server with hylad's remote server on one of
// its ports.
type TailcatServer struct {
	*tailcat.Server
	PairCode string // hylad's address, tailcat:// and the pair code
}

// ServePocket makes pocket the handler a tailcat server's other port
// serves, at port: a phone opens that port beside Hyla, and has no Hyla
// connection to open it over. Every other port, and port itself when
// pocket is nil, answers nothing.
func ServePocket(port string, pocket http.Handler) {
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		n = 7297
	}
	pocketMu.Lock()
	pocketPort, pocketHandler = uint16(n), pocket
	pocketMu.Unlock()
}

var (
	pocketMu      sync.RWMutex
	pocketPort    uint16
	pocketHandler http.Handler
)

func getPocketHandler() http.Handler {
	pocketMu.RLock()
	h := pocketHandler
	pocketMu.RUnlock()
	return h
}

func getPocketPortAndHandler() (uint16, http.Handler) {
	pocketMu.RLock()
	p, h := pocketPort, pocketHandler
	pocketMu.RUnlock()
	return p, h
}

// servePocket answers a connection of the server's other port: one HTTP
// connection of HylaPocket's, which ends as it does.
func servePocket(conn net.Conn) {
	h := getPocketHandler()
	if h == nil {
		_ = conn.Close()
		return
	}
	srv := &http.Server{
		Handler: h,
		// A connection of the relay's port that reads but never answers
		// ends: its header, and each request's, within the time, and one
		// that trickles a body gets at most a little more.
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          log.New(io.Discard, "", 0),
		ConnState: func(_ net.Conn, st http.ConnState) {
			// A hijacked connection belongs to its handler now - HylaPocket's WebSocket, which
			// closes the stream itself when it ends; closing it here ended every WebSocket right
			// after its 101.
			if st == http.StateClosed {
				conn.Close()
			}
		},
	}
	_ = srv.Serve(&oneConnListener{conn: conn})
}

// oneConnListener answers one connection, and then none: http.Server
// takes it as it takes a listener's.
type oneConnListener struct {
	conn net.Conn
	done bool
}

func (l *oneConnListener) Accept() (net.Conn, error) {
	if l.done {
		return nil, io.EOF
	}
	l.done = true
	return l.conn, nil
}

func (l *oneConnListener) Close() error   { return nil }
func (l *oneConnListener) Addr() net.Addr { return l.conn.LocalAddr() }

// ListenTailcat starts hylad's tailcat listener on port for the key at
// path (TailcatKeyAt), whose pair code it makes, and answers the
// connections it takes with srv, within ctx. Hylad is "hyla", for
// whomever lists the clients.
func ListenTailcat(ctx context.Context, path, port string) (*TailcatRelay, error) {
	k, err := TailcatKeyAt(ctx, path)
	if err != nil {
		return nil, err
	}
	code, err := TailcatAddress(ctx, k)
	if err != nil {
		return nil, err
	}
	// The region's map, which the code's region came from: the server
	// starts at that region.
	dm, err := tailcat.FetchDERPMap(ctx, tailcat.DERPMapURL(relayURL()))
	if err != nil {
		return nil, fmt.Errorf("the tailcat relay: %w", err)
	}
	ci, err := tailcat.ParseAddr(tailcat.Addr(code))
	if err != nil {
		return nil, fmt.Errorf("tailcat: %w", err)
	}
	if len(ci.Region) == 0 {
		return nil, errors.New("tailcat: the pair code names no relay")
	}
	region := relayRegion(dm, k.Region)
	if region == nil {
		return nil, fmt.Errorf("tailcat: region %s is not in %s", k.Region, relayURL())
	}
	priv := &tailcat.PrivateKey{Public: ci}
	if err := priv.Private.UnmarshalText([]byte(k.Key)); err != nil {
		return nil, fmt.Errorf("tailcat key: %w", err)
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return nil, fmt.Errorf("tailcat: %q is no port", port)
	}
	s := &tailcat.Server{
		Key:          priv.Private,
		PresharedKey: priv.Public.PresharedKey,
		Region:       region,
		// The relay map, which names the clients' region.
		DERPMapURL: relayURL(),
		// Every other port is HylaPocket's, which a phone opens beside
		// the mux: hylad says so with ServePocketPort (pocket.go).
		OnTCP: func(port uint16) func(net.Conn) {
			pp, ph := getPocketPortAndHandler()
			if port == pp && ph != nil {
				return servePocket
			}
			return func(c net.Conn) { c.Close() }
		},
		// No ServedTCPPorts: the filter admits every port to OnTCP as it
		// signs the handshake, and the port goes away from it. The
		// listeners take their own ports when Listen runs, so a
		// ServedTCPPorts set now would leave one of them out, and its
		// SYN would go unanswered.
	}
	ln, err := s.Listen(ctx, "tcp", ":"+strconv.FormatUint(n, 10))
	if err != nil {
		s.Close()
		return nil, err
	}
	return &TailcatRelay{TailcatServer: &TailcatServer{Server: s, PairCode: "tailcat://" + code}, ln: ln}, nil
}

// Accept takes a connection to the listener's port, which carries what
// hylad's own connections do: the pair code admitted it.
func (r *TailcatRelay) Accept() (net.Conn, error) { return r.ln.Accept() }

// Close stops the listener, and the server with it.
func (r *TailcatRelay) Close() {
	r.ln.Close()
	r.Server.Close()
}
