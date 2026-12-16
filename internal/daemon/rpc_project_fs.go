package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hyla/internal/proto"
	"hyla/internal/remote"
)

func (d *Daemon) callProjectFS(c *controlConn, method string, raw json.RawMessage) (any, error, bool) {
	switch method {
	case "browser":
		var p proto.BrowserParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.ID)
		if err != nil {
			return nil, err, true
		}
		res, err := d.browse(c, pn, p)
		if err == nil {
			d.recordBrowserStep(pn.info.ID, p)
		}
		return res, err, true

	case "browser.record.start":
		var p proto.BrowserRecordParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.browserRecordStart(p)
		return res, err, true

	case "browser.record.stop":
		var p proto.BrowserRecordParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.browserRecordStop(p)
		return res, err, true

	case "browser.record.status":
		var p proto.BrowserRecordParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.browserRecordStatus(p.Pane)
		return res, err, true

	case "browser.record.step":
		var p proto.BrowserParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.recordBrowserStep(p.ID, p)
		return true, nil, true

	case "browser.replay":
		var p proto.BrowserReplayParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pn, err := d.rpcFindPane(p.Pane)
		if err != nil {
			return nil, err, true
		}
		res, err := d.browserReplay(c, pn, p)
		return res, err, true

	case "browser.answer":
		var p proto.BrowserAnswer
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		ch := d.asks[p.Req]
		d.mu.Unlock()
		if ch == nil {
			return false, nil, true
		}
		select {
		case ch <- p:
		default:
		}
		return true, nil, true

	case "project.create":
		var p proto.ProjectParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		dir, err := d.cleanDir(p.Dir)
		if err != nil {
			return nil, err, true
		}
		var info os.FileInfo
		if dir != "" {
			// Opening "." checks read and search access without changing the working directory.
			f, err := os.OpenInRoot(dir, ".")
			if err != nil {
				return nil, err, true
			}
			info, err = f.Stat()
			closeErr := f.Close()
			if err != nil {
				return nil, err, true
			}
			if closeErr != nil {
				return nil, closeErr, true
			}
			if err := checkProjectDir(dir); err != nil {
				return nil, err, true
			}
		}
		name := strings.TrimSpace(p.Name)
		if name == "" && dir != "" {
			name = filepath.Base(dir)
		}
		if name == "" {
			return nil, errors.New("a project needs a name or a directory"), true
		}
		for {
			d.mu.Lock()
			projects := slices.Clone(d.projects)
			d.mu.Unlock()
			var existing proto.Project
			for _, pr := range projects {
				if dir == "" || pr.Dir == "" {
					continue
				}
				if pr.Dir == dir {
					existing = pr
					break
				}
				if old, err := os.Stat(pr.Dir); err == nil && os.SameFile(info, old) {
					existing = pr
					break
				}
			}
			d.mu.Lock()
			// Filesystem probes can block on a share; retry if projects changed meanwhile.
			if !slices.Equal(projects, d.projects) {
				d.mu.Unlock()
				continue
			}
			if existing.ID != "" {
				d.mu.Unlock()
				return existing, nil, true
			}
			pr := proto.Project{ID: newID(), Name: name, Dir: dir, Feishu: p.Feishu}
			d.projects = append(d.projects, pr)
			d.mu.Unlock()
			d.changed()
			return pr, nil, true
		}

	case "project.rename":
		var p proto.ProjectParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		name := strings.TrimSpace(p.Name)
		if name == "" {
			return nil, errors.New("a project needs a name"), true
		}
		d.mu.Lock()
		for i := range d.projects {
			if d.projects[i].ID == p.ID {
				d.projects[i].Name = name
			}
		}
		d.mu.Unlock()
		d.changed()
		return true, nil, true

	case "project.move":
		var p proto.MoveProjectParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		i := slices.IndexFunc(d.projects, func(pr proto.Project) bool { return pr.ID == p.ID })
		if i >= 0 {
			pr := d.projects[i]
			d.projects = slices.Delete(d.projects, i, i+1)
			j := max(0, min(p.Index, len(d.projects)))
			d.projects = slices.Insert(d.projects, j, pr)
		}
		d.mu.Unlock()
		d.changed()
		return true, nil, true

	case "project.close":
		var p proto.IDParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		var ids []string
		for _, s := range d.sessions {
			if s.project == p.ID {
				ids = append(ids, s.id)
			}
		}
		d.projects = slices.DeleteFunc(d.projects, func(pr proto.Project) bool { return pr.ID == p.ID })
		d.mu.Unlock()
		for _, id := range ids {
			d.removeSession(id)
		}
		d.changed()
		return true, nil, true

	case "git.changes", "git.file", "git.diff":
		var p proto.GitParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		switch method {
		case "git.changes":
			res, err := d.gitChanges(p)
			return res, err, true
		case "git.file":
			res, err := d.gitText(p)
			return res, err, true
		}
		res, err := d.gitPatch(p)
		return res, err, true

	case "git.revert":
		var p proto.GitWriteParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.gitRevert(p)
		return res, err, true

	case "fs.list":
		var p proto.FSListParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := fsList(p)
		return res, err, true

	case "fs.create":
		var p proto.FSCreateParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return nil, d.fsCreate(p), true

	case "fs.rename":
		var p proto.FSRenameParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return nil, d.fsRename(p), true

	case "fs.delete":
		var p proto.FSDeleteParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return nil, d.fsDelete(p), true

	case "fs.stat":
		var p proto.FSStatParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return fsStat(p), nil, true

	case "fs.read":
		var p proto.FSReadParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := fsRead(p)
		return res, err, true

	case "fs.write":
		var p proto.FSWriteParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return nil, d.fsWrite(p), true

	case "fs.home":
		return fsHome(), nil, true

	case "paste.text":
		var p proto.PasteTextParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		pane := d.findPane(p.Pane)
		if pane == nil {
			return nil, os.ErrNotExist, true
		}
		pane.writeRelative(p.Text, p.Dir)
		return nil, nil, true

	case "paste.file":
		var p proto.PasteFileParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := pasteFile(p)
		return res, err, true

	case "host.info":
		return remote.LocalInfo(""), nil, true

	case "clients":
		return d.clientList(), nil, true
	}
	return nil, nil, false
}

