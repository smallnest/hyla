package window

import (
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/actions"
	"hyla/internal/adblock"
	"hyla/internal/app/favicon"
	"hyla/internal/app/filepane"
	"hyla/internal/app/host"
	"hyla/internal/app/paneinfo"
	"hyla/internal/app/quit"
	configsync "hyla/internal/app/sync"
	"hyla/internal/client"
	"hyla/internal/proto"
	"hyla/internal/remote"
	"hyla/internal/remotedesktop"
	"hyla/internal/settings"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/layout"
	"hyla/internal/ui/marks"
	"hyla/internal/ui/mdeditor"
	"hyla/internal/ui/panes"
	"hyla/internal/ui/petme"
	uisettings "hyla/internal/ui/settings"
	"hyla/internal/ui/side"
	"hyla/internal/ui/sidebar"
	"hyla/internal/ui/sidebarview"
	"hyla/internal/ui/style"
	"hyla/internal/ui/subagentsview"
	"hyla/internal/ui/webpane"
	"hyla/locales"
)

func init() { proto.SetDevFunc(mygo.IsDev) }

// interactionState groups pointer hover, drag-and-drop, wheel claim, peek,
// and session-switch animation state owned by the main window.
type interactionState struct {
	SplitDrag struct { // the split whose divider is dragged
		session, split string
		ratio          float64 // where the pointer puts it, past its bounds
	}
	SideDrag float32 // the width as a drag of the sidebar's edge began

	// Focus follows the mouse: the pane the pointer went into, and where
	// the pointer was last over a pane, in the window.
	HoverPaneID  string
	HoverAtPoint [2]float32
	// claims are the wheel's rests in each pane, of which the last tells
	// its host the user is there (claimWhenRest). claimMu guards them: the
	// wheel's callback and the frame that drops a pane both reach them, on
	// their own goroutines.
	claimMu sync.Mutex
	Claims  map[string]*claimWait

	// Panes dragged: the zone last under the pointer, the pane whose
	// drop preview shows and since when, and the panes just moved, which
	// spring in.
	LastDropZone panes.Zone
	PreviewPane  string
	// dragAt is the row a drag last hovered, and dragAfter the side of it
	// a drop lands on: a project's, a session's, a machine's or a pod's.
	DragAtAddr    string // the row an insertion line last showed
	DragAfterSide bool   // the side of it the line shows
	PreviewAt     time.Time
	// previewDrawn tells that the frame built a drop preview, which a
	// frame that builds none clears.
	PreviewDrawn     bool
	ArrivedPanes     map[string]bool
	Peek             peek       // the image a path Command hovers shows
	SidebarArt       sidebarArt // the picture behind the sidebar
	PaneArtimage     sidebarArt // the picture in the terminals
	ShownSessionID   string
	SwitchInState    bool
	SwitchFromMotion ui.Motion
	SwitchAtTime     time.Time
}

