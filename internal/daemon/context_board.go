package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hyla/internal/git"
	"hyla/internal/proto"
)

type sessionContextBoard struct {
	SessionID string                         `json:"sessionId"`
	Rev       int64                          `json:"rev"`
	AutoSync  bool                           `json:"autoSync"`
	Entries   map[string]*proto.ContextEntry `json:"entries"`
	PaneSeen  map[string]int64               `json:"paneSeen,omitempty"`
}

func (d *Daemon) contextBoardsPath() string {
	return filepath.Join(d.dir, "context-boards.json")
}

func (d *Daemon) loadContextBoards() {
	data, err := os.ReadFile(d.contextBoardsPath())
	if err != nil {
		return
	}
	var boards map[string]*sessionContextBoard
	if json.Unmarshal(data, &boards) != nil || boards == nil {
		return
	}
	for sid, b := range boards {
		if b == nil {
			delete(boards, sid)
			continue
		}
		if b.SessionID == "" {
			b.SessionID = sid
		}
		if b.Entries == nil {
			b.Entries = map[string]*proto.ContextEntry{}
		}
		if b.PaneSeen == nil {
			b.PaneSeen = map[string]int64{}
		}
	}
	d.mu.Lock()
	d.contextBoards = boards
	d.mu.Unlock()
}

func (d *Daemon) saveContextBoards() {
	d.mu.Lock()
	data, err := json.MarshalIndent(d.contextBoards, "", "  ")
	d.mu.Unlock()
	if err == nil {
		writeAtomic(d.contextBoardsPath(), data)
	}
}

func (d *Daemon) resolveSessionIDLocked(sessionRef, paneRef string) (string, *pane, error) {
	if sref := strings.TrimSpace(sessionRef); sref != "" {
		if s := d.findSessionLocked(sref); s != nil {
			var pn *pane
			if pref := strings.TrimSpace(paneRef); pref != "" {
				pn = d.findPaneLocked(pref)
			}
			return s.id, pn, nil
		}
		return "", nil, fmt.Errorf("no session %q", sref)
	}
	if pref := strings.TrimSpace(paneRef); pref != "" {
		if pn := d.findPaneLocked(pref); pn != nil {
			return pn.sid, pn, nil
		}
		if s := d.findSessionLocked(pref); s != nil {
			return s.id, focusedLocked(s), nil
		}
		return "", nil, fmt.Errorf("no pane or session %q", pref)
	}
	return "", nil, errors.New("session or pane target is required")
}

func (d *Daemon) getOrCreateBoardLocked(sid string) *sessionContextBoard {
	if d.contextBoards == nil {
		d.contextBoards = map[string]*sessionContextBoard{}
	}
	b := d.contextBoards[sid]
	if b == nil {
		b = &sessionContextBoard{
			SessionID: sid,
			Entries:   map[string]*proto.ContextEntry{},
			PaneSeen:  map[string]int64{},
		}
		d.contextBoards[sid] = b
	}
	return b
}

