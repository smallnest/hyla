package daemon

import (
	"bytes"
	"math/rand"
	"strings"
	"testing"
	"testing/quick"
)

// oscAlphabet is the bytes a terminal's output carries where the scanner
// works: the starts and ends of sequences (7-bit and 8-bit), the numbers
// they begin with, and plain text between them.
var oscAlphabet = []byte{
	0x1b, ']', '\\', 0x07, 0x9c, 0x9d, 'c', ';', '=', ':', '7', '5', '0', '1', '3', '9', '4',
	'a', 'B', 'x', ' ', '.', '_',
}

// oscStream is a stream of n bytes of that alphabet, as a program's output
// reads to the scanner.
func oscStream(seed int64, n int) []byte {
	r := rand.New(rand.NewSource(seed))
	out := make([]byte, n)
	for i := range out {
		out[i] = oscAlphabet[r.Intn(len(oscAlphabet))]
	}
	return out
}

// collect scans p and gives the bodies it reports, and how many resets it
// saw: the pieces of a scan, cut where splits name them.
func collect(p []byte, splits []int) (bodies []string, resets int) {
	var o oscScanner
	fn := func(body []byte) { bodies = append(bodies, string(body)) }
	reset := func() { resets++ }
	prev := 0
	for _, at := range splits {
		if at < prev || at > len(p) {
			continue
		}
		o.scan(p[prev:at], fn, reset)
		prev = at
	}
	o.scan(p[prev:], fn, reset)
	return bodies, resets
}

// The scanner follows a sequence across the reads it comes in: however the
// same bytes are cut into reads, it reports the same bodies in the same
// order, and the same resets. A terminal's output arrives in chunks the
// kernel chooses, and a sequence split by one must not be lost.
func TestPropOSCScannerIgnoresReadBoundaries(t *testing.T) {
	f := func(seed int64, n uint16) bool {
		stream := oscStream(seed, 1+int(n%400))
		r := rand.New(rand.NewSource(seed ^ 0x5eed))
		cuts := make([]byte, 1+r.Intn(8))
		for i := range cuts {
			cuts[i] = byte(r.Intn(256))
		}
		var splits []int
		for _, c := range cuts {
			splits = append(splits, int(c))
		}
		one, oneResets := collect(stream, nil)
		many, manyResets := collect(stream, splits)
		return strings.Join(one, "\x00") == strings.Join(many, "\x00") && oneResets == manyResets
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 3000}); err != nil {
		t.Fatal(err)
	}
}

// The scanner takes any bytes a program writes: a lone ESC, a C1 byte, a
// sequence that never ends, and one past its limit are all its input, and
// none of them may panic or hold a body past its bound.
func TestPropOSCScannerTakesAnyBytes(t *testing.T) {
	f := func(seed int64, n uint16) (ok bool) {
		defer func() {
			if recover() != nil {
				ok = false
			}
		}()
		bodies, _ := collect(oscStream(seed, int(n%500)), nil)
		for _, b := range bodies {
			if len(b) > maxOSC+64 {
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 3000}); err != nil {
		t.Fatal(err)
	}
}

// A body the scanner reports is the bytes as they came, not the buffer it
// reads them into: that buffer is reused for the rest of the stream, and a
// caller that keeps it must keep what it had.
func TestPropOSCBodiesOutliveTheRead(t *testing.T) {
	stream := []byte("\x1b]7577;pid=1:time=2\x07\x1b]7501;state=busy\x07\x1b]7577;pid=3\x07")
	bodies, _ := collect(stream, []int{5, 11, 20})
	want := []string{"7577;pid=1:time=2", "7501;state=busy", "7577;pid=3"}
	if strings.Join(bodies, "|") != strings.Join(want, "|") {
		t.Fatalf("bodies are %q, want %q", bodies, want)
	}
}

// An OSC the daemon keeps is reported once, with its body as it was
// written, wherever it sits in the stream and however it is terminated.
func TestPropOSCFindsEverySequenceItKeeps(t *testing.T) {
	prefixes := []string{"7501;", "7577;", "133;", "9;4;"}
	alphabet := []byte("abcXYZ019;=_-.")
	f := func(seed int64, lead, trail []byte) bool {
		r := rand.New(rand.NewSource(seed))
		// A seed may be negative: its remainder is too.
		which := seed % int64(len(prefixes))
		if which < 0 {
			which += int64(len(prefixes))
		}
		body := []byte(prefixes[which])
		for i := 0; i < 1+r.Intn(40); i++ {
			body = append(body, alphabet[r.Intn(len(alphabet))])
		}
		// Filler that carries no ESC or C1 byte cannot start a sequence.
		plain := func(b []byte) []byte {
			out := make([]byte, 0, len(b))
			for _, c := range b {
				if c == 0x1b || c == 0x9d || c == 0x9c || c == 0x07 {
					c = 'x'
				}
				out = append(out, c)
			}
			return out
		}
		var stream bytes.Buffer
		stream.Write(plain(lead))
		stream.WriteString("\x1b]")
		stream.Write(body)
		if r.Intn(2) == 0 {
			stream.WriteString("\x07")
		} else {
			stream.WriteString("\x1b\\")
		}
		stream.Write(plain(trail))
		bodies, _ := collect(stream.Bytes(), nil)
		n := 0
		for _, b := range bodies {
			if b == string(body) {
				n++
			}
		}
		return n == 1
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 500}); err != nil {
		t.Fatal(err)
	}
}
