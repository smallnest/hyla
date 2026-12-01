package chat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/host"
	"hyla/internal/proto"
	"hyla/internal/ui/theme"
)

// benchApp is the view's app with nothing behind it: a conversation the
// test gives, which the view asks no host for.
type benchApp struct {
	st   State
	sess proto.Session
	feed *Feed
}

func (a *benchApp) Chat() *State             { return &a.st }
func (a *benchApp) Feed(string) *Feed        { return a.feed }
func (a *benchApp) HostOf(string) *host.Host { return &host.Host{} }
func (a *benchApp) Main(fn func())           { fn() }
func (a *benchApp) StopPane(string)          {}
func (a *benchApp) SendPane(_, _, _ string)  {}

// benchConversation is a long conversation's end, as a session's: for each
// turn the prompt, the agent's reasoning, the tools it ran one after the
// other, and the answer it wrote, with the Markdown a real one carries.
func benchConversation(turns int) ([]proto.ChatLine, string) {
	var lines []proto.ChatLine
	answer := strings.Repeat("The reply reads as a paragraph with **bold**, `code`, and a list:\n\n"+
		"- the first point, which runs on a while so the line wraps\n"+
		"- the second point\n\n", 3) + "```go\nfunc main() { fmt.Println(\"hi\") }\n```\n"
	for i := 0; i < turns; i++ {
		lines = append(lines,
			proto.ChatLine{Kind: proto.ChatUser, Text: fmt.Sprintf("Turn %d: why does the daemon keep a socket, and what happens when it goes?", i)},
			proto.ChatLine{Kind: proto.ChatThink, Text: "Look at the lock first, then the socket, then what a client dials."},
			proto.ChatLine{Kind: proto.ChatTool, Title: "shell", Detail: `{"command":"ls -l ~/Library/Application Support/hyla"}`, Start: 1, End: 2},
			proto.ChatLine{Kind: proto.ChatTool, Title: "read", Detail: `{"filePath":"internal/daemon/daemon.go"}`, Start: 2, End: 3},
			proto.ChatLine{Kind: proto.ChatTool, Title: "grep", Detail: `{"pattern":"answered\\("}`, Start: 3, End: 4},
			proto.ChatLine{Kind: proto.ChatAgent, Text: answer},
		)
	}
	return lines, answer
}

// benchChat frames x×y of the chat view, as the window draws it, with the
// conversation grown as an agent writes: every frame renders a line whose
// text was longer by a word, as a streaming answer is.
func benchChat(b *testing.B, turns int, streaming bool) {
	lines, answer := benchConversation(turns)
	app := &benchApp{sess: proto.Session{ID: "s1"}, feed: &Feed{Got: true}}
	app.feed.Chat = proto.Chat{Lines: lines, Input: true, Turn: true, Model: "claude-opus-5", Read: 4}
	app.feed.Busy = true // the view reads no host: its lines are the ones given
	pal := theme.PaletteFor(true, "")
	tt := ui.NewTester(func(c *ui.Context) {
		Body(app, c, pal, &app.sess, "p1")
	}, 1200, 800)
	tt.Frame() // the first frame lays the conversation out

	words := strings.Fields(answer)
	last := &app.feed.Chat.Lines[len(app.feed.Chat.Lines)-1]
	b.ResetTimer()
	i := 0
	for b.Loop() {
		if streaming {
			i++
			last.Text = strings.Join(words[:1+i%len(words)], " ")
		}
		tt.Frame()
	}
}

// BenchmarkChatFrame is a frame of a 60-turn conversation, 380 lines, as
// the chat view draws it: the list's rows in view, their Markdown, the
// turn rail and the composer.
func BenchmarkChatFrame(b *testing.B) {
	benchChat(b, 60, true)
}

// BenchmarkChatFrameLong is a frame of a 150-turn conversation, 950 lines,
// as a session that ran a day has: what the view costs per frame as the
// conversation grows, which a frame must not follow.
func BenchmarkChatFrameLong(b *testing.B) {
	benchChat(b, 150, true)
}

// BenchmarkChatFrameStill is a frame of that conversation with nothing
// new to show: what the view costs when the pointer, the content and the
// selection are as they were.
func BenchmarkChatFrameStill(b *testing.B) {
	benchChat(b, 60, false)
}