func normalizeContextFiles(files []string) []string {
	if len(files) == 0 {
		return nil
	}
	out := make([]string, 0, len(files))
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

func sortedBoardEntries(b *sessionContextBoard, asc bool) []proto.ContextEntry {
	if b == nil || len(b.Entries) == 0 {
		return nil
	}
	out := make([]proto.ContextEntry, 0, len(b.Entries))
	for _, e := range b.Entries {
		if e != nil {
			out = append(out, *e)
		}
	}
	slices.SortFunc(out, func(a, c proto.ContextEntry) int {
		if asc {
			if a.Rev != c.Rev {
				return int(a.Rev - c.Rev)
			}
			return strings.Compare(a.Key, c.Key)
		}
		if a.Rev != c.Rev {
			return int(c.Rev - a.Rev)
		}
		return strings.Compare(a.Key, c.Key)
	})
	return out
}

func (d *Daemon) contextSet(p proto.ContextSetParams) (proto.ContextEntry, error) {
	content := strings.TrimSpace(p.Content)
	if content == "" {
		return proto.ContextEntry{}, errors.New("context.set: content is required")
	}
	key := strings.TrimSpace(p.Key)
	if key == "" {
		key = "note_" + newID()[:6]
	}

	d.mu.Lock()
	sid, pn, err := d.resolveSessionIDLocked(p.Session, p.Pane)
	if err != nil {
		d.mu.Unlock()
		return proto.ContextEntry{}, err
	}
	authorPane := strings.TrimSpace(p.Pane)
	authorAgent := ""
	if pn != nil {
		pn.mu.Lock()
		authorPane = pn.info.ID
		authorAgent = pn.info.Agent
		if authorAgent == "" {
			authorAgent = pn.info.Process
		}
		pn.mu.Unlock()
	}

	b := d.getOrCreateBoardLocked(sid)
	b.Rev++
	now := time.Now().UnixMilli()
	entry := &proto.ContextEntry{
		Key:         key,
		Content:     content,
		Files:       normalizeContextFiles(p.Files),
		AuthorPane:  authorPane,
		AuthorAgent: authorAgent,
		Auto:        p.Auto,
		Rev:         b.Rev,
		UpdatedAt:   now,
	}
	b.Entries[key] = entry
	if authorPane != "" {
		b.PaneSeen[authorPane] = b.Rev
	}
	out := *entry
	d.mu.Unlock()

	d.saveContextBoards()
	d.changed()
	return out, nil
}

func (d *Daemon) contextList(p proto.ContextListParams) (proto.ContextBoard, error) {
	d.mu.Lock()
	sid, _, err := d.resolveSessionIDLocked(p.Session, p.Pane)
	if err != nil {
		d.mu.Unlock()
		return proto.ContextBoard{}, err
	}
	b := d.contextBoards[sid]
	if b == nil {
		d.mu.Unlock()
		return proto.ContextBoard{SessionID: sid}, nil
	}
	out := proto.ContextBoard{
		SessionID: sid,
		Rev:       b.Rev,
		AutoSync:  b.AutoSync,
		Entries:   sortedBoardEntries(b, false),
	}
	d.mu.Unlock()
	return out, nil
}

func (d *Daemon) contextRemove(p proto.ContextRemoveParams) error {
	key := strings.TrimSpace(p.Key)
	if key == "" {
		return errors.New("context.remove: key is required")
	}
	d.mu.Lock()
	sid, _, err := d.resolveSessionIDLocked(p.Session, "")
	if err != nil {
		d.mu.Unlock()
		return err
	}
	b := d.contextBoards[sid]
	if b == nil || b.Entries[key] == nil {
		d.mu.Unlock()
		return fmt.Errorf("no context key %q", key)
	}
	delete(b.Entries, key)
	b.Rev++
	d.mu.Unlock()
	d.saveContextBoards()
	d.changed()
	return nil
}

func (d *Daemon) contextClear(p proto.ContextClearParams) error {
	d.mu.Lock()
	sid, _, err := d.resolveSessionIDLocked(p.Session, "")
	if err != nil {
		d.mu.Unlock()
		return err
	}
	b := d.contextBoards[sid]
	if b == nil {
		d.mu.Unlock()
		return nil
	}
	b.Entries = map[string]*proto.ContextEntry{}
	b.PaneSeen = map[string]int64{}
	b.Rev++
	d.mu.Unlock()
	d.saveContextBoards()
	d.changed()
	return nil
}

func (d *Daemon) contextConfig(p proto.ContextConfigParams) (proto.ContextBoard, error) {
	d.mu.Lock()
	sid, _, err := d.resolveSessionIDLocked(p.Session, "")
	if err != nil {
		d.mu.Unlock()
		return proto.ContextBoard{}, err
	}
	b := d.getOrCreateBoardLocked(sid)
	b.AutoSync = p.AutoSync
	out := proto.ContextBoard{
		SessionID: sid,
		Rev:       b.Rev,
		AutoSync:  b.AutoSync,
		Entries:   sortedBoardEntries(b, false),
	}
	d.mu.Unlock()
	d.saveContextBoards()
	d.changed()
	return out, nil
}

func (d *Daemon) contextDelta(p proto.ContextDeltaParams) (proto.ContextDeltaResult, error) {
	d.mu.Lock()
	sid, pn, err := d.resolveSessionIDLocked(p.Session, p.Pane)
	if err != nil {
		d.mu.Unlock()
		return proto.ContextDeltaResult{}, err
	}
	paneID := strings.TrimSpace(p.Pane)
	if pn != nil {
		paneID = pn.info.ID
	}
	b := d.contextBoards[sid]
	if b == nil {
		d.mu.Unlock()
		return proto.ContextDeltaResult{SessionID: sid}, nil
	}
	var seen int64
	if paneID != "" {
		seen = b.PaneSeen[paneID]
	}
	var entries []proto.ContextEntry
	for _, e := range sortedBoardEntries(b, true) {
		if e.Rev <= seen {
			continue
		}
		if paneID != "" && e.AuthorPane == paneID {
			continue
		}
		entries = append(entries, e)
	}
	dirty := false
	if !p.Peek && paneID != "" && b.Rev > seen {
		b.PaneSeen[paneID] = b.Rev
		dirty = true
	}
	res := proto.ContextDeltaResult{
		SessionID: sid,
		Rev:       b.Rev,
		AutoSync:  b.AutoSync,
		Entries:   entries,
	}
	d.mu.Unlock()
	if dirty {
		d.saveContextBoards()
	}
	return res, nil
}

func (d *Daemon) removeContextBoard(sid string) {
	if sid == "" {
		return
	}
	d.mu.Lock()
	_, exists := d.contextBoards[sid]
	if exists {
		delete(d.contextBoards, sid)
	}
	d.mu.Unlock()
	if exists {
		d.saveContextBoards()
	}
}

func (d *Daemon) autoContextSync(sid, paneID, agent, workDir string) {
	d.mu.Lock()
	b := d.contextBoards[sid]
	auto := b != nil && b.AutoSync
	d.mu.Unlock()
	if !auto || paneID == "" {
		return
	}

	tl, err := d.timelineOf(proto.TimelineParams{Session: sid, Pane: paneID})
	if err != nil || len(tl.Turns) == 0 {
		return
	}
	summary := latestTimelineTurnSummary(tl.Turns)
	if summary == "" {
		return
	}

	var files []string
	if workDir != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if r, gerr := git.Open(ctx, workDir); gerr == nil {
			if changes, cerr := r.Changes(ctx, "HEAD", ""); cerr == nil {
				for _, f := range changes {
					if f.Path != "" {
						files = append(files, f.Path)
					}
					if len(files) >= 8 {
						break
					}
				}
			}
		}
		cancel()
	}

	_, _ = d.contextSet(proto.ContextSetParams{
		Session: sid,
		Pane:    paneID,
		Key:     "auto:" + paneID,
		Content: fmt.Sprintf("[%s] %s", cmpOr(agent, "agent"), summary),
		Files:   files,
		Auto:    true,
	})
}

func latestTimelineTurnSummary(turns []proto.TimelineStep) string {
	if len(turns) == 0 {
		return ""
	}
	last := turns[len(turns)-1]
	var lastText string
	var walk func(steps []proto.TimelineStep)
	walk = func(steps []proto.TimelineStep) {
		for _, st := range steps {
			if st.Kind == "text" {
				t := strings.TrimSpace(cmpOr(st.Detail, st.Title))
				if t != "" {
					lastText = t
				}
			}
			if len(st.Children) > 0 {
				walk(st.Children)
			}
		}
	}
	walk(last.Children)
	if lastText == "" {
		lastText = strings.TrimSpace(last.Title)
	}
	lastText = strings.Join(strings.Fields(lastText), " ")
	const maxRunes = 240
	r := []rune(lastText)
	if len(r) > maxRunes {
		lastText = string(r[:maxRunes-1]) + "…"
	}
	return lastText
}

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
