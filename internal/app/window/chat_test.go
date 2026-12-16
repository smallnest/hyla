package window

import (
	"encoding/json"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"hyla/internal/app/host"
	"hyla/internal/app/terms"
	"hyla/internal/client"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeHylad is a hylad that answers a chat window's methods, on a socket
// of its own, where none runs.
type fakeHylad struct {
	mu    sync.Mutex
	chat  proto.Chat
	sends []proto.ChatSendParams
	chats proto.FeishuChats
	sent  []proto.FeishuSend
	seen  int
	a     *App  // whose sessions the state answers
	prog  *pipe // the pane's program
}

// pipe is a program's side of a pane's terminal: what it gets, as typed.
type pipe struct {
	mu  sync.Mutex
	got strings.Builder
}

func (p *pipe) Read(b []byte) (int, error) { select {} }

func (p *pipe) Write(b []byte) (int, error) {
	p.mu.Lock()
	p.got.Write(b)
	p.mu.Unlock()
	return len(b), nil
}

func (p *pipe) Close() error { return nil }

// typed is what the program got.
func (p *pipe) typed() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.got.String()
}

func (f *fakeHylad) answer(req proto.Request) proto.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res any
	switch req.Method {
	case "chat.get":
		res = f.chat
	case "send":
		var p proto.SendParams
		b, _ := json.Marshal(req.Params)
		json.Unmarshal(b, &p)
		if f.prog != nil {
			f.prog.Write([]byte(p.Data))
		}
		res = true
	case "chat.send":
		var p proto.ChatSendParams
		b, _ := json.Marshal(req.Params)
		json.Unmarshal(b, &p)
		f.sends = append(f.sends, p)
		if f.prog != nil {
			f.prog.Write([]byte(p.Text + "\r"))
		}
		res = true
	case "feishu.chats":
		res = f.chats
	case "feishu.send":
		var p proto.FeishuSend
		b, _ := json.Marshal(req.Params)
		json.Unmarshal(b, &p)
		f.sent = append(f.sent, p)
		res = proto.FeishuSent{Message: "om_sent"}
	case "state":
		st := proto.State{}
		if f.a != nil {
			for _, s := range f.a.St.Sessions {
				st.Sessions = append(st.Sessions, *f.a.session(s.ID))
			}
			st.Projects = f.a.St.Projects
		}
		// A state event's, as the app merges it.
		a := f.a
		if a != nil {
			go a.main(func() { a.TakeStateOf(a.Local(), st) })
		}
		return proto.Message{ID: req.ID}
	case "host.info", "view":
		return proto.Message{ID: req.ID}
	default:
		return proto.Message{ID: req.ID}
	}
	return proto.Message{ID: req.ID, Result: res}
}

// serve answers the calls of connections to it.
func (f *fakeHylad) serve(t *testing.T, ln net.Listener) {
	t.Cleanup(func() { ln.Close() })
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go f.conn(t, c)
	}
}

func (f *fakeHylad) conn(t *testing.T, c net.Conn) {
	{
		defer c.Close()
		dec := json.NewDecoder(c)
		// The connection's greeting, as hylad answers it.
		var hello proto.Hello
		if err := dec.Decode(&hello); err != nil {
			return
		}
		if err := json.NewEncoder(c).Encode(proto.Welcome{Version: proto.Version}); err != nil {
			return
		}
		for {
			var req proto.Request
			if err := dec.Decode(&req); err != nil {
				if err != io.EOF {
					return
				}
				return
			}
			if err := json.NewEncoder(c).Encode(f.answer(req)); err != nil {
				return
			}
		}
	}
}