// browseGrace is how long hylad waits for the app's answer to a browser
// call past the call's own timeout: what the page does may take a while,
// and the app waits on the page.
const browseGrace = 30 * time.Second

// browse has the app do something on a browser pane's page, which lives
// in the app, not in hylad, and waits for its answer. Every subscriber
// is asked: one that shows the pane answers with the page's result, the
// others why they can't; the first result wins, else the first refusal.
func (d *Daemon) browse(c *controlConn, s *pane, p proto.BrowserParams) (any, error) {
	s.mu.Lock()
	id, browser := s.info.ID, s.info.Browser()
	s.mu.Unlock()
	if !browser {
		return nil, fmt.Errorf("pane %s is a terminal, not a browser", id)
	}
	d.mu.Lock()
	n := len(d.subs)
	if n == 0 {
		d.mu.Unlock()
		return nil, errors.New("the app is not open: a browser pane's page lives in it")
	}
	if d.asks == nil {
		d.asks = map[int64]chan proto.BrowserAnswer{}
	}
	d.lastAsk++
	req := d.lastAsk
	ch := make(chan proto.BrowserAnswer, n)
	d.asks[req] = ch
	for sub := range d.subs {
		sub.event(proto.Message{Event: "browser", Browser: &proto.BrowserRequest{Req: req, Pane: id, BrowserParams: p}})
	}
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		delete(d.asks, req)
		d.mu.Unlock()
	}()
	t := time.NewTimer(time.Duration(p.Timeout)*time.Millisecond + browseGrace)
	defer t.Stop()
	var refused error
	for range n {
		select {
		case a := <-ch:
			if a.Error == "" {
				if a.Result == nil {
					a.Result = &proto.BrowserResult{}
				}
				return a.Result, nil
			}
			if refused == nil {
				refused = errors.New(a.Error)
			}
		case <-t.C:
			return nil, errors.New("the app did not answer")
		case <-c.done:
			return nil, errors.New("canceled")
		case <-d.quit:
			return nil, errors.New("hylad exited")
		}
	}
	return nil, refused
}
