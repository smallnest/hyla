package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hyla/internal/settings"
)

// doctorHome points hyla at a temporary home, so that neither the checks
// nor hylad reach the developer's own.
func doctorHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HYLA_HOME", filepath.Join(home, "hyla"))
	t.Setenv("HYLA_SOCKET", filepath.Join(home, "hyla", "hylad.sock"))
	t.Setenv("HYLA_CONFIG", filepath.Join(home, "config"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("HYLA_NO_KEYCHAIN", "1")
	settings.Reload()
	t.Cleanup(settings.Reload)
	return home
}

// A configuration hyla cannot read whole fails doctor, and doctor says
// which line and what fixes it.
func TestDoctorReportsProblems(t *testing.T) {
	home := doctorHome(t)
	if err := os.WriteFile(filepath.Join(home, "config"), []byte("font-szie = 13\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	status := -1
	out, err := stdout(t, func() error {
		status = Run([]string{"doctor"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if status != 1 {
		t.Errorf("exit %d, want 1:\n%s", status, out)
	}
	if !strings.Contains(out, `no setting "font-szie"`) {
		t.Errorf("doctor does not name the line:\n%s", out)
	}
	if !strings.Contains(out, "hyla config edit") {
		t.Errorf("doctor does not say how to fix it:\n%s", out)
	}
}

// A home with nothing in it is no problem: the defaults are a Hyla that
// has not run yet.
func TestDoctorCleanHome(t *testing.T) {
	doctorHome(t)
	out, err := stdout(t, func() error { return run([]string{"doctor"}) })
	if err != nil {
		t.Fatalf("doctor on a clean home: %v\n%s", err, out)
	}
	if !strings.Contains(out, "config") || !strings.Contains(out, "(not there yet: the defaults)") {
		t.Errorf("the configuration is not reported as the defaults:\n%s", out)
	}
	if !strings.Contains(out, "not running (a command or the app starts it)") {
		t.Errorf("hylad is not reported as not running:\n%s", out)
	}
}

// --json says the same in a shape a script reads, the checks in the order
// doctor says them.
func TestDoctorJSON(t *testing.T) {
	doctorHome(t)
	out, err := stdout(t, func() error {
		return doctorCmd([]string{"--json"})
	})
	if err != nil {
		t.Fatalf("doctor --json: %v", err)
	}
	var r doctorReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("doctor --json prints %q: %v", out, err)
	}
	var names []string
	for _, c := range r.Checks {
		names = append(names, c.Name)
	}
	var want []string
	for _, c := range checks {
		want = append(want, c.name)
	}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("checks %v, want %v", names, want)
	}
}
