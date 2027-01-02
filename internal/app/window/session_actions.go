package window

import (
	"hyla/internal/labels"

	"hyla/internal/paths"

	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"hyla/internal/app/host"
	"hyla/internal/client"
	"hyla/internal/proto"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/sidebar"
	"hyla/internal/ui/worktree"
	"hyla/locales"
)

type renameState struct {
	Renaming        string
	RenamingProject string
	RenameBuf       string
	RenameFramesF   int // the frames a rename has shown, as the sidebar counts them
}

// openDefaultProject shows the default project's latest session, and starts
// one in the home folder when it has none.
func (a *App) openDefaultProject() {
	for _, p := range a.St.Projects {
		if !p.Default {
			continue
		}
		var best *proto.Session
		for i := range a.St.Sessions {
			s := &a.St.Sessions[i]
			if s.Project != p.ID {
				continue
			}
			if best == nil || sidebar.SessionUpdated(s) > sidebar.SessionUpdated(best) {
				best = s
			}
		}
		if best != nil {
			a.selectSession(best.ID)
			return
		}
		a.SessionIn(paths.Home())
		return
	}
}

// SessionIn starts a session in a project, or in none's folder.
func (a *App) SessionIn(projectID string) {
	h := a.selectedHost()
	if projectID != "" {
		h = a.HostOf(projectID)
	}
	// ⌘T in an SSH or K8s terminal adds a machine or a pod, which opens
	// its terminal, as the project's own New Session does; a shell there
	// is no machine's.
	if projectID == "" && h == a.Local() {
		if cur := a.session(a.Selected); cur != nil && cur.Project != "" {
			if cur.Project == a.Prefs.SSHProject {
				a.AskSSHHost()
				return
			}
			if cur.Project == a.Prefs.K8sProject {
				a.AskK8sPod()
				return
			}
		}
	}
	a.NewSessionOn(h, projectID)
}

// NewSessionOn starts a session on a host, in a project of its, "" for
// the one of the session shown there, else the first.
func (a *App) NewSessionOn(h *host.Host, projectID string) {
	if h.Client == nil {
		return
	}
	// The SSH and K8s projects' New Session adds a machine or a pod,
	// which opens its terminal.
	if projectID != "" && projectID == a.Prefs.SSHProject {
		a.AskSSHHost()
		return
	}
	if projectID != "" && projectID == a.Prefs.K8sProject {
		a.AskK8sPod()
		return
	}
	p := proto.CreateParams{Project: projectID}
	if cur := a.session(a.Selected); cur != nil && a.HostOf(cur.ID) == h {
		if projectID == "" || cur.Project == projectID {
			p.Project, p.After = cur.Project, cur.ID
			if a.settingsIn.NewSessionDir == "current" {
				p.Dir = cur.FocusPane().WorkDir()
			}
		}
		p.Cols, p.Rows = cur.Cols, cur.Rows
	}
	home := paths.Home()
	if a.settingsIn.NewSessionDir == "home" {
		p.Dir = home
	}
	if p.Project == "" && len(a.ProjectsOf(h)) == 0 {
		p.Dir = home
	}
	a.create(h, p, "")
}

// create starts a session on a host, and shows it, opening the project
// expand in the sidebar.
func (a *App) create(h *host.Host, p proto.CreateParams, expand string) {
	cl := h.Client
	if cl == nil {
		return
	}
	go func() {
		var s proto.Session
		err := cl.Call("create", p, &s)
		a.UpdateNow(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			if expand != "" {
				delete(a.Prefs.Collapsed, expand)
			}
			// The state with it may come after the answer.
			a.addPending(h, s)
			a.selectSession(s.ID)
		})
	}()
}

// addPending puts a session just created into the state until its host's
// comes with it.
func (a *App) addPending(h *host.Host, s proto.Session) {
	if a.session(s.ID) != nil {
		return
	}
	a.St.Sessions = append(a.St.Sessions, s)
	if a.project(s.Project) == nil {
		a.St.Projects = append(a.St.Projects, proto.Project{ID: s.Project, Name: labels.DirName(s.Dir), Dir: s.Dir})
	}
	a.changed(sessionsChanged)
}

// OpenProjectDialog asks for a folder, and starts a session there, in its
// project: of this machine, with the system's dialog, else, with hosts,
// of any machine, with the app's picker, from the shown session's.
func (a *App) OpenProjectDialog() {
	h := a.Local()
	if h.Client == nil {
		return
	}
	win := a.Win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: locales.OpenProjectTitle(), Directory: true, ButtonLabel: locales.CommonOpen(),
			Message: locales.OpenProjectMessage(),
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.UpdateNow(func() { a.openProjectAt(h, paths[0]) })
	}()
}

