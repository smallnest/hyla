// Package profile defines Hyla profiles: manual snapshots of a machine's
// Hyla state, which can be saved to a file, exported, imported and loaded
// as the current state.
package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hyla/internal/app/prefs"
	"hyla/internal/appdir"
	"hyla/internal/plugins/manifest"
	"hyla/internal/settings"
)

const (
	// Version is the profile file format this Hyla writes and reads.
	Version = 1
	// Ext is the extension of a managed profile file.
	Ext = ".json"
)

// File is one saved profile. It is plain JSON: it contains secrets such as
// tokens and credentials, and is written with mode 0600.
type File struct {
	Version  int                    `json:"version"`
	Name     string                 `json:"name,omitempty"`
	SavedAt  int64                  `json:"savedAt"`
	Settings settings.Settings      `json:"settings"`
	Feishu   *settings.FeishuSecret `json:"feishuSecret,omitempty"`
	Prefs    prefs.Prefs            `json:"prefs"`
	Plugins  Plugins                `json:"plugins"`
	Daemon   Daemon                 `json:"daemon"`
}

// Plugins is the plugin state a profile carries: the registry's enable
// state, each plugin's configuration, and its secrets. Installed plugin
// files, plugin data, logs and caches are not included.
type Plugins struct {
	Registry *manifest.Registry           `json:"registry,omitempty"`
	Config   map[string]map[string]any    `json:"config,omitempty"`
	Secrets  map[string]map[string]string `json:"secrets,omitempty"`
}

