package window

import (
	"testing"

	"hyla/internal/actions"
	"hyla/locales"
)

// The prompt box's action turns the setting on, then puts the box of the
// pane the user is in away, or brings it back.
func TestPromptToggleAction(t *testing.T) {
	act, ok := actions.Find("prompt.toggle")
	if !ok || actions.Keys(act, nil) == "" {
		t.Fatal("no prompt.toggle action, or no shortcut for it")
	}
	a := testApp(t)
	if a.settingsIn.PromptBox {
		t.Fatal("the prompt box starts on")
	}
	a.run("prompt.toggle", nil)
	if !a.settingsIn.PromptBox || !a.Applied.PromptBox {
		t.Fatal("the action did not turn the prompt box on")
	}
	if b := a.PromptBoxes.Box("a"); b.Dismissed || !b.WantFocus {
		t.Fatalf("box = %+v, want it shown and taking the keyboard", b)
	}
	a.run("prompt.toggle", nil)
	if b := a.PromptBoxes.Box("a"); !b.Dismissed {
		t.Fatal("the second run did not put the box away")
	}
	a.run("prompt.toggle", nil)
	if b := a.PromptBoxes.Box("a"); b.Dismissed {
		t.Fatal("the third run did not bring the box back")
	}
}

// The setting is the master switch: the box belongs under a pane only
// while it asks for one.
func TestPromptBoxSettingGatesTheShow(t *testing.T) {
	a := testApp(t)
	s := &a.St.Sessions[0]
	p := s.PaneByID("a")
	if a.PromptBoxes.Show(p, a.settingsIn, true) {
		t.Fatal("Show = true with the setting off")
	}
	a.settingsIn.PromptBox = true
	if !a.PromptBoxes.Show(p, a.settingsIn, true) {
		t.Fatal("Show = false with the setting on and the shell at a prompt")
	}
	// A pane running a program has no prompt to write at.
	p.Process = "vim"
	if a.PromptBoxes.Show(p, a.settingsIn, true) {
		t.Fatal("Show = true while a program runs")
	}
}

// The action is in the command palette, found by what it does.
func TestPromptToggleInPalette(t *testing.T) {
	a := testApp(t)
	tt := newUITester(t, a.testView, 1100, 640)
	a.OpenPalette()
	tt.Frame()
	tt.Type("prompt box")
	tt.Frame()
	if !tt.HasText(locales.ActionPromptBox()) {
		t.Errorf("prompt box finds no %q; texts %q", locales.ActionPromptBox(), tt.Texts())
	}
}

// A pane that goes takes its box with it.
func TestPromptBoxesDropWithTheirPanes(t *testing.T) {
	a := testApp(t)
	a.PromptBoxes.Box("a").Draft = "ls"
	a.PromptBoxes.Box("ghost").Draft = "ls"
	a.dropPromptBoxes()
	if _, ok := a.PromptBoxes.Boxes["ghost"]; ok {
		t.Fatal("the box of a pane that is gone is still there")
	}
	if _, ok := a.PromptBoxes.Boxes["a"]; !ok {
		t.Fatal("the box of a live pane was dropped")
	}
}

// The pane's directory the box lists is the one its program runs in,
// beside the directory the draft names.
func TestPromptListJoinsThePanesDirectory(t *testing.T) {
	a := testApp(t)
	p := a.St.Sessions[0].PaneByID("a")
	p.Dir = "/work"
	if got := a.promptDir("a"); got != "/work" {
		t.Fatalf("promptDir = %q, want /work", got)
	}
	if a.promptPane("a") == nil {
		t.Fatal("promptPane(a) = nil, want the pane")
	}
	if a.promptPane("x") != nil {
		t.Fatal("promptPane(x) = a pane, want nil")
	}
}
