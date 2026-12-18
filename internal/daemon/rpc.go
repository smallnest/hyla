package daemon

import (
	"encoding/json"
	"fmt"
	"time"

	"hyla/internal/proto"
)

func rpcDecode(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}

func (d *Daemon) rpcFindPane(ref string) (*pane, error) {
	if p := d.findPane(ref); p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("no session or pane %q", ref)
}

// call runs a control method. Methods taking a pane take a session too,
// for its focused pane.
func (d *Daemon) call(c *controlConn, method string, raw json.RawMessage) (any, error) {
	switch method {
	case "state":
		return d.state(), nil

	case "daemon.goroutines":
		// Every goroutine's stack, which takes no lock of the daemon's: a
		// hylad stuck holding one still tells where it waits.
		return goroutineDump(), nil

	case "subscribe", "watch":
		// One that asks to stay is no app either, but keeps hylad at its
		// work, as a bot's connection does.
		var p struct {
			Stay bool `json:"stay,omitempty"`
		}
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err
		}
		// A watcher, as hyla events, hears what an app does but is no app
		// (Daemon.watchers). The first state goes out under the lock the
		// later ones do, so none of them comes before it.
		d.mu.Lock()
		if p.Stay {
			d.idleAt = time.Now()
		}
		if method == "watch" {
			d.watchers[c] = struct{}{}
		} else {
			d.subs[c] = struct{}{}
		}
		st := d.stateLocked()
		c.event(proto.Message{Event: "state", State: &st})
		d.mu.Unlock()
		return true, nil

	case "shutdown":
		d.mu.Lock()
		d.ending = true
		ids := make([]string, 0, len(d.sessions))
		for _, s := range d.sessions {
			ids = append(ids, s.id)
		}
		d.mu.Unlock()
		for _, id := range ids {
			d.removeSession(id)
		}
		d.saveState()
		go func() {
			time.Sleep(100 * time.Millisecond)
			d.stop()
		}()
		return true, nil
	}
	if res, err, ok := d.callSessionPane(c, method, raw); ok {
		return res, err
	}
	if res, err, ok := d.callOrchestration(c, method, raw); ok {
		return res, err
	}
	if res, err, ok := d.callProjectFS(c, method, raw); ok {
		return res, err
	}
	if res, err, ok := d.callIntegrations(method, raw); ok {
		return res, err
	}
	if res, err, ok := d.callProfile(method, raw); ok {
		return res, err
	}
	return nil, fmt.Errorf("unknown method %q", method)
}
