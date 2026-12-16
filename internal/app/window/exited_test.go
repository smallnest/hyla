package window

import (
	"hyla/internal/app/terms"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"hyla/internal/proto"
	"hyla/locales"
)

// A pane whose shell exited says so over the last of its screen, and gives
// the way to start it again: a dead terminal takes no input.
func TestExitedPaneBar(t *testing.T) {
	a := testApp(t)
	s := a.session("s1")
	p := &s.Panes[0]
	p.Status, p.ExitCode = proto.Exited, 130
	o := a.Terms.TermOptions(p.ID, nil)
	o.Conn = &pipe{}
	trm, err := terminal.New(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { trm.Close() })
	a.Terms.Entries[p.ID] = &terms.Entry{Term: trm, Started: time.Now()}

	tt := ui.NewTester(a.testView, 1100, 700)
	for i := 0; i < 20 && tt.FramePending(); i++ {
		tt.Frame()
		tt.Advance(time.Second)
	}
	tt.Frame()
	shot(t, tt, "pane-exited")
	for _, want := range []string{locales.PaneExitedDetail(), locales.CommonRestart(), locales.PaneClose()} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("no %q on the exited pane", want)
		}
	}
	// Said once, over the screen: the header's chip said it again, and could
	// not fit the code.
	said := 0
	for _, text := range tt.Texts() {
		if text == locales.PaneExited("130") {
			said++
		}
	}
	if said != 1 {
		t.Errorf("the pane says its exit %d times, want once", said)
	}
}
