package sound

import (
	"runtime"
	"testing"
)

// Settings offers Hyla's own, the system's, and none, and each system
// sound is one Settings offers.
func TestNames(t *testing.T) {
	names := Names()
	if names[0] != Hyla || names[len(names)-1] != "none" {
		t.Fatalf("names %q: want Hyla first and none last", names)
	}
	for _, n := range SystemSounds() {
		if !IsSystem(n) {
			t.Errorf("%s is not a system sound", n)
		}
	}
	if Resolve("none") != nil || Resolve("") != nil {
		t.Error("none is a sound")
	}
	if c := Resolve("Ping"); c == nil || c.System != "Ping" {
		t.Errorf("Ping resolves to %+v", c)
	}
	if c := Resolve("mission-complete"); c == nil || c.Builtin != "mission-complete" {
		t.Errorf("mission-complete resolves to %+v", c)
	}
	if c := Resolve("mine"); c == nil || c.User != "mine" {
		t.Errorf("mine resolves to %+v", c)
	}
}

// The system's sounds play: macOS's are converted as they first play.
func TestSystemSoundPlays(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the system's sounds are macOS's")
	}
	s := Choice{System: "Ping"}.sound()
	if s == nil {
		t.Fatal("Ping plays nothing")
	}
	if s.Duration() <= 0 {
		t.Error("Ping has no length")
	}
}

// Each built-in sound decodes, as Settings offers it.
func TestBuiltinSoundsPlay(t *testing.T) {
	for _, n := range BuiltinSounds() {
		s := Choice{Builtin: n}.sound()
		if s == nil || s.Duration() <= 0 {
			t.Errorf("%s plays nothing", n)
		}
	}
}
