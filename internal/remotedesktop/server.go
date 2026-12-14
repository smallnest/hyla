package remotedesktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

type captureHandle interface {
	RequestKeyFrame()
	Close()
}

type hostBackend struct {
	startCapture      func(cfg CaptureConfig) (captureHandle, HelloPayload, error)
	injectMouseMove   func(DisplayInfo, MouseMove)
	injectMouseButton func(DisplayInfo, MouseButton)
	injectMouseWheel  func(DisplayInfo, MouseWheel)
	injectKey         func(KeyEvent)
	injectText        func(string)
	readClipboard     func() string
	writeClipboard    func(string)
}

func defaultBackend() hostBackend {
	return hostBackend{
		startCapture: func(cfg CaptureConfig) (captureHandle, HelloPayload, error) {
			return StartCapture(cfg)
		},
		injectMouseMove:   InjectMouseMove,
		injectMouseButton: InjectMouseButton,
		injectMouseWheel:  InjectMouseWheel,
		injectKey:         InjectKey,
		injectText:        InjectText,
		readClipboard:     ReadClipboard,
		writeClipboard:    WriteClipboard,
	}
}

type frameTransport interface {
	ReadFrame(ctx context.Context) (Frame, error)
	WriteFrame(ctx context.Context, typ byte, payload []byte) error
	Close() error
}

type connTransport struct {
	conn net.Conn
}

func (t connTransport) ReadFrame(_ context.Context) (Frame, error) {
	return ReadFrame(t.conn)
}

func (t connTransport) WriteFrame(_ context.Context, typ byte, payload []byte) error {
	return WriteFrame(t.conn, typ, payload)
}

func (t connTransport) Close() error {
	return t.conn.Close()
}

type wsTransport struct {
	conn *websocket.Conn
}

func (t wsTransport) ReadFrame(ctx context.Context) (Frame, error) {
	_, data, err := t.conn.Read(ctx)
	if err != nil {
		return Frame{}, err
	}
	return DecodeFrame(data)
}

func (t wsTransport) WriteFrame(ctx context.Context, typ byte, payload []byte) error {
	return t.conn.Write(ctx, websocket.MessageBinary, EncodeFrame(typ, payload))
}

func (t wsTransport) Close() error {
	return t.conn.Close(websocket.StatusNormalClosure, "")
}

// ServeConn serves a remote desktop session over a raw stream (e.g. a
// BeaconTower "desktop" E2EE stream). It closes conn before returning.
func ServeConn(conn net.Conn) {
	defer conn.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = serveSession(ctx, connTransport{conn: conn}, defaultBackend())
}

// ServeWebSocket upgrades an HTTP request to a WebSocket and serves a remote
// desktop session on this host. Used by Hyla Pocket (/pocket/api/desktop/ws).
func ServeWebSocket(w http.ResponseWriter, r *http.Request) {
	serveWebSocketWithBackend(w, r, defaultBackend())
}

func serveWebSocketWithBackend(w http.ResponseWriter, r *http.Request, b hostBackend) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(MaxFramePayload + 16)
	defer ws.CloseNow()
	_ = serveSession(r.Context(), wsTransport{conn: ws}, b)
}

