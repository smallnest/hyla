package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/anmitsu/go-shlex"

	"hyla/internal/client"
	"hyla/internal/processgroup"
	"hyla/internal/proto"
)

func universeCmd(c *client.Client, args []string) error {
	if len(args) == 0 {
		return usageErr("hyla universe <start|ls|status|test|preview|combine|pick|close> [args…]")
	}
	switch args[0] {
	case "preview":
		return universePreviewCmd(c, args[1:])
	case "combine":
		return universeCombineCmd(c, args[1:])
	default:
		return arenaCmd(c, proto.State{}, args)
	}
}

func universeCombineCmd(c *client.Client, args []string) error {
	f, err := parse(args, map[string]string{"agent": "agent", "a": "agent"}, map[string]string{"json": "json"})
	if err != nil {
		return err
	}
	if len(f.pos) < 2 {
		return usageErr("hyla universe combine <arena-id> <what to take from which lane…> [--agent claude]")
	}
	request := strings.Join(append(f.pos[1:], f.rest...), " ")
	var res proto.ArenaCombineResult
	if err := c.Call("arena.combine", proto.ArenaCombineParams{ID: f.pos[0], Request: request, Agent: f.vals["agent"]}, &res); err != nil {
		return err
	}
	if f.set["json"] {
		return printJSON(res)
	}
	fmt.Printf("combining lane parts with %s in session %s (pane %s, branch %s)\n", res.Agent, res.Session.ID, res.PaneID, res.Branch)
	fmt.Printf("worktree: %s\n", res.Worktree)
	fmt.Printf("prompt: %s\n", res.Prompt)
	return nil
}