// App is the app's state. It lives on the main thread: other goroutines
// change it through Window.Update.
type App struct {
	// win is the main window, and winOpen whether it is open: closed, it
	// still takes the updates of Window.Update, which run without it.
	Win     *mygo.Window
	WinOpen bool
	Tray    *mygo.Tray // the icon in the menu bar or notification area, while it shows

	// hosts are the hylads the app shows, this machine's first; st is
	// what they hold, each host's sessions and projects after the one's
	// before, and owner the host of each session, pane and project.
	Machines []*host.Host // this machine and the others
	Owner    map[string]*host.Host
	St       proto.State
	Loaded   bool // a state came

	Prefs           prefs
	settingsIn      settings.Settings // the user's settings: Settings' controls edit it
	Applied         settings.Settings // set, as last applied and saved
	SetWin          *mygo.Window      // the Settings window, while open
	openSettingsWin func(content any) // test hook replacing mygo.NewWindow in openSettings
	Ss              uisettings.State
	Selected        string
	Terms           map[string]*termEntry
	Webs            map[string]*webpane.Entry             // browser panes' pages, by pane
	Files           filepane.Panes                        // file panes' files, by pane
	mdPanes         map[string]*mdeditor.State            // Markdown editor state for Markdown file panes, by pane
	rdBridges       map[string]*remotedesktop.LocalBridge // BeaconTower remote desktop local bridges, by host name
	Ads             adblock.State                         // what their pages block
	IconsCache      favicon.Cache                         // and the icons they show
	Lru             []string
	Refs            map[string]*ui.Handle // panes' terminals, and splits, by id
	Focus           map[string]string     // the pane the user is in, by session
	// PaneChatMap are the panes the palette gave their session's chat in
	// their terminal's place (toggleChat).
	PaneChatMap map[string]bool

	Active     bool
	focused    bool                    // whether the app is in front, as Focused answers
	Statuses   map[string]proto.Status // as last seen, for notifications
	Agents     map[string]string       // the agent each session ran, as last seen
	Names      map[string]string       // what each session was called, as last seen
	Pet        petme.State             // Hyla the frog, on the window's top edge
	PetSetView *petme.View             // the Codex pet it shows where it is no frog
	PetList    petme.List              // the pets the settings may show, as last read
	petsGen    int                     // the pets installed or removed, which a list reads again
	// idleTime tells how long the user has not used the machine's keyboard
	// or mouse (mygo.Power.IdleTime), 0 when the system does not tell; nil
	// in tests.
	IdleTime func() time.Duration

	configsync.State // this machine's configuration, kept with the others'

	ChromeState layout.Chrome // where the sidebar's animation puts things
	Bar         ui.TitleBar   // the window's title bar, as the frame drew it

	Find         findState
	PendingToast string
	// undoMessage and undoAction are the last removal's words, and what puts
	// back what it took away, as the toast's Undo does: a host, an SSH
	// machine or a pod.
	UndoMessage string
	UndoAction  func()
	// later are actions that change what the view is building, run once
	// it is built.
	Later []func()

	// from is the host whose program asked for the action being run (hyla
	// do), nil for the user's.
	From     *host.Host
	mainHook func(func()) // test-only hook to pump Main(fn) callbacks without a window
	// updHook is a test's window: it keeps Update's callbacks, which the
	// test runs and draws after, as a window's loop does.
	updHook  *updQueue
	testPump *eventPump
	Side    side.State // the side panel, beside a session's panes
	// info is what the Info views read, by pane (info.go).
	Info paneinfo.Panes
	// Subagents is what the side panel's Subagents view shows, of the
	// session it shows (subagents.go), and what a subagents pane shows of
	// its session (subagents_pane.go).
	Subagents *subagentsview.Info

	// quitting is set while the quit quit-ends-sessions makes ends the
	// sessions, either while it asks or once its answer does.
	quitting bool
	// quittingApp tells that the app is leaving, which closes the quick
	// terminal's window rather than hiding it (quick.go); quitTimer
	// leaves even a quit that does not finish.
	quittingApp bool
	quitTimer   *time.Timer
	quick       quickTerm // the terminal the global shortcut drops down

	CopyText string

	modalState
	renameState
	interactionState
	pluginHostState
	rec winRecState
}

// updQueue is a test window's queue of updates.
type updQueue struct {
	mu sync.Mutex
	fn []func()
}

func (q *updQueue) push(fn func()) {
	q.mu.Lock()
	q.fn = append(q.fn, fn)
	q.mu.Unlock()
}

// take is the next update, if one is due within d.
func (q *updQueue) take(d time.Duration) (func(), bool) {
	deadline := time.Now().Add(d)
	for {
		q.mu.Lock()
		if len(q.fn) > 0 {
			fn := q.fn[0]
			q.fn = q.fn[1:]
			q.mu.Unlock()
			return fn, true
		}
		q.mu.Unlock()
		if time.Now().After(deadline) {
			return nil, false
		}
		time.Sleep(time.Millisecond)
	}
}

// settle runs and drops the updates due now, as a window's loop runs them in
// the frame that comes, for a test's host, whose answers land when they
// come, before its frames.
func (q *updQueue) settle() []func() {
	q.mu.Lock()
	defer q.mu.Unlock()
	fns := q.fn
	q.fn = nil
	return fns
}

// eventPump serializes Update/UpdateNow/main callbacks onto the test goroutine
// in headless tests that have no native mygo.Window event loop.
type eventPump struct {
	mu      sync.Mutex
	queue   []func()
	notify  chan struct{}
	closed  bool
	running bool
}

func newEventPump() *eventPump {
	return &eventPump{notify: make(chan struct{}, 1)}
}

