package cli

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"hyla/internal/client"
	"hyla/internal/proto"
)

func resolveContextTarget(st proto.State, sessionVal, paneVal string) (sid, pid string) {
	sid = strings.TrimSpace(sessionVal)
	pid = strings.TrimSpace(paneVal)
	if sid == "" {
		sid = os.Getenv("HYLA_SESSION")
	}
	if pid == "" {
		pid = os.Getenv("HYLA_PANE")
	}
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
	if sid == "" {
		if t, err := findOrCurrent(st, nil); err == nil {
			sid = t.s.ID
			if pid == "" && t.pane != "" {
				pid = t.pane
			}
		}
	}
	return sid, pid
}

func contextBoardCmd(c *client.Client, st proto.State, args []string) error {
	if len(args) == 0 {
		return usageErr("hyla context <set|note|ls|get|rm|clear|auto|delta> [args…]")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "set":
		f, err := parse(rest,
			map[string]string{"session": "session", "s": "session", "pane": "pane", "files": "files"},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) < 2 && len(f.rest) == 0 {
			return usageErr("hyla context set <key> <content…> [--files a,b]")
		}
		key := f.pos[0]
		parts := append(append([]string{}, f.pos[1:]...), f.rest...)
		content := strings.TrimSpace(strings.Join(parts, " "))
		if content == "" {
			return usageErr("hyla context set: content is required")
		}
		sid, pid := resolveContextTarget(st, f.vals["session"], f.vals["pane"])
		var entry proto.ContextEntry
		if err := c.Call("context.set", proto.ContextSetParams{
			Session: sid,
			Pane:    pid,
			Key:     key,
			Content: content,
			Files:   splitCSV(f.vals["files"]),
		}, &entry); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(entry)
		}
		fmt.Printf("%s\trev=%d\t%s\n", entry.Key, entry.Rev, entry.Content)
		return nil

	case "note":
		f, err := parse(rest,
			map[string]string{"session": "session", "s": "session", "pane": "pane", "files": "files"},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		parts := append(append([]string{}, f.pos...), f.rest...)
		content := strings.TrimSpace(strings.Join(parts, " "))
		if content == "" {
			return usageErr("hyla context note <content…>")
		}
		sid, pid := resolveContextTarget(st, f.vals["session"], f.vals["pane"])
		var entry proto.ContextEntry
		if err := c.Call("context.set", proto.ContextSetParams{
			Session: sid,
			Pane:    pid,
			Content: content,
			Files:   splitCSV(f.vals["files"]),
		}, &entry); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(entry)
		}
		fmt.Printf("%s\trev=%d\t%s\n", entry.Key, entry.Rev, entry.Content)
		return nil

	case "ls", "list":
		f, err := parse(rest,
			map[string]string{"session": "session", "s": "session", "pane": "pane"},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		sid, pid := resolveContextTarget(st, f.vals["session"], f.vals["pane"])
		var board proto.ContextBoard
		if err := c.Call("context.list", proto.ContextListParams{Session: sid, Pane: pid}, &board); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(board)
		}
		if len(board.Entries) == 0 {
			fmt.Printf("session %s: empty context board (auto-sync=%v)\n", board.SessionID, board.AutoSync)
			return nil
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "KEY\tREV\tAUTHOR\tCONTENT\tFILES")
		for _, e := range board.Entries {
			author := e.AuthorAgent
			if author == "" {
				author = e.AuthorPane
			}
			fmt.Fprintf(w, "%s\t%d\t%s\t%s\t%s\n", e.Key, e.Rev, author, e.Content, strings.Join(e.Files, ","))
		}
		return w.Flush()

	case "get":
		f, err := parse(rest,
			map[string]string{"session": "session", "s": "session"},
			map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla context get <key>")
		}
		sid, pid := resolveContextTarget(st, f.vals["session"], "")
		var board proto.ContextBoard
		if err := c.Call("context.list", proto.ContextListParams{Session: sid, Pane: pid}, &board); err != nil {
			return err
		}
		for _, e := range board.Entries {
			if e.Key == f.pos[0] {
				if f.set["json"] {
					return printJSON(e)
				}
				fmt.Println(e.Content)
				return nil
			}
		}
		return fmt.Errorf("%w: no context key %q", errNotFound, f.pos[0])

	case "rm", "remove":
		f, err := parse(rest, map[string]string{"session": "session", "s": "session"}, nil)
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla context rm <key>")
		}
		sid, _ := resolveContextTarget(st, f.vals["session"], "")
		return c.Call("context.remove", proto.ContextRemoveParams{Session: sid, Key: f.pos[0]}, nil)

	case "clear":
		f, err := parse(rest, map[string]string{"session": "session", "s": "session"}, nil)
		if err != nil {
			return err
		}
		sid, _ := resolveContextTarget(st, f.vals["session"], "")
		return c.Call("context.clear", proto.ContextClearParams{Session: sid}, nil)

	case "auto":
		f, err := parse(rest, map[string]string{"session": "session", "s": "session"}, map[string]string{"json": "json"})
		if err != nil {
			return err
		}
		if len(f.pos) == 0 {
			return usageErr("hyla context auto <on|off>")
		}
		var enabled bool
		switch strings.ToLower(strings.TrimSpace(f.pos[0])) {
		case "on", "true", "1", "yes":
			enabled = true
		case "off", "false", "0", "no":
			enabled = false
		default:
			return usageErr("hyla context auto <on|off>")
		}
		sid, _ := resolveContextTarget(st, f.vals["session"], "")
		var board proto.ContextBoard
		if err := c.Call("context.config", proto.ContextConfigParams{Session: sid, AutoSync: enabled}, &board); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(board)
		}
		fmt.Printf("session %s auto-sync=%v\n", board.SessionID, board.AutoSync)
		return nil

	case "delta":
		f, err := parse(rest,
			map[string]string{"session": "session", "s": "session", "pane": "pane"},
			map[string]string{"peek": "peek", "json": "json"})
		if err != nil {
			return err
		}
		sid, pid := resolveContextTarget(st, f.vals["session"], f.vals["pane"])
		var res proto.ContextDeltaResult
		if err := c.Call("context.delta", proto.ContextDeltaParams{
			Session: sid,
			Pane:    pid,
			Peek:    f.set["peek"],
		}, &res); err != nil {
			return err
		}
		if f.set["json"] {
			return printJSON(res)
		}
		if s := formatContextDelta(res); s != "" {
			fmt.Println(s)
		}
		return nil

	default:
		return usageErr("unknown context command %q", sub)
	}
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func formatContextDelta(delta proto.ContextDeltaResult) string {
	if len(delta.Entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<hyla-session-context>\n")
	b.WriteString("Shared updates from sibling panes in this Hyla session:\n")
	for _, e := range delta.Entries {
		author := e.AuthorAgent
		if author == "" {
			author = e.AuthorPane
		}
		if author != "" {
			fmt.Fprintf(&b, "- [%s | %s] %s", e.Key, author, e.Content)
		} else {
			fmt.Fprintf(&b, "- [%s] %s", e.Key, e.Content)
		}
		if len(e.Files) > 0 {
			fmt.Fprintf(&b, " (files: %s)", strings.Join(e.Files, ", "))
		}
		b.WriteByte('\n')
	}
	b.WriteString("</hyla-session-context>")
	return b.String()
}
