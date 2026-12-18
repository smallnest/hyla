package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hyla/internal/plugins/manifest"
	"hyla/internal/profile"
	"hyla/internal/proto"
	"hyla/internal/remote"
)

// callProfile serves the profile RPCs: saving the current state, listing,
// inspecting, loading and managing profiles. A load is applied by the
// daemon because it replaces live sessions and the files the app and daemon
// read, in one transaction with a restore point.
func (d *Daemon) callProfile(method string, raw json.RawMessage) (any, error, bool) {
	switch method {
	case "profile.list":
		list, err := profile.List()
		return profile.ListResult{Profiles: list}, err, true

	case "profile.inspect":
		var p profile.Source
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.profileInspect(p)
		return res, err, true

	case "profile.save":
		var p profile.SaveParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.profileSave(p)
		return res, err, true

	case "profile.load":
		var p profile.LoadParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.profileLoad(p.Source)
		return res, err, true

	case "profile.previous":
		res, err := d.profileLoadPrevious()
		return res, err, true

	case "profile.import":
		var p profile.ImportParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		meta, err := profile.Import(p.Path, p.Name, p.Overwrite)
		return meta, err, true

	case "profile.export":
		var p profile.ExportParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, profile.Export(p.Name, p.Path, p.Overwrite), true

	case "profile.rename":
		var p profile.RenameParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, profile.Rename(p.From, p.To), true

	case "profile.delete":
		var p profile.DeleteParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return true, profile.Delete(p.Name), true
	}
	return nil, nil, false
}

// profileInspect reads a profile without applying it, and warns about
// resources on this machine it names but cannot find.
func (d *Daemon) profileInspect(src profile.Source) (profile.InspectResult, error) {
	f, path, err := profile.LoadSource(src.Name, src.Path)
	if err != nil {
		return profile.InspectResult{}, err
	}
	name := src.Name
	if name == "" {
		name = f.Name
	}
	res := profile.InspectResult{Summary: f.Summary(name, path)}
	res.Running = d.runningPanes()
	res.Warnings = d.profileWarnings(f)
	if _, err := os.Stat(profile.PreviousPath()); err == nil {
		res.PreviousAvailable = true
	}
	return res, nil
}

func (d *Daemon) profileWarnings(f *profile.File) []string {
	var out []string
	for _, l := range f.Settings.Listen {
		if _, err := remote.ParseListen(l); err != nil {
			out = append(out, fmt.Sprintf("listen %q: %v", l, err))
		}
	}
	installed := map[string]manifest.InstalledPlugin{}
	if list, err := d.pluginStore().Discover(); err == nil {
		for _, p := range list {
			installed[p.Entry.ID] = p
		}
	}
	for _, s := range f.Daemon.Sessions {
		for _, p := range s.Panes {
			if p.Dir != "" {
				if st, err := os.Stat(p.Dir); err != nil || !st.IsDir() {
					out = append(out, fmt.Sprintf("pane %s: directory does not exist: %s", p.ID, p.Dir))
				}
			}
			if p.Plugin != "" && !pluginAvailableFor(f, p.Plugin, installed) {
				out = append(out, fmt.Sprintf("pane %s: plugin %s is not installed or is disabled", p.ID, p.Plugin))
			}
		}
	}
	return out
}

// runningPanes counts the local panes whose program is running now, which
// a load ends.
func (d *Daemon) runningPanes() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, s := range d.sessions {
		for _, p := range s.panes {
			p.mu.Lock()
			if p.info.Process != "" || p.info.Status == proto.Working || p.info.Status == proto.Waiting {
				n++
			}
			p.mu.Unlock()
		}
	}
	return n
}

// pluginAvailableFor reports whether the plugin will be installed and
// enabled after f is loaded: availability comes from this machine, while
// the enabled state comes from the profile's registry when it names one.
func pluginAvailableFor(f *profile.File, id string, installed map[string]manifest.InstalledPlugin) bool {
	cur, ok := installed[id]
	if !ok {
		if manifest.IsBuiltin(id) {
			cur = manifest.InstalledPlugin{Entry: manifest.RegistryEntry{ID: id, Enabled: true}, Builtin: true}
		} else {
			return false
		}
	}
	if cur.LoadError != "" || cur.Entry.PendingInstall {
		return false
	}
	enabled := cur.Entry.Enabled
	if f.Plugins.Registry != nil {
		if e, named := f.Plugins.Registry.Plugins[id]; named {
			enabled = e.Enabled
		}
	}
	return enabled
}

