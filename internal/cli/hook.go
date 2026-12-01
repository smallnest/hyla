package cli

import (
	"hyla/internal/agenthooks"
)

// hookCmd is what an agent runs as its session starts.
func hookCmd(args []string) error { return agenthooks.HookCmd(args) }