func (p *eventPump) enqueue(fn func()) {
	if fn == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.queue = append(p.queue, fn)
	p.mu.Unlock()
	select {
	case p.notify <- struct{}{}:
	default:
	}
}

func (p *eventPump) drain() int {
	p.mu.Lock()
	if p.running || p.closed {
		p.mu.Unlock()
		return 0
	}
	p.running = true
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.running = false
		p.mu.Unlock()
	}()

	ran := 0
	for {
		p.mu.Lock()
		if p.closed || len(p.queue) == 0 {
			p.mu.Unlock()
			return ran
		}
		batch := p.queue
		p.queue = nil
		p.mu.Unlock()
		for _, fn := range batch {
			fn()
			ran++
		}
	}
}

func (p *eventPump) close() {
	p.mu.Lock()
	p.closed = true
	p.queue = nil
	p.mu.Unlock()
}

func newApp() *App {
	a := &App{
		Terms:            map[string]*termEntry{},
		Webs:             map[string]*webpane.Entry{},
		Statuses:         map[string]proto.Status{},
		Agents:           map[string]string{},
		Names:            map[string]string{},
		Active:           true,
		focused:          true,
		Refs:             map[string]*ui.Handle{},
		Focus:            map[string]string{},
		interactionState: interactionState{ArrivedPanes: map[string]bool{}},
		pluginHostState:  pluginHostState{quitCh: make(chan struct{})},
	}
	a.loadPrefs()
	// The logos the user gave the agents Hyla has none for, as the
	// sidebar draws them.
	marks.LoadUserMarks(marks.MarksDir())
	// Preload Layer 1 plugin actions and washes before settings.Load() checks
	// background / keybind validity so restarts never trigger false problems.
	snap := preloadPluginBaseWithSnap(consumePreseededPluginSnapshot())
	a.settingsIn = settings.Load()
	remote.SetRelay(a.settingsIn.TailcatRelay)
	applied.Lock()
	applied.s = a.settingsIn
	applied.Unlock()
	style.SetTextScale(appTextScale(a.settingsIn))
	a.Ss.Problems = settings.Problems()
	a.Applied = a.settingsIn.Clone()
	a.Selected = a.Prefs.Selected
	a.Machines = []*host.Host{{Conn: host.StateConnecting}}
	a.initPlugins(snap)
	return a
}

// Update runs fn on the main thread, and draws.
func (a *App) Update(fn func()) {
	if a.updHook != nil {
		a.updHook.push(fn)
		return
	}
	if a.Win != nil {
		a.Win.Update(fn)
		return
	}
	if a.SetWin != nil {
		a.SetWin.Update(fn)
		return
	}
	if a.testPump != nil {
		a.testPump.enqueue(fn)
	}
}

// UpdateNow runs fn on the main thread, and draws. It is Update, under
// the name the host link asks: its App names a session's Update too.
func (a *App) UpdateNow(fn func()) { a.Update(fn) }

// main runs fn on the main thread, and draws: a test's app, which has no
// window's loop, runs it as it comes.
func (a *App) main(fn func()) {
	if a.mainHook != nil {
		a.mainHook(fn)
		return
	}
	if a.Win != nil {
		a.UpdateNow(fn)
		return
	}
	if a.SetWin != nil {
		a.SetWin.Update(fn)
		return
	}
	if a.testPump != nil {
		a.testPump.enqueue(fn)
		return
	}
	fn()
}

