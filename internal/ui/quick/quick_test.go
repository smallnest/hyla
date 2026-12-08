package quick

import (
	"testing"

	"github.com/egoist/mygo"
)

// The panel is centered on the work area, never leaves it, and never goes
// below its least.
func TestQuickPlace(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 25, Width: 1440, Height: 875}
	for _, c := range []struct {
		name string
		w, h int
		want mygo.Rectangle
	}{
		{"a share of the work area", 900, 600,
			mygo.Rectangle{X: 270, Y: 162, Width: 900, Height: 600}},
		{"a size of the user's", 1200, 800,
			mygo.Rectangle{X: 120, Y: 62, Width: 1200, Height: 800}},
		{"smaller than its least", 100, 100,
			mygo.Rectangle{X: 480, Y: 302, Width: quickMinW, Height: quickMinH}},
		{"bigger than the work area", 2000, 1000,
			mygo.Rectangle{X: 0, Y: 25, Width: wa.Width, Height: wa.Height}},
	} {
		if got := quickPlace(wa, c.w, c.h); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}
