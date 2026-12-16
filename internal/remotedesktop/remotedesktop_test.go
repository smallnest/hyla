package remotedesktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestFrameRoundTrip(t *testing.T) {
	payload := []byte("hello-desktop")
	raw := EncodeFrame(FrameClipboard, payload)

	f, err := DecodeFrame(raw)
	if err != nil {
		t.Fatalf("DecodeFrame: %v", err)
	}
	if f.Type != FrameClipboard || !bytes.Equal(f.Payload, payload) {
		t.Fatalf("unexpected decoded frame: %+v", f)
	}

	var buf bytes.Buffer
	if err := WriteFrame(&buf, FrameVideoJPEG, EncodeVideoPayload(123456, []byte{0xff, 0xd8, 0xff})); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	rf, err := ReadFrame(&buf)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	if rf.Type != FrameVideoJPEG {
		t.Fatalf("type = 0x%x, want 0x%x", rf.Type, FrameVideoJPEG)
	}
	pts := binary.BigEndian.Uint64(rf.Payload[:8])
	if pts != 123456 {
		t.Fatalf("pts = %d, want 123456", pts)
	}
}

type fakeCapture struct {
	mu       sync.Mutex
	keyReqs  int
	closed   bool
	onFrame  func(byte, uint64, []byte)
	onConfig func([]byte)
}

func (f *fakeCapture) RequestKeyFrame() {
	f.mu.Lock()
	f.keyReqs++
	f.mu.Unlock()
}

func (f *fakeCapture) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeCapture) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func makeFakeBackend() (*fakeCapture, *sync.Mutex, *[]string, hostBackend) {
	return makeFakeBackendWith(nil)
}

// makeFakeBackendWith is makeFakeBackend with hooks that run between the
// config and the frame of each synthetic capture. A hook can delay an old
// capture's frame until after a newer capture started, which happens when
// the frame callback of a capture that Close stopped is still in flight.
func makeFakeBackendWith(beforeFrame func(cfg CaptureConfig, c *fakeCapture)) (*fakeCapture, *sync.Mutex, *[]string, hostBackend) {
	var mu sync.Mutex
	var events []string
	fc := &fakeCapture{}
	clip := "initial-clip"

	b := hostBackend{
		startCapture: func(cfg CaptureConfig) (captureHandle, HelloPayload, error) {
			fc.onFrame = cfg.OnFrame
			fc.onConfig = cfg.OnConfig
			hello := HelloPayload{
				Hostname:      "test-host",
				OS:            "darwin",
				Width:         1920,
				Height:        1080,
				Scale:         2,
				FPS:           cfg.FPS,
				Codec:         cfg.Codec,
				DisplayIndex:  cfg.DisplayIndex,
				Displays:      []DisplayInfo{{Index: 0, Width: 1920, Height: 1080, Scale: 2}},
				HasScreenPerm: true,
				HasInputPerm:  true,
			}
			// Emit one synthetic frame shortly after start.
			go func() {
				if cfg.Codec == "h264" && cfg.OnConfig != nil {
					cfg.OnConfig([]byte{0, 0, 0, 1, 0x67, 0x42, 0xe0, 0x1f})
				}
				if beforeFrame != nil {
					beforeFrame(cfg, fc)
				}
				if cfg.OnFrame != nil {
					if cfg.Codec == "jpeg" {
						cfg.OnFrame(FrameVideoJPEG, 1000, []byte{0xff, 0xd8, 0xff, 0xd9})
					} else {
						cfg.OnFrame(FrameVideoKeyframe, 1000, []byte{0, 0, 0, 1, 0x65, 0x88})
					}
				}
			}()
			return fc, hello, nil
		},
		injectMouseMove: func(_ DisplayInfo, m MouseMove) {
			mu.Lock()
			events = append(events, "move")
			mu.Unlock()
		},
		injectMouseButton: func(_ DisplayInfo, _ MouseButton) {
			mu.Lock()
			events = append(events, "button")
			mu.Unlock()
		},
		injectMouseWheel: func(_ DisplayInfo, _ MouseWheel) {
			mu.Lock()
			events = append(events, "wheel")
			mu.Unlock()
		},
		injectKey: func(k KeyEvent) {
			mu.Lock()
			events = append(events, "key:"+k.Code)
			mu.Unlock()
		},
		injectText: func(s string) {
			mu.Lock()
			events = append(events, "text:"+s)
			mu.Unlock()
		},
		readClipboard: func() string {
			mu.Lock()
			defer mu.Unlock()
			return clip
		},
		writeClipboard: func(s string) {
			mu.Lock()
			clip = s
			events = append(events, "clip:"+s)
			mu.Unlock()
		},
	}
	return fc, &mu, &events, b
}

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

