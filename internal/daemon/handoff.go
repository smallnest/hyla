package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hyla/internal/git"
	"hyla/internal/proto"
)

const (
	defaultHandoffTurns    = 6
	defaultHandoffMaxChars = 6000
	maxStoredHandoffs      = 50
)

func (d *Daemon) handoffsDir() string {
	return filepath.Join(d.dir, "handoffs")
}

func (d *Daemon) handoffPane(p proto.HandoffParams) (proto.HandoffResult, error) {
	ref := strings.TrimSpace(p.From)
	if ref == "" {
		return proto.HandoffResult{}, errors.New("pane.handoff: source pane is required")
	}

	d.mu.Lock()
	at := d.findPaneLocked(ref)
	if at == nil {
		if s := d.findSessionLocked(ref); s != nil {
			at = focusedLocked(s)
		}
	}
	if at == nil {
		d.mu.Unlock()
		return proto.HandoffResult{}, fmt.Errorf("no session or pane %q", ref)
	}
	at.mu.Lock()
	atID := at.info.ID
	sid := at.sid
	workDir := at.info.WorkDir()
	srcAgent := at.info.Agent
	if srcAgent == "" {
		srcAgent = at.info.Process
	}
	shown := at.info.Shown()
	hasTerm := at.term != nil
	at.mu.Unlock()
	d.mu.Unlock()

	if shown {
		return proto.HandoffResult{}, fmt.Errorf("pane %s is not a terminal pane", atID)
	}
	screenFallback := ""
	if hasTerm {
		screenFallback = at.readText(false, 80)
	}

	turns := p.Turns
	if turns <= 0 {
		turns = defaultHandoffTurns
	} else if turns > 20 {
		turns = 20
	}
	maxChars := p.MaxChars
	if maxChars <= 0 {
		maxChars = defaultHandoffMaxChars
	} else if maxChars < 500 {
		maxChars = 500
	} else if maxChars > 32000 {
		maxChars = 32000
	}

	tl, _ := d.timelineOf(proto.TimelineParams{Session: sid, Pane: atID})
	board, _ := d.contextList(proto.ContextListParams{Session: sid})
	gitSummary := ""
	if !p.NoGit && workDir != "" {
		gitSummary = collectHandoffGitSummary(workDir)
	}

	brief := buildHandoffBrief(handoffBriefInput{
		SessionID:  sid,
		PaneID:     atID,
		Source:     srcAgent,
		WorkDir:    workDir,
		GitSummary: gitSummary,
		Timeline:   tl.Turns,
		ScreenTail: screenFallback,
		Board:      board.Entries,
		Task:       strings.TrimSpace(p.Prompt),
		MaxTurns:   turns,
		MaxChars:   maxChars,
	})

	dir := d.handoffsDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return proto.HandoffResult{}, fmt.Errorf("create handoffs dir: %w", err)
	}
	briefPath := filepath.Join(dir, "ho_"+newID()+".md")
	if err := writeAtomic(briefPath, []byte(brief)); err != nil {
		return proto.HandoffResult{}, fmt.Errorf("write handoff brief: %w", err)
	}
	pruneOldHandoffs(dir, maxStoredHandoffs)

	deliveryPrompt := buildHandoffDeliveryPrompt(srcAgent, atID, briefPath, p.Prompt)

	if dstRef := strings.TrimSpace(p.ToPane); dstRef != "" {
		dst := d.findPane(dstRef)
		if dst == nil {
			return proto.HandoffResult{}, fmt.Errorf("no target pane %q", dstRef)
		}
		if dst.term == nil {
			return proto.HandoffResult{}, fmt.Errorf("target pane %s is not a terminal pane", dst.info.ID)
		}
		dst.mu.Lock()
		dstID := dst.info.ID
		dstSID := dst.sid
		dstAgent := dst.info.Agent
		if dstAgent == "" {
			dstAgent = dst.info.Process
		}
		dst.mu.Unlock()
		if dstID == atID {
			return proto.HandoffResult{}, errors.New("pane.handoff: target pane cannot be the same as source pane")
		}
		dst.write([]byte(deliveryPrompt))
		time.Sleep(120 * time.Millisecond)
		dst.input([]byte{'\r'})
		return proto.HandoffResult{
			File:          briefPath,
			TargetPane:    dstID,
			TargetSession: dstSID,
			TargetAgent:   dstAgent,
			SourceAgent:   srcAgent,
			Summary:       handoffOneLiner(board.Entries, tl.Turns),
		}, nil
	}

	targetAgent := canonicalAgent(p.ToAgent)
	if targetAgent == "" {
		var err error
		targetAgent, err = pickReviewerAgent(srcAgent, exec.LookPath)
		if err != nil {
			return proto.HandoffResult{}, err
		}
	}
	direction := p.Direction
	if direction == "" {
		direction = "right"
	}
	ns, err := d.split(proto.CreateParams{
		Split:     atID,
		Direction: direction,
		Dir:       workDir,
		Command:   agentPromptCommand(targetAgent, deliveryPrompt),
		Cols:      p.Cols,
		Rows:      p.Rows,
	})
	if err != nil {
		return proto.HandoffResult{}, err
	}
	return proto.HandoffResult{
		File:          briefPath,
		TargetPane:    ns.Focus,
		TargetSession: ns.ID,
		TargetAgent:   targetAgent,
		SourceAgent:   srcAgent,
		Summary:       handoffOneLiner(board.Entries, tl.Turns),
	}, nil
}

