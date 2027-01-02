package window

import (
	"math"
	"path/filepath"
	"runtime"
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
	a.loop = newChannelLoop(mainCh)
	pumpMain := func() {
		t.Helper()
		select {
		case fn := <-mainCh:
			fn()
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for main callback")
		}
	}

	fakeRec := &fakeWindowRecorder{
		outPath: filepath.Join(t.TempDir(), "hyla-window-test.mp4"),
		elapsed: 5 * time.Second,
		stopCh:  make(chan struct{}),
	}
	var startCalls int
	var gotOpts winrec.Options
	a.rec.startFn = func(opts winrec.Options) (windowRecorder, error) {
		startCalls++
		gotOpts = opts
		return fakeRec, nil
	}

	if got := menus.Title(a, "window.record"); got != locales.ActionRecordWindow() {
		t.Fatalf("initial menu title = %q, want %q", got, locales.ActionRecordWindow())
	}

	// 1. Trigger window.record: opens the control bar without starting recording yet.
	a.run("window.record", nil)
	if !a.rec.barOpen {
		t.Fatal("expected winRec barOpen == true after window.record")
	}
	if a.WindowRecording() {
		t.Fatal("expected WindowRecording() == false before clicking Start Recording")
	}
	if startCalls != 0 {
		t.Fatalf("expected startFn not to be called yet, got %d calls", startCalls)
	}
	if got := menus.Title(a, "window.record"); got != locales.ActionRecordWindow() {
		t.Fatalf("armed menu title = %q, want %q", got, locales.ActionRecordWindow())
	}

	mainTT := newUITester(t, a.testView, 1000, 680)
	mainTT.Frame()
	if mainTT.HasText(locales.WinRecStart()) || mainTT.HasText("00:05") || mainTT.HasText(locales.WinRecStop()) {
		t.Fatalf("expected main window not to render recording HUD, got texts=%v", mainTT.Texts())
	}

	hudTT := newUITester(t, a.winRecHUDView, winRecHUDWidth, winRecHUDHeight)
	hudTT.Frame()
	if !hudTT.HasText(locales.WinRecStart()) {
		t.Fatalf("expected HUD start button %q in texts=%v", locales.WinRecStart(), hudTT.Texts())
	}
	if !hudTT.HasText("×") {
		t.Fatalf("expected HUD close button × in texts=%v", hudTT.Texts())
	}
	if hudTT.HasText(locales.WinRecStop()) {
		t.Fatalf("did not expect Stop button before recording starts, texts=%v", hudTT.Texts())
	}

	// 2. Click Start Recording on the control bar to begin recording.
	if err := hudTT.Click(locales.WinRecStart()); err != nil {
		t.Fatalf("click HUD start button: %v", err)
	}
	pumpMain() // runs a.startWindowRecord queued by startBtn.Clicked()
	pumpMain() // applies startFn result on main

	if startCalls != 1 {
		t.Fatalf("startCalls = %d, want 1", startCalls)
	}
	if !a.WindowRecording() {
		t.Fatal("expected WindowRecording() == true after Start Recording")
	}
	if !gotOpts.WithMic || !gotOpts.WithAudio || !gotOpts.ShowCursor || gotOpts.FPS != 30 {
		t.Fatalf("unexpected winrec.Options: %+v", gotOpts)
	}
	if got := menus.Title(a, "window.record"); got != locales.ActionStopRecording() {
		t.Fatalf("recording menu title = %q, want %q", got, locales.ActionStopRecording())
	}
	if a.PendingToast != "" {
		t.Fatalf("expected no start toast so video stays clean, got %q", a.PendingToast)
	}

	mainTT.Frame()
	if mainTT.HasText("00:05") || mainTT.HasText(locales.WinRecStop()) {
		t.Fatalf("expected main window not to render recording HUD, got texts=%v", mainTT.Texts())
	}

	hudTT.Frame()
	if !hudTT.HasText("00:05") {
		t.Fatalf("expected HUD elapsed time 00:05 in texts=%v", hudTT.Texts())
	}
	if !hudTT.HasText(locales.WinRecStop()) {
		t.Fatalf("expected HUD stop button %q in texts=%v", locales.WinRecStop(), hudTT.Texts())
	}

	// 3. Click Stop on the control bar to stop recording and close the bar.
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
	if a.rec.barOpen {
		t.Fatal("expected winRec barOpen == false after stop")
	}
	if got := menus.Title(a, "window.record"); got != locales.ActionRecordWindow() {
		t.Fatalf("menu title after stop = %q, want %q", got, locales.ActionRecordWindow())
	}
	wantToast := locales.WinRecSaved("hyla-window-test.mp4")
	if a.PendingToast != wantToast {
		t.Fatalf("PendingToast = %q, want %q", a.PendingToast, wantToast)
	}

	// 4. Verify dismissing the armed control bar via × without starting recording.
	a.run("window.record", nil)
	if !a.rec.barOpen {
		t.Fatal("expected winRec barOpen == true after window.record")
	}
	hudTT.Frame()
	if err := hudTT.Click("×"); err != nil {
		t.Fatalf("click HUD close button: %v", err)
	}
	pumpMain() // runs a.dismissWinRecBar queued by closeBtn.Clicked()
	if a.rec.barOpen {
		t.Fatal("expected winRec barOpen == false after clicking ×")
	}
	if startCalls != 1 {
		t.Fatalf("expected startFn not to run on close, got %d total calls", startCalls)
	}

	// 5. Verify windowClosed / shutdownWindowRecord stops an active recording started via bar + Start button.
	fakeRec2 := &fakeWindowRecorder{
		outPath: filepath.Join(t.TempDir(), "hyla-window-close.mp4"),
		elapsed: 2 * time.Second,
		stopCh:  make(chan struct{}),
	}
	a.rec.startFn = func(opts winrec.Options) (windowRecorder, error) {
		return fakeRec2, nil
	}
	a.run("window.record", nil)
	hudTT.Frame()
	if err := hudTT.Click(locales.WinRecStart()); err != nil {
		t.Fatalf("click HUD start button for second recording: %v", err)
	}
	pumpMain()
	pumpMain()
	if !a.WindowRecording() {
		t.Fatal("expected second recording active")
	}
	a.windowClosed()
	if a.WindowRecording() || a.rec.barOpen {
		t.Fatal("expected windowClosed() to stop active recording and close bar")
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

func TestWindowRecordLongShortcutFits(t *testing.T) {
	a := testApp(t)
	a.rec.recorder = &fakeWindowRecorder{}
	const combo = "Ctrl+Option+Shift+Command+Backspace"
	a.rec.pendingCombo = combo
	const width = 560 // minimum main window width
	tt := newUITester(t, a.RecordKeys, width, 360)
	tt.Frame()
	r, ok := tt.Find(combo)
	if !ok || r.X < 20 || r.X+r.W > width-20 || r.H > 40 {
		t.Fatalf("expected the full shortcut on one line inside the window, got %+v", r)
	}
	shot(t, tt, "winrec-long")
}

// TestWindowRecordShowsPressedKeys checks the shortcut a user presses while a
// recording runs: it appears in the middle of the window, stays about
// two seconds, and follows the keys held rather than any shortcut the app binds.
func TestWindowRecordShowsPressedKeys(t *testing.T) {
	a := testApp(t)
	mainCh := make(chan func(), 16)
	a.loop = newChannelLoop(mainCh)
	pumpMain := func() {
		t.Helper()
		select {
		case fn := <-mainCh:
			fn()
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for main callback")
		}
	}
	a.rec.startFn = func(winrec.Options) (windowRecorder, error) {
		return &fakeWindowRecorder{
			outPath: filepath.Join(t.TempDir(), "hyla-window-keys.mp4"),
			stopCh:  make(chan struct{}),
		}, nil
	}

	tt := newUITester(t, a.testView, 1000, 680)
	// Control, Alt and K: no action binds it on any platform (palette.open,
	// the sidebar's hint for "Go to Session…", is Ctrl+Shift+P elsewhere),
	// so the overlay is the only thing in the window spelling it.
	combo := "Ctrl+Alt+K"
	if runtime.GOOS == "darwin" {
		combo = "Ctrl+Option+K"
	}
	// The overlay draws the combination as its own text, where a menu tip is
	// a title with it in brackets ("Go to Session… (Ctrl+Shift+P)"): only an
	// exact match is the overlay.
	shown := func() bool { _, ok := tt.Find(combo); return ok }
	hold := func() {
		t.Helper()
		tt.KeyDown(ui.KeyK)
		tt.HoldModifiers(ui.Ctrl | ui.Alt)
	}
	release := func() {
		t.Helper()
		tt.KeyUp(ui.KeyK)
		tt.Frame()
	}

	// Nothing shows while nothing records.
	hold()
	tt.Frame()
	if shown() {
		t.Fatalf("expected no shortcut overlay without a recording, texts=%v", tt.Texts())
	}
	release()

	a.startWindowRecord()
	pumpMain()
	if !a.WindowRecording() {
		t.Fatal("expected the recording to have started")
	}

	// Tap Ctrl+B without holding any keys through the frame.
	if a.Terms.TermOptions("a", nil).OnKey(ui.Ctrl, ui.KeyB) {
		t.Fatal("recording consumed Ctrl+B")
	}
	tt.Frame()
	const want = "Ctrl+B"
	if _, ok := tt.Find(want); !ok {
		t.Fatalf("missing terminal tap %q", want)
	}
	tt.Advance(1900 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find(want); !ok {
		t.Fatal("terminal tap disappeared before two seconds")
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find(want); ok {
		t.Fatal("terminal tap did not expire")
	}

	// The combination pressed shows in the window's centre.
	hold()
	tt.Frame()
	if !shown() {
		t.Fatalf("expected %q in the window, texts=%v", combo, tt.Texts())
	}
	r, ok := tt.Find(combo)
	if !ok {
		t.Fatalf("expected to find %q, texts=%v", combo, tt.Texts())
	}
	if cx, cy := r.X+r.W/2, r.Y+r.H/2; math.Abs(float64(cx-500)) > 2 || math.Abs(float64(cy-340)) > 2 {
		t.Errorf("the shortcut draws at (%v, %v), want the window's centre (500, 340)", cx, cy)
	}
	shot(t, tt, "winrec-keys")

	// Letting go keeps it for its moment, and a second press shows it again.
	release()
	tt.Advance(1500 * time.Millisecond)
	tt.Frame()
	if !shown() {
		t.Fatalf("expected %q to stay for two seconds, texts=%v", combo, tt.Texts())
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if shown() {
		t.Fatalf("expected %q to go after two seconds, texts=%v", combo, tt.Texts())
	}
	hold()
	tt.Frame()
	if !shown() {
		t.Fatalf("expected %q again on a second press, texts=%v", combo, tt.Texts())
	}

	// A key that types alone is no combination: the overlay stays away.
	release()
	tt.Advance(2 * time.Second)
	tt.Frame()
	tt.Key(0, ui.KeyA)
	tt.Frame()
	if shown() {
		t.Fatalf("expected no overlay for a key typed alone, texts=%v", tt.Texts())
	}
}