// EventOf takes a message from a host's hylad.
func (a *App) EventOf(h *host.Host, cl *client.Client, m proto.Message) {
	if h.Client != cl {
		return
	}
	switch m.Event {
	case "state":
		if m.State != nil {
			a.TakeStateOf(h, *m.State)
			// The chat windows read their turns as the host's state
			// changes: a chat's turn ends as the session goes idle.
			a.chatChanged(h)
		}
	case "select":
		// A host shows its own sessions, none of another machine.
		if !a.remoteControl(h) || a.hostOf(m.Select) != h {
			return
		}
		// In the pane hylad has it focus, as hyla focus <pane> asks: the
		// state with it came just before.
		if s := a.session(m.Select); s != nil && s.PaneByID(s.Focus) != nil {
			a.Focus[s.ID] = s.Focus
		}
		a.selectSession(m.Select)
		if a.Win != nil {
			a.ShowWindow()
		}
	case "action":
		if !a.remoteControl(h) {
			return
		}
		if act, ok := actions.Find(m.Action); ok && act.Remote {
			a.From = h
			a.run(act.ID, m.Args)
			a.From = nil
		}
	case "browser":
		// hyla browser waits on the answer, which refuses when Remote
		// Control is off, not as an action does, silently.
		if r := m.Browser; r != nil {
			a.browse(h, r, func(res *proto.BrowserResult, err error) {
				ans := proto.BrowserAnswer{Req: r.Req, Result: res}
				if err != nil {
					ans.Result, ans.Error = nil, err.Error()
				}
				cl.Go("browser.answer", ans, nil)
			})
		}
	case "notice":
		// A program's own notification, as a terminal shows it: not
		// while the user looks at its session.
		n := m.Notice
		s := a.session(n.Session)
		if s == nil || a.watching(n.Session) {
			return
		}
		title := n.Title
		if title == "" {
			title = s.DisplayName(a.settingsIn.SessionName)
		}
		a.showNotification(n.Session, title, n.Body)
	case "plugin.ui.invalidate":
		if a.Plugins != nil && m.Plugin != "" {
			var slots []string
			if raw := m.PluginArgs["slots"]; raw != "" {
				slots = strings.Split(raw, ",")
			}
			a.Plugins.Invalidate(m.Plugin, slots)
		}
	case "plugin.webview.emit":
		if a.Plugins != nil && a.Plugins.Web != nil && !h.Remote() && m.Plugin != "" {
			a.Plugins.Web.Emit(m.Plugin, m.PluginArgs["slotId"], m.Topic, m.PluginData)
		}
	case "plugin.webview.pictureInPicture":
		if a.Plugins != nil && a.Plugins.Web != nil && !h.Remote() && m.Plugin != "" {
			_ = a.Plugins.Web.PictureInPicture(m.Plugin)
		}
	case "plugin.reload":
		if h == a.Local() && a.Plugins != nil {
			if !a.consumeLocalDaemonReload() {
				_ = a.reloadPlugins(false)
			}
		}
		a.RefreshDaemonPluginStatuses(h)
	case "plugin.status":
		a.RefreshDaemonPluginStatuses(h)
	}
}

// TakeStateOf takes a host's state.
func (a *App) TakeStateOf(h *host.Host, st proto.State) {
	first, hostFirst := !a.Loaded, !h.Loaded
	h.Loaded = true
	// A divider dragged keeps the ratios it set, which the daemon hears of
	// only once it is let go.
	var dragged *proto.Layout
	if s := a.session(a.SplitDrag.session); s != nil {
		dragged = s.Layout
	}
	a.mergeState(h, st)
	a.Loaded = true
	if s := a.session(a.SplitDrag.session); s != nil && s.Layout.SameShape(dragged) {
		s.Layout = dragged
	}
	// Terminals of panes gone go too.
	live := map[string]bool{}
	for _, s := range a.St.Sessions {
		for _, p := range s.Panes {
			live[p.ID] = true
		}
	}
	for id := range a.Terms {
		if !live[id] {
			a.dropTerm(id)
		}
	}
	for id := range a.Webs {
		if !live[id] {
			a.DropWeb(id)
		}
	}
	if a.Plugins != nil && a.Plugins.Web != nil {
		a.Plugins.Web.ReleaseStale(live)
	}
	if a.Plugins != nil && a.Plugins.AppMgr != nil && (h == nil || !h.Remote()) {
		prev := a.lastPluginState
		prevDark := a.lastPluginDark
		curDark := a.pluginIsDark()
		a.lastPluginState = st
		a.lastPluginDark = curDark
		themeName := a.settingsIn.LightTheme
		if curDark {
			themeName = a.settingsIn.DarkTheme
		}
		if themeName == "" {
			themeName = "hyla"
		}
		a.Plugins.AppMgr.DiffAndNotifyState(prev, st, prevDark, curDark, themeName)
	}
	if hostFirst && a.hostSupportsPlugins(h) {
		a.RefreshDaemonPluginStatuses(h)
	}
	a.Files.Forget(func(id string) bool { return live[id] })
	for id, md := range a.mdPanes {
		if !live[id] {
			md.Close()
			delete(a.mdPanes, id)
		}
	}
	a.quickChanged()
	if first {
		// Hyla opens on the default project: its latest session, or one
		// started for it.
		a.openDefaultProject()
	}
	if a.session(a.Selected) == nil {
		a.ReselectNow()
	} else if first || hostFirst && a.hostOf(a.Selected) == h {
		a.selectSession(a.Selected)
	}
	a.notify(first)
	a.UpdateTitle()
	if h.Remote() && a.SetWin != nil {
		a.SetWin.Invalidate()
	}
}

