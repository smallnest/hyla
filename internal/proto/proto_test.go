package proto

import (
	"path/filepath"
	"testing"
)

// A console's default title, its program's path, names nothing: the pane
// goes by its program.
func TestConsoleTitle(t *testing.T) {
	for title, want := range map[string]bool{
		`管理员: C:\Program Files\WindowsApps\Microsoft.PowerShell_7.6.7.0_x64__8wekyb3d8bbwe\pwsh.exe`: true,
		`Administrator: C:\Windows\system32\cmd.exe - ping  -n 6 127.0.0.1`:                          true,
		`C:\Program Files\PowerShell\7\pwsh.exe`:                                                     true,
		`C:\src\hyla`:                                                                                true,
		`Fix the build`:                                                                              false,
		`Deploying: C:\deploy.ps1 running`:                                                           false,
	} {
		if got := looksLikePath(title); got != want {
			t.Errorf("looksLikePath(%q) = %v", title, got)
		}
	}
	p := Pane{Process: "node", Title: `管理员: C:\Program Files\PowerShell\7\pwsh.exe`}
	if got := p.PaneName(); got != "node" {
		t.Errorf("pane named %q", got)
	}
}

func TestWithin(t *testing.T) {
	sep := string(filepath.Separator)
	home := sep + "home" + sep + "me"
	for path, want := range map[string]bool{home: true, home + sep + "src": true, home + "2": false, sep + "home": false} {
		if got := Within(path, home); got != want {
			t.Errorf("Within(%q, %q) = %v", path, home, got)
		}
	}
}

// A Windows host's directory names its pane by its last element on any
// system the app runs on.
func TestDirName(t *testing.T) {
	for dir, want := range map[string]string{
		`C:\Users\egoist\dev\mygo`: "mygo",
		`C:\src\hyla\`:             "hyla",
		`C:\`:                      `C:\`,
		"/home/me/src":             "src",
		"/":                        "/",
	} {
		if got := DirName(dir); got != want {
			t.Errorf("DirName(%q) = %q", dir, got)
		}
	}
	p := Pane{Dir: `C:\Users\egoist\dev\mygo`}
	if got := p.PaneName(); got != "mygo" {
		t.Errorf("pane named %q", got)
	}
}

// A turn starts as an agent goes to working from rest, and ends as it
// stops working: a turn that waits for the user, and goes on as they
// answer, is one turn.
func TestTurnEdges(t *testing.T) {
	for _, tc := range []struct {
		prev, next     Status
		started, ended bool
	}{
		{Idle, Working, true, false},
		{Failed, Working, true, false},
		{Working, Idle, false, true},
		{Working, Failed, false, true},
		// Waiting is the same turn, held for the user.
		{Working, Waiting, false, false},
		{Waiting, Working, false, false},
		{Idle, Waiting, false, false},
		{Idle, Idle, false, false},
		{Exited, Working, false, false},
	} {
		started, ended := TurnEdges(tc.prev, tc.next)
		if started != tc.started || ended != tc.ended {
			t.Errorf("%s → %s: started %v ended %v, want %v %v", tc.prev, tc.next, started, ended, tc.started, tc.ended)
		}
	}
}

func TestSetDevFuncAndName(t *testing.T) {
	t.Cleanup(func() { SetDevFunc(nil) })

	SetDevFunc(func() bool { return true })
	if !IsDev() || Name() != "hyla-dev" {
		t.Fatalf("dev mode: IsDev=%v Name=%q, want true / hyla-dev", IsDev(), Name())
	}

	SetDevFunc(func() bool { return false })
	if IsDev() || Name() != "hyla" {
		t.Fatalf("prod mode: IsDev=%v Name=%q, want false / hyla", IsDev(), Name())
	}

	SetDevFunc(nil)
	t.Setenv("MYGO_ENV", "production")
	if IsDev() || Name() != "hyla" {
		t.Fatalf("MYGO_ENV=production fallback: IsDev=%v Name=%q, want false / hyla", IsDev(), Name())
	}
}