// chatApp is the app with a Feishu app, and a fake hylad of this machine
// that answers the chat window's methods.
func chatApp(t *testing.T) (*App, *fakeHylad) {
	t.Helper()
	a := testApp(t)
	// The pane runs commands instead of a terminal, as a Feishu chat's does:
	// its conversation is the chat the view shows.
	a.session("s1").Panes[0].Background = true
	home := t.TempDir()
	path := filepath.Join(home, "config")
	if err := os.WriteFile(path, []byte("feishu-app = cli_test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HYLA_CONFIG", path)
	set := settings.Load()
	a.settingsIn.Feishu = set.Feishu
	f := &fakeHylad{a: a}
	f.chat = proto.Chat{Session: "s1", Pane: "a", Agent: "claude", Model: "claude-opus-5", Read: 1_761_285_600_000, Input: true, Lines: []proto.ChatLine{
		{Kind: proto.ChatUser, Text: "Fix the build"},
		{Kind: proto.ChatThink, Text: "The build broke."},
		{Kind: proto.ChatTool, Title: "Bash", Detail: `{"command":"go build","description":"Build it"}`},
		{Kind: proto.ChatAgent, Text: "I will look."},
		{Kind: proto.ChatAgent, Text: "Here: **fixed** the `main.go` syntax:\n\n```go\nfunc main() {}\n```\n\n- one\n- two"},
		{Kind: proto.ChatAgent, Text: "The build passes."},
	}}
	f.chats = proto.FeishuChats{Host: "mac", Chats: []proto.FeishuChat{{ID: "oc_1", Name: "Hyla bot", Type: "p2p", Session: "s1"}, {ID: "oc_2", Name: "Team", Type: "group"}}}
	ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "hylad.sock"))
	if err != nil {
		t.Fatal(err)
	}
	go f.serve(t, ln)
	cl, err := client.ConnectVia(dialer(ln.Addr().String()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cl.Close() })
	h := a.Local()
	h.Client = cl
	h.Conn = host.StateReady
	// The pane's terminal, whose program is a pipe here, takes the chat's
	// prompts, as the user would type them.
	f.prog = &pipe{}
	o := a.Terms.TermOptions("a", nil)
	o.Conn = f.prog
	trm, err := terminal.New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { trm.Close() })
	a.Terms.Entries["a"] = &terms.Entry{Term: trm, Started: time.Now()}
	return a, f
}

// dialer is a host's connection to a fake hylad.
type dialer string

func (d dialer) Dial() (net.Conn, error) { return net.Dial("unix", string(d)) }

// chatSettle shows the view until the reads answer.
func chatSettle(tt *ui.Tester, done func() bool) {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if done() {
			return
		}
		runtime.Gosched()
	}
}

// The Chat view shows the session's conversation in the focused pane's
// terminal's place, and a prompt written in it goes to the session's chat.
func TestChatView(t *testing.T) {
	a, f := chatApp(t)
	a.session("s1").Zoomed = "a"
	tt := newUITester(t, a.testView, 1600, 800)
	tt.Frame()
	chatSettle(tt, func() bool { return tt.HasText("Fix the build") })
	// The agent's Markdown reads as it is written: no ** or ` about.
	for _, want := range []string{"Fix the build", "Bash", `{"command":"go build","description":"Build it"}`,
		"The build passes.", "Here: fixed the main.go syntax:", "func main() {}", "one", "Claude Opus 5"} {
		if !tt.HasText(want) {
			t.Errorf("the conversation lacks %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("**fixed**") {
		t.Errorf("the Markdown shows unread: %v", tt.Texts())
	}
	// The composer's prompt goes to the pane's program, as one typed in
	// the terminal would.
	a.SendPane("s1", "a", "Fix the build")
	chatSettle(tt, func() bool { return strings.Contains(f.typed(), "Fix the build\r") })
	if got := f.typed(); !strings.Contains(got, "Fix the build\r") {
		t.Errorf("the pane's program got %q", got)
	}
}

// typed is what the pane's program got.
func (f *fakeHylad) typed() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.prog.typed()
}

// The Chat view lets the window be narrow: the conversation shrinks with
// it, as a chat app's does.
func TestChatNarrow(t *testing.T) {
	a, _ := chatApp(t)
	a.session("s1").Zoomed = "a"
	tt := newUITester(t, a.testView, 1600, 800)
	tt.Frame()
	chatSettle(tt, func() bool { return tt.HasText("Fix the build") })
	shot(t, tt, "chat-wide")
	tt.SetSize(900, 600)
	chatSettle(tt, func() bool { return tt.HasText("The build passes.") })
	shot(t, tt, "chat-narrow")
	if !tt.HasText("The build passes.") {
		t.Errorf("the narrow view lacks the answer: %v", tt.Texts())
	}
	// A tool's line opens its details.
	if err := tt.Click("Bash"); err != nil {
		t.Fatal(err)
	}
	chatSettle(tt, func() bool { return tt.HasText(`{"command":"go build","description":"Build it"}`) })
	if !tt.HasText(`{"command":"go build","description":"Build it"}`) {
		t.Errorf("the tool's details stay folded: %v", tt.Texts())
	}
}
