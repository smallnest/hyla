package window

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/internal/winrec"
	"hyla/locales"
)

type windowRecorder interface {
	Stop() (string, error)
	Elapsed() time.Duration
	OutputPath() string
}

// WindowRecording reports whether window recording is active or starting.
func (a *App) WindowRecording() bool {
	return a != nil && (a.winRec != nil || a.winRecStarting)
}

func (a *App) refreshWindowMenu() {
	if a.Win != nil {
		mygo.App.SetMenu(a.menu())
	}
}

func (a *App) toggleWindowRecord() {
	if a.winRecStopping {
		return
	}
	if a.winRec != nil {
		a.stopWindowRecord()
		return
	}
	if a.winRecStarting {
		return
	}
	if a.startWinRecFn == nil && !winrec.Supported() {
		a.toast(locales.WinRecUnsupported())
		return
	}

	var windowID uint32
	scale := 2.0
	if a.startWinRecFn == nil {
		if !winrec.HasPermission() {
			if !winrec.RequestPermission() {
				a.toast(locales.WinRecNeedPermission())
				_ = mygo.Shell.OpenExternal("x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture")
				return
			}
		}
		if a.Win == nil {
			return
		}
		var err error
		windowID, scale, err = winrec.WindowInfo(a.Win.NativeHandle())
		if err != nil {
			a.toast(locales.WinRecFailed(err.Error()))
			return
		}
	} else {
		windowID = 1
	}

	a.winRecStarting = true
	a.refreshWindowMenu()

	startFn := a.startWinRecFn
	if startFn == nil {
		startFn = func(opts winrec.Options) (windowRecorder, error) {
			return winrec.Start(opts)
		}
	}

	opts := winrec.Options{
		WindowID:   windowID,
		Scale:      scale,
		OutputPath: winrec.DefaultOutputPath(time.Now()),
		FPS:        30,
		WithMic:    true,
		ShowCursor: true,
		OnStop: func(err error) {
			a.main(func() {
				a.stopWinRecTicker()
				if a.winRec == nil {
					return
				}
				a.winRec = nil
				a.winRecStopping = false
				a.refreshWindowMenu()
				if err != nil {
					a.toast(locales.WinRecFailed(err.Error()))
				}
				if a.Win != nil {
					a.Win.Invalidate()
				}
			})
		},
	}

	go func() {
		rec, err := startFn(opts)
		a.main(func() {
			a.winRecStarting = false
			if err != nil {
				a.refreshWindowMenu()
				a.toast(locales.WinRecFailed(err.Error()))
				if a.Win != nil {
					a.Win.Invalidate()
				}
				return
			}
			if a.shuttingDown.Load() || (a.Win == nil && a.startWinRecFn == nil) {
				if rec != nil {
					go func() { _, _ = rec.Stop() }()
				}
				return
			}
			a.winRec = rec
			a.startWinRecTicker()
			a.refreshWindowMenu()
			a.toast(locales.WinRecStarted())
			if a.Win != nil {
				a.Win.Invalidate()
			}
		})
	}()
}

func (a *App) stopWindowRecord() {
	if a.winRec == nil || a.winRecStopping {
		return
	}
	rec := a.winRec
	a.winRecStopping = true
	a.stopWinRecTicker()

	go func() {
		path, err := rec.Stop()
		a.main(func() {
			a.winRec = nil
			a.winRecStopping = false
			a.refreshWindowMenu()
			if err != nil {
				a.toast(locales.WinRecFailed(err.Error()))
			} else if path != "" {
				a.toast(locales.WinRecSaved(filepath.Base(path)))
			}
			if a.Win != nil {
				a.Win.Invalidate()
			}
		})
	}()
}

func (a *App) shutdownWindowRecord() {
	a.stopWinRecTicker()
	a.winRecStarting = false
	if a.winRec == nil {
		return
	}
	rec := a.winRec
	a.winRec = nil
	a.winRecStopping = false
	_, _ = rec.Stop()
}

func (a *App) startWinRecTicker() {
	a.stopWinRecTicker()
	stopCh := make(chan struct{})
	a.winRecStopTick = stopCh
	go func() {
		tk := time.NewTicker(500 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-tk.C:
				if a.Win != nil {
					a.Win.Invalidate()
				}
			}
		}
	}()
}

func (a *App) stopWinRecTicker() {
	if a.winRecStopTick != nil {
		close(a.winRecStopTick)
		a.winRecStopTick = nil
	}
}

// ScreenRecordHUD draws a compact floating pill at the bottom-right while
// the main window is being recorded.
func (a *App) ScreenRecordHUD(c *ui.Context, pal *theme.Palette) {
	if a.winRec == nil {
		return
	}
	red := ui.Hex("#ef4444")
	pill := ui.Row(c.Key("winrec-hud")).Absolute().Right(16).Bottom(16).
		Radius(999).Padding(5, 8, 5, 12).Gap(8).AlignItems(ui.Center).
		Background(pal.Popover)
	style.Floating(pill, pal)
	pill.Children(func() {
		ui.Box(c).Size(8, 8).Radius(4).Background(red)
		ui.Text(c, winrec.FormatElapsed(a.winRec.Elapsed())).
			Font("monospace").FontSize(12).FontWeight(600).TextColor(pal.Text)
		btnBg := red.Alpha(0.14)
		stopBtn := ui.Box(c.Key("winrec-stop")).Radius(999).Padding(3, 10).Background(btnBg)
		if !a.winRecStopping {
			if stopBtn.Hovered() {
				stopBtn.Background(red.Alpha(0.24))
			}
			stopBtn.Cursor(ui.CursorPointer)
		} else {
			stopBtn.Opacity(0.6)
		}
		stopBtn.Children(func() {
			ui.Text(c, locales.WinRecStop()).FontSize(12).FontWeight(600).TextColor(red)
		})
		if !a.winRecStopping && stopBtn.Clicked() {
			a.RunLater(a.stopWindowRecord)
		}
	})
}