func (a *App) session(id string) *proto.Session {
	if id == "" {
		return nil
	}
	for i := range a.St.Sessions {
		if a.St.Sessions[i].ID == id {
			return &a.St.Sessions[i]
		}
	}
	return nil
}

func (a *App) project(id string) *proto.Project {
	for i := range a.St.Projects {
		if a.St.Projects[i].ID == id {
			return &a.St.Projects[i]
		}
	}
	return nil
}

func (a *App) selectSession(id string) {
	if a.session(id) == nil {
		return
	}
	changed := a.Selected != id
	a.Selected = id
	s := a.session(id)
	// The session shows: its project unfolds to it, chosen from the
	// palette or as the one that needs the user, with its row in sight.
	if s.Project != "" {
		delete(a.Prefs.Collapsed, s.Project)
	}
	for _, p := range s.Panes {
		a.EnsureTerm(p.ID)
	}
	if pane := a.focusOf(s); pane != "" {
		a.Touch(pane)
	}
	a.focusTerminal()
	a.ReportViewNow()
	a.UpdateTitle()
	if changed {
		a.savePrefs()
	}
}

// watching tells whether the user looks at the session: it's selected,
// and the main window has the keyboard. Only macOS says when the app
// stops being the active one, so the window's focus has to tell
// elsewhere.
func (a *App) watching(id string) bool {
	return id != "" && id == a.Selected && a.Active && a.focused
}

// ReportViewNow tells each host's hylad which of its sessions the user looks
// at, which it then never marks unread.
func (a *App) ReportViewNow() {
	shown := a.selectedHost()
	for _, h := range a.Machines {
		if h.Client == nil {
			continue
		}
		id := ""
		switch {
		case a.quick.Shown && h == a.Local():
			id = a.Prefs.QuickSession
		case a.watching(a.Selected) && h == shown:
			id = a.Selected
		}
		if h.ViewSent != nil && *h.ViewSent == id {
			continue
		}
		h.ViewSent = &id
		h.Client.Go("view", proto.ViewParams{ID: id}, nil)
	}
}

// --- actions & RPC ---

// CallPane calls a method of the hylad that has id: a session's, a pane's
// or a project's, toasting a failure unless done takes it.
func (a *App) CallPane(id, method string, params any, done func(err error)) {
	a.callOn(a.hostOf(id), method, params, done)
}

// Call calls a method of the hylad that has id, toasting a failure unless
// done takes it.
func (a *App) Call(id, method string, params any, done func(error)) {
	a.CallPane(id, method, params, done)
}

// callOn calls a method of a host's hylad.
func (a *App) callOn(h *host.Host, method string, params any, done func(err error)) {
	if h.Client == nil {
		// What the app showed at once comes back as the host does: say so.
		err := errors.New(locales.HostNotConnected(h.Label()))
		if done != nil {
			done(err)
		} else {
			a.toast(err.Error())
		}
		return
	}
	h.Client.Go(method, params, func(err error) {
		if done != nil || err != nil {
			a.UpdateNow(func() {
				if done != nil {
					done(err)
				} else {
					a.toast(err.Error())
				}
			})
		}
	})
}

func (a *App) toast(msg string) { a.PendingToast = msg }

// UndoSays says what a removal took away, and offers undo, which puts it
// back.
func (a *App) UndoSays(msg string, undo func()) {
	a.UndoMessage, a.UndoAction = msg, undo
	a.toast(msg)
}

// quitRequested is mygo's quit request, from Cmd+Q, the menu, the window's
// close, or the Dock, and reports whether the quit goes ahead.
func (a *App) quitRequested() bool { return quit.Requested(a) }

// ArmQuitTimer leaves the app after quit.Grace, whatever holds the quit.
func (a *App) ArmQuitTimer() {
	if a.Win == nil || a.quitTimer != nil {
		return
	}
	a.quitTimer = time.AfterFunc(quit.Grace, func() { os.Exit(0) })
}

