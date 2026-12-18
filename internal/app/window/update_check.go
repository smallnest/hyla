package window

import (
	"time"

	"github.com/egoist/mygo/plugins/updater"
	uisettings "hyla/internal/ui/settings"

	"hyla/internal/client"
	"hyla/internal/proto"
)

// checkUpdatesFor answers an update request from hylad (update.check,
// what `hyla update` sends): it runs the updater's check as the user's
// menu item does, and reports what it found, whether it downloaded it,
// or an error, over the app's daemon connection. The updater's window
// shows as it does for a menu check, so the user sees the progress and
// the offer to relaunch.
func (a *App) checkUpdatesFor(req int64, cl *client.Client) {
	answer := func(res proto.UpdateCheck) {
		if cl == nil {
			return // no connection, as in a test
		}
		cl.Go("update.answer", proto.UpdateAnswerParams{Req: req, UpdateCheck: res}, nil)
	}
	// The wait runs off the main thread: EventOf runs there, and the
	// updater's window cannot render while it blocks. The updater calls
	// panic where the plugin is not used, as in a test build; an answer of
	// error is what reaches the CLI then.
	defer func() {
		if r := recover(); r != nil {
			answer(proto.UpdateCheck{Error: "this build of Hyla has no updater"})
		}
	}()
	go a.awaitUpdateCheck(req, answer)
}

// awaitUpdateCheck waits for the check to end, off the main thread. The
// updater's state changes tell it what happened: OnChange fires for each
// state change of a check (a found version, its clearing, LastCheck), and
// OnInstalled for a download. The updater's window shows as it does for a
// menu check, so the user sees the progress and the offer to relaunch.
func (a *App) awaitUpdateCheck(req int64, answer func(proto.UpdateCheck)) {
	defer func() {
		if r := recover(); r != nil {
			answer(proto.UpdateCheck{Error: "this build of Hyla has no updater"})
		}
	}()
	// Installed reports the version staged, which AvailableVersion also
	// carries once it lands; either way the CLI says "staged".
	installed := make(chan string, 1)
	offI := updater.OnInstalled(func() {
		select {
		case installed <- updater.AvailableVersion():
		default:
		}
	})
	defer offI()
	// A state change with no version offered is a check that ended and
	// found nothing (or failed): both clear or leave available, and both
	// fire OnChange when the state moved.
	changed := make(chan struct{}, 1)
	offC := updater.OnChange(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	defer offC()
	beforeVersion := updater.AvailableVersion()
	go func() {
		defer func() { recover() }() // no updater in a test build
		uisettings.CheckUpdates()
	}()
	deadline := time.After(10 * time.Minute)
	for {
		select {
		case v := <-installed:
			answer(proto.UpdateCheck{Version: v, Installed: true})
			return
		case <-changed:
			if v := updater.AvailableVersion(); v != "" && v != beforeVersion {
				// This check found (or kept) a version that is not the one
				// it started with: the CLI offers it as available.
				answer(proto.UpdateCheck{Version: v})
				return
			}
			// A state change with no new version is a finished check that
			// found nothing or failed; the window says which.
			answer(proto.UpdateCheck{})
			return
		case <-deadline:
			answer(proto.UpdateCheck{Error: "the update check did not finish: see the app's window"})
			return
		}
	}
}
