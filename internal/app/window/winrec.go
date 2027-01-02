package window

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	uisettings "hyla/internal/ui/settings"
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

type winRecState struct {
	recorder windowRecorder
	barOpen  bool
	starting bool
	stopping bool
	stopTick chan struct{}
	hud      *mygo.Window
	hudOff   []func()
	startFn  func(winrec.Options) (windowRecorder, error)
	// The shortcut a user pressed, drawn in the window's centre for a moment,
	// and the combination the last frame found held, which starts the show.
	keys         string
	keysSeen     string
	pendingCombo string
	keysUntil    time.Time
}

// WindowRecording reports whether window recording is active or starting.
func (a *App) WindowRecording() bool {
	return a != nil && (a.rec.recorder != nil || a.rec.starting)
}

func (a *App) refreshWindowMenu() {
	if a.Win != nil {
		mygo.App.SetMenu(a.menu())
	}
}

func (a *App) toggleWindowRecord() {
	if a.rec.stopping || a.rec.starting {
		return
	}
	if a.rec.recorder != nil {
		a.stopWindowRecord()
		return
	}
	if a.rec.barOpen {
		a.dismissWinRecBar()
		return
	}
	if a.rec.startFn == nil && !winrec.Supported() {
		a.toast(locales.WinRecUnsupported())
		return
	}
	a.openWinRecHUD()
}

func (a *App) dismissWinRecBar() {
	if a.rec.recorder != nil || a.rec.starting || a.rec.stopping {
		return
	}
	a.closeWinRecHUD()
}

