package window

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *App) drainPump() int {
	if a == nil || a.testPump == nil {
		return 0
	}
	return a.testPump.drain()
}

func (a *App) waitPump(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		a.drainPump()
		if cond() {
			return
		}
		select {
		case <-a.testPump.notify:
		case <-time.After(5 * time.Millisecond):
		case <-timer.C:
			a.drainPump()
			if cond() {
				return
			}
			t.Fatalf("timed out after %s waiting on test event pump condition", timeout)
		}
	}
}

func (a *App) waitPumpFrame(t *testing.T, tt *ui.Tester, timeout time.Duration, cond func() bool) {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		a.drainPump()
		tt.Frame()
		if cond() {
			return
		}
		select {
		case <-a.testPump.notify:
		case <-time.After(5 * time.Millisecond):
		case <-timer.C:
			a.drainPump()
			tt.Frame()
			if cond() {
				return
			}
			t.Fatalf("timed out after %s waiting on test event pump frame condition", timeout)
		}
	}
}

func TestEventPumpSerializesConcurrentCallbacks(t *testing.T) {
	a := testApp(t)
	var events []int
	var wg sync.WaitGroup
	const workers = 16
	for i := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			a.main(func() {
				events = append(events, id)
			})
			a.Update(func() {
				events = append(events, id+100)
			})
		}(i)
	}
	wg.Wait()
	a.waitPump(t, time.Second, func() bool { return len(events) == workers*2 })
	if len(events) != workers*2 {
		t.Fatalf("got %d events, want %d", len(events), workers*2)
	}
}

func TestEventPumpReentrantAndClose(t *testing.T) {
	a := testApp(t)
	var order []string
	a.main(func() {
		order = append(order, "first")
		a.Update(func() {
			order = append(order, "nested")
		})
	})
	a.main(func() {
		order = append(order, "second")
	})

	if ran := a.drainPump(); ran != 3 {
		t.Fatalf("drainPump ran %d callbacks, want 3", ran)
	}
	if !slices.Equal(order, []string{"first", "second", "nested"}) {
		t.Fatalf("callback order = %v, want [first second nested]", order)
	}

	a.testPump.close()
	a.main(func() {
		order = append(order, "after-close")
	})
	if ran := a.drainPump(); ran != 0 {
		t.Fatalf("drainPump after close ran %d callbacks, want 0", ran)
	}
	if slices.Contains(order, "after-close") {
		t.Fatal("callback queued after close executed")
	}
}
