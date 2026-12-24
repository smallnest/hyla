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
		return usageErr("hyla universe <start|ls|status|test|preview|pick|close> [args…]")
	}
	if args[0] != "preview" {
		return arenaCmd(c, proto.State{}, args)
	}
	f, err := parse(args[1:], map[string]string{"cmd": "cmd"}, nil)
	if err != nil {
		return err
	}
	argv, err := shlex.Split(f.vals["cmd"], true)
	if err != nil || len(argv) == 0 || argv[0] == "" || len(f.pos) != 1 || len(f.rest) > 0 {
		return usageErr("hyla universe preview <arena-id> --cmd 'npm run dev -- --host 127.0.0.1 --port {port}'")
	}
	var arena proto.Arena
	if err := c.Call("arena.status", proto.ArenaStatusParams{ID: f.pos[0]}, &arena); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	return previewUniverse(ctx, arena, argv, func(url string) {
		fmt.Printf("Parallel Universe %s · %d previews\nOpen %s in Chrome or Firefox. Ctrl+C stops all previews.\n", arena.ID, len(arena.Contestants), url)
	})
}

type universeLane struct {
	Contestant proto.ArenaContestant
	Host       string
	upstream   string
}

func previewUniverse(parent context.Context, arena proto.Arena, argv []string, ready func(string)) error {
	if arena.Status != "running" || len(arena.Contestants) < 2 {
		return errors.New("preview needs a running arena with at least two worktrees")
	}
	for _, c := range arena.Contestants {
		if st, err := os.Stat(c.Worktree); !filepath.IsAbs(c.Worktree) || err != nil || !st.IsDir() {
			return fmt.Errorf("%s: missing local worktree %q", c.Agent, c.Worktree)
		}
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
		args := make([]string, len(argv))
		for j, arg := range argv {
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
	handler, err := universeHandler(host, arena.ID, lanes)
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
