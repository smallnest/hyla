package daemon

import (
	"fmt"
	"strings"
	"testing"
)

// This is a model of the thing hylad's lock and socket keep true, searched
// rather than argued: a handful of processes, each with a home of its own
// (whose lock it takes) and one socket path between them, and every order
// their starts, exits, crashes and repairs can take, to the depth below.
//
// The property it looks for is the one the guard on hylad's socket serves:
// a hylad that runs holds its lock and answers on the path, so a client
// that dials reaches it. A hylad of another home — a pane exports
// HYLA_SOCKET, the path of the hylad that runs it — must not take the path
// from under it, which is what happened before the guard (4b39c21).

const modelDepth = 9

// procState is what a process of the model does.
type procState int

const (
	absent procState = iota // not started
	waits                   // started, waiting for its home's lock
	holds                   // holds its lock and answers on the path
	orphan                  // answers, and the path no longer names it
	dead
)

func (s procState) live() bool { return s == holds || s == orphan }

// proc is a process: its state and the home whose lock it takes.
type proc struct {
	state procState
	home  int
}

// model is the world: two homes' locks, one socket path, and the processes.
type model struct {
	locks [2]int // the process holding each home's lock, -1 for none
	path  int    // the process the socket path names, -1 for none
	procs []proc
	guard bool // a hylad that finds the path answered leaves it alone
}

func newModel(guard bool) model {
	return model{locks: [2]int{-1, -1}, path: -1, guard: guard, procs: []proc{
		{state: absent, home: 0},
		{state: absent, home: 0},
		{state: absent, home: 1},
	}}
}

// key is the state as a string, to search each one once.
func (m model) key() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d/%d/p%d", m.locks[0], m.locks[1], m.path)
	for _, p := range m.procs {
		fmt.Fprintf(&b, "/%d", p.state)
	}
	return b.String()
}

// live names a process that answers on the path now, -1 for none.
func (m model) live() int {
	for i, p := range m.procs {
		if p.state.live() {
			return i
		}
	}
	return -1
}

// broken reports the property that a hylad which runs is the one a client
// that dials reaches: a process that holds its home's lock and answers
// must be the path's, and no process may answer without it.
func (m model) broken() string {
	for home, holder := range m.locks {
		if holder < 0 {
			continue
		}
		p := m.procs[holder]
		if !p.state.live() {
			continue // a crash left its pid in the lock: a client clears it
		}
		if p.state == orphan || m.path != holder {
			return fmt.Sprintf("home %d's lock is held by %d, which answers on nothing (path %d)", home, holder, m.path)
		}
	}
	return ""
}

// step is one thing that happens, with the actions it makes possible.
type step struct {
	what string
	next func() []model
}

// steps are what can happen now.
func (m model) steps() []step {
	var out []step
	for i := range m.procs {
		i := i
		switch s := m.procs[i].state; s {
		case absent:
			out = append(out, step{fmt.Sprintf("start %d", i), func() []model { return m.start(i) }})
		case waits:
			out = append(out, step{fmt.Sprintf("timeout %d", i), func() []model {
				n := m.clone()
				n.procs[i].state = dead
				return []model{n}
			}})
		case holds, orphan:
			out = append(out, step{fmt.Sprintf("exit %d", i), func() []model { return m.exit(i) }})
			out = append(out, step{fmt.Sprintf("crash %d", i), func() []model { return m.crash(i) }})
			if s == orphan {
				// A client that finds the lock held and nothing answering
				// stops that hylad, as client.dial does.
				out = append(out, step{fmt.Sprintf("repair %d", i), func() []model { return m.repair(i) }})
			}
		case dead:
			if m.locks[m.procs[i].home] == i {
				out = append(out, step{fmt.Sprintf("clear %d", i), func() []model {
					n := m.clone()
					n.locks[m.procs[i].home] = -1
					return []model{n}
				}})
			}
		}
	}
	return out
}

// start runs a process: it takes its home's lock, waiting for it, and
// then answers on the path if it may.
func (m model) start(i int) []model {
	n := m.clone()
	if holder := n.locks[n.procs[i].home]; holder >= 0 {
		// The lock is another hylad's: this one waits for it, as one
		// started with HYLA_TAKEOVER does.
		n.procs[i].state = waits
		return []model{n}
	}
	n.locks[n.procs[i].home] = i
	if other := n.live(); other >= 0 {
		if n.guard {
			// Someone answers on the path: it is theirs, and this one
			// says so and stops.
			n.locks[n.procs[i].home] = -1
			n.procs[i].state = dead
			return []model{n}
		}
		// Without the guard, the path is taken from the hylad that had
		// it: that one answers on nothing now.
		n.procs[other].state = orphan
	}
	n.path = i
	n.procs[i].state = holds
	return []model{n}
}

// exit ends a process as it is asked to: it lets go of its lock and the
// path, if they are its.
func (m model) exit(i int) []model {
	n := m.clone()
	if n.locks[n.procs[i].home] == i {
		n.locks[n.procs[i].home] = -1
	}
	if n.path == i {
		n.path = -1
	}
	n.procs[i].state = dead
	return []model{n}
}

// crash kills a process: the lock keeps its pid and the path stays as it
// was, both stale.
func (m model) crash(i int) []model {
	n := m.clone()
	n.procs[i].state = dead
	return []model{n}
}

// repair stops the hylad a client cannot reach, as client.dial's
// stopUnanswering does: SIGTERM, on which it saves its sessions and lets
// go of both.
func (m model) repair(i int) []model {
	n := m.clone()
	if n.locks[n.procs[i].home] == i {
		n.locks[n.procs[i].home] = -1
	}
	if n.path == i {
		n.path = -1
	}
	n.procs[i].state = dead
	return []model{n}
}

func (m model) clone() model {
	n := m
	n.procs = append([]proc(nil), m.procs...)
	return n
}

// violation is the shortest order of steps that breaks the property, or
// nil when none does to modelDepth.
func violation(guard bool) []string {
	start := newModel(guard)
	type node struct {
		m    model
		path []string
	}
	seen := map[string]bool{start.key(): true}
	queue := []node{{m: start}}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if bad := n.m.broken(); bad != "" {
			return append(n.path, "→ "+bad)
		}
		if len(n.path) >= modelDepth {
			continue
		}
		for _, s := range n.m.steps() {
			for _, next := range s.next() {
				k := next.key()
				if seen[k] {
					continue
				}
				seen[k] = true
				queue = append(queue, node{m: next, path: append(append([]string(nil), n.path...), s.what)})
			}
		}
	}
	return nil
}

// With the guard, no order of starts, exits, crashes and repairs leaves a
// hylad that runs with nothing to connect to: every state the search
// reaches has the process that answers be the one its path names.
func TestModelKeepsTheRunningHyladReachable(t *testing.T) {
	if path := violation(true); path != nil {
		t.Fatalf("the guard does not hold the property:\n  %s", strings.Join(path, "\n  "))
	}
}

// Without it, the search finds the order that broke it, which is the bug
// the guard closes: a hylad of another home starts with this home's
// socket path, and takes it.
func TestModelFindsTheOrphanWithoutTheGuard(t *testing.T) {
	path := violation(false)
	if path == nil {
		t.Fatal("the search found no way to lose the socket, which the guard would then not be needed for")
	}
	want := []string{"start 0", "start 2"}
	if len(path) < len(want) || strings.Join(path[:len(want)], ",") != strings.Join(want, ",") {
		t.Fatalf("the shortest way is\n  %s\nwant it to begin with %q", strings.Join(path, "\n  "), want)
	}
	t.Logf("without the guard:\n  %s", strings.Join(path, "\n  "))
}
