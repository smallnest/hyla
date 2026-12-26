package cli

import (
	"fmt"
	"os"
	"strings"

	"hyla/internal/client"
	"hyla/internal/proto"
)

func ruleCmd(c *client.Client, _ proto.State, args []string) error {
	if len(args) == 0 {
		return usageErr("hyla rule add <reason> [--dir path] [--file relpath] [--dest agents|hyla]")
	}
	sub, rest := args[0], args[1:]
	if sub != "add" {
		return usageErr("unknown rule command %q", sub)
	}
	f, err := parse(rest,
		map[string]string{"dir": "dir", "target": "target", "file": "file", "snippet": "snippet", "dest": "dest"},
		map[string]string{"json": "json"})
	if err != nil {
		return err
	}
	reason := strings.TrimSpace(strings.Join(f.pos, " "))
	if reason == "" {
		return usageErr("hyla rule add <reason>")
	}
	dir := f.vals["dir"]
	if dir == "" && f.vals["target"] == "" {
		dir, _ = os.Getwd()
	}
	var res proto.RuleAddResult
	if err := c.Call("rule.add", proto.RuleAddParams{
		Target:  f.vals["target"],
		Dir:     dir,
		File:    f.vals["file"],
		Reason:  reason,
		Snippet: f.vals["snippet"],
		Dest:    f.vals["dest"],
	}, &res); err != nil {
		return err
	}
	if f.set["json"] {
		return printJSON(res)
	}
	if res.Added {
		fmt.Printf("added rule to %s: %s\n", res.Path, res.Content)
	} else {
		fmt.Printf("rule already present in %s\n", res.Path)
	}
	return nil
}
