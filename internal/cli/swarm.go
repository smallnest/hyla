package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"hyla/internal/client"
	"hyla/internal/proto"
)

type swarmCall func(method string, params, out any) error

func swarmCmd(c *client.Client, st proto.State, args []string) error {
	return runSwarm(c.Call, st, args)
}

func runSwarm(call swarmCall, st proto.State, args []string) error {
	if len(args) == 0 {
		return usageErr("hyla swarm <init|add|status|ls|board|post|send|wait|title|overview|kill|done|close> [args…]")
	}
	sub, rest := args[0], args[1:]
	defaultSess, defaultPane := resolveSwarmEnv(st)

	switch sub {
	case "init":
		f, err := parse(rest,
			map[string]string{"goal": "goal", "role": "role", "session": "session", "s": "session", "pane": "pane"},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		sid := cmpStr(f.vals["session"], defaultSess)
		pid := cmpStr(f.vals["pane"], defaultPane)
		title := strings.TrimSpace(strings.Join(append(f.pos, f.rest...), " "))
		var sw proto.Swarm
		if err := call("swarm.init", proto.SwarmInitParams{
			Session: sid,
			Pane:    pid,
			Title:   title,
			Goal:    f.vals["goal"],
			Role:    f.vals["role"],
		}, &sw); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(sw)
		}
		printSwarmStatus(sw)
		return nil

	case "add":
		f, err := parse(rest,
			map[string]string{
				"swarm":     "swarm",
				"role":      "role",
				"agent":     "agent",
				"a":         "agent",
				"model":     "model",
				"m":         "model",
				"workspace": "workspace",
				"w":         "workspace",
				"base":      "base",
				"fork":      "fork",
				"files":     "files",
				"channels":  "channels",
				"direction": "direction",
				"d":         "direction",
				"anchor":    "anchor",
				"count":     "count",
				"n":         "count",
				"tasks":     "tasks",
				"session":   "session",
				"s":         "session",
				"pane":      "pane",
			},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) < 1 {
			return usageErr("hyla swarm add <name> [--role role] [--agent claude|codex|agy|...] [--workspace inherit|worktree] <brief…>")
		}
		name := f.pos[0]
		brief := strings.TrimSpace(strings.Join(f.pos[1:], " "))
		count := 0
		if raw := f.vals["count"]; raw != "" {
			n, perr := strconv.Atoi(raw)
			if perr != nil || n < 1 {
				return usageErr("invalid --count %q", raw)
			}
			count = n
		}
		var res proto.SwarmAddResult
		if err := call("swarm.add", proto.SwarmAddParams{
			Swarm:     cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM")),
			Session:   cmpStr(f.vals["session"], defaultSess),
			Pane:      cmpStr(f.vals["pane"], defaultPane),
			Name:      name,
			Role:      f.vals["role"],
			Agent:     f.vals["agent"],
			Model:     f.vals["model"],
			Brief:     brief,
			Workspace: f.vals["workspace"],
			Base:      f.vals["base"],
			Fork:      f.vals["fork"],
			Direction: f.vals["direction"],
			Anchor:    f.vals["anchor"],
			Files:     splitCSV(f.vals["files"]),
			Channels:  splitCSV(f.vals["channels"]),
			Count:     count,
			Tasks:     splitCSV(f.vals["tasks"]),
			Command:   f.rest,
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("Swarm %s (%s)\n", res.Swarm.ID, res.Swarm.Title)
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "MEMBER\tROLE\tAGENT\tPANE\tWORKSPACE\tBRANCH")
		for _, m := range res.Added {
			br := cmpStr(m.Branch, "-")
			fmt.Fprintf(w, "@%s\t%s\t%s\t%s\t%s\t%s\n", m.Name, cmpStr(m.Role, "-"), m.Agent, m.PaneID, m.Workspace, br)
		}
		return w.Flush()

	case "status":
		f, err := parse(rest,
			map[string]string{"swarm": "swarm", "session": "session", "s": "session", "pane": "pane"},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		if len(f.pos) > 0 {
			swRef = f.pos[0]
		}
		var sw proto.Swarm
		if err := call("swarm.status", proto.SwarmStatusParams{
			Swarm:   swRef,
			Session: cmpStr(f.vals["session"], defaultSess),
			Pane:    cmpStr(f.vals["pane"], defaultPane),
		}, &sw); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(sw)
		}
		printSwarmStatus(sw)
		return nil

	case "ls", "list":
		f, err := parse(rest,
			map[string]string{"session": "session", "s": "session"},
			map[string]string{"all": "all", "json": "json"})
		if err != nil {
			return err
		}
		var list []proto.Swarm
		if err := call("swarm.list", proto.SwarmListParams{
			All:     f.set["all"],
			Session: f.vals["session"],
		}, &list); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(list)
		}
		if len(list) == 0 {
			fmt.Println("no swarms")
			return nil
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSTATUS\tMEMBERS\tSEQ\tTITLE")
		for _, s := range list {
			fmt.Fprintf(w, "%s\t%s\t%d\t#%d\t%s\n", s.ID, s.Status, len(s.Members), s.Seq, s.Title)
		}
		return w.Flush()

	case "board":
		f, err := parse(rest,
			map[string]string{
				"swarm":   "swarm",
				"since":   "since",
				"channel": "channel",
				"c":       "channel",
				"limit":   "limit",
				"as":      "member",
				"session": "session",
				"s":       "session",
				"pane":    "pane",
			},
			map[string]string{
				"unread":       "unread",
				"all-channels": "allchannels",
				"mentions":     "mentions",
				"peek":         "peek",
				"json":         "json",
			})
		if err != nil {
			return err
		}
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		if len(f.pos) > 0 {
			swRef = f.pos[0]
		}
		var since int64
		if raw := f.vals["since"]; raw != "" {
			n, perr := strconv.ParseInt(raw, 10, 64)
			if perr != nil || n < 0 {
				return usageErr("invalid --since %q", raw)
			}
			since = n
		}
		limit := 0
		if raw := f.vals["limit"]; raw != "" {
			n, perr := strconv.Atoi(raw)
			if perr != nil || n < 1 {
				return usageErr("invalid --limit %q", raw)
			}
			limit = n
		}
		var res proto.SwarmBoardResult
		if err := call("swarm.board", proto.SwarmBoardParams{
			Swarm:        swRef,
			Session:      cmpStr(f.vals["session"], defaultSess),
			Pane:         cmpStr(f.vals["pane"], defaultPane),
			Member:       cmpStr(f.vals["member"], os.Getenv("HYLA_SWARM_MEMBER")),
			Since:        since,
			UnreadOnly:   f.set["unread"],
			Channel:      f.vals["channel"],
			AllChannels:  f.set["allchannels"],
			MentionsOnly: f.set["mentions"],
			Peek:         f.set["peek"],
			Limit:        limit,
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		printSwarmBoard(res)
		return nil

	case "post":
		f, err := parse(rest,
			map[string]string{
				"swarm":   "swarm",
				"to":      "to",
				"channel": "channel",
				"c":       "channel",
				"as":      "as",
				"session": "session",
				"s":       "session",
				"pane":    "pane",
			},
			map[string]string{"wake": "wake", "json": "json"})
		if err != nil {
			return err
		}
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		msgParts := append(append([]string{}, f.pos...), f.rest...)
		if swRef == "" && defaultPane == "" && len(f.pos) >= 2 && strings.HasPrefix(f.pos[0], "sw_") {
			swRef = f.pos[0]
			msgParts = append(append([]string{}, f.pos[1:]...), f.rest...)
		}
		body := strings.TrimSpace(strings.Join(msgParts, " "))
		if body == "" {
			return usageErr("hyla swarm post [--to member] [--channel ch] [--wake] <message…>")
		}
		var res proto.SwarmPostResult
		if err := call("swarm.post", proto.SwarmPostParams{
			Swarm:   swRef,
			Session: cmpStr(f.vals["session"], defaultSess),
			Pane:    cmpStr(f.vals["pane"], defaultPane),
			From:    cmpStr(f.vals["as"], os.Getenv("HYLA_SWARM_MEMBER")),
			To:      f.vals["to"],
			Channel: f.vals["channel"],
			Body:    body,
			Wake:    f.set["wake"],
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("#%d @%s: %s\n", res.Message.Seq, res.Message.From, res.Message.Body)
		if len(res.Woken) > 0 {
			fmt.Printf("woken: %s\n", strings.Join(res.Woken, ", "))
		}
		return nil

	case "send":
		f, err := parse(rest,
			map[string]string{
				"swarm":   "swarm",
				"channel": "channel",
				"c":       "channel",
				"as":      "as",
				"session": "session",
				"s":       "session",
				"pane":    "pane",
			},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) < 2 && len(f.rest) == 0 {
			return usageErr("hyla swarm send <worker> <message…>")
		}
		worker := f.pos[0]
		body := strings.TrimSpace(strings.Join(append(append([]string{}, f.pos[1:]...), f.rest...), " "))
		if body == "" {
			return usageErr("hyla swarm send <worker> <message…>")
		}
		var res proto.SwarmPostResult
		if err := call("swarm.post", proto.SwarmPostParams{
			Swarm:   cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM")),
			Session: cmpStr(f.vals["session"], defaultSess),
			Pane:    cmpStr(f.vals["pane"], defaultPane),
			From:    cmpStr(f.vals["as"], os.Getenv("HYLA_SWARM_MEMBER")),
			To:      worker,
			Channel: f.vals["channel"],
			Body:    body,
			Wake:    true,
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("#%d -> @%s: %s\n", res.Message.Seq, worker, res.Message.Body)
		if len(res.Woken) > 0 {
			fmt.Printf("woken: %s\n", strings.Join(res.Woken, ", "))
		}
		return nil

	case "wait":
		f, err := parse(rest,
			map[string]string{
				"swarm":   "swarm",
				"since":   "since",
				"channel": "channel",
				"c":       "channel",
				"worker":  "worker",
				"timeout": "timeout",
				"t":       "timeout",
				"as":      "member",
				"session": "session",
				"s":       "session",
				"pane":    "pane",
			},
			map[string]string{"mentions": "mentions", "idle": "idle", "json": "json"})
		if err != nil {
			return err
		}
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		if len(f.pos) > 0 {
			swRef = f.pos[0]
		}
		var since int64
		if raw := f.vals["since"]; raw != "" {
			n, perr := strconv.ParseInt(raw, 10, 64)
			if perr != nil || n < 0 {
				return usageErr("invalid --since %q", raw)
			}
			since = n
		}
		timeoutMs, err := parseTimeout(f.vals["timeout"])
		if err != nil {
			return err
		}
		var res proto.SwarmWaitResult
		if err := call("swarm.wait", proto.SwarmWaitParams{
			Swarm:        swRef,
			Session:      cmpStr(f.vals["session"], defaultSess),
			Pane:         cmpStr(f.vals["pane"], defaultPane),
			Member:       cmpStr(f.vals["member"], os.Getenv("HYLA_SWARM_MEMBER")),
			Since:        since,
			Channel:      f.vals["channel"],
			MentionsOnly: f.set["mentions"],
			Worker:       f.vals["worker"],
			WaitIdle:     f.set["idle"],
			TimeoutMs:    timeoutMs,
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Printf("wait: %s (head #%d)\n", res.Reason, res.HeadSeq)
		for _, msg := range res.Messages {
			fmt.Println(formatSwarmMessageLine(msg))
		}
		if res.Stall != nil && res.Stall.Stalled {
			fmt.Printf("stall [%s] target=@%s: %s\n", res.Stall.Kind, res.Stall.Target, res.Stall.Reason)
		}
		return nil

	case "title":
		f, err := parse(rest,
			map[string]string{"swarm": "swarm", "goal": "goal", "session": "session", "s": "session", "pane": "pane"},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		parts := append(append([]string{}, f.pos...), f.rest...)
		if swRef == "" && defaultPane == "" && len(f.pos) >= 2 && strings.HasPrefix(f.pos[0], "sw_") {
			swRef = f.pos[0]
			parts = append(append([]string{}, f.pos[1:]...), f.rest...)
		}
		title := strings.TrimSpace(strings.Join(parts, " "))
		if title == "" && strings.TrimSpace(f.vals["goal"]) == "" {
			return usageErr("hyla swarm title [--goal text] <title…>")
		}
		var sw proto.Swarm
		if err := call("swarm.title", proto.SwarmTitleParams{
			Swarm:   swRef,
			Session: cmpStr(f.vals["session"], defaultSess),
			Pane:    cmpStr(f.vals["pane"], defaultPane),
			Title:   title,
			Goal:    f.vals["goal"],
		}, &sw); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(sw)
		}
		fmt.Printf("%s: %s\n", sw.ID, sw.Title)
		return nil

	case "overview":
		f, err := parse(rest,
			map[string]string{"swarm": "swarm", "session": "session", "s": "session", "pane": "pane"},
			map[string]string{"open": "open", "json": "json"})
		if err != nil {
			return err
		}
		// --pane is both a value flag (for target) and a boolean in other CLI commands; support --open and treat bare --pane carefully via alias check below.
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		if len(f.pos) > 0 {
			swRef = f.pos[0]
		}
		var res proto.SwarmOverviewResult
		if err := call("swarm.overview", proto.SwarmOverviewParams{
			Swarm:    swRef,
			Session:  cmpStr(f.vals["session"], defaultSess),
			Pane:     cmpStr(f.vals["pane"], defaultPane),
			OpenPane: f.set["open"],
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		fmt.Print(res.Markdown)
		if res.PaneID != "" {
			fmt.Printf("\noverview pane: %s (%s)\n", res.PaneID, res.File)
		}
		return nil

	case "kill":
		f, err := parse(rest,
			map[string]string{"swarm": "swarm", "as": "caller", "session": "session", "s": "session", "pane": "pane"},
			map[string]string{"remove-worktree": "rmwt", "force": "force", "json": "json"})
		if err != nil {
			return err
		}
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		if len(f.pos) == 0 {
			return usageErr("hyla swarm kill <worker|all> [--remove-worktree] [--force]")
		}
		target := f.pos[0]
		if len(f.pos) >= 2 && swRef == "" {
			swRef = f.pos[0]
			target = f.pos[1]
		}
		var res proto.SwarmKillResult
		if err := call("swarm.kill", proto.SwarmKillParams{
			Swarm:          swRef,
			Session:        cmpStr(f.vals["session"], defaultSess),
			Pane:           cmpStr(f.vals["pane"], defaultPane),
			Caller:         cmpStr(f.vals["caller"], os.Getenv("HYLA_SWARM_MEMBER")),
			Target:         target,
			RemoveWorktree: f.set["rmwt"],
			Force:          f.set["force"],
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		if len(res.Killed) == 0 {
			fmt.Println("nothing killed")
			return nil
		}
		fmt.Printf("killed: %s\n", strings.Join(res.Killed, ", "))
		return nil

	case "done":
		f, err := parse(rest,
			map[string]string{"swarm": "swarm", "session": "session", "s": "session", "pane": "pane"},
			map[string]string{"keep-panes": "keep", "remove-worktrees": "rmwt", "force": "force", "json": "json"})
		if err != nil {
			return err
		}
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		parts := append(append([]string{}, f.pos...), f.rest...)
		if swRef == "" && defaultPane == "" && len(f.pos) >= 1 && strings.HasPrefix(f.pos[0], "sw_") {
			swRef = f.pos[0]
			parts = append(append([]string{}, f.pos[1:]...), f.rest...)
		}
		var sw proto.Swarm
		if err := call("swarm.done", proto.SwarmDoneParams{
			Swarm:           swRef,
			Session:         cmpStr(f.vals["session"], defaultSess),
			Pane:            cmpStr(f.vals["pane"], defaultPane),
			Summary:         strings.TrimSpace(strings.Join(parts, " ")),
			KeepPanes:       f.set["keep"],
			RemoveWorktrees: f.set["rmwt"],
			Force:           f.set["force"],
		}, &sw); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(sw)
		}
		fmt.Printf("swarm %s done (head #%d)\n", sw.ID, sw.Seq)
		return nil

	case "close":
		f, err := parse(rest,
			map[string]string{"swarm": "swarm", "session": "session", "s": "session", "pane": "pane"},
			map[string]string{"remove-worktrees": "rmwt", "force": "force", "json": "json"})
		if err != nil {
			return err
		}
		swRef := cmpStr(f.vals["swarm"], os.Getenv("HYLA_SWARM"))
		if len(f.pos) > 0 {
			swRef = f.pos[0]
		}
		var sw proto.Swarm
		if err := call("swarm.close", proto.SwarmCloseParams{
			Swarm:           swRef,
			Session:         cmpStr(f.vals["session"], defaultSess),
			Pane:            cmpStr(f.vals["pane"], defaultPane),
			RemoveWorktrees: f.set["rmwt"],
			Force:           f.set["force"],
		}, &sw); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(sw)
		}
		fmt.Printf("swarm %s closed\n", sw.ID)
		return nil

	default:
		return usageErr("unknown swarm command %q", sub)
	}
}

func resolveSwarmEnv(st proto.State) (sid, pid string) {
	sid = strings.TrimSpace(os.Getenv("HYLA_SESSION"))
	pid = strings.TrimSpace(os.Getenv("HYLA_PANE"))
	if sid == "" && pid != "" {
		if t, err := find(st, pid); err == nil {
			sid = t.s.ID
			if t.pane != "" {
				pid = t.pane
			}
		}
	} else if sid != "" {
		if t, err := find(st, sid); err == nil {
			sid = t.s.ID
			if pid == "" && t.pane != "" {
				pid = t.pane
			}
		}
	}
	return sid, pid
}

func cmpStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}

func printSwarmStatus(sw proto.Swarm) {
	fmt.Printf("Swarm %s (%s) — %s\n", sw.ID, sw.Status, sw.Title)
	if sw.Goal != "" {
		fmt.Printf("Goal: %s\n", sw.Goal)
	}
	fmt.Printf("Coordinator: %s (pane %s) · Board head: #%d\n", cmpStr(sw.CoordinatorAgent, "agent"), sw.CoordinatorPane, sw.Seq)
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tROLE\tAGENT\tPANE\tWORKSPACE\tSTATE\tREAD\tLAST POST")
	for _, m := range sw.Members {
		last := "-"
		if m.LastPostSeq > 0 {
			last = fmt.Sprintf("#%d", m.LastPostSeq)
		}
		ws := cmpStr(m.Workspace, "inherit")
		if m.Branch != "" {
			ws += " (" + m.Branch + ")"
		}
		fmt.Fprintf(w, "@%s\t%s\t%s\t%s\t%s\t%s\t#%d\t%s\n",
			m.Name, cmpStr(m.Role, "-"), cmpStr(m.Agent, "-"), m.PaneID, ws, m.State, m.ReadSeq, last)
	}
	_ = w.Flush()
	if sw.Stall != nil && sw.Stall.Stalled {
		fmt.Printf("\nStall [%s] target=@%s: %s\n", sw.Stall.Kind, sw.Stall.Target, sw.Stall.Reason)
	}
}

func formatSwarmMessageLine(msg proto.SwarmMessage) string {
	ch := ""
	if msg.Channel != "" {
		ch = " [#" + msg.Channel + "]"
	}
	role := ""
	if msg.FromRole != "" {
		role = " (" + msg.FromRole + ")"
	}
	return fmt.Sprintf("#%d%s @%s%s: %s", msg.Seq, ch, msg.From, role, msg.Body)
}

func printSwarmBoard(res proto.SwarmBoardResult) {
	if len(res.Messages) == 0 {
		fmt.Printf("swarm %s: no messages (head #%d)\n", res.SwarmID, res.HeadSeq)
	} else {
		for _, msg := range res.Messages {
			fmt.Println(formatSwarmMessageLine(msg))
		}
	}
	if res.Stall != nil && res.Stall.Stalled {
		fmt.Printf("stall [%s] target=@%s: %s\n", res.Stall.Kind, res.Stall.Target, res.Stall.Reason)
	}
}
