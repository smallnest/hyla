package aiworkspace

import (
	"strings"
	"testing"
)

func TestRecommend(t *testing.T) {
	for task, want := range map[string]string{
		"给我三个方案": "universe", "帮我分工并行开发": "pane-swarm", "晚上帮我找问题": "dream", "换台机器继续": "wormhole",
		"Compare two designs": "universe", "/dream compare tests": "dream", "別のマシンで続ける": "wormhole", "": "", "fix it": "",
	} {
		if got := recommend(task); got != want {
			t.Errorf("%s: got %s, want %s", task, got, want)
		}
	}
	for _, w := range workflows {
		if got := recommend(w.example()); got != w.name {
			t.Errorf("%s example routes to %s", w.name, got)
		}
		task := "inspect $(echo sample) & report"
		if got := w.prompt(task); got != "/"+w.name+" "+task || w.prompt(got) != got {
			t.Errorf("unexpected prompt %q", got)
		}
		if strings.TrimSpace(w.prompt("")) != "/"+w.name+" "+w.example() {
			t.Error(w.name)
		}
	}
}