func (a *App) startWindowRecord() {
	if a.rec.recorder != nil || a.rec.starting || a.rec.stopping {
		return
	}
	if a.rec.startFn == nil && !winrec.Supported() {
		a.toast(locales.WinRecUnsupported())
		return
	}

	var windowID uint32
	scale := 2.0
	if a.rec.startFn == nil {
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

	if a.rec.hud == nil {
		a.openWinRecHUD()
	}
	a.rec.barOpen = true
	a.rec.starting = true
	a.refreshWindowMenu()
	if a.rec.hud != nil && !a.rec.hud.IsDestroyed() {
		a.rec.hud.Invalidate()
	}

	startFn := a.rec.startFn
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
		WithAudio:  true,
		ShowCursor: true,
		OnStop: func(err error) {
			a.main(func() {
				a.stopWinRecTicker()
				a.closeWinRecHUD()
				if a.rec.recorder == nil {
					return
				}
				a.rec.recorder = nil
				a.rec.stopping = false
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
			a.rec.starting = false
			if err != nil {
				a.refreshWindowMenu()
				a.toast(locales.WinRecFailed(err.Error()))
				if a.rec.hud != nil && !a.rec.hud.IsDestroyed() {
					a.rec.hud.Invalidate()
				}
				if a.Win != nil {
					a.Win.Invalidate()
				}
				return
			}
			if a.ShuttingDown() || (a.Win == nil && a.rec.startFn == nil) {
				if rec != nil {
					go func() { _, _ = rec.Stop() }()
				}
				return
			}
			a.rec.recorder = rec
			if a.rec.hud == nil {
				a.openWinRecHUD()
			}
			a.startWinRecTicker()
			a.refreshWindowMenu()
			if a.rec.hud != nil && !a.rec.hud.IsDestroyed() {
				a.rec.hud.Invalidate()
			}
		})
	}()
}

func (a *App) stopWindowRecord() {
	if a.rec.recorder == nil || a.rec.stopping {
		return
	}
	rec := a.rec.recorder
	a.rec.stopping = true
	a.stopWinRecTicker()
	if a.rec.hud != nil && !a.rec.hud.IsDestroyed() {
		a.rec.hud.Invalidate()
	}

	go func() {
		path, err := rec.Stop()
		a.main(func() {
			a.closeWinRecHUD()
			a.rec.recorder = nil
			a.rec.stopping = false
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
	a.rec.starting = false
	if a.rec.recorder == nil {
		return
	}
	rec := a.rec.recorder
	a.rec.recorder = nil
	a.rec.stopping = false
	_, _ = rec.Stop()
}

func (a *App) startWinRecTicker() {
	a.stopWinRecTicker()
	stopCh := make(chan struct{})
	a.rec.stopTick = stopCh
	hud := a.rec.hud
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
	if a.rec.stopTick != nil {
		close(a.rec.stopTick)
		a.rec.stopTick = nil
	}
}

const (
	winRecHUDWidth  = 176
	winRecHUDHeight = 36
	winRecHUDMargin = 16
	// winRecKeyShow is how long a shortcut a user pressed stays in the window.
	winRecKeyShow = 2 * time.Second
)

func winRecHUDPosition(b mygo.Rectangle) (int, int) {
	return b.X + b.Width - winRecHUDWidth - winRecHUDMargin,
		b.Y + b.Height - winRecHUDHeight - winRecHUDMargin
}

// openWinRecHUD creates a standalone, capture-excluded floating panel so the
// recording pill stays visible on screen without appearing in the recorded video.
func (a *App) openWinRecHUD() {
	a.closeWinRecHUD()
	a.rec.barOpen = true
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
	a.rec.hud = hud
	a.rec.hudOff = []func(){
		a.Win.OnMove(a.placeWinRecHUD),
		a.Win.OnResize(a.placeWinRecHUD),
	}
}

func (a *App) placeWinRecHUD() {
	if a.Win == nil || a.Win.IsDestroyed() || a.rec.hud == nil || a.rec.hud.IsDestroyed() {
		return
	}
	x, y := winRecHUDPosition(a.Win.Bounds())
	a.rec.hud.SetPosition(x, y)
}

func (a *App) closeWinRecHUD() {
	a.rec.barOpen = false
	for _, off := range a.rec.hudOff {
		off()
	}
	a.rec.hudOff = nil
	hud := a.rec.hud
	a.rec.hud = nil
	if hud != nil && !hud.IsDestroyed() {
		hud.Destroy()
	}
}

// winRecHUDView draws the compact recording pill inside the floating HUD panel.
func (a *App) winRecHUDView(c *ui.Context) {
	pal := theme.For(c)
	c.Root().Background(pal.Popover)
	if !a.rec.barOpen && a.rec.recorder == nil {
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
		if a.rec.recorder == nil {
			startBtn := ui.Row(c.Key("winrec-start")).Radius(999).Padding(4, 10).Gap(6).
				AlignItems(ui.Center).Background(red)
			if !a.rec.starting {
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
			if !a.rec.starting && startBtn.Clicked() {
				a.main(a.startWindowRecord)
			}

			closeBtn := ui.Row(c.Key("winrec-close")).Size(22, 22).Radius(11).
				AlignItems(ui.Center).Justify(ui.Center)
			if !a.rec.starting {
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
			if !a.rec.starting && closeBtn.Clicked() {
				a.main(a.dismissWinRecBar)
			}
			return
		}

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(8, 8).Radius(4).Background(red)
			ui.Text(c, winrec.FormatElapsed(a.rec.recorder.Elapsed())).
				Font("monospace").FontSize(style.T(12)).FontWeight(600).TextColor(pal.Text)
		})
		btnBg := red.Alpha(0.14)
		stopBtn := ui.Box(c.Key("winrec-stop")).Radius(999).Padding(3, 10).Background(btnBg)
		if !a.rec.stopping {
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
		if !a.rec.stopping && stopBtn.Clicked() {
			a.main(a.stopWindowRecord)
		}
	})
}

// RecordKeys draws the shortcut a user pressed, in the window's centre, for a
// moment: what a viewer of the video needs to see of a combination, which the
// frames of the recording would otherwise not show. It reads the keys held
// each frame, as a shortcut sheet does, and a combination that appears where
// none was starts the show. Recording alone reads them, so the rest of the
// time a key press asks no frame of its own.
func (a *App) RecordKeys(c *ui.Context) {
	if !a.WindowRecording() {
		a.rec.pendingCombo = ""
		a.rec.keys, a.rec.keysSeen, a.rec.keysUntil = "", "", time.Time{}
		return
	}
	held, mods := c.KeysDown(), c.Modifiers()
	combo := ""
	if len(held) > 0 {
		// The last key pressed is the one the combination is about.
		combo = uisettings.KeyCombo(mods, held[len(held)-1])
	}
	now := c.Now()
	if combo != a.rec.keysSeen {
		a.rec.keysSeen = combo
		if combo != "" {
			// Letting go keeps the combination up for its moment.
			a.rec.keys, a.rec.keysUntil = combo, now.Add(winRecKeyShow)
		}
	}
	if a.rec.pendingCombo != "" {
		a.rec.keys, a.rec.keysUntil = a.rec.pendingCombo, now.Add(winRecKeyShow)
		a.rec.pendingCombo = ""
	}
	if a.rec.keys == "" {
		return
	}
	if !now.Before(a.rec.keysUntil) {
		a.rec.keys = ""
		return
	}
	c.After(a.rec.keysUntil.Sub(now))
	// Fit even Ctrl+Option+Shift+Command+Backspace on a narrow window.
	const pad = 20
	label := ui.Span{Text: a.rec.keys, Font: "monospace", Size: style.T(30), Weight: 600}
	width, _ := c.Size()
	available := width - 2*pad - 24
	if w, _ := c.MeasureText(0, label); w > available && available > 0 {
		label.Size *= available / w
	}
	ui.Row(c.Key("winrec-keys")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
		AlignItems(ui.Center).Justify(ui.Center).PassThrough().Children(func() {
		ui.Row(c).Radius(12).Padding(10, pad).PassThrough().
			Background(ui.RGBA(38, 38, 42, 0.88)).Children(func() {
			ui.Text(c, label.Text).Font(label.Font).FontSize(label.Size).FontWeight(label.Weight).
				TextColor(ui.Hex("#ffffff"))
		})
	})
}

// A terminal shortcut can be pressed and released between window frames.
func (a *App) recordTerminalKey(mods ui.Modifiers, key ui.Key) {
	if !a.WindowRecording() {
		return
	}
	if combo := uisettings.KeyCombo(mods, key); combo != "" {
		a.rec.pendingCombo = combo
		if a.Win != nil {
			a.Win.Invalidate()
		}
	}
}