// profileSave captures the current files and session skeleton and writes
// them to a managed name or a local path.
func (d *Daemon) profileSave(p profile.SaveParams) (profile.Summary, error) {
	if p.Name == "" && p.Path == "" {
		return profile.Summary{}, errors.New("profile save needs a name or a path")
	}
	name := p.Name
	if name == "" {
		name = profile.NameFromPath(p.Path)
	}
	d.profileMu.Lock()
	defer d.profileMu.Unlock()
	f, err := d.captureCurrent(name)
	if err != nil {
		return profile.Summary{}, err
	}
	if p.Path != "" {
		if err := profile.WriteTo(p.Path, f, p.Overwrite); err != nil {
			return profile.Summary{}, err
		}
		return f.Summary(name, p.Path), nil
	}
	if err := profile.SaveManaged(name, f, p.Overwrite); err != nil {
		return profile.Summary{}, err
	}
	path, _ := profile.ManagedPath(name)
	return f.Summary(name, path), nil
}

func (d *Daemon) profileLoad(src profile.Source) (profile.LoadResult, error) {
	f, path, err := profile.LoadSource(src.Name, src.Path)
	if err != nil {
		return profile.LoadResult{}, err
	}
	name := src.Name
	if name == "" {
		name = f.Name
	}
	return d.applyProfile(f, name, path, false)
}

func (d *Daemon) profileLoadPrevious() (profile.LoadResult, error) {
	f, err := profile.ReadPrevious()
	if err != nil {
		return profile.LoadResult{}, err
	}
	return d.applyProfile(f, "previous", profile.PreviousPath(), true)
}

// applyProfile replaces the local files and the daemon's sessions with f.
// The state before the load is kept as the previous restore point; any
// failure rolls back the files, the plugin runtime and the sessions the
// load closed.
func (d *Daemon) applyProfile(f *profile.File, name, path string, previous bool) (profile.LoadResult, error) {
	if err := f.Validate(); err != nil {
		return profile.LoadResult{}, err
	}
	d.profileMu.Lock()
	defer d.profileMu.Unlock()

	store := d.pluginStore()
	cur, err := d.captureCurrent("previous")
	if err != nil {
		return profile.LoadResult{}, err
	}
	oldPrevious, oldPrevErr := os.ReadFile(profile.PreviousPath())
	if err := profile.WritePrevious(cur); err != nil {
		return profile.LoadResult{}, fmt.Errorf("keep previous state: %w", err)
	}
	oldClosed := false
	rollback := func() {
		_ = profile.ApplyFiles(store, cur)
		_ = d.reloadPluginsForProfile(false)
		d.restartFeishu(false)
		if oldClosed {
			d.rebuildCurrentSessions(cur)
		}
		// A failed load must not clobber the restore point that existed
		// before it.
		if oldPrevErr == nil {
			_ = os.WriteFile(profile.PreviousPath(), oldPrevious, 0o600)
		} else if os.IsNotExist(oldPrevErr) {
			_ = os.Remove(profile.PreviousPath())
		}
	}
	// End the current sessions before starting the profile's, so an agent
	// conversation is never resumed beside the process that still runs it.
	oldIDs := d.closeCurrentSessions()
	oldClosed = true
	// Settings and plugins come before the new panes, so scripts, resume
	// commands and plugin availability match the profile. Preferences wait
	// until the sessions are built, so the old app state cannot save over
	// them while startup is in flight.
	if err := profile.ApplySettings(f); err != nil {
		rollback()
		return profile.LoadResult{}, err
	}
	if err := profile.ApplyPluginsState(store, f); err != nil {
		rollback()
		return profile.LoadResult{}, err
	}
	if err := d.reloadPluginsForProfile(false); err != nil {
		rollback()
		return profile.LoadResult{}, err
	}
	d.restartFeishu(false)
	warnings := d.profileWarnings(f)
	newSessions, newPanes, buildWarnings, err := d.buildProfileSessions(f.Daemon)
	warnings = append(warnings, buildWarnings...)
	if err != nil {
		rollback()
		return profile.LoadResult{}, err
	}
	if err := profile.ApplyPrefs(f); err != nil {
		closeBuilt(newSessions)
		rollback()
		return profile.LoadResult{}, err
	}
	// Success: clear old scrollback histories, make the new panes normal
	// closable panes, and install the profile's sessions.
	clearHistoryFiles(d.dir)
	for _, p := range newPanes {
		p.mu.Lock()
		p.silentEnd = false
		p.mu.Unlock()
	}
	d.installSessions(f.Daemon.Projects, newSessions, newPanes)
	for _, id := range oldIDs {
		d.removeContextBoard(id)
	}
	// The profile notice goes first, so the app reloads prefs and settings
	// before the new state arrives and it selects a session (which saves
	// prefs back). The state and plugin notices follow in order.
	d.mu.Lock()
	st := d.stateLocked()
	d.broadcastLocked(proto.Message{Event: "profile"})
	d.broadcastLocked(proto.Message{Event: "state", State: &st})
	d.broadcastLocked(proto.Message{Event: "plugin.reload"})
	d.mu.Unlock()
	d.changed()
	d.saveState()
	res := profile.LoadResult{
		Name: name, Path: path,
		Projects: len(f.Daemon.Projects), Sessions: len(newSessions), Panes: len(newPanes),
		Warnings: warnings, Previous: previous,
	}
	d.log.Printf("profile %q loaded: %d sessions, %d panes", name, res.Sessions, res.Panes)
	return res, nil
}

