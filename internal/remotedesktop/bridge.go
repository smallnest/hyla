package remotedesktop

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// LocalBridge runs a loopback HTTP + WebSocket server that serves the HTML5
// remote desktop viewer and proxies binary frames to a remote BeaconTower
// "desktop" E2EE stream. Access is gated by a per-bridge random token.
type LocalBridge struct {
	ln     net.Listener
	srv    *http.Server
	token  string
	title  string
	dialFn func(ctx context.Context) (net.Conn, error)

	mu     sync.Mutex
	closed bool
}

// NewLocalBridge starts a loopback viewer bridge on 127.0.0.1:0.
func NewLocalBridge(title string, dial func(ctx context.Context) (net.Conn, error)) (*LocalBridge, error) {
	if dial == nil {
		return nil, errors.New("remotedesktop: dial function is required")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	return newLocalBridgeWithListener(ln, title, dial)
}

func newLocalBridgeWithListener(ln net.Listener, title string, dial func(ctx context.Context) (net.Conn, error)) (*LocalBridge, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		_ = ln.Close()
		return nil, err
	}

	b := &LocalBridge{
		ln:     ln,
		token:  hex.EncodeToString(raw[:]),
		title:  title,
		dialFn: dial,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", b.handleIndex)
	mux.HandleFunc("/ws", b.handleWS)

	b.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		_ = b.srv.Serve(ln)
	}()
	return b, nil
}

// URL returns the authenticated viewer URL for opening in a browser or WebView.
func (b *LocalBridge) URL() string {
	return fmt.Sprintf("http://%s/?token=%s", b.ln.Addr().String(), b.token)
}

// Close shuts down the local bridge server.
func (b *LocalBridge) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	b.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return b.srv.Shutdown(ctx)
}

func (b *LocalBridge) validToken(r *http.Request) bool {
	got := r.URL.Query().Get("token")
	return subtle.ConstantTimeCompare([]byte(got), []byte(b.token)) == 1
}

func (b *LocalBridge) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if !b.validToken(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, ViewerHTML(ViewerOptions{
		Title:    b.title,
		WSPath:   "/ws?token=" + b.token,
		Subtitle: "BeaconTower E2EE",
	}))
}

func (b *LocalBridge) handleWS(w http.ResponseWriter, r *http.Request) {
	if !b.validToken(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(MaxFramePayload + 16)
	defer ws.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	dialCtx, dialCancel := context.WithTimeout(ctx, 15*time.Second)
	conn, err := b.dialFn(dialCtx)
	dialCancel()
	if err != nil {
		_ = ws.Write(ctx, websocket.MessageBinary, EncodeFrame(FrameError, []byte("Failed to connect to remote host: "+err.Error())))
		_ = ws.Close(websocket.StatusInternalError, "dial failed")
		return
	}
	defer conn.Close()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	errCh := make(chan error, 2)

	// Remote stream -> WebSocket.
	go func() {
		for {
			f, err := ReadFrame(conn)
			if err != nil {
				errCh <- err
				return
			}
			if err := ws.Write(ctx, websocket.MessageBinary, EncodeFrame(f.Type, f.Payload)); err != nil {
				errCh <- err
				return
			}
		}
	}()

	// WebSocket -> Remote stream.
	go func() {
		for {
			_, raw, err := ws.Read(ctx)
			if err != nil {
				errCh <- err
				return
			}
			f, err := DecodeFrame(raw)
			if err != nil {
				errCh <- err
				return
			}
			if err := WriteFrame(conn, f.Type, f.Payload); err != nil {
				errCh <- err
				return
			}
		}
	}()

	<-errCh
	cancel()
}
