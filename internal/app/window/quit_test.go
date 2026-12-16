package window

import (
	"hyla/internal/app/host"
	"testing"

	"github.com/egoist/mygo/ui"

	"hyla/locales"
)

// quit-ends-sessions, off by default, makes every quit end this machine's
// sessions, asking first while a program runs.
func TestQuitEndsSessions(t *testing.T) {
	a := testApp(t)
	if a.settingsIn.QuitEndsSessions {
		t.Fatal("quit-ends-sessions is on by default")
	}

	// A shell alone: the quit is let through, to end the sessions as it
	// goes, not to close the window and leave them.
	a.Local().Conn, a.Local().Loaded = host.StateReady, true
	a.settingsIn.QuitEndsSessions = true
	if !a.quitRequested() {
		t.Fatal("a quit of idle sessions was taken back")
	}

	// A program runs: the quit asks, and the question takes a click.
	a = testApp(t)
	a.Local().Conn, a.Local().Loaded = host.StateReady, true
	a.settingsIn.QuitEndsSessions, a.St.Sessions[0].Process = true, "claude" // the sessions came
	if a.quitRequested() {
		t.Fatal("a quit that ends a running program went ahead unasked")
	}
	if a.Confirm == nil || !a.Confirm.Ends {
		t.Fatalf("no question that ends programs before the quit: %+v", a.Confirm)
	}
	tt := newUITester(t, a.testView, 1100, 640)
	tt.Frame()
	// Return may be a program's to read: only a click answers it.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.Confirm == nil || !a.Confirm.Open {
		t.Fatalf("Return answered a question that ends programs: %+v", a.Confirm)
	}
	tt.Click("End Sessions and Quit")
	tt.Frame()
	if a.Confirm != nil {
		t.Fatalf("a click left the question: %+v", a.Confirm)
	}

	// The quit the answer makes goes ahead, without asking again, and
	// closes the window.
	if !a.quitRequested() {
		t.Fatal("the quit the answer made was taken back")
	}
	if a.quitting {
		t.Fatal("the quit the answer made was taken back after all")
	}
}

// The question that ends programs goes at a click on Cancel, or Escape:
// it stays until an answer.
func TestQuitAllQuestionCancel(t *testing.T) {
	for _, answer := range []string{"click", "esc"} {
		a := testApp(t)
		a.Local().Conn, a.Local().Loaded = host.StateReady, true
		a.settingsIn.QuitEndsSessions, a.St.Sessions[0].Process = true, "claude"
		if a.quitRequested() || a.Confirm == nil {
			t.Fatalf("%s: the quit did not ask: %+v", answer, a.Confirm)
		}
		tt := newUITester(t, a.testView, 1100, 640)
		tt.Frame()
		if answer == "click" {
			if err := tt.Click(locales.CommonCancel()); err != nil {
				t.Fatal(err)
			}
		} else {
			tt.Key(0, ui.KeyEscape)
		}
		tt.Frame()
		if a.Confirm != nil {
			t.Fatalf("%s: the question stayed open: %+v", answer, a.Confirm)
		}
	}
}

// A quit before the sessions came, whose programs it cannot know, is taken
// back while the app shows them, as it ends them; the quit the window makes
// then goes ahead. A keyboard shortcut reaches the app before it closes
// its windows.
func TestQuitEndsSessionsNotLoaded(t *testing.T) {
	a := testApp(t)
	a.settingsIn.QuitEndsSessions = true
	if a.quitRequested() {
		t.Fatal("a quit of sessions the app has not seen went ahead")
	}
	if a.Confirm != nil || !a.quitting {
		t.Fatalf("a quit with nothing seen asked a question: %+v, quitting %v", a.Confirm, a.quitting)
	}
	if !a.quitRequested() {
		t.Fatal("the quit the window makes after was taken back")
	}
}

// A quit the app lets through closes the quick terminal's window with it,
// rather than leaving it to hide itself; a quit that asks first lets
// nothing go until it is answered.
func TestQuitLeavesTheQuickTerminal(t *testing.T) {
	a := testApp(t)
	a.Local().Conn, a.Local().Loaded = host.StateReady, true
	if !a.quitRequested() {
		t.Fatal("a quit was taken back")
	}
	if !a.quittingApp {
		t.Fatal("a quit would leave the quick terminal's window to hide it")
	}

	a = testApp(t)
	a.Local().Conn, a.Local().Loaded = host.StateReady, true
	a.settingsIn.QuitEndsSessions, a.St.Sessions[0].Process = true, "claude"
	if a.quitRequested() {
		t.Fatal("a quit that ends a program went ahead unasked")
	}
	if a.quittingApp {
		t.Fatal("a quit still asking would close the quick terminal")
	}
}