func (d *Daemon) captureCurrent(name string) (*profile.File, error) {
	s, feishu, p, plugins, err := profile.CaptureFiles(d.pluginStore())
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	daemon := d.snapshotLocked()
	d.mu.Unlock()
	daemon.Ended = nil
	f := &profile.File{
		Version: profile.Version, Name: name, SavedAt: time.Now().UnixMilli(),
		Settings: s, Feishu: feishu, Prefs: p, Plugins: plugins, Daemon: daemon,
	}
	return f, nil
}

func closeBuilt(sessions []*session) {
	for _, s := range sessions {
		for _, p := range s.panes {
			p.close()
		}
	}
}

// buildProfileSessions creates the panes of target before any current
// session is closed, so a startup failure leaves the old state untouched.
func (d *Daemon) buildProfileSessions(target profile.Daemon) ([]*session, map[string]*pane, []string, error) {
	var (
		sessions []*session
		panes    = map[string]*pane{}
		warnings []string
	)
	fail := func(err error) ([]*session, map[string]*pane, []string, error) {
		closeBuilt(sessions)
		for _, p := range panes {
			p.close()
		}
		return nil, nil, nil, err
	}
	now := time.Now().UnixMilli()
	for _, ss := range target.Sessions {
		s := &session{
			id: ss.ID, project: ss.Project, name: ss.Name, agentNamed: ss.AgentNamed,
			created: ss.Created, focus: ss.Focus,
		}
		if s.created == 0 {
			s.created = now
		}
		for _, sp := range ss.Panes {
			p, warn, err := d.buildProfilePane(ss.ID, sp, now)
			if err != nil {
				// Include this one in the cleanup even though its session is
				// not appended yet.
				if p != nil {
					p.close()
				}
				return fail(fmt.Errorf("restore session %s pane %s: %w", ss.ID, sp.ID, err))
			}
			if warn != "" {
				warnings = append(warnings, warn)
			}
			s.panes = append(s.panes, p)
			panes[p.info.ID] = p
		}
		if len(s.panes) == 0 {
			return fail(fmt.Errorf("restore session %s: no pane could be restored", ss.ID))
		}
		s.layout = profile.LayoutFor(ss)
		if s.focus == "" || !slicesContainsPane(s.panes, panes[s.focus]) {
			s.focus = s.panes[0].info.ID
		}
		sessions = append(sessions, s)
	}
	return sessions, panes, warnings, nil
}

func slicesContainsPane(ps []*pane, want *pane) bool {
	for _, p := range ps {
		if p == want {
			return true
		}
	}
	return false
}

