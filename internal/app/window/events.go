package window

import (
	"sync/atomic"

	"github.com/egoist/mygo"
)

// mainLoop delivers callbacks to the app's main thread: its window's event
// loop in the app, or a test's loop in a headless test.
type mainLoop interface {
	Update(fn func())
	Main(fn func())
	Changed(viewChange)
}

// windowLoop is the production loop, backed by the mygo windows' event loops.
type windowLoop struct {
	a *App
	// Workers post through this pointer without reading the app's window
	// fields while the UI thread reopens the window. A closed v0.11 window
	// still delivers Update callbacks until its replacement is published.
	target atomic.Pointer[mygo.Window]
}

func (l *windowLoop) Update(fn func()) {
	if w := l.target.Load(); w != nil {
		w.Update(fn)
	}
}

func (l *windowLoop) Main(fn func()) {
	if w := l.target.Load(); w != nil {
		w.Update(fn)
		return
	}
	// While running tray-only with both windows closed, keep background
	// callbacks serialized on the OS main thread.
	if mygo.App.IsReady() {
		go mygo.RunOnMain(fn)
		return
	}
	fn()
}

// RunLater schedules model changes after the current handler or build has
// returned. Only capture persistent data here. The next frame may never run.
func (a *App) RunLater(fn func()) { a.main(fn) }

// Publish changes on the UI loop after the model is consistent. Window.Update
// only wakes the window that received the callback. Other views of the same
// state (in particular the quick terminal) need their own invalidation.
type viewChange uint8

const (
	sessionsChanged viewChange = iota
	selectionChanged
	terminalChanged
	settingsChanged
	syncChanged
	promptChanged
)

func (a *App) changed(change viewChange) {
	if a.loop != nil {
		a.loop.Changed(change)
	}
}

func (l *windowLoop) Changed(change viewChange) {
	a := l.a
	if change == syncChanged {
		if a.SetWin != nil {
			a.SetWin.Invalidate()
		}
		return
	}
	if a.Win != nil {
		a.Win.Invalidate()
	}
	if a.quick.Win != nil && (a.quick.Shown || change == settingsChanged) {
		a.quick.Win.Invalidate()
	}
	if (change == settingsChanged || change == sessionsChanged) && a.SetWin != nil {
		a.SetWin.Invalidate()
	}
	if change == settingsChanged && a.Pet.Win != nil {
		a.Pet.Win.Invalidate()
	}
	if change == promptChanged && a.SetWin != nil {
		a.SetWin.Invalidate()
	}
}
