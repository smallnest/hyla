package window

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/ui/menus"
	"hyla/internal/winrec"
	"hyla/locales"
)

type fakeWindowRecorder struct {
	mu      sync.Mutex
	outPath string
	elapsed time.Duration
	stopped bool
	stopErr error
	stopCh  chan struct{}
}

func (f *fakeWindowRecorder) Stop() (string, error) {
	f.mu.Lock()
	already := f.stopped
	f.stopped = true
	path := f.outPath
	err := f.stopErr
	ch := f.stopCh
	f.mu.Unlock()
	if !already && ch != nil {
		close(ch)
	}
	return path, err
}

func (f *fakeWindowRecorder) Elapsed() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.elapsed
}

func (f *fakeWindowRecorder) OutputPath() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.outPath
}

func TestWindowRecordActionHUDAndLifecycle(t *testing.T) {
	a := testApp(t)
	mainCh := make(chan func(), 16)
	a.mainHook = func(fn func()) {
		mainCh <- fn
	}
	pumpMain := func() {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			select {
			case fn := <-mainCh:
				fn()
				return
			default:
				time.Sleep(5 * time.Millisecond)
			}
		}
		t.Fatal("timed out waiting for main callback")
	}

	fakeRec := &fakeWindowRecorder{
		outPath: filepath.Join(t.TempDir(), "hyla-window-test.mp4"),
		elapsed: 5 * time.Second,
		stopCh:  make(chan struct{}),
	}
	var gotOpts winrec.Options
	a.startWinRecFn = func(opts winrec.Options) (windowRecorder, error) {
		gotOpts = opts
		return fakeRec, nil
	}

	if got := menus.Title(a, "window.record"); got != locales.ActionRecordWindow() {
		t.Fatalf("initial menu title = %q, want %q", got, locales.ActionRecordWindow())
	}

	// 1. Trigger window.record to start recording.
	a.run("window.record", nil)
	pumpMain()

	if !a.WindowRecording() {
		t.Fatal("expected WindowRecording() == true after start")
	}
	if !gotOpts.WithMic || !gotOpts.ShowCursor || gotOpts.FPS != 30 {
		t.Fatalf("unexpected winrec.Options: %+v", gotOpts)
	}
	if got := menus.Title(a, "window.record"); got != locales.ActionStopRecording() {
		t.Fatalf("recording menu title = %q, want %q", got, locales.ActionStopRecording())
	}
	if a.PendingToast != locales.WinRecStarted() {
		t.Fatalf("PendingToast = %q, want %q", a.PendingToast, locales.WinRecStarted())
	}
	a.PendingToast = ""

	// 2. Render main window (must NOT contain HUD) and floating HUD view; click Stop in HUD.
	mainTT := ui.NewTester(a.view, 1000, 680)
	mainTT.Frame()
	if mainTT.HasText("00:05") || mainTT.HasText(locales.WinRecStop()) {
		t.Fatalf("expected main window not to render recording HUD, got texts=%v", mainTT.Texts())
	}

	hudTT := ui.NewTester(a.winRecHUDView, winRecHUDWidth, winRecHUDHeight)
	hudTT.Frame()
	if !hudTT.HasText("00:05") {
		t.Fatalf("expected HUD elapsed time 00:05 in texts=%v", hudTT.Texts())
	}
	if !hudTT.HasText(locales.WinRecStop()) {
		t.Fatalf("expected HUD stop button %q in texts=%v", locales.WinRecStop(), hudTT.Texts())
	}
	if err := hudTT.Click(locales.WinRecStop()); err != nil {
		t.Fatalf("click HUD stop button: %v", err)
	}
	pumpMain() // runs a.stopWindowRecord queued by stopBtn.Clicked()

	select {
	case <-fakeRec.stopCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for recorder.Stop()")
	}
	pumpMain()

	if a.WindowRecording() {
		t.Fatal("expected WindowRecording() == false after stop")
	}
	if got := menus.Title(a, "window.record"); got != locales.ActionRecordWindow() {
		t.Fatalf("menu title after stop = %q, want %q", got, locales.ActionRecordWindow())
	}
	wantToast := locales.WinRecSaved("hyla-window-test.mp4")
	if a.PendingToast != wantToast {
		t.Fatalf("PendingToast = %q, want %q", a.PendingToast, wantToast)
	}

	// 3. Verify windowClosed / shutdownWindowRecord stops an active recording synchronously.
	fakeRec2 := &fakeWindowRecorder{
		outPath: filepath.Join(t.TempDir(), "hyla-window-close.mp4"),
		elapsed: 2 * time.Second,
		stopCh:  make(chan struct{}),
	}
	a.startWinRecFn = func(opts winrec.Options) (windowRecorder, error) {
		return fakeRec2, nil
	}
	a.run("window.record", nil)
	pumpMain()
	if !a.WindowRecording() {
		t.Fatal("expected second recording active")
	}
	a.windowClosed()
	if a.WindowRecording() {
		t.Fatal("expected windowClosed() to stop active recording")
	}
	fakeRec2.mu.Lock()
	stopped := fakeRec2.stopped
	fakeRec2.mu.Unlock()
	if !stopped {
		t.Fatal("expected fakeRec2.Stop() to be called on windowClosed()")
	}
}

func TestWinRecHUDPosition(t *testing.T) {
	b := mygo.Rectangle{X: 100, Y: 50, Width: 1180, Height: 760}
	x, y := winRecHUDPosition(b)
	wantX := b.X + b.Width - winRecHUDWidth - winRecHUDMargin
	wantY := b.Y + b.Height - winRecHUDHeight - winRecHUDMargin
	if x != wantX || y != wantY {
		t.Fatalf("winRecHUDPosition(%+v) = (%d, %d), want (%d, %d)", b, x, y, wantX, wantY)
	}
}