func (d *Daemon) buildProfilePane(sid string, sp profile.DaemonPane, now int64) (*pane, string, error) {
	p, shown, err := newSavedPane(d, sid, sp, now, false)
	if err != nil {
		return nil, "", err
	}
	p.silentEnd = true
	if shown {
		return p, "", nil
	}
	warning := ""
	if sp.Dir != "" {
		if st, serr := os.Stat(sp.Dir); serr != nil || !st.IsDir() {
			warning = fmt.Sprintf("pane %s: directory does not exist: %s", sp.ID, sp.Dir)
		}
	}
	if sp.Background {
		p.bg = newBackground("")
		p.info.Background = true
		return p, warning, nil
	}
	// Only an agent's conversation resumes. A plain shell starts again in
	// its directory; commands and programs that ran before do not.
	var command []string
	if sp.Agent != nil {
		command = d.pluginResumeCommand(sp.Agent, sp.Dir)
	}
	p.info.Dir = sp.Dir
	resumed := len(command) > 0
	err = p.startArgv(command, nil)
	if err != nil && resumed {
		d.log.Printf("resuming %s: %v", sp.ID, err)
		err = p.start(nil, nil)
	}
	if err != nil {
		p.close()
		return nil, "", err
	}
	p.dirty = true
	return p, warning, nil
}

// closeCurrentSessions ends the live sessions without noting them as ended
// or removing their histories, which a successful profile load replaces
// and a failed one restores.
func (d *Daemon) closeCurrentSessions() []string {
	d.mu.Lock()
	old := d.sessions
	d.sessions = nil
	d.panes = map[string]*pane{}
	var panes []*pane
	var ids []string
	for _, s := range old {
		ids = append(ids, s.id)
		for _, p := range s.panes {
			p.mu.Lock()
			p.silentEnd, p.closeWaits = true, true
			p.mu.Unlock()
			panes = append(panes, p)
		}
	}
	d.mu.Unlock()
	for _, p := range panes {
		p.close()
	}
	for _, s := range old {
		if d.log != nil {
			d.log.Printf("session %s closed", s.id)
		}
	}
	return ids
}

// rebuildCurrentSessions restores the sessions of cur after a failed load
// closed them, using their histories and the files rollback restored.
func (d *Daemon) rebuildCurrentSessions(cur *profile.File) {
	sessions := make([]*session, 0, len(cur.Daemon.Sessions))
	panes := map[string]*pane{}
	now := time.Now().UnixMilli()
	for _, ss := range cur.Daemon.Sessions {
		s := &session{
			id: ss.ID, project: ss.Project, name: ss.Name, agentNamed: ss.AgentNamed,
			created: ss.Created, focus: ss.Focus,
		}
		if s.created == 0 {
			s.created = now
		}
		for _, sp := range ss.Panes {
			if p := d.restorePane(ss.ID, sp); p != nil {
				s.panes = append(s.panes, p)
				panes[p.info.ID] = p
			}
		}
		if len(s.panes) == 0 {
			continue
		}
		s.layout = profile.LayoutFor(ss)
		if s.focus == "" || !slicesContainsPane(s.panes, panes[s.focus]) {
			s.focus = s.panes[0].info.ID
		}
		sessions = append(sessions, s)
	}
	d.installSessions(cur.Daemon.Projects, sessions, panes)
}

func (d *Daemon) installSessions(projects []proto.Project, sessions []*session, panes map[string]*pane) {
	d.mu.Lock()
	d.projects = append([]proto.Project(nil), projects...)
	d.sessions = sessions
	d.panes = panes
	empty := ""
	d.viewed.Store(&empty)
	d.mu.Unlock()
}

func clearHistoryFiles(dir string) {
	if entries, err := os.ReadDir(filepath.Join(dir, dirSessions)); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".vt") {
				_ = os.Remove(filepath.Join(dir, dirSessions, e.Name()))
			}
		}
	}
}

// reloadPluginsForProfile refreshes the daemon's plugin runtime from the
// plugin files now on disk.
func (d *Daemon) reloadPluginsForProfile(notify bool) error {
	snap, err := manifest.ApplyBase(d.pluginStore())
	if err != nil {
		return err
	}
	if d.plugins != nil {
		if err := d.plugins.ReloadWithPlugins(snap.Plugins); err != nil {
			return err
		}
		d.plugins.NotifyTopic("settings.changed", nil)
	}
	if notify {
		d.mu.Lock()
		d.broadcastLocked(proto.Message{Event: "plugin.reload"})
		d.mu.Unlock()
	}
	return nil
}
