package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"hyla/internal/plugins/manifest"
)

// CapturePlugins gathers the enabled state, per-plugin configuration and
// secrets of the plugins in st. Plugin binaries and installed files,
// plugin-data, logs and caches are not included.
func CapturePlugins(st *manifest.Store) (Plugins, error) {
	if st == nil {
		st = manifest.DefaultStore()
	}
	var out Plugins
	reg, err := st.LoadRegistry()
	if err != nil {
		return out, err
	}
	if reg != nil && len(reg.Plugins) > 0 {
		out.Registry = reg
	}
	declared := declaredSecretKeys(st)
	ids := map[string]bool{}
	if reg != nil {
		for id := range reg.Plugins {
			ids[id] = true
		}
	}
	// Configuration files.
	if entries, err := os.ReadDir(st.ConfigDir()); err == nil {
		for _, e := range entries {
			if e.IsDir() || e.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			id := strings.TrimSuffix(e.Name(), ".json")
			if manifest.ValidateID(id) != nil {
				continue
			}
			raw, rerr := os.ReadFile(filepath.Join(st.ConfigDir(), e.Name()))
			if rerr != nil {
				return out, rerr
			}
			var cfg map[string]any
			if jerr := json.Unmarshal(raw, &cfg); jerr != nil {
				return out, fmt.Errorf("read plugin config %s: %w", id, jerr)
			}
			if cfg == nil {
				cfg = map[string]any{}
			}
			if out.Config == nil {
				out.Config = map[string]map[string]any{}
			}
			out.Config[id] = cfg
			ids[id] = true
		}
	}
	// Keys in fallback secret files, and keys the manifests declare.
	for id := range declared {
		ids[id] = true
	}
	secretKeys := map[string]map[string]bool{}
	addKey := func(id, k string) {
		if secretKeys[id] == nil {
			secretKeys[id] = map[string]bool{}
		}
		secretKeys[id][k] = true
	}
	for id := range ids {
		for _, k := range declared[id] {
			addKey(id, k)
		}
		if manifest.ValidateID(id) != nil {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(st.SecretsDir(), id+".json"))
		if rerr != nil {
			continue
		}
		var m map[string]string
		if json.Unmarshal(raw, &m) == nil {
			for k := range m {
				addKey(id, k)
			}
		}
	}
	for id, keys := range secretKeys {
		for k := range keys {
			val, ok, gerr := st.GetSecret(id, k)
			if gerr != nil {
				return out, fmt.Errorf("read plugin secret %s/%s: %w", id, k, gerr)
			}
			if !ok {
				continue
			}
			if out.Secrets == nil {
				out.Secrets = map[string]map[string]string{}
			}
			if out.Secrets[id] == nil {
				out.Secrets[id] = map[string]string{}
			}
			out.Secrets[id][k] = val
		}
	}
	return out, nil
}

// declaredSecretKeys maps each installed plugin to the keys of its
// settings declared as secrets.
func declaredSecretKeys(st *manifest.Store) map[string][]string {
	out := map[string][]string{}
	plugins, err := st.Discover()
	if err != nil {
		return out
	}
	for _, p := range plugins {
		if p.Manifest == nil {
			continue
		}
		for _, s := range p.Manifest.Settings {
			if s.Type == "secret" && s.Key != "" {
				out[p.Entry.ID] = append(out[p.Entry.ID], s.Key)
			}
		}
	}
	for id := range out {
		sort.Strings(out[id])
	}
	return out
}

// ApplyPlugins replaces the plugin registry, configuration and secrets in
// st with p. Installed plugin files and plugin-data are left as they are.
func ApplyPlugins(st *manifest.Store, p Plugins) error {
	if st == nil {
		st = manifest.DefaultStore()
	}
	if err := p.Validate(); err != nil {
		return err
	}
	// Remember the current secret keys before changing the registry, so
	// keys of plugins about to be disabled are cleared too.
	currentKeys := map[string]map[string]bool{}
	add := func(keys map[string]map[string]bool, id, k string) {
		if keys[id] == nil {
			keys[id] = map[string]bool{}
		}
		keys[id][k] = true
	}
	for id, keys := range declaredSecretKeys(st) {
		for _, k := range keys {
			add(currentKeys, id, k)
		}
	}
	if entries, err := os.ReadDir(st.SecretsDir()); err == nil {
		for _, e := range entries {
			if e.IsDir() || e.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			id := strings.TrimSuffix(e.Name(), ".json")
			if manifest.ValidateID(id) != nil {
				continue
			}
			raw, rerr := os.ReadFile(filepath.Join(st.SecretsDir(), e.Name()))
			if rerr != nil {
				continue
			}
			var m map[string]string
			if json.Unmarshal(raw, &m) == nil {
				for k := range m {
					add(currentKeys, id, k)
				}
			}
		}
	}
	reg := p.Registry
	if reg == nil {
		reg = &manifest.Registry{Version: 1, Plugins: map[string]manifest.RegistryEntry{}}
	}
	if err := st.SaveRegistry(reg); err != nil {
		return err
	}
	// Replace configuration files.
	if entries, err := os.ReadDir(st.ConfigDir()); err == nil {
		for _, e := range entries {
			if e.IsDir() || e.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			if rerr := os.Remove(filepath.Join(st.ConfigDir(), e.Name())); rerr != nil && !os.IsNotExist(rerr) {
				return rerr
			}
		}
	}
	for id, cfg := range p.Config {
		if err := st.SaveConfig(id, cfg); err != nil {
			return err
		}
	}
	// Clear secrets no longer in the profile.
	for id, keys := range currentKeys {
		for k := range keys {
			if _, want := p.Secrets[id][k]; want {
				continue
			}
			if err := st.DeleteSecret(id, k); err != nil {
				return err
			}
		}
	}
	for id, keys := range p.Secrets {
		names := make([]string, 0, len(keys))
		for k := range keys {
			names = append(names, k)
		}
		slices.Sort(names)
		for _, k := range names {
			if err := st.SetSecret(id, k, keys[k]); err != nil {
				return err
			}
		}
	}
	return nil
}
