package window

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
)

// queueLoop is a mainLoop for headless tests: callbacks wait in a queue and
// run when the test pumps them, as a window's loop runs them between frames.
type queueLoop struct {
	mu      sync.Mutex
	queue   []func()
	notify  chan struct{}
	closed  bool
	running bool
	mainCh  chan func()
}

func newQueueLoop() *queueLoop { return &queueLoop{notify: make(chan struct{}, 1)} }

func newChannelLoop(ch chan func()) *queueLoop { return &queueLoop{mainCh: ch} }

func (l *queueLoop) Changed(viewChange) {}
func (l *queueLoop) Update(fn func())   { l.post(fn) }
func (l *queueLoop) Main(fn func())     { l.post(fn) }

func (l *queueLoop) post(fn func()) {
	if fn == nil {
		return
	}
	if l.mainCh != nil {
		l.mainCh <- fn
		return
	}
	if l.notify == nil {
		l.notify = make(chan struct{}, 1)
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.queue = append(l.queue, fn)
	l.mu.Unlock()
	select {
	case l.notify <- struct{}{}:
	default:
	}
}

func (l *queueLoop) enqueue(fn func()) { l.post(fn) }

func (l *queueLoop) drain() int {
	l.mu.Lock()
	if l.running || l.closed {
		l.mu.Unlock()
		return 0
	}
	l.running = true
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.running = false
		l.mu.Unlock()
	}()

	ran := 0
	for {
		l.mu.Lock()
		if l.closed || len(l.queue) == 0 {
			l.mu.Unlock()
			return ran
		}
		batch := l.queue
		l.queue = nil
		l.mu.Unlock()
		for _, fn := range batch {
			fn()
			ran++
		}
	}
}

// take is the next queued callback if one is due within d.
func (l *queueLoop) take(d time.Duration) (func(), bool) {
	deadline := time.NewTimer(d)
	defer deadline.Stop()
	for {
		l.mu.Lock()
		if len(l.queue) > 0 {
			fn := l.queue[0]
			l.queue = l.queue[1:]
			l.mu.Unlock()
			return fn, true
		}
		l.mu.Unlock()
		select {
		case <-l.notify:
		case <-deadline.C:
			l.mu.Lock()
			defer l.mu.Unlock()
			if len(l.queue) > 0 {
				fn := l.queue[0]
				l.queue = l.queue[1:]
				return fn, true
			}
			return nil, false
		}
	}
}

func (l *queueLoop) close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.closed = true
	l.queue = nil
	l.mu.Unlock()
}

// testView drains the test loop before building a frame, as a window's event
// loop runs callbacks between frames.
func (a *App) testView(c *ui.Context) {
	if l := a.loopQueue(); l != nil {
		l.drain()
	}
	a.view(c)
}

func (a *App) loopQueue() *queueLoop {
	if l, ok := a.loop.(*queueLoop); ok && l != nil && l.mainCh == nil {
		return l
	}
	return nil
}

func (a *App) drainPump() int {
	if l := a.loopQueue(); l != nil {
		return l.drain()
	}
	return 0
}

func (a *App) waitPump(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	l := a.loopQueue()
	if l == nil {
		t.Fatal("waitPump needs a queue loop")
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		l.drain()
		if cond() {
			return
		}
		select {
		case <-l.notify:
		case <-time.After(5 * time.Millisecond):
		case <-timer.C:
			l.drain()
			if cond() {
				return
			}
			t.Fatalf("timed out after %s waiting on test loop condition", timeout)
		}
	}
}

func (a *App) waitPumpFrame(t *testing.T, tt *ui.Tester, timeout time.Duration, cond func() bool) {
	t.Helper()
	l := a.loopQueue()
	if l == nil {
		t.Fatal("waitPumpFrame needs a queue loop")
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		l.drain()
		tt.Frame()
		if cond() {
			return
		}
		select {
		case <-l.notify:
		case <-time.After(5 * time.Millisecond):
		case <-timer.C:
			l.drain()
			tt.Frame()
			if cond() {
				return
			}
			t.Fatalf("timed out after %s waiting on test loop frame condition", timeout)
		}
	}
}

// Rendering must not open a terminal or dial a host: attaching belongs to
// the lifecycle that makes a session visible, not to a frame.
func TestRenderDoesNotAttachTerminals(t *testing.T) {
	a := testApp(t)
	a.Local().Conn = host.StateReady
	if len(a.Terms.Entries) != 0 {
		t.Fatalf("testApp started with terminals: %d", len(a.Terms.Entries))
	}
	tt := ui.NewTester(a.testView, 1100, 640)
	tt.Frame()
	if len(a.Terms.Entries) != 0 {
		t.Fatalf("render attached terminals: %d", len(a.Terms.Entries))
	}
}
