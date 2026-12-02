package window

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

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

	// 2. Render frame and verify HUD timer + Stop button appear; click Stop.
	tt := ui.NewTester(a.view, 1000, 680)
	tt.Frame()
	if !tt.HasText("00:05") {
		t.Fatalf("expected HUD elapsed time 00:05 in texts=%v", tt.Texts())
	}
	if !tt.HasText(locales.WinRecStop()) {
		t.Fatalf("expected HUD stop button %q in texts=%v", locales.WinRecStop(), tt.Texts())
	}
	if err := tt.Click(locales.WinRecStop()); err != nil {
		t.Fatalf("click HUD stop button: %v", err)
	}
	tt.Frame() // runs a.Later -> stopWindowRecord()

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