type handoffBriefInput struct {
	SessionID  string
	PaneID     string
	Source     string
	WorkDir    string
	GitSummary string
	Timeline   []proto.TimelineStep
	ScreenTail string
	Board      []proto.ContextEntry
	Task       string
	MaxTurns   int
	MaxChars   int
}

func buildHandoffBrief(in handoffBriefInput) string {
	var b strings.Builder
	b.WriteString("# Hyla Agent Context Handoff\n\n")
	fmt.Fprintf(&b, "- **Source Pane**: `%s` (Session `%s`)\n", in.PaneID, in.SessionID)
	if in.Source != "" {
		fmt.Fprintf(&b, "- **Source Agent / Program**: `%s`\n", in.Source)
	}
	if in.WorkDir != "" {
		fmt.Fprintf(&b, "- **Working Directory**: `%s`\n", in.WorkDir)
	}
	fmt.Fprintf(&b, "- **Generated At**: %s\n", time.Now().Format(time.RFC3339))

	if in.Task != "" {
		b.WriteString("\n## Task for You\n\n")
		b.WriteString(in.Task)
		b.WriteString("\n")
	}

	if len(in.Board) > 0 {
		b.WriteString("\n## Shared Session Context Board\n\n")
		for _, e := range in.Board {
			fmt.Fprintf(&b, "- **`%s`**", e.Key)
			if e.AuthorAgent != "" || e.AuthorPane != "" {
				fmt.Fprintf(&b, " (%s @ %s)", cmpOr(e.AuthorAgent, "pane"), e.AuthorPane)
			}
			fmt.Fprintf(&b, ": %s", e.Content)
			if len(e.Files) > 0 {
				fmt.Fprintf(&b, " [files: %s]", strings.Join(e.Files, ", "))
			}
			b.WriteString("\n")
		}
	}

	if in.GitSummary != "" {
		b.WriteString("\n## Repository State\n\n")
		b.WriteString(in.GitSummary)
		if !strings.HasSuffix(in.GitSummary, "\n") {
			b.WriteString("\n")
		}
	}

	if len(in.Timeline) > 0 {
		b.WriteString("\n## Recent Turns from Source Agent\n\n")
		start := max(0, len(in.Timeline)-in.MaxTurns)
		for idx, turn := range in.Timeline[start:] {
			fmt.Fprintf(&b, "### Turn %d\n", start+idx+1)
			if u := strings.TrimSpace(turn.Title); u != "" {
				fmt.Fprintf(&b, "**Goal / Prompt**: %s\n\n", u)
			}
			tools, texts := extractTurnDetails(turn.Children)
			if len(tools) > 0 {
				fmt.Fprintf(&b, "**Actions**: %s\n\n", strings.Join(tools, " -> "))
			}
			if len(texts) > 0 {
				b.WriteString("**Outcome**:\n")
				for _, tx := range texts {
					b.WriteString(tx)
					b.WriteString("\n\n")
				}
			}
		}
	} else if tail := trimNonEmptyLines(in.ScreenTail, 60); tail != "" {
		b.WriteString("\n## Source Terminal Tail\n\n```text\n")
		b.WriteString(tail)
		b.WriteString("\n```\n")
	}

	out := b.String()
	runes := []rune(out)
	if len(runes) > in.MaxChars {
		out = string(runes[:in.MaxChars-48]) + "\n\n...[truncated to Handoff MaxChars limit]...\n"
	}
	return out
}

