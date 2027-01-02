package window

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"

	"hyla/internal/app/prefs"
	"hyla/internal/remote"
	"hyla/internal/settings"
	uisettings "hyla/internal/ui/settings"
	"hyla/internal/ui/style"
	"hyla/locales"
)

func (a *App) loadPrefs() { a.Prefs = prefs.Load() }

func (a *App) savePrefs() {
	a.Prefs.Selected = a.Selected
	if err := a.Prefs.Save(); err != nil {
		appLog("prefs: %v", err)
	}
}

// applySettings makes settings the app's, saving them: the terminals take
// what changed at once, and are attached again for what only a new
// terminal takes.
func (a *App) applySettings(s settings.Settings) {
	// Where tailcat finds its relays, which a pair code's region names.
	remote.SetRelay(s.TailcatRelay)
	a.apply(s, true)
	a.rememberEnv()
	a.State.Soon(a)
}

// rememberEnv keeps this window's environment, which hylad runs the
// bot's commands in: launchd starts it with the system's PATH, and none
// of the account's variables, the providers' settings among them. The
// settings' save, as the app starts and as each of them changes, reads
// them again, as a token that ended is read where it is kept.
func (a *App) rememberEnv() {
	if !settings.FeishuSet(settings.Load().Feishu) {
		return
	}
	host, err := os.Hostname()
	if err != nil {
		return
	}
	if err := settings.SetAppEnv(host, uisettings.AppEnv(), time.Now()); err != nil {
		a.toast(err.Error())
	}
}

// apply makes settings the app's, saving them to the configuration when
// they come from the app rather than from the file.
func (a *App) apply(s settings.Settings, save bool) {
	old := a.Applied
	if save {
		if err := settings.Save(s); err != nil {
			a.toast(locales.ToastSaveSettingsFailed(err.Error()))
		}
		// The file's keep the app's: a value it keeps in range, or
		// reads as another, is one the app shows as saved.
		s = settings.Load()
	}
	a.settingsIn, a.Applied = s, s.Clone()
	a.refreshPluginLocaleAndTheme()
	applied.Lock()
	applied.s = a.settingsIn
	applied.Unlock()
	style.SetTextScale(appTextScale(a.settingsIn))
	font := old.FontFamily != s.FontFamily || old.FontFallback != s.FontFallback || old.FontSize != s.FontSize || old.FontWeight != s.FontWeight ||
		old.CellWidth != s.CellWidth || old.LineHeight != s.LineHeight || old.Ligatures != s.Ligatures || old.Thicken != s.Thicken ||
		!slices.Equal(old.FontFeatures, s.FontFeatures)
	themes := old.LightTheme != s.LightTheme || old.DarkTheme != s.DarkTheme || (old.Background == "inkstone") != (s.Background == "inkstone")
	anew := old.Cursor != s.Cursor || old.CursorBlink != s.CursorBlink || old.OptionAsAlt != s.OptionAsAlt ||
		old.Clipboard != s.Clipboard || old.RightClick != s.RightClick
	light, dark := a.Terms.TermThemes()
	retune := func(t *terminal.Terminal) {
		if font {
			t.SetFont(a.Terms.TermFont())
		}
		if themes {
			t.SetTheme(light, dark)
		}
		if old.MinContrast != s.MinContrast {
			t.SetMinimumContrast(s.MinContrast)
		}
		if old.ScrollPrecision != s.ScrollPrecision || old.ScrollDiscrete != s.ScrollDiscrete {
			t.SetScrollMultiplier(terminal.ScrollMultiplier{Precision: s.ScrollPrecision, Discrete: s.ScrollDiscrete})
		}
		if old.CopyOnSelect != s.CopyOnSelect {
			mode := terminal.CopyOnSelectNone
			if s.CopyOnSelect {
				mode = terminal.CopyOnSelectClipboard
			}
			t.SetCopyOnSelect(mode)
		}
	}
	dropped := false
	for id, e := range a.Terms.Entries {
		if e.Term == nil {
			continue
		}
		if anew {
			a.Terms.Drop(id)
			dropped = true
			continue
		}
		retune(e.Term)
	}
	if dropped {
		// Settings can change during a build. Reattach only panes still visible
		// when the loop next runs, without waiting for another daemon snapshot.
		a.RunLater(a.ensureVisibleTerms)
	}
	if old.Appearance != s.Appearance && a.Win != nil {
		// Only in the running app: before it runs, the call waits for it.
		mygo.Theme.SetSource(mygo.ThemeSource(s.Appearance))
	}
	if old.Appearance != s.Appearance || old.LightTheme != s.LightTheme || old.DarkTheme != s.DarkTheme ||
		old.Background != s.Background || old.AppFontFamily != s.AppFontFamily || old.AppFontFallback != s.AppFontFallback {
		a.broadcastPluginTheme()
	}
	if old.Language != s.Language && a.Win != nil {
		mygo.App.SetLocale(uisettings.LocaleTag(s.Language))
	}
	// The wash changes with the material or its blur, which a change of
	// opacity too, its alpha only, would leave as it was.
	if old.Vibrancy != s.Vibrancy || old.WindowBlur != s.WindowBlur || old.WindowOpacity != s.WindowOpacity || old.WindowMaterial != s.WindowMaterial {
		if a.Win != nil {
			a.Win.SetVibrancy(vibrancyFor(s))
		}
		if a.SetWin != nil {
			a.SetWin.SetVibrancy(vibrancyFor(s))
		}
	}
	if !maps.Equal(old.Shortcuts, s.Shortcuts) && a.Win != nil {
		mygo.App.SetMenu(a.menu())
		a.applyGlobalShortcuts()
	}
	if old.Pet != s.Pet && a.Win != nil {
		// Not from inside a view's build: the pet's window opens, or
		// goes, once this frame is done.
		a.UpdateNow(a.syncPet)
	}
	if (old.PetOffset != s.PetOffset || old.PetSize != s.PetSize) && a.Pet.Win != nil {
		a.UpdateNow(a.petPlace)
	}
	if old.PetSet != s.PetSet && a.Pet.Win != nil {
		a.UpdateNow(a.petSetReload)
	}
	if old.AppIcon != s.AppIcon && a.Win != nil {
		a.changeAppIcon()
	}
	// Only once a browser pane showed a page: until then, no lists are
	// downloaded.
	if (old.BlockAds != s.BlockAds || !slices.Equal(old.AdLists, s.AdLists)) && (a.Ads.Started() || len(a.Webs) > 0) {
		a.applyAdBlock()
	}
	// The bot's commands run in this window's environment, which a token
	// or a variable read at each login changes: restart when Feishu config
	// changes, or when reloading an external config file with Feishu enabled.
	if a.Win != nil && feishuRestartNeeded(old, s, save) {
		a.restartFeishu()
	}
	a.changed(settingsChanged)
}

