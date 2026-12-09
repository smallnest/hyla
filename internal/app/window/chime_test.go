package window

import (
	"testing"

	"hyla/internal/proto"
	"hyla/internal/settings"
)

// An agent's session rings its state's chime as it comes to it: done as
// it stops working, exited whatever it was doing before. A session that
// ended has no agent, and its end rings for the agent it ran. A session
// that runs no agent, and a chime that is off or silent, ring nothing.
func TestChimeSound(t *testing.T) {
	on := settings.When{On: true, Sound: "Glass"}
	for _, tc := range []struct {
		name         string
		prev, status proto.Status
		agent        string // the session's agent now
		lastAgent    string // the agent it ran as last seen
		chimes       settings.Chimes
		want         string
	}{
		{"working to idle rings done", proto.Working, proto.Idle, "claude", "claude", settings.Chimes{WhenDone: on}, "Glass"},
		{"waiting", proto.Working, proto.Waiting, "claude", "claude", settings.Chimes{WhenWaiting: on}, "Glass"},
		{"failed", proto.Working, proto.Failed, "claude", "claude", settings.Chimes{WhenFailed: on}, "Glass"},
		{"exited from working", proto.Working, proto.Exited, "claude", "claude", settings.Chimes{WhenExited: on}, "Glass"},
		{"exited from waiting", proto.Waiting, proto.Exited, "claude", "claude", settings.Chimes{WhenExited: on}, "Glass"},
		{"exited from idle", proto.Idle, proto.Exited, "claude", "claude", settings.Chimes{WhenExited: on}, "Glass"},
		// The daemon clears the agent as the pane ends, so the chime
		// rings for the agent the session ran as last seen.
		{"exited without its agent", proto.Working, proto.Exited, "", "claude", settings.Chimes{WhenExited: on}, "Glass"},
		{"exited without an agent", proto.Working, proto.Exited, "", "", settings.Chimes{WhenExited: on}, ""},
		{"a shell that waits", proto.Idle, proto.Waiting, "", "", settings.Chimes{WhenWaiting: on}, ""},
		{"idle that was not working", proto.Idle, proto.Idle, "claude", "claude", settings.Chimes{WhenDone: on}, ""},
		{"exited off", proto.Working, proto.Exited, "", "claude", settings.Chimes{WhenExited: settings.When{Sound: "Glass"}}, ""},
		{"exited none", proto.Working, proto.Exited, "", "claude", settings.Chimes{WhenExited: settings.When{On: true, Sound: "none"}}, ""},
		{"exited without a sound", proto.Working, proto.Exited, "", "claude", settings.Chimes{WhenExited: settings.When{On: true}}, ""},
	} {
		if got := chimeSound(tc.prev, tc.status, tc.agent, tc.lastAgent, tc.chimes); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
