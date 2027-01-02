package settings

import (
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"hyla/internal/buildinfo"
	"hyla/internal/client"
	"hyla/internal/paths"
	"hyla/internal/platform"
	"hyla/internal/profile"
	"hyla/internal/proto"
	"hyla/internal/settings"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/glyph"
	"hyla/internal/ui/settings/draft"
	"hyla/internal/ui/settings/kit"
	"hyla/internal/ui/settings/search"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

// settingsPage is a page of the Settings window.
type settingsPage struct {
	id    string
	title func() string
	icon  *ui.SVG
}

var settingsPages = []settingsPage{
	{"general", locales.PageGeneral, glyph.Of("f7-gear-alt")},
	{"appearance", locales.PageAppearance, glyph.Of("f7-paintbrush")},
	{"terminal", locales.PageTerminal, glyph.Terminal},
	{"shell", locales.PageShell, glyph.Of("f7-chevron-left-slash-chevron-right")},
	{"browser", locales.PageBrowser, glyph.Globe},
	{"notifications", locales.PageNotifications, glyph.Of("f7-bell")},
	{"keyboard", locales.PageKeyboard, glyph.Of("f7-keyboard")},
	{"feishu", locales.PageFeishu, glyph.Of("f7-chat-bubble-2")},
	{"agents", locales.PageAgents, glyph.Of("f7-sparkles")},
	{"plugins", locales.PagePlugins, glyph.Plugins},
	{"sync", locales.PageSync, glyph.Sync},
	{"hosts", locales.PageHosts, glyph.Host},
	{"profiles", locales.PageProfiles, glyph.Archive},
	{"advanced", locales.PageAdvanced, glyph.Of("f7-slider-horizontal-3")},
}

// PluginFieldDraft holds a single editable field's current buffer and baseline
// value so Settings › Plugins keeps one stable address per input control.
type PluginFieldDraft struct {
	Value string
	init  string
}

// State is what the Settings window keeps besides the settings.
type State struct {
	Page      string
	Recording string // the action whose shortcut is being typed
	RecordRef ui.Handle
	Filter    string // the keyboard page's search
	Query     string // the sidebar's search, of every page
	SearchRef ui.Handle
	Revealed  string // the query and page the search last scrolled to
	Draft     map[string]string
	// Secrets are the password fields' states, by their key: a page whose
	// fields come and go keeps them here.
	Secrets    map[string]*controls.Secret
	EnvDraft   string
	ShellDraft string
	// PromptDraft and PromptEditing are the prompt box's endpoint and
	// model as their fields have them, while one of them is edited, and
	// PromptKeyDraft the key before it is saved.
	PromptDraft    [2]string
	PromptEditing  [2]bool
	PromptKeyDraft string
	// FeaturesDraft is font-feature as the field has it, while
	// FeaturesEditing.
	FeaturesDraft   string
	FeaturesEditing bool
	ShellEditing    bool
	// ResumeAllowDraft is resume-programs-allow as the field has it,
	// while ResumeAllowEditing.
	ResumeAllowDraft   string
	ResumeAllowEditing bool
	// ProxyDraft is http-proxy as the field has it, while ProxyEditing.
	ProxyDraft   string
	ProxyEditing bool
	LoginOpen    bool // open at login, as the system says
	PetKnob      bool // the pet's size slider was held, last frame
	Updates      updatePrefs
	CLIPath      string
	Service      string // hylad, as last asked
	Notice       string // a line under the keyboard page, as of a conflict
	Toast        string
	Menus        map[string]*controls.SearchMenu // the search menus', by key
	Problems     []string                        // what the configuration file got wrong
	Scrolls      map[string]*ui.ScrollState      // each page's, for its scroll edge
	Confirm      *confirm.Ask                    // a question, asked in this window

	// The forms the root keeps keep their drafts here.
	BeaconTower draft.BeaconTowerDraft // the BeaconTower form
	BTHost      draft.BTHostDraft      // the machines reached by a BeaconTower pair code
	Tailcat     draft.TailcatDraft     // the Tailcat form
	P2P         draft.P2PDraft         // the P2P form
	TCHost      draft.TCHostDraft      // the machines reached by a pair code
	Remote      draft.HostDraft        // the other machines' form
	Feishu      draft.FeishuDraft      // the Feishu page's form

	// Profiles is the managed profile list and its drafts.
	Profiles         []profile.Meta
	ProfilesLoaded   bool
	ProfileName      string
	ProfileRename    string
	ProfileRenameBuf string

	PluginDetail   string
	PluginLogsID   string
	PluginLogsText string
	PluginDrafts   map[string]*PluginFieldDraft
	NavRevealed    string
}

// CheckUpdates asks the updater for a newer app, which none does where
// the app has no updater, as in a test.
func CheckUpdates() {
	defer func() { recover() }() // no updater: the panic of mygo's CheckForUpdates
	updater.CheckForUpdates()
}

// SetPage sets the Settings window's active page, clearing any active search
// filter when navigating explicitly to a non-empty page.
func SetPage(ss *State, page string) {
	if page != "" {
		ss.Page = page
		ss.Query = ""
		ss.Revealed = ""
	}
	if ss.Page == "" {
		ss.Page = "general"
	}
}

// Open shows the Settings window, on a page, making it when there is
// none, and calling w with the content to show when it makes one.
func Open(x App, page string, w func(content any)) {
	ss := x.SettingsState()
	SetPage(ss, page)
	if x.SettingsWindow() != nil {
		x.SettingsWindow().Show()
		x.SettingsWindow().Focus()
		x.SettingsWindow().Invalidate()
		return
	}
	if x.RootWindow() == nil {
		w(View(x))
		return
	}
	ss.LoginOpen = mygo.App.OpenAtLogin()
	refreshUpdates(x)
	invalidate := func() {
		if x.SettingsWindow() != nil {
			x.SettingsWindow().Invalidate()
		}
	}
	offUpdates := updater.OnChange(func() {
		refreshUpdates(x)
		invalidate()
	})
	ss.Draft = map[string]string{}
	refreshAgents(x)
	refreshService(x)
	w(View(x))
	// The window closes as it is made, in a test: no further window.
	if win := x.SettingsWindow(); win != nil {
		win.OnClosed(func() {
			offUpdates()
			x.SetSettingsWindow(nil)
			x.StartRecording("") // the menus take their shortcuts back
			ss.Query = ""
		})
	}
}

// updatePrefs are the updater's, as last read: the page reads these, not
// the updater, which needs the running app.
type updatePrefs struct {
	Enabled     bool // this copy of Hyla can update itself
	Automatic   bool // checks in the background
	Download    bool // and installs what it finds without asking
	LastChecked time.Time
}

func refreshUpdates(x App) {

	var (
		ss = x.SettingsState()
		s  = x.Settings()
	)
	var _ = ss
	var _ = s
	x.SettingsState().Updates = updatePrefs{
		Enabled:     mygo.Updater.Enabled(),
		Automatic:   updater.AutomaticChecks(),
		Download:    updater.AutomaticDownloads(),
		LastChecked: updater.LastCheck(),
	}
}

func refreshAgents(x App) {

	var (
		ss = x.SettingsState()
		s  = x.Settings()
	)
	var _ = ss
	var _ = s
	x.SettingsState().CLIPath = x.CLIPath()
}

// refreshService asks hylad how it is, off the main thread.
func refreshService(x App) {
	s := x.Settings()
	var _ = s
	go func() {
		line := locales.SvcNotRunning()
		if c, err := client.Connect(true); err == nil {
			var st proto.State
			c.Call("state", nil, &st)
			panes := 0
			for _, s := range st.Sessions {
				panes += len(s.Panes)
			}
			up := time.Since(time.UnixMilli(c.Welcome.Started)).Round(time.Minute)
			line = locales.SvcRunning(strconv.Itoa(c.Welcome.PID), durationWords(up), len(st.Sessions), panes)
			if buildinfo.Stale(c.Welcome.App, c.Welcome.Build) {
				line += locales.SvcStale()
			}
			c.Close()
		}
		x.Main(func() {
			x.SettingsState().Service = line
			if x.SettingsWindow() != nil {
				x.SettingsWindow().Invalidate()
			}
		})
	}()
}

func durationWords(d time.Duration) string {
	switch {
	case d < time.Minute:
		return locales.DurUnderMinute()
	case d < time.Hour:
		return locales.DurMinutes(int(d.Minutes()))
	case d < 48*time.Hour:
		return locales.DurHours(int(math.Round(d.Hours())))
	}
	return locales.DurDays(int(d.Hours() / 24))
}

// View is the window's content: the sidebar of pages, the search and the
// page shown.
func View(x App) func(c *ui.Context) { return func(c *ui.Context) { view(x, c) } }

func allSettingsPages(x App) (builtin, plugin, all []settingsPage) {
	builtin = settingsPages
	if x != nil {
		if pa := x.PluginsView(); pa != nil {
			for _, pp := range pa.SettingsPages() {
				ic := pp.Icon
				if ic == nil {
					ic = glyph.Plugins
				}
				title := pp.Title
				plugin = append(plugin, settingsPage{
					id:    pp.ID,
					title: func() string { return title },
					icon:  ic,
				})
			}
		}
	}
	all = make([]settingsPage, 0, len(builtin)+len(plugin))
	all = append(all, builtin...)
	all = append(all, plugin...)
	return builtin, plugin, all
}

func view(x App, c *ui.Context) {
	ss, s := x.SettingsState(), x.Settings()
	pal := theme.ForBackground(c, s.Background)
	c.SetTheme(x.Borderless(c, pal))
	if ss.Toast != "" {
		c.Toast(ss.Toast)
		ss.Toast = ""
	}
	builtinPages, pluginPages, allPages := allSettingsPages(x)
	if !slices.ContainsFunc(allPages, func(p settingsPage) bool { return p.id == ss.Page }) {
		if strings.HasPrefix(ss.Page, "plugin:") {
			ss.Page = "plugins"
		} else {
			ss.Page = "general"
		}
		x.StartRecording("")
	}
	found, pluginHits := searchSettings(x, allPages)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() { ss.SearchRef.Focus(c) })
	row := ui.Row(c).Fill().AlignItems(ui.Stretch)
	theme.Backdrop(c, pal, row, *s)
	row.Children(func() {
		// Under the traffic lights on macOS; elsewhere the search starts
		// the sidebar, centered on barMid as the page's title and the
		// window controls are.
		headerH := x.HeaderHeight()
		top := x.TopInset()
		if platform.OwnControls {
			top = x.BarMid() - (style.ControlH+2)/2
		}
		ui.Column(c).Width(212).Shrink(0).Padding(top, 10, 12, 10).Gap(2).DragWindow().Children(func() {
			settingsSearch(x, c, pal)
			prevPage := ss.Page
			ui.Scroll(c.Key("nav")).Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					shownBuiltin := false
					for _, p := range builtinPages {
						if found == nil || found[p.id] != nil {
							settingsNav(x, c, pal, p)
							shownBuiltin = true
						}
					}
					shownPlugin := false
					for _, p := range pluginPages {
						if found == nil || found[p.id] != nil {
							if !shownPlugin && shownBuiltin {
								ui.Box(c.Key("nav-plg-sep")).Height(1).Margin(6, 10).Shrink(0).Background(pal.Divider)
							}
							settingsNav(x, c, pal, p)
							shownPlugin = true
						}
					}
					if found != nil && len(found) == 0 {
						ui.Text(c, locales.CommonNoResults()).FontSize(style.T(13)).TextColor(pal.TextFaint).Padding(8, 10)
					}
				})
			})
			if ss.Page != prevPage && found != nil {
				applySearchSelection(ss, found, pluginHits)
			}
			link := ui.ButtonBase(c.Key("open-config")).Shrink(0).Padding(6, 10).Gap(6).Radius(7).AlignItems(ui.Center).Label(locales.SettingsOpenConfigLabel())
			fg := pal.TextMuted
			if link.Hovered() {
				fg = pal.Text
				link.Background(pal.RowHover)
			}
			link.TextColor(fg).Tooltip(paths.ShortDir(settings.Path())).Children(func() {
				ui.Icon(c, glyph.Of("f7-chevron-left-slash-chevron-right")).Size(13, 13)
				ui.Text(c, locales.SettingsOpenConfig()).FontSize(style.T(12.5)).SingleLine()
			})
			if link.Clicked() {
				x.OpenConfig()
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Padding(x.CardGap(), x.CardGap(), x.CardGap(), 0).Children(func() {
			card := style.Raised(ui.Column(c).Grow(1).MinHeight(0).Radius(14).Background(pal.Card), pal).Clip()
			card.Children(func() {
				page := allPages[0]
				for _, p := range allPages {
					if p.id == ss.Page {
						page = p
					}
				}
				// The page scrolls under its header, which macOS 27's hard
				// scroll edge frosts it under, as System Settings does.
				// The edge shows, as AppKit's, once content is under the bar,
				// or while the pointer is over it.
				if ss.Scrolls == nil {
					ss.Scrolls = map[string]*ui.ScrollState{}
				}
				sc := ss.Scrolls[page.id]
				if sc == nil {
					sc = &ui.ScrollState{}
					ss.Scrolls[page.id] = sc
				}
				box := ui.Box(c.Key("page")).Grow(1).MinHeight(0)
				_, py, over := box.PointerPosition()
				edgeOn := sc.Y > 0.5 || over && py < headerH
				box.Children(func() {
					ui.Scroll(c.Key("page-"+page.id)).Fill().Padding(headerH+16, 24, 28, 24).ScrollbarInsets(headerH, 0, 0).TrackScroll(sc).Children(func() {
						ui.Column(c).Gap(22).MaxWidth(620).Children(func() {
							if strings.HasPrefix(page.id, "plugin:") {
								pluginSettingsPage(x, c, pal, page.id)
							} else {
								switch page.id {
								case "general":
									generalPage(x, c, pal)
								case "appearance":
									appearancePage(x, c, pal)
								case "terminal":
									terminalPage(x, c, pal)
								case "shell":
									shellPage(x, c, pal)
								case "browser":
									browserPage(x, c, pal)
								case "notifications":
									notificationsPage(x, c, pal)
								case "keyboard":
									keyboardPage(x, c, pal)
								case "feishu":
									feishuPage(x, c, pal)
								case "agents":
									agentsPage(x, c, pal)
								case "plugins":
									pluginsPage(x, c, pal)
								case "sync":
									page := SyncPage
									if page == nil {
										page = func(x App, c *ui.Context, pal *theme.Palette) { x.Sync(c, pal) }
									}
									page(x, c, pal)
								case "hosts":
									bt := BeaconTowerPage
									if bt == nil {
										bt = func(x App, c *ui.Context, pal *theme.Palette) { x.BeaconTower(c, pal) }
									}
									tailcat := TailcatPage
									if tailcat == nil {
										tailcat = func(x App, c *ui.Context, pal *theme.Palette) { x.Tailcat(c, pal) }
									}
									p2p := P2PPage
									if p2p == nil {
										p2p = func(x App, c *ui.Context, pal *theme.Palette) { x.P2P(c, pal) }
									}
									bt(x, c, pal)
									tailcat(x, c, pal)
									p2p(x, c, pal)
								case "advanced":
									advancedPage(x, c, pal)
								case "profiles":
									profilesPage(x, c, pal)
								}
								if page.id != "plugins" {
									if pa := x.PluginsView(); pa != nil {
										pa.RenderSettingsMount(c, pal, "settings."+page.id, "")
									}
								}
							}
						})
					})
					edge := ui.Box(c.Key("edge")).Absolute().Top(0).Left(0).Right(0).Height(headerH).PassThrough().
						Material(glass.ScrollEdge{Hard: true, Background: pal.Card})
					edge.Opacity(edge.Animate("on", b2f(edgeOn), 160*time.Millisecond))
					ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(headerH).AlignItems(ui.Center).Padding(0, 10, 0, 24).DragWindow().Children(func() {
						ui.Text(c, page.title()).FontSize(style.T(15)).FontWeight(650).TextColor(pal.Text)
						ui.Spacer(c)
						x.WindowControls(c, pal)
					})
				})
			})
		})
	})
	if ss.Confirm != nil {
		confirm.Dialog(c, pal, &ss.Confirm)
	}
	// The controls edit *s: what changed applies, and saves.
	if !reflect.DeepEqual(*s, x.SettingsApplied()) {
		x.ApplySettings(*s)
	}
}

