package cli

import (
	"context"

	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"hyla/internal/proto"
)

func TestUniverseServer(t *testing.T) {
	if os.Getenv("HYLA_UNIVERSE_FIXTURE") != "yes" {
		return
	}
	port := os.Getenv("PORT")
	if os.Args[len(os.Args)-1] != port {
		t.Fatal("missing port substitution")
	}
	addr := net.JoinHostPort(os.Getenv("HOST"), port)
	if err := os.WriteFile("server", []byte(addr), 0600); err != nil {
		t.Fatal(err)
	}
	t.Fatal(http.ListenAndServe(addr, http.FileServer(http.Dir("."))))
}

func universeFixture(t *testing.T) (proto.Arena, []string) {
	t.Helper()
	t.Setenv("HYLA_UNIVERSE_FIXTURE", "yes")
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := proto.Arena{ID: "ar_fixture", Status: "running"}
	for _, name := range []string{"<alpha>", "beta"} {
		dir := t.TempDir()
		page := `<!doctype html><title>demo</title><button id="ok" onclick="this.textContent='Done'">Click</button><input type="search" id="q" data-hyla-sync><input type="password" id="password"><p style="height:250vh">` + name + `</p>`
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0600); err != nil {
			t.Fatal(err)
		}
		a.Contestants = append(a.Contestants, proto.ArenaContestant{Agent: name, SessionID: name + "-id", Worktree: dir})
	}
	return a, []string{path, "-test.run=^TestUniverseServer$", "--", "{port}"}
}

func TestUniversePreview(t *testing.T) {
	a, argv := universeFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var started bool
	err := previewUniverse(ctx, a, argv, func(url string) {
		started = true
		defer cancel()
		get := func(host string) (string, int) {
			t.Helper()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				t.Fatal(err)
			}
			if host != "" {
				req.Host = host
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			return string(body), resp.StatusCode
		}
		page, status := get("")
		hosts := regexp.MustCompile(`src="http://([a-z0-9]+\.localhost:[0-9]+)/"`).FindAllStringSubmatch(page, -1)
		if status != 200 || len(hosts) != 2 || hosts[0][1] == hosts[1][1] || strings.Contains(page, "<alpha>") {
			t.Fatalf("bad comparison page: %s", page)
		}
		if _, status := get("invalid.localhost"); status != 404 {
			t.Fatalf("unknown origin returned %d", status)
		}
		for i, m := range hosts {
			body, status := get(m[1])
			if status != 200 || !strings.Contains(body, a.Contestants[i].Agent) || !strings.Contains(body, "hyla-ready") {
				t.Fatalf("missing worktree page or sync bridge: %s", body)
			}
		}
	})
	if err != nil || !started {
		t.Fatalf("preview did not run: %v", err)
	}
	for _, c := range a.Contestants {
		addr, err := os.ReadFile(filepath.Join(c.Worktree, "server"))
		if err != nil {
			t.Fatal(err)
		}
		if conn, err := net.DialTimeout("tcp", string(addr), time.Second); err == nil {
			conn.Close()
			t.Fatalf("server still running: %s", addr)
		}
	}
}

func TestUniverseInvalid(t *testing.T) {
	if err := universeCmd(nil, []string{"preview", "test"}); err == nil {
		t.Fatal("expected missing command error")
	}
	a, args := universeFixture(t)
	a.Contestants[1].Worktree = ""
	err := previewUniverse(t.Context(), a, args, func(string) { t.Fatal("missing worktree accepted") })
	if err == nil || !strings.Contains(err.Error(), "beta") {
		t.Fatalf("expected worktree error: %v", err)
	}
}

func TestUniverseExit(t *testing.T) {
	a, argv := universeFixture(t)
	t.Setenv("HYLA_UNIVERSE_FIXTURE", "no")
	args := []string{argv[0], "-test.run=^TestUniverseServer$"}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := previewUniverse(ctx, a, args, func(string) { t.Fatal("unexpected launch") })
	if err == nil || !strings.Contains(err.Error(), "preview exited") {
		t.Fatalf("expected early exit: %v", err)
	}
}
