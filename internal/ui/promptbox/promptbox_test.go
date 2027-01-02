package promptbox

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"hyla/internal/app/prompt"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/theme"
)

// fakeApp is the app the box draws in, with what it asks of it recorded.
type fakeApp struct {
	st    *prompt.State
	set   settings.Settings
	keys  []string
	held  map[string]bool
	takes bool
}

func (a *fakeApp) PromptBox() (*prompt.State, prompt.Host) { return a.st, a }
func (a *fakeApp) Settings() *settings.Settings            { return &a.set }
func (a *fakeApp) Main(fn func())                          { fn() }
func (a *fakeApp) Toast(string)                            {}
func (a *fakeApp) List(string, string, int)                {}
func (a *fakeApp) Screen(string) string                    { return "" }
func (a *fakeApp) Dir(string) string                       { return "" }
func (a *fakeApp) Ask(string, string, int)                 {}
func (a *fakeApp) Keys(pane string, b []byte) bool {
	a.keys = append(a.keys, string(b))
	return a.takes
}
func (a *fakeApp) Hold(pane string, on bool) {
	if a.held == nil {
		a.held = map[string]bool{}
	}
	a.held[pane] = on
}

func newApp() *fakeApp {
	a := &fakeApp{st: &prompt.State{}, takes: true}
	a.set = settings.Default()
	a.set.PromptBox = true
	return a
}

func newBox(t *testing.T, a *fakeApp, p *proto.Pane, focused bool) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		pal := theme.For(c)
		ui.Column(c).Fill().Children(func() {
			Box(a, c, pal, &proto.Session{ID: "s"}, p, focused)
		})
	}, 720, 320)
	tt.Frame()
	return tt
}

func TestBoxTypesAndTakesTheKeys(t *testing.T) {
	a := newApp()
	tt := newBox(t, a, &proto.Pane{ID: "p"}, true)
	if !a.held["p"] {
		t.Fatal("the box shows but does not hold the keys")
	}
	tt.Type("ls -la")
	tt.Frame()
	if got := a.st.Box("p").Draft; got != "ls -la" {
		t.Fatalf("draft = %q, want %q", got, "ls -la")
	}
}

func TestShiftReturnBreaksTheLine(t *testing.T) {
	a := newApp()
	tt := newBox(t, a, &proto.Pane{ID: "p"}, true)
	tt.Type("echo one")
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	tt.Type("echo two")
	tt.Frame()
	if got, want := a.st.Box("p").Draft, "echo one\necho two"; got != want {
		t.Fatalf("draft = %q, want %q", got, want)
	}
	if len(a.keys) != 0 {
		t.Fatalf("keys = %q, want none: Shift+Return breaks the line", a.keys)
	}
}

func TestReturnSends(t *testing.T) {
	a := newApp()
	tt := newBox(t, a, &proto.Pane{ID: "p"}, true)
	tt.Type("ls -la")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(a.keys) != 1 || a.keys[0] != "ls -la\r" {
		t.Fatalf("keys = %q, want one line and a return", a.keys)
	}
	if got := a.st.Box("p").Draft; got != "" {
		t.Fatalf("draft = %q, want cleared", got)
	}
}

func TestCtrlCClearsTheBox(t *testing.T) {
	a := newApp()
	tt := newBox(t, a, &proto.Pane{ID: "p"}, true)
	tt.Type("rm -rf /")
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyC)
	tt.Frame()
	if got := a.st.Box("p").Draft; got != "" {
		t.Fatalf("draft = %q, want cleared", got)
	}
	if len(a.keys) != 0 {
		t.Fatalf("keys = %q, want none", a.keys)
	}
}

func TestCtrlRGivesTheKeyBackToTheShell(t *testing.T) {
	a := newApp()
	tt := newBox(t, a, &proto.Pane{ID: "p"}, true)
	tt.Type("ls")
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyR)
	tt.Frame()
	if len(a.keys) != 1 || a.keys[0] != "\x12" {
		t.Fatalf("keys = %q, want Control+R of the shell", a.keys)
	}
}

func TestTabTakesTheSuggestion(t *testing.T) {
	a := newApp()
	tt := newBox(t, a, &proto.Pane{ID: "p"}, true)
	tt.Type("git")
	tt.Frame()
	b := a.st.Box("p")
	b.Suggest, b.SuggestFor = " status", b.Draft
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if got := a.st.Box("p").Draft; got != "git status" {
		t.Fatalf("draft = %q, want %q", got, "git status")
	}
}

func TestEscapeDismissesTheBox(t *testing.T) {
	a := newApp()
	tt := newBox(t, a, &proto.Pane{ID: "p"}, true)
	tt.Type("ls")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.st.Show(&proto.Pane{ID: "p"}, a.set, true) {
		t.Fatal("the box still shows after Escape")
	}
}

func TestBoxWaitsForAPrompt(t *testing.T) {
	a := newApp()
	p := &proto.Pane{ID: "p", Process: "vim"}
	newBox(t, a, p, true)
	if a.held["p"] {
		t.Fatal("a pane running a program still holds the keys")
	}
}

func TestBoxStaysAwayWhenTheSettingIsOff(t *testing.T) {
	a := newApp()
	a.set.PromptBox = false
	tt := newBox(t, a, &proto.Pane{ID: "p"}, true)
	tt.Type("ls")
	tt.Frame()
	if got := a.st.Box("p").Draft; got != "" {
		t.Fatalf("draft = %q, want the box to take nothing", got)
	}
}
