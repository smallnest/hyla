package processgroup

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestCancel(t *testing.T) {
	if os.Getenv("HYLA_PROCESSGROUP_TEST") == "sleep" {
		time.Sleep(time.Minute)
		return
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCancel$")
	cmd.Env = append(os.Environ(), "HYLA_PROCESSGROUP_TEST=sleep")
	Configure(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := cmd.Wait(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.Success() {
		t.Fatalf("cancelled command %v, %v", cmd.ProcessState, err)
	}
}