// openProjectAt starts a session in a folder of a host, in its project.
func (a *App) openProjectAt(h *host.Host, dir string) {
	cl, local := h.Client, true
	if cl == nil {
		return
	}
	go a.openProjectDirs(h, cl, []string{dir}, local)
}

// openProjectDirs runs off the UI thread with the host and client captured.
func (a *App) openProjectDirs(h *host.Host, cl *client.Client, dirs []string, local bool) {
	seen := map[string]bool{}
	var errs []error
	for _, dir := range dirs {
		// Remote paths are validated by their host, not this machine's path rules.
		if local && !filepath.IsAbs(dir) {
			errs = append(errs, fmt.Errorf("not an absolute directory: %s", dir))
			continue
		}
		var p proto.Project
		if err := cl.Call("project.create", proto.ProjectParams{Dir: dir}, &p); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dir, err))
			continue
		}
		if seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		var s proto.Session
		if err := cl.Call("create", proto.CreateParams{Project: p.ID, Dir: dir}, &s); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dir, err))
			continue
		}
		a.UpdateNow(func() {
			if h.Client != cl {
				return
			}
			delete(a.Prefs.Collapsed, p.ID)
			if a.project(p.ID) == nil {
				a.St.Projects = append(a.St.Projects, p)
			}
			a.addPending(h, s)
			a.selectSession(s.ID)
		})
	}
	if err := errors.Join(errs...); err != nil {
		a.UpdateNow(func() {
			if h.Client == cl {
				a.toast(err.Error())
			}
		})
	}
}

// busy reports whether closing a session would end a program the user may
// care about: anything but the shell at its prompt.
func busy(s *proto.Session) bool {
	return s.Status != proto.Exited && s.Process != ""
}

func (a *App) CloseSession(id string, ask bool) {
	s := a.session(id)
	if s == nil {
		return
	}
	if ask && s.Worktree != nil && a.HostOf(id).Client != nil {
		worktree.AskCloseSession(a, id)
		return
	}
	if ask && a.settingsIn.ConfirmClose && busy(s) {
		name := s.DisplayName(a.settingsIn.SessionName)
		a.Confirm = &confirm.Ask{
			Open:    true,
			Title:   locales.ConfirmCloseTitle(name),
			Detail:  locales.ConfirmCloseSessionDetail(s.Process),
			Action:  locales.ActionCloseSession(),
			Destroy: true,
			Run:     func() { a.CloseSession(id, false) },
		}
		return
	}
	a.EndSession(id, proto.CloseParams{ID: id})
}

// EndSession closes a session, as p says, without asking.
func (a *App) EndSession(id string, p proto.CloseParams) {
	s := a.session(id)
	if s == nil {
		return
	}
	h := a.HostOf(id)
	if id == a.Selected {
		// The next session takes its place, else the one before.
		ids := sidebar.VisibleOrder(a.order())
		i := slices.Index(ids, id)
		next := ""
		if i >= 0 && i+1 < len(ids) {
			next = ids[i+1]
		} else if i > 0 {
			next = ids[i-1]
		}
		if next != "" {
			a.selectSession(next)
		} else {
			a.Selected = ""
			a.changed(selectionChanged)
		}
	}
	for _, p := range s.Panes {
		a.Terms.Drop(p.ID)
	}
	a.St.Sessions = slices.DeleteFunc(a.St.Sessions, func(x proto.Session) bool { return x.ID == id })
	a.changed(sessionsChanged)
	a.callOn(h, "close", p, nil)
}

// CloseAllSessions closes every session of a group, leaving its
// project, once the user confirmed it: what runs in them ends with
// them. The ids are gathered first: closing moves the state the
// group's sessions point into.
func (a *App) CloseAllSessions(g sidebar.Group) {
	for _, id := range slices.Clone(g.Sessions) {
		a.CloseSession(id, false)
	}
}

func (a *App) RestartSession(id string) {
	a.Call(id, "restart", proto.IDParams{ID: id}, nil)
}

func (a *App) StartRename(id string) {
	s := a.session(id)
	if s == nil {
		return
	}
	a.Renaming, a.RenamingProject, a.RenameBuf = id, "", s.DisplayName(a.settingsIn.SessionName)
	a.RenameFramesF = 0
}

func (a *App) CommitRename() {
	id, name := a.Renaming, strings.TrimSpace(a.RenameBuf)
	a.Renaming = ""
	s := a.session(id)
	if s == nil || name == s.DisplayName(a.settingsIn.SessionName) {
		a.focusTerminal()
		return
	}
	s.Name = name // at once; the daemon's state follows
	a.Call(id, "rename", proto.RenameParams{ID: id, Name: name}, nil)
	a.focusTerminal()
	a.UpdateTitle()
}

