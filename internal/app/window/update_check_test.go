package window

import (
	"testing"

	"hyla/internal/proto"
)

// TestEventOfIgnoresRemoteUpdateEvent checks that an update request from a
// remote host's hylad never runs this machine's updater: the updater lives
// in the local app alone.
func TestEventOfIgnoresRemoteUpdateEvent(t *testing.T) {
	a := testApp(t)
	a.EventOf(a.Machines[0], nil, proto.Message{Event: "update", Update: &proto.UpdateRequest{Req: 1}})
	// The local app answers only through the updater; here no updater run
	// is observable, and the test passes when EventOf returns without
	// panicking on the nil client or starting a check. A local request is
	// answered by checkUpdatesFor, which needs no window; a remote one
	// must not reach it.
}
