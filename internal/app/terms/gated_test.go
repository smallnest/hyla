package terms

import "testing"

func TestTerminalReply(t *testing.T) {
	replies := []string{
		"\x1b[I",                // focus in
		"\x1b[O",                // focus out
		"\x1b[1;2c",             // primary device attributes
		"\x1b[0n",               // device status
		"\x1b[3;5R",             // cursor position
		"\x1b]10;rgb:1/2/3\x07", // the foreground color
		"\x1bP1$r0m\x1b\\",      // a DCS answer
	}
	for _, r := range replies {
		if !terminalReply([]byte(r)) {
			t.Errorf("terminalReply(%q) = false, want true", r)
		}
	}
	typing := []string{
		"ls",
		"\r",
		"\x1b[A",    // the up arrow: the user's
		"\x1b[1;5A", // Control+Right, of the shell's line editor
		"\x1b[200~", // the opening of a bracketed paste
		"\x1b",
		"\x1b[",
	}
	for _, r := range typing {
		if terminalReply([]byte(r)) {
			t.Errorf("terminalReply(%q) = true, want false", r)
		}
	}
}

// A held terminal takes the user's keys off the stream, and nowhere
// else: a reply of its own, and the keys while it is not held, go on.
func TestGatedHoldsTheUsersKeys(t *testing.T) {
	g := &Gated{}
	g.Hold(true)
	n, err := g.Write([]byte("ls -la"))
	if err != nil || n != len("ls -la") {
		t.Fatalf("Write(held) = %d, %v, want the keys dropped", n, err)
	}
	// Nothing to write to: the reply is not the user's, and reaches for
	// the stream.
	if _, err := g.Write([]byte("\x1b[1;2c")); err == nil {
		t.Fatal("Write(held, reply) = nil error, want the stream's")
	}
	g.Hold(false)
	if _, err := g.Write([]byte("ls")); err == nil {
		t.Fatal("Write(not held) = nil error, want the stream's")
	}
}