func extractTurnDetails(children []proto.TimelineStep) (tools []string, texts []string) {
	var walk func([]proto.TimelineStep)
	walk = func(steps []proto.TimelineStep) {
		for _, s := range steps {
			switch s.Kind {
			case "tool":
				name := strings.TrimSpace(s.Title)
				if name != "" {
					if len(tools) == 0 || tools[len(tools)-1] != name {
						tools = append(tools, name)
					}
				}
			case "text":
				tx := strings.TrimSpace(cmpOr(s.Detail, s.Title))
				if tx != "" {
					texts = append(texts, tx)
				}
			}
			if len(s.Children) > 0 {
				walk(s.Children)
			}
		}
	}
	walk(children)
	if len(tools) > 12 {
		tools = append(tools[:12], fmt.Sprintf("(+%d more)", len(tools)-12))
	}
	if len(texts) > 3 {
		texts = texts[len(texts)-3:]
	}
	return tools, texts
}

func trimNonEmptyLines(raw string, limit int) string {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		kept = append(kept, strings.TrimRight(ln, "\r"))
	}
	for len(kept) > 0 && strings.TrimSpace(kept[0]) == "" {
		kept = kept[1:]
	}
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}
	if len(kept) > limit {
		kept = kept[len(kept)-limit:]
	}
	return strings.Join(kept, "\n")
}

func collectHandoffGitSummary(workDir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r, err := git.Open(ctx, workDir)
	if err != nil {
		return ""
	}
	var b strings.Builder
	if st, serr := r.Status(ctx); serr == nil {
		if st.Branch != "" {
			fmt.Fprintf(&b, "- **Branch**: `%s`\n", st.Branch)
		}
		if st.Files > 0 {
			fmt.Fprintf(&b, "- **Working Tree**: %d files (+%d / -%d)\n", st.Files, st.Added, st.Removed)
		}
	}
	if changes, cerr := r.Changes(ctx, "HEAD", ""); cerr == nil && len(changes) > 0 {
		b.WriteString("- **Changed Files**: ")
		names := make([]string, 0, min(12, len(changes)))
		for i, f := range changes {
			if i >= 12 {
				break
			}
			names = append(names, f.Path)
		}
		b.WriteString(strings.Join(names, ", "))
		if len(changes) > 12 {
			fmt.Fprintf(&b, " (+%d more)", len(changes)-12)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func buildHandoffDeliveryPrompt(srcAgent, srcPane, briefPath, userPrompt string) string {
	from := cmpOr(srcAgent, "pane "+srcPane)
	var b strings.Builder
	fmt.Fprintf(&b, "Context handoff from %s (%s): read the structured handoff brief at `%s` first.", from, srcPane, briefPath)
	if task := strings.TrimSpace(userPrompt); task != "" {
		fmt.Fprintf(&b, " Then proceed with this task: %s", task)
	} else {
		b.WriteString(" Continue the work cleanly from that state.")
	}
	return b.String()
}

func handoffOneLiner(board []proto.ContextEntry, turns []proto.TimelineStep) string {
	if s := latestTimelineTurnSummary(turns); s != "" {
		return s
	}
	if len(board) > 0 {
		return fmt.Sprintf("%d context entries", len(board))
	}
	return "handoff brief ready"
}

func pruneOldHandoffs(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= keep {
		return
	}
	type item struct {
		name string
		mod  time.Time
	}
	items := make([]item, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, item{name: e.Name(), mod: info.ModTime()})
	}
	if len(items) <= keep {
		return
	}
	slices.SortFunc(items, func(a, b item) int {
		return b.mod.Compare(a.mod)
	})
	for _, old := range items[keep:] {
		_ = os.Remove(filepath.Join(dir, old.name))
	}
}
