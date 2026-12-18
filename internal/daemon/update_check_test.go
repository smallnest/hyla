package daemon

import (
	"testing"
	"time"

	"hyla/internal/proto"
)

func TestUpdateCheckNoApp(t *testing.T) {
	d := testDaemon(t)
	_, err := d.updateCheck()
	if err == nil || err.Error() != "the app is not open: its updater lives in it" {
		t.Fatalf("updateCheck with no app = %v", err)
	}
}

func TestUpdateAnswerReachesWaiter(t *testing.T) {
	d := testDaemon(t)
	d.mu.Lock()
	if d.updateAsks == nil {
		d.updateAsks = map[int64]chan proto.UpdateCheck{}
	}
	d.lastAsk++
	req := d.lastAsk
	ch := make(chan proto.UpdateCheck, 1)
	d.updateAsks[req] = ch
	d.mu.Unlock()
	if !d.updateAnswer(proto.UpdateCheck{Version: "9.9.9"}, req) {
		t.Fatal("the answer found no waiter")
	}
	if got := <-ch; got.Version != "9.9.9" {
		t.Fatalf("answer = %+v", got)
	}
	// A request whose updateCheck cleaned up answers no more.
	d.mu.Lock()
	delete(d.updateAsks, req)
	d.mu.Unlock()
	if d.updateAnswer(proto.UpdateCheck{}, req) {
		t.Fatal("a stale request still answers")
	}
}

func TestUpdateCheckSkipsRemoteSubscribers(t *testing.T) {
	d := testDaemon(t)
	// A remote connection (over a listener or a bridge) subscribes: the
	// updater lives in the local app alone, so it is not asked and the
	// check says the app is closed.
	remote := &controlConn{done: make(chan struct{}), out: make(chan proto.Message, 4)}
	d.mu.Lock()
	d.subs[remote] = struct{}{}
	d.mu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := d.updateCheck()
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || err.Error() != "the app is not open: its updater lives in it" {
			t.Fatalf("updateCheck with a remote subscriber = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("updateCheck waited on a remote subscriber")
	}
	// Nothing went out to the remote connection.
	select {
	case m := <-remote.out:
		t.Fatalf("a remote subscriber was asked: %+v", m)
	default:
	}
}

func TestUpdateCheckAsksLocalAndTakesFirstAnswer(t *testing.T) {
	d := testDaemon(t)
	local := &controlConn{done: make(chan struct{}), out: make(chan proto.Message, 4), local: true}
	remote := &controlConn{done: make(chan struct{}), out: make(chan proto.Message, 4)}
	d.mu.Lock()
	d.subs[local] = struct{}{}
	d.subs[remote] = struct{}{}
	d.mu.Unlock()
	done := make(chan error, 1)
	var res proto.UpdateCheck
	go func() {
		r, err := d.updateCheck()
		res = r
		done <- err
	}()
	select {
	case m := <-local.out:
		if m.Event != "update" || m.Update == nil || m.Update.Req == 0 {
			t.Fatalf("the local app was not asked properly: %+v", m)
		}
		// The answer rides update.answer, as the app sends it.
		if !d.updateAnswer(proto.UpdateCheck{Version: "9.9.9"}, m.Update.Req) {
			t.Fatal("the answer found no waiter")
		}
	case <-time.After(time.Second):
		t.Fatal("the local app was not asked")
	}
	select {
	case m := <-remote.out:
		t.Fatalf("a remote subscriber was asked: %+v", m)
	default:
	}
	select {
	case err := <-done:
		if err != nil || res.Version != "9.9.9" {
			t.Fatalf("updateCheck = %+v, %v", res, err)
		}
	case <-time.After(time.Second):
		t.Fatal("no answer delivered")
	}
	// The pending ask is gone once the check returned.
	d.mu.Lock()
	n := len(d.updateAsks)
	d.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d asks left after the check", n)
	}
}