// searchSettings applies the sidebar's search: it shows a page with
// finds, when the page shown has none, and sets what the pages highlight.
// It returns what search.ResultsWithPlugins does.
func searchSettings(x App, allPages []settingsPage) (map[string][]string, map[string][]string) {
	ss, s := x.SettingsState(), x.Settings()
	if strings.TrimSpace(ss.Query) == "" {
		kit.Hits, kit.Reveal = nil, ""
		ss.Revealed = ""
		return nil, nil
	}
	var extras []search.PluginEntry
	if pa := x.PluginsView(); pa != nil {
		extras = pa.SearchEntries()
	}
	spages := make([]search.Page, 0, len(allPages))
	for _, p := range allPages {
		spages = append(spages, search.Page{ID: p.id, Title: p.title()})
	}
	found, pluginHits := search.ResultsWithPlugins(ss.Query, s.Shortcuts, spages, extras, x.ActionTitle)
	kit.Hits, kit.Reveal = nil, ""
	if found == nil {
		ss.Revealed = ""
		return nil, nil
	}
	if found[ss.Page] == nil {
		for _, p := range allPages {
			if found[p.id] != nil {
				ss.Page = p.id
				x.StartRecording("")
				break
			}
		}
	}
	applySearchSelection(ss, found, pluginHits)
	return found, pluginHits
}