// feishuSettingsChanged reports whether settings fields consumed by the
// daemon's Feishu bot changed between old and cur.
func feishuSettingsChanged(old, cur settings.Settings) bool {
	return old.FeishuYolo != cur.FeishuYolo || !reflect.DeepEqual(old.Feishu, cur.Feishu)
}

// feishuRestartNeeded reports whether applying s must restart the daemon's
// Feishu bot: its configuration changed, or an external configuration reload
// found Feishu enabled.
func feishuRestartNeeded(old, cur settings.Settings, save bool) bool {
	return feishuSettingsChanged(old, cur) || (!save && settings.FeishuSet(cur.Feishu))
}

// watchConfig applies the configuration as the user saves it in an
// editor, and tells what it got wrong. The system hints at changes in the
// file's directory (FSEvents on macOS), where an editor's save, which
// replaces the file, shows too: a hint is all it takes, as Load reads the
// file again only when its modification time changed, so the watch keeps
// no snapshot and stats nothing. The app's own saves come back as changes
// already applied, which change nothing. A configuration that is a
// symlink, as one kept in a dotfiles repository, is watched in the
// directory of the file it points to as well, where the user edits it.
func (a *App) watchConfig() {
	dir := filepath.Dir(settings.Path())
	for {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return
		}
		ctx, stop := context.WithCancel(context.Background())
		w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{HintsOnly: true})
		if err != nil {
			stop()
			return
		}
		linked := filepath.Dir(settings.Target())
		if linked != dir {
			go a.watchLinkedConfig(ctx, linked)
		}
		for {
			if _, err := w.Next(context.Background()); err != nil {
				break // the directory went: watch it again, made anew
			}
			a.reloadConfig()
			if filepath.Dir(settings.Target()) != linked {
				break // the symlink points elsewhere now: watch there
			}
		}
		stop()
		w.Close()
	}
}

// watchLinkedConfig applies the configuration as the user saves the file
// a symlinked configuration points to, watching its directory till ctx
// ends.
func (a *App) watchLinkedConfig(ctx context.Context, dir string) {
	w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{HintsOnly: true})
	if err != nil {
		return
	}
	defer w.Close()
	for {
		if _, err := w.Next(ctx); err != nil {
			return
		}
		a.reloadConfig()
	}
}

func (a *App) reloadConfig() {
	cur := settings.Load()
	problems := settings.Problems()
	a.UpdateNow(func() {
		changed := strings.Join(problems, "\n") != strings.Join(a.Ss.Problems, "\n")
		a.Ss.Problems = problems
		if !reflect.DeepEqual(cur, a.Applied) {
			a.apply(cur, false)
		}
		if changed && len(problems) > 0 {
			a.toast(locales.ToastConfigProblems(len(problems)))
		}
		if a.SetWin != nil {
			a.SetWin.Invalidate()
		}
	})
}

// vibrancyFor is the window's material, if Background blur is on: off,
// the desktop shows behind the wash without it. The material is the
// setting's: the sidebar's by default, and Liquid Glass, as the Dock's,
// by choice.
func vibrancyFor(s settings.Settings) mygo.Vibrancy {
	if !s.Vibrancy || !s.WindowBlur {
		return mygo.VibrancyNone
	}
	switch s.WindowMaterial {
	case "window":
		return mygo.VibrancyWindow
	case "popover":
		return mygo.VibrancyPopover
	case "plastic":
		return mygo.VibrancyContent
	case "glass":
		return mygo.VibrancyGlass
	case "glass-clear":
		return mygo.VibrancyGlassClear
	}
	return mygo.VibrancySidebar
}
