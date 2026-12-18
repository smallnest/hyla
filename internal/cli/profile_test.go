package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileRequiresRunningDaemon(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HYLA_HOME", home)
	t.Setenv("HYLA_SOCKET", filepath.Join(home, "no.sock"))
	t.Setenv("HYLA_CONFIG", filepath.Join(home, "config"))
	if code := Run([]string{"profile", "list"}); code != 4 {
		t.Fatalf("exit code = %d, want 4 (unreachable)", code)
	}
	if code := Run([]string{"profile", "load", "missing", "--yes"}); code != 4 {
		t.Fatalf("load exit code = %d, want 4", code)
	}
}

func TestProfileUsageAndHelp(t *testing.T) {
	err := profileCmd(nil)
	if err == nil || !strings.Contains(err.Error(), "hyla profile") {
		t.Fatalf("nil args error = %v", err)
	}
	if err := profileCmd([]string{"load"}); err == nil {
		t.Fatal("load without a target succeeded")
	}
	if !containsString(Commands, "profile") {
		t.Fatal("profile is not a CLI command")
	}
}

func containsString(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func TestProfilePathIsAbsolute(t *testing.T) {
	got, err := profilePath("relative.json")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(got) || filepath.Base(got) != "relative.json" {
		t.Fatalf("profilePath = %q, want absolute path ending relative.json", got)
	}
	if got, err := profilePath(""); err != nil || got != "" {
		t.Fatalf("profilePath empty = %q, %v", got, err)
	}
}
