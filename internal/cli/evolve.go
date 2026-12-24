package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"time"

	"github.com/anmitsu/go-shlex"

	"hyla/internal/evolution"
)

func evolveCmd(args []string) error {
	f, err := parse(args, map[string]string{
		"bench": "bench", "generations": "generations", "duration": "duration",
		"agent": "agent", "goal": "goal", "out": "out",
	}, map[string]string{"json": "json"})
	if err != nil {
		return err
	}
	if len(f.pos) > 1 || len(f.rest) != 0 {
		return usageErr("hyla evolve [./pkg] --bench BenchmarkName")
	}
	c := evolution.Config{
		Package: ".", Bench: f.vals["bench"], Goal: "latency",
		Generations: 3, Duration: 30 * time.Minute,
		Agent: []string{"codex", "exec", "--sandbox", "workspace-write"},
		Out:   f.vals["out"],
	}
	if len(f.pos) > 0 {
		c.Package = f.pos[0]
	}
	if goal, ok := f.vals["goal"]; ok {
		c.Goal = goal
	}
	if v, ok := f.vals["generations"]; ok {
		c.Generations, err = strconv.Atoi(v)
		if err != nil {
			return usageErr("invalid --generations %q", v)
		}
	}
	if v, ok := f.vals["duration"]; ok {
		c.Duration, err = time.ParseDuration(v)
		if err != nil {
			return usageErr("invalid --duration %q", v)
		}
	}
	if v, ok := f.vals["agent"]; ok {
		c.Agent, err = shlex.Split(v, true)
		if err != nil {
			return usageErr("invalid --agent: %v", err)
		}
	}
	if err := c.Validate(); err != nil {
		return usageErr("%v", err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	var progress func(evolution.Generation, string)
	if !f.set["json"] {
		fmt.Printf("Testing %s at HEAD (uncommitted changes excluded)\n", c.Bench)
		progress = func(g evolution.Generation, unit string) {
			if g.Reason != "" {
				fmt.Printf("%d  %s: %s\n", g.Number, g.Decision, g.Reason)
				return
			}
			fmt.Printf("%d  %-10s %g %s\n", g.Number, g.Decision, g.Median, unit)
		}
	}
	r, err := evolution.Run(ctx, c, progress)
	if r.Out != "" {
		if f.set["json"] {
			if e := printJSON(r); e != nil {
				return e
			}
		} else {
			fmt.Println("Results:", r.Out)
			if r.Best > 0 {
				fmt.Printf("Best generation %d saved as best.patch\n", r.Best)
			}
		}
	}
	return err
}
