package cli

import (
	"fmt"
	"strconv"
	"strings"

	"hyla/internal/client"
	"hyla/internal/proto"
)

func handoffCmd(c *client.Client, st proto.State, args []string) error {
	f, err := parse(args,
		map[string]string{
			"from":      "from",
			"f":         "from",
			"to":        "to",
			"to-pane":   "topane",
			"direction": "direction",
			"d":         "direction",
			"turns":     "turns",
			"max-chars": "maxchars",
		},
		map[string]string{
			"no-git": "nogit",
			"json":   "json",
		})
	if err != nil {
		return err
	}

	from := strings.TrimSpace(f.vals["from"])
	promptParts := make([]string, 0, len(f.pos)+len(f.rest))
	if from == "" {
		if cur := current(); cur != "" {
			// Inside a Hyla pane, default source to current pane and treat positional args as task prompt.
			from = cur
			promptParts = append(promptParts, f.pos...)
		} else if len(f.pos) > 0 {
			if t, ferr := find(st, f.pos[0]); ferr == nil {
				from = t.ref()
				promptParts = append(promptParts, f.pos[1:]...)
			} else if curSess, cerr := findOrCurrent(st, nil); cerr == nil {
				from = curSess.ref()
				promptParts = append(promptParts, f.pos...)
			} else {
				return ferr
			}
		} else {
			t, ferr := findOrCurrent(st, nil)
			if ferr != nil {
				return ferr
			}
			from = t.ref()
		}
	} else {
		if t, ferr := find(st, from); ferr == nil {
			from = t.ref()
		}
		promptParts = append(promptParts, f.pos...)
	}
	promptParts = append(promptParts, f.rest...)

	var turns, maxChars int
	if v := f.vals["turns"]; v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil || n <= 0 {
			return usageErr("invalid --turns %q", v)
		}
		turns = n
	}
	if v := f.vals["maxchars"]; v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil || n <= 0 {
			return usageErr("invalid --max-chars %q", v)
		}
		maxChars = n
	}

	toPane := strings.TrimSpace(f.vals["topane"])
	if toPane != "" {
		if t, ferr := find(st, toPane); ferr == nil {
			toPane = t.ref()
		}
	}

	var res proto.HandoffResult
	if err := c.Call("pane.handoff", proto.HandoffParams{
		From:      from,
		ToAgent:   f.vals["to"],
		ToPane:    toPane,
		Prompt:    strings.TrimSpace(strings.Join(promptParts, " ")),
		Direction: f.vals["direction"],
		Turns:     turns,
		MaxChars:  maxChars,
		NoGit:     f.set["nogit"],
	}, &res); err != nil {
		return err
	}
	if f.set["json"] {
		return printJSON(res)
	}
	fmt.Printf("handed off -> pane %s (%s)\n%s\n", res.TargetPane, res.TargetAgent, res.File)
	return nil
}
