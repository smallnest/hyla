// Package sync keeps this machine's configuration in step with the
// others', by the server the Sync page names: it pulls at launch, and
// pushes a change once it waited.
package sync

import (
	"context"
	"os"
	"strings"
	"time"

	"hyla/internal/plugins/manifest"
	"hyla/internal/settings"
	hylasync "hyla/internal/sync"
)

// Delay is how long a change waits before it goes up: the controls save
// as they change, and a run of them is one push.
const Delay = 30 * time.Second

// Wait bounds a sync: a server that does not answer in that time leaves
// the next one to try.
const Wait = 90 * time.Second

// State is what the app knows of syncing this machine's configuration:
// the server it syncs to, as the Sync page last saved it, and what the
// last sync did.
type State struct {
	// Cfg is the server and the settings it carries, and Saved the same
	// as the file has it, for what changed.
	Cfg   hylasync.Config
	Saved hylasync.Config
	// Loaded tells that Cfg and Saved came from the file, and Busy that
	// a sync runs.
	Loaded bool
	Busy   bool
	// Pulled records the launch check. Applied suppresses automatic pushes
	// while installing a pull.
	Pulled  bool
	Applied bool
	// Due is when a change's push waits for, and At when the last attempt
	// was; Action and Host say what it did, and Err what went wrong.
	Due    time.Time
	At     time.Time
	Action string
	Host   string
	Err    string

	// Timer callbacks only post work. All scheduler state belongs to the UI loop.
	timer   *time.Timer
	stopped bool
	cancel  context.CancelFunc
}

// Hosts delivers sync completions and applies the settings a pull brought.
type Hosts interface {
	// SyncChanged refreshes the status on the Settings page.
	SyncChanged()
	// Main serializes completions even while the app is tray-only.
	Main(fn func())
	// Toast shows a line to the user.
	Toast(msg string)
	// ToastSyncKept says that the server's configuration before a pull is
	// kept, at path.
	ToastSyncKept(path string)
	// ApplySettings makes a pull's settings the app's.
	ApplySettings(s settings.Settings)
	// ApplyPlugins refreshes the app's plugin runtime with the snapshot a
	// pull applied.
	ApplyPlugins(snap *manifest.Snapshot)
}

// Ensure reads the configuration from the file, once.
func (st *State) Ensure() {
	if !st.Loaded {
		st.Cfg = hylasync.Load()
		st.Saved, st.Loaded = st.Cfg, true
	}
}

// Ready handles the first state from hylad. A manual sync already running
// at startup also satisfies the launch check.
func (st *State) Ready(h Hosts) {
	if st.stopped || st.Pulled {
		return
	}
	st.Ensure()
	st.Pulled = true
	st.Run(h, "")
}

func (st *State) runDue(h Hosts) {
	if st.Cfg.Auto && !st.Due.IsZero() && !time.Now().Before(st.Due) {
		st.Run(h, "")
	}
}

func (st *State) unschedule() {
	if st.timer != nil {
		st.timer.Stop()
		st.timer = nil
	}
	st.Due = time.Time{}
}

// Soon debounces local changes. A timer already posted to the main loop
// checks the current deadline, so it cannot send a more recent edit early.
func (st *State) Soon(h Hosts) {
	if st.stopped || st.Applied {
		return
	}
	st.Ensure()
	st.unschedule()
	if !st.Cfg.Auto || !hylasync.Configured(st.Cfg) {
		return
	}
	st.Due = time.Now().Add(Delay)
	st.timer = time.AfterFunc(Delay, func() {
		h.Main(func() { st.runDue(h) })
	})
}

// Stop cancels pending work on application quit, including callbacks that
// reached the main queue just before the timer was stopped.
func (st *State) Stop() {
	st.stopped = true
	st.unschedule()
	if st.cancel != nil {
		st.cancel()
	}
}

// Run syncs now, way being "" to decide by what both sides did, or
// "push"/"pull".
func (st *State) Run(h Hosts, way string) {
	if st.stopped || st.Busy || !hylasync.Configured(st.Cfg) {
		return
	}
	st.unschedule()
	cfg := st.Cfg
	ctx, cancel := context.WithTimeout(context.Background(), Wait)
	st.Busy, st.At, st.cancel = true, time.Now(), cancel
	h.SyncChanged()
	go func() {
		defer cancel()
		res, out, err := hylasync.Run(ctx, cfg, way, MachineName())
		h.Main(func() {
			st.Busy, st.cancel = false, nil
			if st.stopped {
				return
			}
			// A push may have become due while we were busy, even on failure.
			defer st.runDue(h)
			defer h.SyncChanged()
			// Settings can be edited during a sync. Serialize writes to sync.json
			// with Save, and never replace a newly configured server with the old one.
			if st.Cfg != cfg {
				return
			}
			if err == nil {
				err = hylasync.Save(out)
			}
			if err != nil {
				st.Err, st.Action = err.Error(), ""
				return
			}
			st.Cfg, st.Saved, st.Err, st.Action, st.Host = out, out, "", res.Action, res.Host
			if res.Action == "pulled" {
				// The configuration the server had is this machine's now:
				// applying it is no change to send back.
				st.Applied = true
				h.ApplySettings(settings.Load())
				st.Applied = false
				if res.PluginsApplied != nil {
					h.ApplyPlugins(res.PluginsApplied)
				}
			}
			if res.Backup != "" {
				h.ToastSyncKept(res.Backup)
			}
		})
	}()
}

// Save keeps the Sync page's changes, and starts the push they wait for.
// A file that does not take them is h.Toast's to say.
func (st *State) Save(h Hosts) bool {
	if err := hylasync.Save(st.Cfg); err != nil {
		h.Toast(err.Error())
		return false
	}
	st.Saved, st.Loaded, st.Err = st.Cfg, true, ""
	st.Soon(h)
	return true
}

// MachineName is this machine, as a commit in a repository names it.
func MachineName() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "a machine"
	}
	if i := strings.IndexByte(h, '.'); i > 0 {
		h = h[:i]
	}
	return h
}
