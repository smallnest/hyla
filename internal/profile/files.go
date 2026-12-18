package profile

import (
	"errors"
	"os"
	"time"

	"hyla/internal/app/prefs"
	"hyla/internal/plugins/manifest"
	"hyla/internal/settings"
)

// CaptureFiles captures the settings, app preferences and plugin state
// from their local files.
func CaptureFiles(st *manifest.Store) (settings.Settings, *settings.FeishuSecret, prefs.Prefs, Plugins, error) {
	plugins, err := CapturePlugins(st)
	if err != nil {
		return settings.Settings{}, nil, prefs.Prefs{}, Plugins{}, err
	}
	var feishu *settings.FeishuSecret
	if sec, err := settings.LoadFeishuSecret(); err == nil {
		feishu = &sec
	} else if !errors.Is(err, settings.ErrFeishuNotConfigured) {
		return settings.Settings{}, nil, prefs.Prefs{}, Plugins{}, err
	}
	return settings.Load(), feishu, prefs.Load(), plugins, nil
}

// NewFile builds a complete profile from local files and the given
// session skeleton.
func NewFile(name string, st *manifest.Store, daemon Daemon) (*File, error) {
	s, feishu, p, plugins, err := CaptureFiles(st)
	if err != nil {
		return nil, err
	}
	f := &File{
		Version:  Version,
		Name:     name,
		SavedAt:  time.Now().UnixMilli(),
		Settings: s,
		Feishu:   feishu,
		Prefs:    p,
		Plugins:  plugins,
		Daemon:   daemon,
	}
	f.Daemon.Version = 2
	f.Daemon.Saved = f.SavedAt
	f.Daemon.Ended = nil
	if f.Settings.Check() != nil {
		return nil, errSettings
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return f, nil
}

type profileError string

func (e profileError) Error() string { return string(e) }

const errSettings = profileError("current settings are not valid")

// ApplySettings writes f's settings and Feishu secret. It is separate from
// the preferences and plugins so a load can build the new sessions with
// the new shell and theme while leaving the app's preferences untouched
// until the switch is ready.
func ApplySettings(f *File) error {
	if err := f.Validate(); err != nil {
		return err
	}
	if err := settings.Save(f.Settings); err != nil {
		return err
	}
	if f.Feishu != nil {
		if err := settings.SaveFeishuSecret(*f.Feishu); err != nil {
			return err
		}
	} else if err := os.Remove(settings.FeishuSecretPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ApplyPluginsState writes f's plugin registry, plugin configuration and
// plugin secrets.
func ApplyPluginsState(st *manifest.Store, f *File) error {
	if err := f.Validate(); err != nil {
		return err
	}
	return ApplyPlugins(st, f.Plugins)
}

// ApplyPrefs writes f's app preferences.
func ApplyPrefs(f *File) error {
	if err := f.Validate(); err != nil {
		return err
	}
	p := f.Prefs
	p.Normalize()
	return p.Save()
}

// ApplyPrefsPlugins writes f's app preferences and plugin state.
func ApplyPrefsPlugins(st *manifest.Store, f *File) error {
	if err := ApplyPluginsState(st, f); err != nil {
		return err
	}
	return ApplyPrefs(f)
}

// ApplyFiles writes the settings, preferences and plugin state of f,
// replacing what is on disk. The caller keeps the previous state to roll
// back on error.
func ApplyFiles(st *manifest.Store, f *File) error {
	if err := ApplySettings(f); err != nil {
		return err
	}
	return ApplyPrefsPlugins(st, f)
}
