package chat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hyla/internal/proto"
	"hyla/internal/ui/theme"
)

// benchMutating frames the chat while something of the conversation
// changes, as a frame of a live session does: mut says what changes, and
// the numbers tell what each change costs.
func benchMutating(b *testing.B, turns int, mut string, scale float32) {
	lines, answer := benchConversation(turns)
	app := &benchApp{sess: proto.Session{ID: "s1"}, feed: &Feed{Got: true}}
	app.feed.Chat = proto.Chat{Lines: lines, Input: true, Turn: true, Model: "claude-opus-5", Read: 4}
	app.feed.Busy = true
	pal := theme.PaletteFor(true, "")
	tt := ui.NewTester(func(c *ui.Context) {
		Body(app, c, pal, &app.sess, "p1")
	}, 1200, 800)
	tt.SetScale(scale)
	tt.Frame()

	ls := app.feed.Chat.Lines
	last := &ls[len(ls)-1]
	original := last.Text
	words := strings.Fields(answer)
	b.ResetTimer()
	i := 0
	for b.Loop() {
		i++
		switch mut {
		case "still":
			// nothing changes
		case "oneword":
			last.Text = original + " word" + strings.Repeat("x", i%2)
		case "samelen":
			// the same text again, with a different word of the same length.
			last.Text = strings.Replace(original, "The reply", "A reply", 1)
		case "longer":
			last.Text = strings.Join(words[:1+i%len(words)], " ")
		case "middle":
			// a line in view, not the end of the conversation.
			ls[len(ls)-6].Text = ls[len(ls)-6].Text + strings.Repeat(" ", i%2)
		}
		tt.Frame()
	}
}

// What a frame costs, and what each kind of change adds to it: nothing at
// all, one word at the end of the answer, the same answer rewritten, a
// longer answer, and a line above the end.
func BenchmarkChatMutations(b *testing.B) {
	for _, mut := range []string{"still", "oneword", "samelen", "longer", "middle"} {
		b.Run(mut, func(b *testing.B) { benchMutating(b, 60, mut, 2) })
	}
	// The same frame at 1× and 2×: a rasterizer's work grows with the
	// pixels, and the layout's does not, so the two tell them apart.
	for _, scale := range []float32{1, 2} {
		b.Run(fmt.Sprintf("scale%g/oneword", scale), func(b *testing.B) {
			benchMutating(b, 60, "oneword", scale)
		})
		b.Run(fmt.Sprintf("scale%g/still", scale), func(b *testing.B) {
			benchMutating(b, 60, "still", scale)
		})
	}
}