// Meta is one profile in the managed directory, as the list shows it.
type Meta struct {
	Name       string `json:"name"`
	SavedAt    int64  `json:"savedAt,omitempty"`
	Version    int    `json:"version,omitempty"`
	Projects   int    `json:"projects,omitempty"`
	Sessions   int    `json:"sessions,omitempty"`
	Panes      int    `json:"panes,omitempty"`
	HasSecrets bool   `json:"hasSecrets,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Summary describes a profile before it is loaded, for its confirmation
// and CLI output.
type Summary struct {
	Name          string   `json:"name,omitempty"`
	Path          string   `json:"path,omitempty"`
	Version       int      `json:"version"`
	SavedAt       int64    `json:"savedAt"`
	Projects      int      `json:"projects"`
	Sessions      int      `json:"sessions"`
	Panes         int      `json:"panes"`
	Plugins       int      `json:"plugins"`
	AgentSessions int      `json:"agentSessions"`
	Commands      int      `json:"commands"`
	HasSecrets    bool     `json:"hasSecrets"`
	Warnings      []string `json:"warnings,omitempty"`
}

// ErrExists is returned when saving would overwrite a profile without
// permission to.
var ErrExists = errors.New("profile already exists")

// ErrNotFound is returned when a named profile does not exist.
var ErrNotFound = errors.New("profile not found")

// Dir is where named profiles live.
func Dir() string { return filepath.Join(appdir.Dir(), "profiles") }

// PreviousPath is where the state before the last load is kept, as the
// single restore point. It is hidden and not listed among profiles.
func PreviousPath() string { return filepath.Join(Dir(), ".previous.json") }

// ValidName reports whether name is usable as a managed profile name.
func ValidName(name string) error {
	switch {
	case name == "":
		return errors.New("a profile needs a name")
	case strings.TrimSpace(name) != name:
		return errors.New("profile name has leading or trailing spaces")
	case strings.HasPrefix(name, "."):
		return errors.New("profile name may not start with a dot")
	case strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0):
		return errors.New("profile name may not contain path separators")
	}
	return nil
}

// NameFromPath is the default name of a profile file: its base name
// without its extension.
func NameFromPath(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// ManagedPath returns the file of the managed profile name.
func ManagedPath(name string) (string, error) {
	if err := ValidName(name); err != nil {
		return "", err
	}
	return filepath.Join(Dir(), name+Ext), nil
}

// Validate checks a profile's version and every field before anything is
// changed.
func (f *File) Validate() error {
	if f == nil {
		return errors.New("empty profile")
	}
	if f.Version != Version {
		return fmt.Errorf("unsupported profile version %d (this Hyla reads version %d)", f.Version, Version)
	}
	if f.Settings.Check() != nil {
		return errors.New("settings are not valid")
	}
	if f.Feishu != nil && (f.Feishu.AppID == "" || f.Feishu.AppSecret == "") {
		return errors.New("Feishu secret needs both an app ID and an app secret")
	}
	if errs := prefs.Validate(f.Prefs); len(errs) > 0 {
		return fmt.Errorf("preferences: %s", strings.Join(errs, "; "))
	}
	if err := f.Plugins.Validate(); err != nil {
		return fmt.Errorf("plugins: %w", err)
	}
	if errs := f.Daemon.Validate(); len(errs) > 0 {
		return fmt.Errorf("sessions: %s", strings.Join(errs, "; "))
	}
	return nil
}

// Validate checks plugin IDs and JSON shapes.
func (p *Plugins) Validate() error {
	if p == nil {
		return nil
	}
	if p.Registry != nil {
		for id := range p.Registry.Plugins {
			if err := manifest.ValidateID(id); err != nil {
				return fmt.Errorf("registry: %w", err)
			}
		}
	}
	for id, cfg := range p.Config {
		if err := manifest.ValidateID(id); err != nil {
			return fmt.Errorf("config: %w", err)
		}
		if cfg == nil {
			return fmt.Errorf("config for %s is not an object", id)
		}
	}
	for id, sec := range p.Secrets {
		if err := manifest.ValidateID(id); err != nil {
			return fmt.Errorf("secrets: %w", err)
		}
		if sec == nil {
			return fmt.Errorf("secrets for %s is not an object", id)
		}
	}
	return nil
}

// Parse decodes and validates a profile from a file's bytes.
func Parse(data []byte) (*File, error) {
	var f File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("read profile: trailing data after the profile")
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return &f, nil
}

// ReadFile reads and validates a profile at path.
func ReadFile(path string) (*File, []byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, fmt.Errorf("%w: %s", ErrNotFound, path)
		}
		return nil, nil, err
	}
	f, err := Parse(data)
	if err != nil {
		return nil, nil, err
	}
	return f, data, nil
}

// Encode renders a profile as indented JSON.
func Encode(f *File) ([]byte, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".profile-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	cleanup = false
	return os.Chmod(path, 0o600)
}

// WriteTo writes a profile to an arbitrary local file. It refuses to
// overwrite an existing file unless overwrite is true.
func WriteTo(path string, f *File, overwrite bool) error {
	if path == "" {
		return errors.New("profile path is empty")
	}
	if !overwrite {
		if _, err := os.Stat(path); err == nil {
			return ErrExists
		}
	}
	data, err := Encode(f)
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

// SaveManaged writes a named profile into the managed directory.
func SaveManaged(name string, f *File, overwrite bool) error {
	path, err := ManagedPath(name)
	if err != nil {
		return err
	}
	f.Name = name
	if f.Version == 0 {
		f.Version = Version
	}
	if f.SavedAt == 0 {
		f.SavedAt = time.Now().UnixMilli()
	}
	if err := f.Validate(); err != nil {
		return err
	}
	if !overwrite {
		if _, err := os.Stat(path); err == nil {
			return ErrExists
		}
	}
	return WriteTo(path, f, true)
}

// LoadManaged reads a named profile from the managed directory.
func LoadManaged(name string) (*File, error) {
	path, err := ManagedPath(name)
	if err != nil {
		return nil, err
	}
	f, _, err := ReadFile(path)
	return f, err
}

// List returns the managed profiles, skipping hidden files. A corrupt
// profile is still listed, with Error set, so it can be deleted.
func List() ([]Meta, error) {
	entries, err := os.ReadDir(Dir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Meta
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, Ext) {
			continue
		}
		profileName := strings.TrimSuffix(name, Ext)
		path := filepath.Join(Dir(), name)
		f, _, rerr := ReadFile(path)
		if rerr != nil {
			out = append(out, Meta{Name: profileName, Error: rerr.Error()})
			continue
		}
		m := f.Meta(profileName)
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b Meta) int {
		if a.SavedAt != b.SavedAt {
			if a.SavedAt > b.SavedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out, nil
}

// Meta summarizes f for the profile list.
func (f *File) Meta(name string) Meta {
	if name == "" {
		name = f.Name
	}
	m := Meta{
		Name: name, SavedAt: f.SavedAt, Version: f.Version,
		Projects: len(f.Daemon.Projects), Sessions: len(f.Daemon.Sessions),
		HasSecrets: f.HasSecrets(),
	}
	for _, s := range f.Daemon.Sessions {
		m.Panes += len(s.Panes)
	}
	return m
}

// Summary describes f for a confirmation or CLI output.
func (f *File) Summary(name, path string) Summary {
	if name == "" {
		name = f.Name
	}
	s := Summary{
		Name: name, Path: path, Version: f.Version, SavedAt: f.SavedAt,
		Projects: len(f.Daemon.Projects), Sessions: len(f.Daemon.Sessions),
		HasSecrets: f.HasSecrets(),
	}
	for _, sess := range f.Daemon.Sessions {
		s.Panes += len(sess.Panes)
		for _, p := range sess.Panes {
			if p.Agent != nil {
				s.AgentSessions++
			}
			if len(p.Command) > 0 {
				s.Commands++
			}
		}
	}
	if f.Plugins.Registry != nil {
		s.Plugins = len(f.Plugins.Registry.Plugins)
	}
	return s
}

// HasSecrets reports whether the profile carries any token, password or
// other secret.
func (f *File) HasSecrets() bool {
	if f == nil {
		return false
	}
	if f.Settings.ListenToken != "" || f.Settings.BeaconTowerToken != "" || f.Settings.Feishu != nil || f.Feishu != nil {
		return true
	}
	if len(f.Plugins.Secrets) > 0 {
		return true
	}
	for _, r := range f.Prefs.RemoteHosts {
		if r.Token != "" {
			return true
		}
	}
	for _, kv := range f.Settings.Env {
		if looksSecret(kv) {
			return true
		}
	}
	return false
}

func looksSecret(kv string) bool {
	k, _, ok := strings.Cut(kv, "=")
	if !ok {
		return false
	}
	k = strings.ToUpper(k)
	for _, word := range []string{"TOKEN", "SECRET", "PASSWORD", "API_KEY", "APIKEY", "CREDENTIAL"} {
		if strings.Contains(k, word) {
			return true
		}
	}
	return false
}

// LoadSource reads a profile from a managed name or a file path.
func LoadSource(name, path string) (*File, string, error) {
	if path != "" {
		f, _, err := ReadFile(path)
		return f, path, err
	}
	if name == "" {
		return nil, "", errors.New("name a profile or give a file")
	}
	p, err := ManagedPath(name)
	if err != nil {
		return nil, "", err
	}
	f, _, err := ReadFile(p)
	return f, p, err
}

// Import copies a profile from src into the managed directory.
func Import(src, name string, overwrite bool) (Meta, error) {
	f, _, err := ReadFile(src)
	if err != nil {
		return Meta{}, err
	}
	if name == "" {
		name = NameFromPath(src)
	}
	if err := ValidName(name); err != nil {
		return Meta{}, err
	}
	if err := SaveManaged(name, f, overwrite); err != nil {
		return Meta{}, err
	}
	return f.Meta(name), nil
}

// Export copies a managed profile to dest.
func Export(name, dest string, overwrite bool) error {
	f, err := LoadManaged(name)
	if err != nil {
		return err
	}
	return WriteTo(dest, f, overwrite)
}

// Rename renames a managed profile. It keeps its saved time and content.
func Rename(oldName, newName string) error {
	if err := ValidName(newName); err != nil {
		return err
	}
	oldPath, err := ManagedPath(oldName)
	if err != nil {
		return err
	}
	newPath, err := ManagedPath(newName)
	if err != nil {
		return err
	}
	if oldName == newName {
		return nil
	}
	if _, err := os.Stat(oldPath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrNotFound, oldName)
		}
		return err
	}
	if _, err := os.Stat(newPath); err == nil {
		return ErrExists
	}
	f, _, err := ReadFile(oldPath)
	if err != nil {
		return err
	}
	f.Name = newName
	if err := WriteTo(newPath, f, false); err != nil {
		return err
	}
	return os.Remove(oldPath)
}

// Delete removes a managed profile.
func Delete(name string) error {
	path, err := ManagedPath(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrNotFound, name)
		}
		return err
	}
	return nil
}

// WritePrevious keeps the current state as the single restore point.
func WritePrevious(f *File) error {
	f.Version = Version
	if f.SavedAt == 0 {
		f.SavedAt = time.Now().UnixMilli()
	}
	return WriteTo(PreviousPath(), f, true)
}

// ReadPrevious reads the restore point, if there is one.
func ReadPrevious() (*File, error) {
	f, _, err := ReadFile(PreviousPath())
	return f, err
}
