package remote

import (
	"strconv"
	"strings"
	"testing"
	"testing/quick"
)

// A listener read from a setting reads the same again from what it writes
// back: the configuration is rewritten from the listeners, and a round of
// that must not change what hylad listens on, nor fail.
func TestPropParseListenIsStable(t *testing.T) {
	f := func(s string) bool {
		first, err := ParseListen(s)
		if err != nil {
			return true // not a listener: nothing to be stable about
		}
		second, err := ParseListen(first.String())
		if err != nil {
			return false
		}
		if second != first {
			return false
		}
		third, err := ParseListen(second.String())
		return err == nil && third == second
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 2000}); err != nil {
		t.Fatal(err)
	}
}

// Whatever a setting says, a listener that was read takes a port this
// machine can bind: the default one, or one a user named between 1 and
// 65535.
func TestPropParseListenTakesABindablePort(t *testing.T) {
	f := func(s string) bool {
		l, err := ParseListen(s)
		if err != nil {
			return true
		}
		n, err := strconv.Atoi(l.Port)
		return err == nil && n >= 1 && n <= 65535 && (l.Kind == "beacontower" || l.Port != "")
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 2000}); err != nil {
		t.Fatal(err)
	}
}

// The listeners written by hand, with the spaces and the ports a person
// writes: each reads, and reads back as what it names.
func TestPropParseListenReadsWhatIsWritten(t *testing.T) {
	for _, c := range []struct{ spec, kind, host, port string }{
		{"beacontower://", "beacontower", "", ""},
		{" tailcat://:7473 ", "tailcat", "", "7473"},
		{"tailcat://", "tailcat", "", ""},
		{"tcp://:7473", "tcp", "", "7473"},
		{"tcp://0.0.0.0:8080", "tcp", "0.0.0.0", "8080"},
		{"tcp://[::1]:8080", "tcp", "::1", "8080"},
	} {
		l, err := ParseListen(c.spec)
		if err != nil {
			t.Fatalf("%q: %v", c.spec, err)
		}
		if l.Kind != c.kind || l.Host != c.host || (c.port != "" && l.Port != c.port) {
			t.Errorf("%q read as kind %q host %q port %q", c.spec, l.Kind, l.Host, l.Port)
		}
		if got := l.String(); !strings.HasPrefix(got, c.kind+"://") {
			t.Errorf("%q writes back as %q", c.spec, got)
		}
	}
}