type pipeListener struct {
	ch     chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{ch: make(chan net.Conn, 16), closed: make(chan struct{})}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr("127.0.0.1:0") }

func (l *pipeListener) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	c1, c2 := net.Pipe()
	select {
	case l.ch <- c2:
		return c1, nil
	case <-l.closed:
		c1.Close()
		c2.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		c1.Close()
		c2.Close()
		return nil, ctx.Err()
	}
}

func TestServeSessionAndLocalBridge(t *testing.T) {
	_, evMu, events, b := makeFakeBackend()
	ln := newPipeListener()

	bridge, err := newLocalBridgeWithListener(ln, "test-host", func(_ context.Context) (net.Conn, error) {
		c1, c2 := net.Pipe()
		go func() {
			defer c2.Close()
			_ = serveSession(context.Background(), connTransport{conn: c2}, b)
		}()
		return c1, nil
	})
	if err != nil {
		t.Fatalf("newLocalBridgeWithListener: %v", err)
	}
	defer bridge.Close()

	hc := &http.Client{Transport: &http.Transport{DialContext: ln.DialContext}}

	// 1. Unauthorized index request must be rejected.
	resp, err := hc.Get("http://" + bridge.ln.Addr().String() + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want 401", resp.StatusCode)
	}

	// 2. Authorized index request returns HTML5 viewer.
	resp, err = hc.Get(bridge.URL())
	if err != nil {
		t.Fatalf("GET bridge.URL(): %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "VideoDecoder") {
		t.Fatalf("unexpected viewer response: status=%d len=%d", resp.StatusCode, len(body))
	}

	// 3. Connect WebSocket to bridge and verify Hello + video + ping/pong + input.
	wsURL := strings.Replace(bridge.URL(), "http://", "ws://", 1)
	wsURL = strings.Replace(wsURL, "/?token=", "/ws?token=", 1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ws, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: hc})
	if err != nil {
		t.Fatalf("websocket.Dial: %v", err)
	}
	defer ws.CloseNow()

	// Send ping and key/move controls.
	var pingBuf [8]byte
	binary.BigEndian.PutUint64(pingBuf[:], 99999)
	if err := ws.Write(ctx, websocket.MessageBinary, EncodeFrame(CtrlPing, pingBuf[:])); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	if err := ws.Write(ctx, websocket.MessageBinary, EncodeFrame(CtrlKey, MarshalJSONFrame(KeyEvent{Code: "KeyA", Down: true}))); err != nil {
		t.Fatalf("write key: %v", err)
	}
	if err := ws.Write(ctx, websocket.MessageBinary, EncodeFrame(CtrlClipboard, []byte("from-viewer"))); err != nil {
		t.Fatalf("write clipboard: %v", err)
	}

	var gotHello, gotVideo, gotPong bool
	for !(gotHello && gotVideo && gotPong) {
		_, raw, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("ws.Read: %v (hello=%v video=%v pong=%v)", err, gotHello, gotVideo, gotPong)
		}
		f, err := DecodeFrame(raw)
		if err != nil {
			t.Fatalf("DecodeFrame: %v", err)
		}
		switch f.Type {
		case FrameHello:
			var h HelloPayload
			if err := json.Unmarshal(f.Payload, &h); err != nil {
				t.Fatalf("unmarshal hello: %v", err)
			}
			if h.Hostname != "test-host" || h.Width != 1920 {
				t.Fatalf("unexpected hello: %+v", h)
			}
			gotHello = true
		case FrameVideoKeyframe, FrameVideoJPEG:
			gotVideo = true
		case FramePong:
			if binary.BigEndian.Uint64(f.Payload) != 99999 {
				t.Fatalf("pong mismatch")
			}
			gotPong = true
		}
	}

	// Verify controls arrived at backend.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		evMu.Lock()
		joined := strings.Join(*events, ",")
		evMu.Unlock()
		if strings.Contains(joined, "key:KeyA") && strings.Contains(joined, "clip:from-viewer") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	evMu.Lock()
	t.Fatalf("expected key and clipboard events, got %v", *events)
	evMu.Unlock()
}

