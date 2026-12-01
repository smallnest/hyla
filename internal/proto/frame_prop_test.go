package proto

import (
	"bufio"
	"bytes"
	"errors"
	"testing"
	"testing/quick"
)

// A line of any bytes under the bound comes back as it went in, its
// newline with it, however the reads cut it: a connection's buffer is not
// the sender's, and a line it splits must read whole.
func TestPropReadLineGivesBackLines(t *testing.T) {
	f := func(lines [][]byte) bool {
		var wire bytes.Buffer
		var clean [][]byte
		for _, l := range lines {
			// The newline ends a line: no line may hold one.
			b := make([]byte, 0, len(l))
			ok := true
			for _, c := range l {
				if c == '\n' {
					ok = false
					break
				}
				b = append(b, c)
			}
			if !ok || len(b) > 4096 {
				continue
			}
			clean = append(clean, b)
			wire.Write(b)
			wire.WriteByte('\n')
		}
		r := bufio.NewReaderSize(&wire, 64)
		for _, want := range clean {
			got, err := ReadLine(r, MaxLine)
			if err != nil {
				return false
			}
			payload, ok := bytes.CutSuffix(got, []byte("\n"))
			if !ok || !bytes.Equal(payload, want) {
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 500}); err != nil {
		t.Fatal(err)
	}
}

// A line past the bound is refused, and the read comes back rather than
// wait for a newline that never comes: the other side of a connection
// cannot make this one hold a line without end.
func TestPropReadLineRefusesPastTheBound(t *testing.T) {
	f := func(n uint16) bool {
		max := 1 + int(n%4096)
		wire := bytes.Repeat([]byte("a"), max)
		r := bufio.NewReaderSize(bytes.NewReader(wire), 64)
		_, err := ReadLine(r, max-1)
		return errors.Is(err, ErrLineTooLong)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
	// As the line ends: a bound of max takes a line of max bytes, its
	// newline included, and no more.
	line := append(bytes.Repeat([]byte("a"), 15), '\n')
	if got, err := ReadLine(bufio.NewReader(bytes.NewReader(line)), 16); err != nil || len(got) != 16 {
		t.Fatalf("a line at the bound read %d bytes, %v", len(got), err)
	}
	long := append(bytes.Repeat([]byte("a"), 16), '\n') // 17 bytes, its newline with them
	if _, err := ReadLine(bufio.NewReader(bytes.NewReader(long)), 16); !errors.Is(err, ErrLineTooLong) {
		t.Fatalf("a line past the bound is %v, want ErrLineTooLong", err)
	}
}
