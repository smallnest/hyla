package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/anmitsu/go-shlex"

	"hyla/internal/evolution"
)

func evolveCmd(args []string) error {
	f, err := parse(args, map[string]string{
		"bench": "bench", "generations": "generations", "duration": "duration",
		"agent": "agent", "agents": "agents", "goal": "goal", "out": "out",
		"budget": "budget", "price": "price", "fuzz": "fuzz", "fuzztime": "fuzztime",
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
	if v, ok := f.vals["agents"]; ok {
		for part := range strings.SplitSeq(v, ";;") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			a, err := shlex.Split(part, true)
			if err != nil {
				return usageErr("invalid --agents: %v", err)
			}
			c.Agents = append(c.Agents, a)
		}
	}
	if v, ok := f.vals["budget"]; ok {
		c.Budget, err = strconv.ParseFloat(v, 64)
		if err != nil {
			return usageErr("invalid --budget %q", v)
		}
	}
	if v, ok := f.vals["price"]; ok {
		c.Price, err = strconv.ParseFloat(v, 64)
		if err != nil {
			return usageErr("invalid --price %q", v)
		}
	}
	c.Fuzz = f.vals["fuzz"]
	c.FuzzTime = 10 * time.Second
	if v, ok := f.vals["fuzztime"]; ok {
		c.FuzzTime, err = time.ParseDuration(v)
		if err != nil {
			return usageErr("invalid --fuzztime %q", v)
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
			line := fmt.Sprintf("%d  %-10s %g %s", g.Number, g.Decision, g.Median, unit)
			if g.Proposer > 0 {
				line += fmt.Sprintf("  (agent %d)", g.Proposer+1)
			}
			if g.Cost > 0 {
				line += fmt.Sprintf("  $%.2f", g.Cost)
			}
			fmt.Println(line)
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
			if r.Spent > 0 || r.Budget > 0 {
				if r.Budget > 0 {
					fmt.Printf("Budget: $%.2f / $%.2f (%s)\n", r.Spent, r.Budget, r.StopReason)
				} else {
					fmt.Printf("Spent: $%.2f\n", r.Spent)
				}
			}
		}
	}
	return err
}
