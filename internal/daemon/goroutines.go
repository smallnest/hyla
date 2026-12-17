package daemon

import "runtime"

// goroutineDump returns every goroutine's stack, as runtime.Stack writes
// them, growing the buffer until it holds them all. It takes no lock of
// the daemon's, so a hylad stuck holding one still answers it.
func goroutineDump() string {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return string(buf[:n])
		}
		buf = make([]byte, 2*len(buf))
	}
}