func applySearchSelection(ss *State, found map[string][]string, pluginHits map[string][]string) {
	labels := found[ss.Page]
	kit.Hits = map[string]bool{}
	for _, l := range labels {
		kit.Hits[l] = true
	}
	// The first find comes into view once for each query and page, after
	// which the page scrolls as the user likes.
	if at := ss.Query + "\x00" + ss.Page; ss.Revealed != at {
		if len(labels) > 0 {
			ss.Revealed, kit.Reveal = at, labels[0]
		} else {
			ss.Revealed = at
		}
		if ss.Page == "plugins" {
			if pids := pluginHits["plugins"]; len(pids) > 0 && !slices.Contains(pids, ss.PluginDetail) {
				ss.PluginDetail = pids[0]
			}
		}
	}
}

// settingsSearch is the sidebar's search field, which finds settings in
// every page by their labels, their keys in the configuration file, and
// words for them.
func settingsSearch(x App, c *ui.Context, pal *theme.Palette) {
	ss := x.SettingsState()
	var in ui.Element
	frame := ui.Row(c.Key("search")).Cursor(ui.CursorText).Margin(0, 0, 10, 0)
	frame.Children(func() {
		ui.Icon(c, glyph.Search).Size(13, 13).TextColor(pal.TextFaint).Shrink(0)
		in = ui.TextInputBase(c.Key("in"), &ss.Query).Bind(&ss.SearchRef).Grow(1).MinWidth(0).AlignSelf(ui.Stretch).FontSize(style.T(13)).
			Placeholder(locales.CommonSearch()).Label(locales.SettingsSearchLabel())
		in.OnShortcut(0, ui.KeyEscape, func() { ss.Query = "" })
		if ss.Query != "" {
			x := ui.ButtonBase(c.Key("clear")).Size(16, 16).Radius(8).Center().Shrink(0).Label(locales.SettingsClearSearch()).
				Background(pal.TextFaint.Alpha(0.55)).TextColor(pal.Card)
			if x.Hovered() {
				x.Background(pal.TextMuted)
			}
			x.Children(func() { ui.Icon(c, glyph.Close).Size(8, 8) })
			if x.Clicked() {
				ss.Query = ""
				ss.SearchRef.Focus(c)
			}
		}
	})
	controls.Field(c, frame, in.Focused(), pal)
}