func TestServeWebSocketDirect(t *testing.T) {
	_, _, _, b := makeFakeBackend()
	ln := newPipeListener()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveWebSocketWithBackend(w, r, b)
	})}
	go srv.Serve(ln)
	defer srv.Close()

	hc := &http.Client{Transport: &http.Transport{DialContext: ln.DialContext}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ws, _, err := websocket.Dial(ctx, "ws://127.0.0.1:0/", &websocket.DialOptions{HTTPClient: hc})
	if err != nil {
		t.Fatalf("websocket.Dial: %v", err)
	}
	defer ws.CloseNow()

	// Switch to JPEG via CtrlConfig and expect a JPEG frame.
	if err := ws.Write(ctx, websocket.MessageBinary, EncodeFrame(CtrlConfig, MarshalJSONFrame(ClientConfig{Codec: "jpeg", FPS: 15}))); err != nil {
		t.Fatalf("write config: %v", err)
	}
	for {
		_, raw, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("ws.Read: %v", err)
		}
		f, err := DecodeFrame(raw)
		if err != nil {
			t.Fatalf("DecodeFrame: %v", err)
		}
		if f.Type == FrameVideoJPEG {
			return
		}
	}
}

// TestServeWebSocketDirectIgnoresStoppedCaptureFrame checks that a frame from
// a capture that a CtrlConfig restart stopped cannot replace or follow the
// frame of the new capture. The first capture's frame is held in flight until
// the viewer has received the new JPEG frame, then released; the viewer must
// not receive that stale keyframe.
func TestServeWebSocketDirectIgnoresStoppedCaptureFrame(t *testing.T) {
	h264Held := make(chan struct{})
	newDelivered := make(chan struct{})
	var oldGens atomic.Int32
	_, _, _, b := makeFakeBackendWith(func(cfg CaptureConfig, _ *fakeCapture) {
		switch cfg.Codec {
		case "h264":
			if oldGens.Add(1) == 1 {
				close(h264Held)
			}
			<-newDelivered
		}
	})
	ln := newPipeListener()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveWebSocketWithBackend(w, r, b)
	})}
	go srv.Serve(ln)
	defer srv.Close()

	hc := &http.Client{Transport: &http.Transport{DialContext: ln.DialContext}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws://127.0.0.1:0/", &websocket.DialOptions{HTTPClient: hc})
	if err != nil {
		t.Fatalf("websocket.Dial: %v", err)
	}
	defer ws.CloseNow()

	// Wait until the initial h264 capture's callback is in flight.
	select {
	case <-h264Held:
	case <-ctx.Done():
		t.Fatal("initial h264 capture frame did not start")
	}
	if err := ws.Write(ctx, websocket.MessageBinary, EncodeFrame(CtrlConfig, MarshalJSONFrame(ClientConfig{Codec: "jpeg", FPS: 15}))); err != nil {
		t.Fatalf("write config: %v", err)
	}
	for {
		_, raw, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("ws.Read: %v", err)
		}
		f, err := DecodeFrame(raw)
		if err != nil {
			t.Fatalf("DecodeFrame: %v", err)
		}
		if f.Type == FrameVideoJPEG {
			break
		}
	}
	// Release the stopped capture's in-flight frame and verify it never
	// reaches the viewer.
	close(newDelivered)
	waitCtx, stop := context.WithTimeout(ctx, 200*time.Millisecond)
	defer stop()
	for {
		_, raw, err := ws.Read(waitCtx)
		if err != nil {
			break
		}
		f, err := DecodeFrame(raw)
		if err != nil {
			t.Fatalf("DecodeFrame: %v", err)
		}
		if f.Type == FrameVideoKeyframe || f.Type == FrameVideoDelta {
			t.Fatalf("received stale video frame type 0x%x after the new capture's JPEG", f.Type)
		}
	}
}
