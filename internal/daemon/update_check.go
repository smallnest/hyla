package daemon

import (
	"errors"
	"time"

	"hyla/internal/proto"
)

// updateGrace is how long the app may take to answer an update check,
// which reads the update feed and may download an update.
const updateGrace = 10 * time.Minute

// updateCheck asks the app to check its update feed now (update.check),
// as the CLI's `hyla update` does: it broadcasts an update request to the
// apps and waits for the first answer, as a browser call does. No app, or
// none that answers in time, is the error.
func (d *Daemon) updateCheck() (proto.UpdateCheck, error) {
	d.mu.Lock()
	// The updater lives in this machine's app alone: a remote host's
	// connection is never asked, and none answering means the app is
	// closed, which the CLI says at once.
	n := 0
	for sub := range d.subs {
		if sub.local {
			n++
		}
	}
	if n == 0 {
		d.mu.Unlock()
		return proto.UpdateCheck{}, errors.New("the app is not open: its updater lives in it")
	}
	if d.updateAsks == nil {
		d.updateAsks = map[int64]chan proto.UpdateCheck{}
	}
	d.lastAsk++
	req := d.lastAsk
	ch := make(chan proto.UpdateCheck, n)
	d.updateAsks[req] = ch
	for sub := range d.subs {
		if sub.local {
			sub.event(proto.Message{Event: "update", Update: &proto.UpdateRequest{Req: req}})
		}
	}
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		delete(d.updateAsks, req)
		d.mu.Unlock()
	}()
	// The one local app answers; the channel takes every answer, and the
	// first wins.
	t := time.NewTimer(updateGrace)
	defer t.Stop()
	select {
	case a := <-ch:
		return a, nil
	case <-t.C:
		return proto.UpdateCheck{}, errors.New("the app did not answer: check its window")
	case <-d.quit:
		return proto.UpdateCheck{}, errors.New("hylad exited")
	}
}

// updateAnswer takes the app's answer to an update request.
func (d *Daemon) updateAnswer(p proto.UpdateCheck, req int64) bool {
	d.mu.Lock()
	ch := d.updateAsks[req]
	d.mu.Unlock()
	if ch == nil {
		return false
	}
	select {
	case ch <- p:
	default:
	}
	return true
}
