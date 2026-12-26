// Package boardsdialog shows the Dream and Swarm boards, one at a time.
package boardsdialog

import (
	"hyla/internal/app/host"
	"hyla/internal/proto"
)

// State is the modal state of a board. One type carries both, since the
// window shows one of them at a time.
type State struct {
	Open     bool
	Host     *host.Host
	board    string // "dream" or "swarm"
	dreams   []proto.FactoryRun
	swarms   []proto.Swarm
	selected string
	message  string
	Loaded   bool
	Busy     bool
	Err      string
}
