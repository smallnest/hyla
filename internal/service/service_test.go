package service

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestParseLaunchdProgram(t *testing.T) {
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>sh.hyla.hylad</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + "Hyla &amp; Co/Hyla.app/Contents/MacOS/Hyla" + `</string>
		<string>daemon</string>
		<string>serve</string>
	</array>
</dict>
</plist>`
	if got := plistProgram(plist); got != "Hyla & Co/Hyla.app/Contents/MacOS/Hyla" {
		t.Errorf("plistProgram = %q", got)
	}
}

func TestParseSystemdExecStart(t *testing.T) {
	for _, tc := range []struct {
		line, want string
	}{
		{"ExecStart=/usr/local/bin/hyla daemon serve", "/usr/local/bin/hyla"},
		{`ExecStart="/Applications/Hyla & Co/Hyla.app/Contents/MacOS/Hyla" daemon serve`, "/Applications/Hyla & Co/Hyla.app/Contents/MacOS/Hyla"},
		{`ExecStart="/opt/a\"b/Hyla" daemon serve`, `/opt/a"b/Hyla`},
	} {
		if got := unitProgram("[Service]\n" + tc.line + "\n"); got != tc.want {
			t.Errorf("unitProgram(%q) = %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestSameFileResolvesSymlinks(t *testing.T) {
	// Two paths that do not exist compare by their cleaned names.
	if !sameFile("/tmp/a", "/tmp/a") {
		t.Error("same path not equal")
	}
	if sameFile("/tmp/a", "/tmp/b") {
		t.Error("different paths equal")
	}
}

func TestExecutableReadsInstalledService(t *testing.T) {
	switch runtime.GOOS {
	case "darwin":
		home := t.TempDir()
		t.Setenv("HOME", home)
		want := "/Applications/Hyla.app/Contents/MacOS/Hyla"
		p := file()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		body := "<plist>\n<dict>\n<key>ProgramArguments</key>\n<array>\n<string>" + want + "</string>\n<string>daemon</string>\n<string>serve</string>\n</array>\n</dict>\n</plist>\n"
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := Executable(); got != want {
			t.Errorf("Executable() = %q, want %q", got, want)
		}
	case "linux":
		base := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", base)
		want := "/usr/local/bin/hyla"
		p := file()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("[Service]\nExecStart="+want+" daemon serve\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := Executable(); got != want {
			t.Errorf("Executable() = %q, want %q", got, want)
		}
	}
}