func universePreviewCmd(c *client.Client, args []string) error {
	f, err := parse(args, map[string]string{"cmd": "cmd", "test": "test"}, map[string]string{"pane": "pane"})
	if err != nil {
		return err
	}
	const previewUsage = "hyla universe preview <arena-id> [--cmd 'npm run dev'] [--test cmd] [--pane]"
	var argv []string
	if raw := strings.TrimSpace(f.vals["cmd"]); raw != "" {
		if argv, err = shlex.Split(raw, true); err != nil || len(argv) == 0 || argv[0] == "" {
			return usageErr("%s", previewUsage)
		}
	}
	if len(f.pos) != 1 || len(f.rest) > 0 {
		return usageErr("%s", previewUsage)
	}
	var arena proto.Arena
	if err := c.Call("arena.status", proto.ArenaStatusParams{ID: f.pos[0]}, &arena); err != nil {
		return err
	}
	// Populate the metrics panel's test row when a test command is known.
	testCmd := f.vals["test"]
	if testCmd == "" && arena.TestCmd != "" {
		hasCheck := false
		for _, ct := range arena.Contestants {
			if ct.CheckStatus != "" {
				hasCheck = true
			}
		}
		if !hasCheck {
			testCmd = arena.TestCmd
		}
	}
	if testCmd != "" {
		var tested proto.Arena
		if err := c.Call("arena.test", proto.ArenaTestParams{ID: arena.ID, Cmd: testCmd}, &tested); err == nil {
			arena = tested
		} else {
			fmt.Fprintln(os.Stderr, "test command failed to start:", err)
		}
	}
	opts := universeOptions{
		Combine: func(request string) (proto.ArenaCombineResult, error) {
			var res proto.ArenaCombineResult
			err := c.Call("arena.combine", proto.ArenaCombineParams{ID: arena.ID, Request: request}, &res)
			return res, err
		},
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	return previewUniverse(ctx, arena, argv, func(url string) {
		fmt.Printf("Parallel Universe %s · %d previews\nOpen %s in Chrome or Firefox, or the browser pane below. Ctrl+C stops all previews.\n", arena.ID, len(arena.Contestants), url)
		if !f.set["pane"] {
			return
		}
		var sess proto.Session
		var perr error
		if pane := os.Getenv("HYLA_PANE"); pane != "" {
			perr = c.Call("split", proto.CreateParams{Split: pane, Direction: "down", Ratio: 0.5, URL: url}, &sess)
		} else {
			perr = c.Call("create", proto.CreateParams{URL: url, Name: "universe:" + arena.ID}, &sess)
		}
		if perr != nil {
			fmt.Fprintln(os.Stderr, "could not open the browser pane:", perr)
			return
		}
		if sess.Focus != "" {
			fmt.Printf("browser pane: %s\n", sess.Focus)
		}
	}, opts)
}

type universeLane struct {
	Contestant proto.ArenaContestant
	Host       string
	upstream   string
}

// universeOptions are callbacks the page's controls invoke in the CLI
// process that serves it.
type universeOptions struct {
	// Combine asks the daemon to start a fourth version that takes parts of
	// the existing lanes.
	Combine func(request string) (proto.ArenaCombineResult, error)
}

func previewUniverse(parent context.Context, arena proto.Arena, argv []string, ready func(string), opts ...universeOptions) error {
	if arena.Status != "running" || len(arena.Contestants) < 2 {
		return errors.New("preview needs a running arena with at least two worktrees")
	}
	for _, c := range arena.Contestants {
		if st, err := os.Stat(c.Worktree); !filepath.IsAbs(c.Worktree) || err != nil || !st.IsDir() {
			return fmt.Errorf("%s: missing local worktree %q", c.Agent, c.Worktree)
		}
	}
	var opt universeOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	host := listener.Addr().String()
	_, port, _ := net.SplitHostPort(host)
	ctx, stop := context.WithCancelCause(parent)
	var wg sync.WaitGroup
	defer func() { stop(nil); wg.Wait() }()
	lanes := make([]universeLane, len(arena.Contestants))
	pids := make([]int, len(arena.Contestants))
	ports := make([]net.Listener, len(lanes))
	// Reserve all ports before handing them off, so slow startups don't reuse one.
	for i, c := range arena.Contestants {
		ports[i], err = net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return err
		}
		defer ports[i].Close()
		lanes[i] = universeLane{Contestant: c, Host: strings.ToLower(rand.Text()) + ".localhost:" + port, upstream: ports[i].Addr().String()}
	}
	for i, lane := range lanes {
		_, p, _ := net.SplitHostPort(lane.upstream)
		laneArgv := argv
		if len(laneArgv) == 0 {
			detected, derr := detectPreviewCommand(lane.Contestant.Worktree)
			if derr != nil {
				return fmt.Errorf("%s: %w", lane.Contestant.Agent, derr)
			}
			laneArgv = detected
		}
		args := make([]string, len(laneArgv))
		for j, arg := range laneArgv {
			args[j] = strings.ReplaceAll(arg, "{port}", p)
		}
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = lane.Contestant.Worktree
		cmd.Env = append(cmd.Environ(), "HOST=127.0.0.1", "PORT="+p)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		processgroup.Configure(cmd)
		ports[i].Close()
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("%s: start preview: %w", lane.Contestant.Agent, err)
		}
		pids[i] = cmd.Process.Pid
		wg.Go(func() {
			err := cmd.Wait()
			if err == nil {
				err = errors.New("expected a foreground server")
			}
			stop(fmt.Errorf("%s: preview exited: %w", lane.Contestant.Agent, err))
		})
	}
	startup, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	for _, lane := range lanes {
		if err := waitForUniverse(startup, lane.upstream); err != nil {
			if parent.Err() != nil {
				return nil
			}
			if cause := context.Cause(ctx); cause != nil {
				return cause
			}
			return fmt.Errorf("%s: server did not listen on %s within 45s (use PORT or {port}): %w", lane.Contestant.Agent, lane.upstream, err)
		}
	}
	handler, err := universeHandler(host, arena.ID, lanes, pids, opt)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	defer srv.Close()
	wg.Go(func() { stop(srv.Serve(listener)) })
	ready("http://" + host + "/")
	<-ctx.Done()
	if parent.Err() != nil {
		return nil
	}
	return context.Cause(ctx)
}

func waitForUniverse(ctx context.Context, addr string) error {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp4", addr)
		if err == nil {
			conn.Close()
			return nil
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-tick.C:
		}
	}
}

// processMemoryMB returns the resident memory of a process in megabytes, or
// zero when it cannot be read.
func processMemoryMB(pid int) float64 {
	if pid <= 0 {
		return 0
	}
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0
	}
	kb, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || kb <= 0 {
		return 0
	}
	return kb / 1024
}
