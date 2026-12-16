package cli

import (
	"hyla/internal/appdir"
	"hyla/internal/paths"

	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"hyla/internal/build"
	"hyla/internal/buildinfo"
	"hyla/internal/client"
	"hyla/internal/plugins/manifest"
	"hyla/internal/proto"
	"hyla/internal/service"
	"hyla/internal/settings"
)

// checkStatus is a check's verdict.
type checkStatus string

const (
	checkOK   checkStatus = "ok"
	checkWarn checkStatus = "warn"
	checkFail checkStatus = "fail"
)

// check is one thing doctor looks at: how it stands, one line on it, and
// what fixes it, when something does.
type check struct {
	Name   string      `json:"name"`
	Status checkStatus `json:"status"`
	Detail string      `json:"detail"`
	Fix    string      `json:"fix,omitempty"`
}

// checks are what `hyla doctor` looks at, in the order it says them.
var checks = []struct {
	name string
	run  func() check
}{
	{"version", checkVersion},
	{"config", checkConfig},
	{"hylad", checkHylad},
	{"service", checkService},
	{"plugins", checkPlugins},
	{"agents", checkAgents},
	{"path", checkPath},
}

// doctorReport is what `hyla doctor --json` prints; `report` is a command.
type doctorReport struct {
	Checks   []check `json:"checks"`
	Failed   int     `json:"failed"`
	Warnings int     `json:"warnings"`
}

// diagnose runs the checks, in order, naming each.
func diagnose() doctorReport {
	var r doctorReport
	for _, c := range checks {
		got := c.run()
		got.Name = c.name
		switch got.Status {
		case checkFail:
			r.Failed++
		case checkWarn:
			r.Warnings++
		}
		r.Checks = append(r.Checks, got)
	}
	return r
}

// doctorCmd is `hyla doctor`: the checks, a line each, then the counts; the
// exit status is 1 when one failed.
func doctorCmd(args []string) error {
	f, err := parse(args, nil, map[string]string{"json": "json"})
	if err != nil {
		return err
	}
	if len(f.pos) > 0 {
		return usageErr("hyla doctor [--json]")
	}
	r := diagnose()
	if f.set["json"] {
		if err := printJSON(r); err != nil {
			return err
		}
	} else {
		printReport(r)
	}
	if r.Failed > 0 {
		if r.Failed == 1 {
			return errors.New("1 check failed")
		}
		return fmt.Errorf("%d checks failed", r.Failed)
	}
	return nil
}

// printReport prints one line a check: the name, its status and the first
// line of its detail, the rest of the detail and the fix under that.
func printReport(r doctorReport) {
	width := 0
	for _, c := range r.Checks {
		width = max(width, len(c.Name))
	}
	width += 2
	for _, c := range r.Checks {
		first, rest, _ := strings.Cut(c.Detail, "\n")
		fmt.Printf("%-*s%-6s%s\n", width, c.Name, c.Status, first)
		indent := strings.Repeat(" ", width+6)
		if rest != "" {
			for _, l := range strings.Split(rest, "\n") {
				fmt.Println(indent + l)
			}
		}
		if c.Fix != "" {
			fmt.Println(indent + "fix: " + c.Fix)
		}
	}
	fmt.Printf("%d checks: %d failed, %d warnings\n", len(r.Checks), r.Failed, r.Warnings)
}

func checkVersion() check {
	v := build.Version()
	if v == "" {
		v = "dev"
	}
	var lines []string
	line := fmt.Sprintf("hyla %s (protocol %d)", v, proto.Version)
	if build.Server {
		line += ", server build"
	}
	lines = append(lines, line)
	if dir := os.Getenv("HYLA_HOME"); dir != "" {
		lines = append(lines, "HYLA_HOME "+dir)
	}
	if cfg := os.Getenv("HYLA_CONFIG"); cfg != "" {
		lines = append(lines, "HYLA_CONFIG "+cfg)
	}
	return check{Status: checkOK, Detail: strings.Join(lines, "\n")}
}

func checkConfig() check {
	path := settings.Path()
	if _, err := os.Stat(path); err != nil {
		return check{Status: checkOK, Detail: path + " (not there yet: the defaults)"}
	}
	settings.Load()
	problems := settings.Problems()
	if len(problems) == 0 {
		return check{Status: checkOK, Detail: path}
	}
	lines := []string{fmt.Sprintf("%d problem(s) in %s", len(problems), path)}
	lines = append(lines, problems...)
	return check{Status: checkFail, Detail: strings.Join(lines, "\n"), Fix: "hyla config edit"}
}