// BringToFront shows the window, and brings it forward, so that the user
// sees what the app asks, or ends.
func (a *App) BringToFront() {
	if a.Win == nil {
		return
	}
	a.Win.Show() // it has no native window, as in tests
	a.Win.Restore()
	a.Win.Focus()
}

// daemonStale reports whether hylad runs another version of Hyla than
// this one, as after an update.
func (a *App) daemonStale() bool { return a.Local().Stale() }

// OfferRestart restarts hylad into this version of Hyla.
func (a *App) OfferRestart() { quit.Offer(a) }

// busyCount counts a host's sessions whose programs a restart of its
// hylad would end.
func (a *App) busyCount(h *host.Host) int {
	n := 0
	for _, s := range a.SessionsOf(h) {
		if busy(&s) {
			n++
		}
	}
	return n
}

// restartFeishu connects the bot again, with what the configuration says
// now: the environment its agent's commands run in.
func (a *App) restartFeishu() {
	p := proto.FeishuEnv{Env: uisettings.AppEnv()}
	p.Host, _ = os.Hostname()
	a.callOn(a.Local(), "feishu.restart", p, nil)
}

// restartDaemon restarts this machine's hylad.
func (a *App) restartDaemon() { quit.Daemon(a) }

// quitAndEnd ends every session of this machine, and its hylad, then
// quits: other machines' keep running.
func (a *App) quitAndEnd() {
	n := len(a.SessionsOf(a.Local()))
	a.Confirm = &confirm.Ask{
		Open:    true,
		Title:   locales.ConfirmQuitAllTitle(),
		Detail:  quit.Detail(n, len(a.Machines) > 1),
		Action:  locales.ConfirmQuitAllAction(),
		Destroy: true,
		Ends:    true,
		Run:     a.EndSessionsAndQuit,
	}
}

// EndSessionsAndQuit ends every session of this machine, and its hylad,
// then quits: other machines' keep running.
func (a *App) EndSessionsAndQuit() {
	h := a.Local()
	cl := h.Client
	a.ArmQuitTimer()
	go func() {
		if cl == nil {
			quit.EndsSession(a)
		} else if cl.Call("shutdown", nil, nil) != nil {
			a.StopDaemon()
		}
		mygo.App.Quit()
	}()
}

// The app, as the sidebar's order asks it.
var _ sidebar.App = order{}

func (a *App) SessionsNow() []proto.Session { return a.St.Sessions }

func (a *App) ProjectsNow() []proto.Project { return a.St.Projects }

func (a *App) PrefsNowAll() sidebarview.Prefs {
	return sidebarview.Prefs{
		Prefs: sidebar.Prefs{
			Collapsed:    a.Prefs.Collapsed,
			ProjectOrder: a.Prefs.ProjectOrder,
			SessionOrder: a.Prefs.SessionOrder,
			SessionProjects: a.movedSessions(),
			FixedProjects: map[string]bool{
				a.Prefs.SSHProject: true,
				a.Prefs.K8sProject: true,
			},
			HiddenProjects: a.Prefs.HiddenProjects,
			SidebarGroup:   a.Prefs.SidebarGroup,
			SidebarOrder:   a.Prefs.SidebarOrder,
			SetProjectOrder: func(o []string) {
				a.Prefs.ProjectOrder = o
			},
			SetSessionOrder: func(o []string) {
				a.Prefs.SessionOrder = o
			},
			SetSessionProjects: func(m map[string]string) {
				a.Prefs.MovedSessions = m
			},
			Save: a.savePrefs,
		},
		SSHProject: a.Prefs.SSHProject,
		K8sProject: a.Prefs.K8sProject,
	}
}

func (a *App) SelectedID() string { return a.Selected }

// movedSessions are the sessions a drag moved into their project: the
// last drag's session alone, whose place the drag order it moved among
// keeps, and none for another.
func (a *App) movedSessions() map[string]string {
	if len(a.Prefs.SessionOrder) == 0 {
		return a.Prefs.MovedSessions
	}
	last := a.Prefs.SessionOrder[len(a.Prefs.SessionOrder)-1]
	out := map[string]string{}
	if v, ok := a.Prefs.MovedSessions[last]; ok {
		out[last] = v
	}
	return out
}
