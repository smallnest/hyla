package sync

import (
	"testing"
	"testing/synctest"
	"time"

	"hyla/internal/plugins/manifest"
	"hyla/internal/settings"
	hylasync "hyla/internal/sync"
)

type testHost struct{ queue chan func() }

func (h testHost) Main(fn func())                { h.queue <- fn }
func (testHost) SyncChanged()                    {}
func (testHost) Toast(string)                    {}
func (testHost) ToastSyncKept(string)            {}
func (testHost) ApplySettings(settings.Settings) {}
func (testHost) ApplyPlugins(*manifest.Snapshot) {}
func (h testHost) pump(t *testing.T) {
	t.Helper()
	synctest.Wait()
	select {
	case fn := <-h.queue:
		fn()
	default:
		t.Fatal("no callback on the main queue")
	}
}

func scheduler() (*State, testHost) {
	// This address fails local validation before any network or disk access.
	cfg := hylasync.Config{Backend: "webdav", WebDAV: hylasync.WebDAV{URL: "no-scheme"}, Passphrase: "test", Auto: true}
	return &State{Loaded: true, Cfg: cfg, Saved: cfg}, testHost{make(chan func(), 8)}
}

func TestFirstStateAndBusyDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, h := scheduler()
		st.Ready(h)
		if !st.Pulled || !st.Busy {
			t.Fatal("first daemon state did not start sync")
		}
		first := st.At
		synctest.Wait()
		st.Soon(h)
		time.Sleep(Delay)
		synctest.Wait()
		if len(h.queue) != 2 {
			t.Fatalf("want a completion and timer, got %d", len(h.queue))
		}
		completion := <-h.queue
		h.pump(t)
		if st.At != first || !st.Busy {
			t.Fatal("overlapping sync")
		}
		completion()
		if !st.At.After(first) || !st.Busy || !st.Due.IsZero() {
			t.Fatal("missed edit during sync")
		}
		h.pump(t)
		st.Ready(h)
		if st.Err == "" || st.Busy {
			t.Fatal("failed launch retried without an edit")
		}
	})
}

func TestEditsWithoutFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, h := scheduler()
		st.Pulled = true
		st.Soon(h)
		time.Sleep(Delay)
		synctest.Wait()
		st.Soon(h) // old timer has fired but has not run on the main loop
		h.pump(t)
		if st.Busy {
			t.Fatal("old callback sent the latest edit early")
		}
		time.Sleep(Delay - time.Second)
		synctest.Wait()
		if len(h.queue) != 0 {
			t.Fatal("early callback")
		}
		time.Sleep(time.Second)
		h.pump(t)
		if !st.Busy || !st.Due.IsZero() {
			t.Fatal("timer did not start a sync")
		}
		h.pump(t)
		if st.Busy || st.Err == "" {
			t.Fatal("completion needed a render")
		}
	})
}

func TestCancelScheduledSync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, h := scheduler()
		st.Applied = true
		st.Soon(h)
		if !st.Due.IsZero() {
			t.Fatal("pull scheduled a push")
		}
		st.Applied = false
		st.Soon(h)
		st.Cfg.Auto = false
		st.Soon(h)
		time.Sleep(Delay)
		synctest.Wait()
		if len(h.queue) != 0 || !st.Due.IsZero() {
			t.Fatal("disabled timer still live")
		}
		st.Cfg.Auto = true
		st.Soon(h)
		time.Sleep(Delay)
		synctest.Wait()
		st.Stop()
		h.pump(t)
		if st.Busy || !st.At.IsZero() {
			t.Fatal("started sync after quit")
		}
	})
}

func TestManualSyncSupersedesTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st, h := scheduler()
		st.Soon(h)
		time.Sleep(Delay)
		synctest.Wait()
		st.Run(h, "push")
		if !st.Busy || !st.Due.IsZero() {
			t.Fatal("manual sync left an edit pending")
		}
		h.pump(t) // queued timer
		st.Cfg.WebDAV.URL = "other-server"
		h.pump(t) // result belongs to the previous server
		if st.Err != "" || st.Busy || st.Cfg.WebDAV.URL != "other-server" {
			t.Fatal("stale completion affected the new server")
		}
	})
}