func checkHylad() check {
	c, err := client.Connect(true)
	if err == nil {
		defer c.Close()
		lines := []string{
			fmt.Sprintf("Hyla %s, pid %d, up %s", orDash(c.Welcome.App), c.Welcome.PID,
				time.Since(time.UnixMilli(c.Welcome.Started)).Round(time.Second)),
			"socket " + appdir.SocketPath(),
		}
		out := check{Status: checkOK}
		if buildinfo.Stale(c.Welcome.App, c.Welcome.Build) {
			out.Status = checkWarn
			out.Fix = "hyla daemon restart (it restarts the sessions)"
			lines = append(lines, "hylad runs code this Hyla's update replaced")
		}
		out.Detail = strings.Join(lines, "\n")
		return out
	}
	if errors.Is(err, client.ErrVersion) {
		return check{
			Status: checkFail,
			Detail: fmt.Sprintf("an hylad of another protocol answers at %s", appdir.SocketPath()),
			Fix:    "hyla daemon restart (it restarts the sessions)",
		}
	}
	// No hylad holds its lock: none runs, and the next command or the app
	// starts one. One that holds the lock and answers nothing is a fault,
	// not a state.
	if pid, _ := client.LockedPID(); pid != 0 {
		return check{Status: checkFail, Detail: err.Error()}
	}
	return check{Status: checkOK, Detail: "not running (a command or the app starts it)"}
}

func checkService() check {
	svc := service.Get()
	if !svc.Installed {
		return check{Status: checkOK, Detail: "not installed (the app starts hylad)"}
	}
	detail := "installed at " + paths.ShortDir(svc.File)
	if svc.Detail != "" {
		detail += "\n" + svc.Detail
	}
	out := check{Status: checkOK, Detail: detail}
	if !svc.Running {
		out.Status = checkWarn
		out.Fix = "hyla daemon install-service"
	}
	if !svc.Linger {
		out.Status = checkWarn
		if out.Fix == "" {
			out.Fix = "loginctl enable-linger"
		} else {
			out.Fix = out.Fix + ", and loginctl enable-linger"
		}
	}
	return out
}

func checkPlugins() check {
	plugins, err := manifest.DefaultStore().Discover()
	if err != nil {
		return check{Status: checkFail, Detail: err.Error()}
	}
	enabled := 0
	for _, p := range plugins {
		if p.Entry.Enabled {
			enabled++
		}
	}
	lines := []string{fmt.Sprintf("%d installed, %d enabled", len(plugins), enabled)}
	status := checkOK
	for _, p := range plugins {
		if p.LoadError != "" {
			status = checkFail
			lines = append(lines, p.Entry.ID+": "+p.LoadError)
		}
	}
	for _, p := range plugins {
		if p.Entry.PendingInstall {
			if status != checkFail {
				status = checkWarn
			}
			lines = append(lines, p.Entry.ID+": its install did not finish")
		}
	}
	return check{Status: status, Detail: strings.Join(lines, "\n")}
}

func checkAgents() check {
	var parts []string
	outdated := false
	for _, s := range SkillStates() {
		parts = append(parts, s.Agent+": "+s.State)
		if s.State == "outdated" {
			outdated = true
		}
	}
	out := check{Status: checkOK, Detail: strings.Join(parts, ", ")}
	if outdated {
		out.Status = checkWarn
		out.Fix = "hyla skill setup"
	}
	return out
}

func checkPath() check {
	found, err := exec.LookPath("hyla")
	if err != nil {
		return check{Status: checkWarn, Detail: "hyla is not on PATH", Fix: "Install Command Line Tool… in the app's menu"}
	}
	exe, err := os.Executable()
	if err != nil {
		return check{Status: checkOK, Detail: found}
	}
	a, err := filepath.EvalSymlinks(found)
	if err != nil {
		a = found
	}
	b, err := filepath.EvalSymlinks(exe)
	if err != nil {
		b = exe
	}
	if a == b {
		return check{Status: checkOK, Detail: found}
	}
	return check{Status: checkWarn, Detail: found + " on PATH, not this " + exe}
}
