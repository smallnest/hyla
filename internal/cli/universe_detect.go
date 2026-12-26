package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// previewScripts are the script names a project's dev server may go by, in
// the order Hyla prefers them.
var previewScripts = []string{"dev", "start", "serve", "preview"}

// detectPreviewCommand picks the command that starts a worktree's preview
// server, so "hyla universe preview" needs no --cmd for a project whose
// files say how to start it. The reserved port reaches the command both in
// the PORT and HOST environment and as {port}, which preview substitutes.
func detectPreviewCommand(dir string) ([]string, error) {
	detectors := []func(string) []string{
		detectNodePreview, detectDenoPreview, detectMakePreview, detectPythonPreview,
		detectRustPreview, detectGoPreview, detectStaticPreview,
	}
	for _, detect := range detectors {
		if cmd := detect(dir); cmd != nil {
			return cmd, nil
		}
	}
	return nil, fmt.Errorf("no preview command detected in %s; pass --cmd", dir)
}

// detectNodePreview reads package.json's scripts and the lockfile's package
// manager to run the project's dev script.
func detectNodePreview(dir string) []string {
	raw := map[string]any{}
	if !readJSON(filepath.Join(dir, "package.json"), &raw) {
		return nil
	}
	scripts := stringMap(raw["scripts"])
	script := ""
	for _, name := range previewScripts {
		if _, ok := scripts[name]; ok {
			script = name
			break
		}
	}
	if script == "" {
		return nil
	}
	manager := "npm"
	switch {
	case fileExists(filepath.Join(dir, "bun.lock")) || fileExists(filepath.Join(dir, "bun.lockb")):
		manager = "bun"
	case fileExists(filepath.Join(dir, "pnpm-lock.yaml")):
		manager = "pnpm"
	case fileExists(filepath.Join(dir, "yarn.lock")):
		manager = "yarn"
	}
	argv := []string{manager, "run", script}
	// A dependency alone does not mean the dev script accepts Vite flags.
	if words := strings.Fields(scripts[script]); len(words) > 0 && (words[0] == "vite" || words[0] == "parcel") {
		if manager == "npm" {
			argv = append(argv, "--")
		}
		argv = append(argv, "--host", "127.0.0.1", "--port", "{port}")
	}
	return argv
}

// detectDenoPreview runs a deno.json task.
func detectDenoPreview(dir string) []string {
	raw := map[string]any{}
	if !readJSON(filepath.Join(dir, "deno.json"), &raw) {
		return nil
	}
	tasks := stringMap(raw["tasks"])
	for _, task := range previewScripts {
		if _, ok := tasks[task]; ok {
			return []string{"deno", "task", task}
		}
	}
	return nil
}

var makePreviewTarget = regexp.MustCompile("(?m)^(dev|serve|start):")

// detectMakePreview runs a Makefile's dev, serve or start target.
func detectMakePreview(dir string) []string {
	for _, name := range []string{"Makefile", "makefile"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if m := makePreviewTarget.FindSubmatch(data); m != nil {
			return []string{"make", string(m[1])}
		}
	}
	return nil
}

// detectPythonPreview starts a Django project on the reserved port.
func detectPythonPreview(dir string) []string {
	if fileExists(filepath.Join(dir, "manage.py")) {
		return []string{"python3", "manage.py", "runserver", "127.0.0.1:{port}"}
	}
	return nil
}

func detectRustPreview(dir string) []string {
	if fileExists(filepath.Join(dir, "Cargo.toml")) {
		return []string{"cargo", "run"}
	}
	return nil
}

// detectGoPreview runs a main package, at the root or in cmd/.
func detectGoPreview(dir string) []string {
	if !fileExists(filepath.Join(dir, "go.mod")) {
		return nil
	}
	if fileExists(filepath.Join(dir, "main.go")) {
		return []string{"go", "run", "."}
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "cmd")); err == nil {
		var candidate string
		for _, entry := range entries {
			if entry.IsDir() && fileExists(filepath.Join(dir, "cmd", entry.Name(), "main.go")) {
				if candidate != "" {
					return nil
				}
				candidate = "./cmd/" + entry.Name()
			}
		}
		if candidate != "" {
			return []string{"go", "run", candidate}
		}
	}
	return nil
}

// detectStaticPreview serves a directory that only holds HTML.
func detectStaticPreview(dir string) []string {
	if fileExists(filepath.Join(dir, "index.html")) {
		return []string{"python3", "-m", "http.server", "{port}", "--bind", "127.0.0.1"}
	}
	return nil
}

func stringMap(v any) map[string]string {
	out := map[string]string{}
	if m, ok := v.(map[string]any); ok {
		for key, value := range m {
			if s, ok := value.(string); ok {
				out[key] = s
			}
		}
	}
	return out
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func readJSON(path string, v any) bool {
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, v) != nil {
		return false
	}
	return true
}
