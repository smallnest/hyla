package window

import "github.com/egoist/mygo"

// mainLoop delivers callbacks to the app's main thread: its window's event
// loop in the app, or a test's loop in a headless test.
type mainLoop interface {
	Update(fn func())
	Main(fn func())
}

// windowLoop is the production loop, backed by the mygo windows' event loops.
type windowLoop struct{ a *App }

func (l windowLoop) Update(fn func()) {
	if l.a.Win != nil {
		l.a.Win.Update(fn)
		return
	}
	if l.a.SetWin != nil {
		l.a.SetWin.Update(fn)
	}
}

func (l windowLoop) Main(fn func()) {
	if l.a.Win != nil {
		l.a.Win.Update(fn)
		return
	}
	if l.a.SetWin != nil {
		l.a.SetWin.Update(fn)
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
