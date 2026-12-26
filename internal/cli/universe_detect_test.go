package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDetectPreviewCommand(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name:  "npm dev script",
			files: map[string]string{"package.json": `{"scripts":{"build":"tsc","dev":"next dev"}}`},
			want:  []string{"npm", "run", "dev"},
		},
		{
			name: "bun and vite name the port",
			files: map[string]string{
				"package.json": `{"scripts":{"start":"vite"},"devDependencies":{"vite":"^5"}}`,
				"bun.lock":     "",
			},
			want: []string{"bun", "run", "start", "--host", "127.0.0.1", "--port", "{port}"},
		},
		{
			name: "pnpm prefers dev over serve",
			files: map[string]string{
				"package.json":   `{"scripts":{"serve":"x","dev":"y"}}`,
				"pnpm-lock.yaml": "",
			},
			want: []string{"pnpm", "run", "dev"},
		},
		{
			name:  "deno task",
			files: map[string]string{"deno.json": `{"tasks":{"dev":"deno run -A main.ts"}}`},
			want:  []string{"deno", "task", "dev"},
		},
		{
			name:  "makefile target",
			files: map[string]string{"Makefile": "all:\ngo build\nserve:\n./site\n"},
			want:  []string{"make", "serve"},
		},
		{
			name:  "django",
			files: map[string]string{"manage.py": "#!/usr/bin/env python\n"},
			want:  []string{"python3", "manage.py", "runserver", "127.0.0.1:{port}"},
		},
		{
			name:  "cargo",
			files: map[string]string{"Cargo.toml": "[package]\nname = demo\n"},
			want:  []string{"cargo", "run"},
		},
		{
			name:  "go main in cmd",
			files: map[string]string{"go.mod": "module demo\n", "cmd/api/main.go": "package main\n"},
			want:  []string{"go", "run", "./cmd/api"},
		},
		{
			name:  "static html",
			files: map[string]string{"index.html": "<!doctype html>\n"},
			want:  []string{"python3", "-m", "http.server", "{port}", "--bind", "127.0.0.1"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tc.files {
				writeFile(t, dir, name, body)
			}
			got, err := detectPreviewCommand(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("command = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDetectPreviewCommandUnknown(t *testing.T) {
	if _, err := detectPreviewCommand(t.TempDir()); err == nil || !strings.Contains(err.Error(), "--cmd") {
		t.Fatalf("empty project error = %v", err)
	}
}

func TestUniverseSyncBridge(t *testing.T) {
	// The bridge mirrors typing, focus and navigation as well as the scroll
	// and click it started with.
	for _, want := range []string{"hyla-field", "hyla-focus", "hyla-nav", "pushState", "location.assign"} {
		if !strings.Contains(universeBridge, want) {
			t.Errorf("bridge is missing %q", want)
		}
	}
	for _, action := range []string{"hyla-scroll", "hyla-click", "hyla-field", "hyla-focus", "hyla-nav"} {
		if !strings.Contains(universePage, action) {
			t.Errorf("missing forwarded action %s", action)
		}
	}
	if strings.Contains(universePage, `startsWith("hyla-")`) {
		t.Error("must not forward arbitrary control messages")
	}
}
