package daemon

import (
	"sync"
	"testing"
	"time"

	"hyla/internal/proto"
)

func TestEnsureHookOncePerAgent(t *testing.T) {
	d := testDaemon(t)
	var mu sync.Mutex
	var got []string
	// The install may run after the test returns, as the pane's ticker
	// runs it: the channel holds every install, and none blocks.
	done := make(chan string, 8)
	// The pane's own ticker may see an agent start too; the test calls
	// no ticker, and blocks the instances it does not read.
	blocked := make(chan struct{})
	defer close(blocked)
	d.hooksInstall = func(agent string) {
		mu.Lock()
		got = append(got, agent)
		mu.Unlock()
		select {
		case done <- agent:
		case <-blocked:
		}
	}

	ses, err := d.create(proto.CreateParams{Name: "hooks"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	pn := d.findPane(ses.Panes[0].ID)

	// The same agent twice: one install, not two.
	pn.ensureHook("opencode")
	pn.ensureHook("opencode")
	pn.ensureHook("pi")
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("install %d: none", i+1)
		}
	}

	// An agent Hyla installs no hook for: none.
	pn.ensureHook("aider")
	pn.ensureHook("agy")
	select {
	case a := <-done:
		t.Errorf("installed a hook for %s", a)
	case <-time.After(200 * time.Millisecond):
	}

	mu.Lock()
	defer mu.Unlock()
	// Whatever else the pane's ticker installed, no agent is installed
	// twice.
	seen := map[string]bool{}
	for _, a := range got {
		if seen[a] {
			t.Errorf("installed %s twice: %v", a, got)
		}
		seen[a] = true
		if a != "opencode" && a != "pi" {
			t.Errorf("installed a hook for %s", a)
		}
	}
	if !seen["opencode"] || !seen["pi"] {
		t.Errorf("installed %v, want opencode and pi", got)
	}
}