// Secret is the state of the password field key: what the page's eye has
// asked of it.
func (s *State) Secret(key string) *controls.Secret {
	if s.Secrets == nil {
		s.Secrets = map[string]*controls.Secret{}
	}
	if s.Secrets[key] == nil {
		s.Secrets[key] = &controls.Secret{}
	}
	return s.Secrets[key]
}

func settingsNav(x App, c *ui.Context, pal *theme.Palette, p settingsPage) {
	ss := x.SettingsState()
	sel := ss.Page == p.id
	item := ui.Row(c.Key(p.id)).Height(32).Padding(0, 10).Gap(10).AlignItems(ui.Center).Radius(8)
	if pal.Dark {
		item.Border(1, ui.Transparent) // room for the chosen item's edge
	}
	bg := ui.Transparent
	switch {
	case sel:
		bg = pal.RowSelected
		style.Chosen(item, pal)
	case item.Hovered():
		bg = pal.RowHover
	}
	item.Background(item.AnimateColor("bg", bg, ui.Animation{Duration: 110 * time.Millisecond}))
	// A quick tap can press and release between frames; keep its click too.
	if (item.Pressed() || item.Clicked()) && !sel {
		ss.Page = p.id
		x.StartRecording("")
		if p.id == "profiles" {
			x.RefreshProfiles()
		}
	}
	if sel && ss.NavRevealed != ss.Page {
		ss.NavRevealed = ss.Page
		item.ScrollIntoView()
	}
	item.Children(func() {
		ic := ui.Icon(c, p.icon).Size(15, 15).TextColor(pal.TextMuted)
		if sel {
			ic.TextColor(pal.Accent)
		}
		ui.Text(c, p.title()).FontSize(style.T(13.5)).TextColor(pal.Text).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
	})
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

func searchPagesFor(x App) []search.Page {
	_, _, all := allSettingsPages(x)
	pages := make([]search.Page, 0, len(all))
	for _, p := range all {
		pages = append(pages, search.Page{ID: p.id, Title: p.title()})
	}
	return pages
}

// --- the pages the root keeps ---

// pageFunc is a page that reads beyond the window's state, as the host
// forms and the Sync and Feishu pages do: it is the app's.
type pageFunc func(x App, c *ui.Context, pal *theme.Palette)

// OnPages are the pages the app draws in place of the window's own.
var (
	SyncPage        pageFunc
	BeaconTowerPage pageFunc
	TailcatPage     pageFunc
	P2PPage         pageFunc
)

func feishuPage(x App, c *ui.Context, pal *theme.Palette) { Feishu(x, c, pal) }

// bundledFont is the name of the font hyla brings.
const bundledFont = "JetBrains Mono Nerd Font"

// LocaleTag is the locale a language names.
func LocaleTag(language string) string { return localeTag(language) }

// KeyNames are the keys a shortcut takes, by their accelerator names.
func KeyNames() map[ui.Key]string { return keyNames }
