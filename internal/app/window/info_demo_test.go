package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/proto"
)

// TestInfoDemo lays out the side panel's Info view with processes and
// ports, for a look at it with HYLA_SHOTS.
func TestInfoDemo(t *testing.T) {
	a := testApp(t)
	p := a.session("s1").FocusPane()
	st := a.InfoViews().Of(p)
	st.Dir = "/Users/smallnest/ai/hyla"
	st.Procs = []proto.Process{
		{PID: 4211, Name: "zsh", Age: "2-03:11:40"},
		{PID: 88130, Name: "claude", Age: "01:12:05", Ports: []int{3000}},
		{PID: 88201, Name: "node", Age: "58:17", CPU: 3.2, Ports: []int{5173, 9229}},
	}
	st.ProcsAt, st.ListedAt = true, time.Now()
	st.Ports = 3
	a.showSide(sideInfo)
	tt := ui.NewTester(a.testView, 1100, 720)
	tt.Frame()
	shot(t, tt, "info-demo")
}