func (a *App) StartProjectRename(id string) {
	for _, p := range a.St.Projects {
		if p.ID == id {
			a.Renaming, a.RenamingProject, a.RenameBuf = "", id, p.Name
			a.RenameFramesF = 0
		}
	}
}

func (a *App) CommitProjectRename() {
	id, name := a.RenamingProject, strings.TrimSpace(a.RenameBuf)
	a.RenamingProject = ""
	for i := range a.St.Projects {
		if p := &a.St.Projects[i]; p.ID == id && name != "" && name != p.Name {
			p.Name = name // at once; the daemon's state follows
			a.Call(id, "project.rename", proto.ProjectParams{ID: id, Name: name}, nil)
		}
	}
	a.focusTerminal()
}

func (a *App) moveSession(id, project string) {
	if s := a.session(id); s != nil {
		s.Project = project
	}
	a.Call(id, "move", proto.MoveParams{ID: id, Project: project, Index: -1}, nil)
}

func (a *App) selectOffset(d int) {
	ids := sidebar.VisibleOrder(a.order())
	if len(ids) == 0 {
		return
	}
	i := slices.Index(ids, a.Selected)
	if i < 0 {
		i = 0
	} else {
		i = (i + d + len(ids)) % len(ids)
	}
	a.selectSession(ids[i])
}

// jumpTo goes to the next session that want takes, after the one shown,
// in the sidebar's order, opening its project, and reports whether there
// was one.
func (a *App) jumpTo(want func(*proto.Session) bool) bool {
	var ids []string
	for _, g := range sidebar.Groups(a.order()) {
		ids = append(ids, g.Sessions...)
	}
	i := slices.Index(ids, a.Selected)
	for k := 1; k <= len(ids); k++ {
		id := ids[(i+k+len(ids))%len(ids)]
		if s := a.session(id); s != nil && id != a.Selected && want(s) {
			delete(a.Prefs.Collapsed, s.Project)
			a.selectSession(id)
			return true
		}
	}
	return false
}

// jumpToAttention goes to the next session that needs the user, after the
// one shown, else to the next with something unseen.
func (a *App) jumpToAttention() {
	if a.jumpTo(func(s *proto.Session) bool { return s.Status == proto.Waiting }) ||
		a.jumpTo(func(s *proto.Session) bool { return s.Unread }) {
		return
	}
	a.toast(locales.ToastNothingNeedsYou())
}

func (a *App) ToggleSidebar() {
	a.Prefs.SidebarHidden = !a.Prefs.SidebarHidden
	a.savePrefs()
}

func (a *App) toggleProject(id string) {
	a.Prefs.Collapsed[id] = !a.Prefs.Collapsed[id]
	if !a.Prefs.Collapsed[id] {
		delete(a.Prefs.Collapsed, id)
	}
	a.savePrefs()
}

// allProjectsCollapsed reports whether every group the sidebar lists by
// project is folded.
func (a *App) allProjectsCollapsed() bool {
	gs := sidebar.Groups(a.order())
	shown := 0
	for _, g := range gs {
		if sidebar.Hidden(a.order(), g) {
			continue
		}
		shown++
		if !sidebar.Collapsed(a.order(), g) {
			return false
		}
	}
	return shown > 0
}

// ToggleAllProjects folds every group the sidebar lists by project, or
// unfolds them all unless all are folded, so that one press always shows
// a change.
func (a *App) ToggleAllProjects() {
	collapse := !a.allProjectsCollapsed()
	for _, g := range sidebar.Groups(a.order()) {
		if sidebar.Hidden(a.order(), g) {
			continue
		}
		if collapse {
			a.Prefs.Collapsed[g.Key()] = true
			continue
		}
		delete(a.Prefs.Collapsed, g.Key())
	}
	a.savePrefs()
}

func (a *App) hideProject(id string) {
	if id == "" || id == a.Prefs.SSHProject || id == a.Prefs.K8sProject {
		return
	}
	a.Prefs.HiddenProjects[id] = true
	delete(a.Prefs.Collapsed, id)
	a.savePrefs()
	a.UndoSays(locales.SidebarProjectHidden(sidebar.ProjectName(a.order(), id)), func() {
		a.unhideProject(id)
	})
}

func (a *App) unhideProject(id string) {
	if !a.Prefs.HiddenProjects[id] {
		return
	}
	delete(a.Prefs.HiddenProjects, id)
	a.savePrefs()
}