func serveSession(ctx context.Context, tr frameTransport, b hostBackend) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Ensure blocking ReadFrame unblocks when context is cancelled.
	go func() {
		<-ctx.Done()
		_ = tr.Close()
	}()

	ctrlCh := make(chan Frame, 64)
	var videoMu sync.Mutex
	var pendingVideo *Frame
	videoNotify := make(chan struct{}, 1)

	// cfgGen is the current capture. A capture's frame callback can run
	// after a restart closed it, and after the new capture sent a frame.
	// Drop such frames so they cannot replace the new capture's frame.
	var cfgGen atomic.Uint64

	enqueueCtrl := func(typ byte, payload []byte) {
		select {
		case ctrlCh <- Frame{Type: typ, Payload: payload}:
		case <-ctx.Done():
		}
	}

	enqueueVideo := func(gen uint64, typ byte, payload []byte) {
		videoMu.Lock()
		if gen != cfgGen.Load() {
			videoMu.Unlock()
			return
		}
		if pendingVideo != nil && pendingVideo.Type == FrameVideoKeyframe && typ == FrameVideoDelta {
			// Preserve an unsent keyframe over a newer delta frame.
			videoMu.Unlock()
			return
		}
		f := Frame{Type: typ, Payload: payload}
		pendingVideo = &f
		videoMu.Unlock()
		select {
		case videoNotify <- struct{}{}:
		default:
		}
	}

	// Single writer goroutine: control frames have priority; video is latest-frame-wins.
	writeErrCh := make(chan error, 1)
	go func() {
		for {
			// Drain control queue first.
			select {
			case f := <-ctrlCh:
				if err := tr.WriteFrame(ctx, f.Type, f.Payload); err != nil {
					writeErrCh <- err
					cancel()
					return
				}
				continue
			default:
			}

			select {
			case <-ctx.Done():
				writeErrCh <- ctx.Err()
				return
			case f := <-ctrlCh:
				if err := tr.WriteFrame(ctx, f.Type, f.Payload); err != nil {
					writeErrCh <- err
					cancel()
					return
				}
			case <-videoNotify:
				videoMu.Lock()
				f := pendingVideo
				pendingVideo = nil
				videoMu.Unlock()
				if f == nil {
					continue
				}
				if err := tr.WriteFrame(ctx, f.Type, f.Payload); err != nil {
					writeErrCh <- err
					cancel()
					return
				}
			}
		}
	}()

	var (
		capMu         sync.Mutex
		activeSession captureHandle
		activeDisplay DisplayInfo
		curCfg        = CaptureConfig{
			DisplayIndex: 0,
			FPS:          30,
			Bitrate:      4_000_000,
			JPEGQuality:  70,
			Codec:        "h264",
		}
	)

	stopCapture := func() {
		capMu.Lock()
		s := activeSession
		activeSession = nil
		capMu.Unlock()
		if s != nil {
			s.Close()
		}
	}
	defer stopCapture()

	startOrRestart := func(cfg CaptureConfig) {
		stopCapture()
		if cfg.FPS <= 0 {
			cfg.FPS = 30
		} else if cfg.FPS > 60 {
			cfg.FPS = 60
		}
		if cfg.JPEGQuality <= 0 {
			cfg.JPEGQuality = 70
		} else if cfg.JPEGQuality < 20 {
			cfg.JPEGQuality = 20
		} else if cfg.JPEGQuality > 95 {
			cfg.JPEGQuality = 95
		}
		if cfg.Bitrate <= 0 {
			cfg.Bitrate = 4_000_000
		}
		if cfg.Codec != "jpeg" {
			cfg.Codec = "h264"
		}

		gen := cfgGen.Add(1)
		cfg.OnConfig = func(spsPPS []byte) {
			if gen != cfgGen.Load() {
				return
			}
			cp := append([]byte(nil), spsPPS...)
			enqueueCtrl(FrameVideoConfig, cp)
		}
		cfg.OnFrame = func(typ byte, ptsUs uint64, data []byte) {
			enqueueVideo(gen, typ, EncodeVideoPayload(ptsUs, data))
		}
		cfg.OnError = func(err error) {
			if err != nil && gen == cfgGen.Load() {
				enqueueCtrl(FrameError, []byte(err.Error()))
			}
		}

		sess, hello, err := b.startCapture(cfg)
		if err != nil {
			// Still send a HelloPayload so the viewer knows OS / permissions.
			fallbackHello := HelloPayload{
				OS:            runtime.GOOS,
				FPS:           cfg.FPS,
				Codec:         cfg.Codec,
				HasScreenPerm: false,
				HasInputPerm:  HasInputPermission(),
			}
			enqueueCtrl(FrameHello, MarshalJSONFrame(fallbackHello))
			enqueueCtrl(FrameError, []byte(err.Error()))
			return
		}

		capMu.Lock()
		activeSession = sess
		curCfg = cfg
		if hello.DisplayIndex >= 0 && hello.DisplayIndex < len(hello.Displays) {
			activeDisplay = hello.Displays[hello.DisplayIndex]
		} else if len(hello.Displays) > 0 {
			activeDisplay = hello.Displays[0]
		} else {
			activeDisplay = DisplayInfo{Width: hello.Width, Height: hello.Height, Scale: hello.Scale}
		}
		capMu.Unlock()

		enqueueCtrl(FrameHello, MarshalJSONFrame(hello))
	}

	// Start initial capture immediately.
	startOrRestart(curCfg)

	// Clipboard sync poller (host -> viewer).
	var clipMu sync.Mutex
	lastClip := b.readClipboard()
	go func() {
		ticker := time.NewTicker(900 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				txt := b.readClipboard()
				if txt == "" {
					continue
				}
				clipMu.Lock()
				changed := txt != lastClip
				if changed {
					lastClip = txt
				}
				clipMu.Unlock()
				if changed {
					enqueueCtrl(FrameClipboard, []byte(txt))
				}
			}
		}
	}()

	// Control message reader loop.
	for {
		f, err := tr.ReadFrame(ctx)
		if err != nil {
			cancel()
			if errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}

		switch f.Type {
		case CtrlMouseMove:
			var m MouseMove
			if json.Unmarshal(f.Payload, &m) == nil {
				capMu.Lock()
				d := activeDisplay
				capMu.Unlock()
				b.injectMouseMove(d, m)
			}
		case CtrlMouseButton:
			var btn MouseButton
			if json.Unmarshal(f.Payload, &btn) == nil {
				capMu.Lock()
				d := activeDisplay
				capMu.Unlock()
				b.injectMouseButton(d, btn)
			}
		case CtrlMouseWheel:
			var wh MouseWheel
			if json.Unmarshal(f.Payload, &wh) == nil {
				capMu.Lock()
				d := activeDisplay
				capMu.Unlock()
				b.injectMouseWheel(d, wh)
			}
		case CtrlKey:
			var k KeyEvent
			if json.Unmarshal(f.Payload, &k) == nil {
				b.injectKey(k)
			}
		case CtrlText:
			if len(f.Payload) > 0 {
				b.injectText(string(f.Payload))
			}
		case CtrlClipboard:
			txt := string(f.Payload)
			clipMu.Lock()
			lastClip = txt
			clipMu.Unlock()
			b.writeClipboard(txt)
		case CtrlRequestKeyFrame:
			capMu.Lock()
			s := activeSession
			capMu.Unlock()
			if s != nil {
				s.RequestKeyFrame()
			}
		case CtrlConfig:
			var req ClientConfig
			if json.Unmarshal(f.Payload, &req) == nil {
				capMu.Lock()
				next := curCfg
				capMu.Unlock()
				if req.Codec == "h264" || req.Codec == "jpeg" {
					next.Codec = req.Codec
				}
				if req.FPS > 0 {
					next.FPS = req.FPS
				}
				if req.Bitrate > 0 {
					next.Bitrate = req.Bitrate
				}
				if req.JPEGQuality > 0 {
					next.JPEGQuality = req.JPEGQuality
				}
				if req.MaxWidth >= 0 {
					next.MaxWidth = req.MaxWidth
				}
				if req.DisplayIndex != nil {
					next.DisplayIndex = *req.DisplayIndex
				}
				startOrRestart(next)
			}
		case CtrlPing:
			cp := append([]byte(nil), f.Payload...)
			enqueueCtrl(FramePong, cp)
		default:
			_ = fmt.Sprintf("unknown control frame 0x%02x", f.Type)
		}
	}
}
