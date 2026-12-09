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
	if a.winRecStopping || a.winRecStarting {
		return
	}
	if a.winRec != nil {
		a.stopWindowRecord()
		return
	}
	if a.winRecBarOpen {
		a.dismissWinRecBar()
		return
	}
	if a.startWinRecFn == nil && !winrec.Supported() {
		a.toast(locales.WinRecUnsupported())
		return
	}
	a.openWinRecHUD()
}

func (a *App) dismissWinRecBar() {
	if a.winRec != nil || a.winRecStarting || a.winRecStopping {
		return
	}
	a.closeWinRecHUD()
}

func (a *App) startWindowRecord() {
	if a.winRec != nil || a.winRecStarting || a.winRecStopping {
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

	if a.winRecHUD == nil {
		a.openWinRecHUD()
	}
	a.winRecBarOpen = true
	a.winRecStarting = true
	a.refreshWindowMenu()
	if a.winRecHUD != nil && !a.winRecHUD.IsDestroyed() {
		a.winRecHUD.Invalidate()
	}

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
				a.closeWinRecHUD()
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
				if a.winRecHUD != nil && !a.winRecHUD.IsDestroyed() {
					a.winRecHUD.Invalidate()
				}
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
			if a.winRecHUD == nil {
				a.openWinRecHUD()
			}
			a.startWinRecTicker()
			a.refreshWindowMenu()
			if a.winRecHUD != nil && !a.winRecHUD.IsDestroyed() {
				a.winRecHUD.Invalidate()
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
	if a.winRecHUD != nil && !a.winRecHUD.IsDestroyed() {
		a.winRecHUD.Invalidate()
	}

	go func() {
		path, err := rec.Stop()
		a.main(func() {
			a.closeWinRecHUD()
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
	a.closeWinRecHUD()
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
	hud := a.winRecHUD
	go func() {
		tk := time.NewTicker(500 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-tk.C:
				if hud != nil && !hud.IsDestroyed() {
					hud.Invalidate()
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

const (
	winRecHUDWidth  = 176
	winRecHUDHeight = 36
	winRecHUDMargin = 16
)

func winRecHUDPosition(b mygo.Rectangle) (int, int) {
	return b.X + b.Width - winRecHUDWidth - winRecHUDMargin,
		b.Y + b.Height - winRecHUDHeight - winRecHUDMargin
}

// openWinRecHUD creates a standalone, capture-excluded floating panel so the
// recording pill stays visible on screen without appearing in the recorded video.
func (a *App) openWinRecHUD() {
	a.closeWinRecHUD()
	a.winRecBarOpen = true
	if a.Win == nil || a.Win.IsDestroyed() {
		return
	}
	x, y := winRecHUDPosition(a.Win.Bounds())
	hud := mygo.NewWindow(mygo.WindowOptions{
		Title:         locales.ActionRecordWindow(),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		DisableResize: true,
		DisableClose:  true,
		X:             x,
		Y:             y,
		Width:         winRecHUDWidth,
		Height:        winRecHUDHeight,
		CornerRadius:  winRecHUDHeight / 2,
		Content:       ui.View(a.winRecHUDView),
	})
	hud.SetContentProtection(true)
	hud.ShowInactive()
	a.winRecHUD = hud
	a.winRecHUDOff = []func(){
		a.Win.OnMove(a.placeWinRecHUD),
		a.Win.OnResize(a.placeWinRecHUD),
	}
}

func (a *App) placeWinRecHUD() {
	if a.Win == nil || a.Win.IsDestroyed() || a.winRecHUD == nil || a.winRecHUD.IsDestroyed() {
		return
	}
	x, y := winRecHUDPosition(a.Win.Bounds())
	a.winRecHUD.SetPosition(x, y)
}

func (a *App) closeWinRecHUD() {
	a.winRecBarOpen = false
	for _, off := range a.winRecHUDOff {
		off()
	}
	a.winRecHUDOff = nil
	hud := a.winRecHUD
	a.winRecHUD = nil
	if hud != nil && !hud.IsDestroyed() {
		hud.Destroy()
	}
}

// winRecHUDView draws the compact recording pill inside the floating HUD panel.
func (a *App) winRecHUDView(c *ui.Context) {
	pal := theme.For(c)
	c.Root().Background(pal.Popover)
	if !a.winRecBarOpen && a.winRec == nil {
		return
	}
	red := ui.Hex("#ef4444")
	borderColor := ui.RGBA(0, 0, 0, 0.12)
	if pal.Dark {
		borderColor = pal.Text.Alpha(0.14)
	}
	pill := ui.Row(c.Key("winrec-hud")).Fill().Radius(winRecHUDHeight/2).
		Padding(0, 8, 0, 10).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).
		Background(pal.Popover).Border(1, borderColor).DragWindow()
	pill.Children(func() {
		if a.winRec == nil {
			startBtn := ui.Row(c.Key("winrec-start")).Radius(999).Padding(4, 10).Gap(6).
				AlignItems(ui.Center).Background(red)
			if !a.winRecStarting {
				if startBtn.Hovered() {
					startBtn.Background(red.Alpha(0.88))
				}
				startBtn.Cursor(ui.CursorPointer)
			} else {
				startBtn.Opacity(0.6)
			}
			startBtn.Children(func() {
				ui.Box(c).Size(7, 7).Radius(4).Background(ui.Hex("#ffffff"))
				ui.Text(c, locales.WinRecStart()).FontSize(style.T(12)).FontWeight(600).TextColor(ui.Hex("#ffffff"))
			})
			if !a.winRecStarting && startBtn.Clicked() {
				a.main(a.startWindowRecord)
			}

			closeBtn := ui.Row(c.Key("winrec-close")).Size(22, 22).Radius(11).
				AlignItems(ui.Center).Justify(ui.Center)
			if !a.winRecStarting {
				if closeBtn.Hovered() {
					closeBtn.Background(pal.Text.Alpha(0.1))
				}
				closeBtn.Cursor(ui.CursorPointer)
			} else {
				closeBtn.Opacity(0.4)
			}
			closeBtn.Children(func() {
				ui.Text(c, "×").FontSize(style.T(14)).TextColor(pal.Text.Alpha(0.75))
			})
			if !a.winRecStarting && closeBtn.Clicked() {
				a.main(a.dismissWinRecBar)
			}
			return
		}

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(8, 8).Radius(4).Background(red)
			ui.Text(c, winrec.FormatElapsed(a.winRec.Elapsed())).
				Font("monospace").FontSize(style.T(12)).FontWeight(600).TextColor(pal.Text)
		})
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
			ui.Text(c, locales.WinRecStop()).FontSize(style.T(12)).FontWeight(600).TextColor(red)
		})
		if !a.winRecStopping && stopBtn.Clicked() {
			a.main(a.stopWindowRecord)
		}
	})
}
