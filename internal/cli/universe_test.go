package cli

import (
	"context"
	"encoding/json"

	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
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
	mux := http.NewServeMux()
	mux.HandleFunc("/api/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		dir, _ := os.Getwd()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"agent": filepath.Base(dir), "method": r.Method, "body": string(body)})
	})
	mux.HandleFunc("/api/same", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.Handle("/", http.FileServer(http.Dir(".")))
	t.Fatal(http.ListenAndServe(addr, mux))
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
	// --cmd is optional now, so the arena id is what must be named.
	if err := universeCmd(nil, []string{"preview"}); err == nil {
		t.Fatal("expected missing arena id error")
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

func TestUniverseMetricsRequestAndCombine(t *testing.T) {
	a, argv := universeFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var combined string
	var started bool
	err := previewUniverse(ctx, a, argv, func(url string) {
		started = true
		defer cancel()
		getJSON := func(method, path string, body string, out any) int {
			t.Helper()
			var rd io.Reader
			if body != "" {
				rd = strings.NewReader(body)
			}
			req, err := http.NewRequestWithContext(ctx, method, url+strings.TrimPrefix(path, "/"), rd)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if out != nil {
				if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
					t.Fatalf("%s %s: %v", method, path, err)
				}
			}
			return resp.StatusCode
		}
		var metrics universeMetricsResponse
		if code := getJSON(http.MethodGet, "/universe/metrics", "", &metrics); code != 200 || len(metrics.Lanes) != 2 {
			t.Fatalf("metrics: %d %+v", code, metrics)
		}
		for i, m := range metrics.Lanes {
			if !m.Reachable || m.SessionID != a.Contestants[i].SessionID || m.MemoryMB <= 0 {
				t.Fatalf("lane %d metrics: %+v", i, m)
			}
		}
		var diff universeRequestResponse
		if code := getJSON(http.MethodPost, "/universe/request", `{"method":"POST","path":"/api/echo","body":"hi"}`, &diff); code != 200 || len(diff.Lanes) != 2 {
			t.Fatalf("request: %d %+v", code, diff)
		}
		if diff.Same || diff.Lanes[0].Status != 200 || !strings.Contains(diff.Lanes[0].Body, `"hi"`) || diff.Lanes[0].Body == diff.Lanes[1].Body {
			t.Fatalf("expected differing echoes: %+v", diff)
		}
		var same universeRequestResponse
		if code := getJSON(http.MethodPost, "/universe/request", `{"path":"/api/same"}`, &same); code != 200 || !same.Same {
			t.Fatalf("expected identical responses: %d %+v", code, same)
		}
		if code := getJSON(http.MethodPost, "/universe/combine", `{"request":""}`, nil); code != 400 {
			t.Fatalf("empty combine request returned %d", code)
		}
		var res proto.ArenaCombineResult
		if code := getJSON(http.MethodPost, "/universe/combine", `{"request":"alpha's nav"}`, &res); code != 200 || res.Branch != "combined-branch" || res.Prompt != "alpha's nav" {
			t.Fatalf("combine: %d %+v", code, res)
		}
		if combined != "alpha's nav" {
			t.Fatalf("combine callback got %q", combined)
		}
	}, universeOptions{Combine: func(request string) (proto.ArenaCombineResult, error) {
		combined = request
		return proto.ArenaCombineResult{Branch: "combined-branch", PaneID: "p1", Agent: "claude", Prompt: request}, nil
	}})
	if err != nil || !started {
		t.Fatalf("preview did not run: %v", err)
	}
}

func TestUniverseBridge(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	if out, err := exec.Command(node, "testdata/universe.test.cjs").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestUniverseAutomaticPreview(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no static server")
	}
	a, _ := universeFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	ready := false
	err := previewUniverse(ctx, a, nil, func(url string) {
		defer cancel()
		resp, err := http.Get(url)
		if err != nil {
			t.Error(err)
			return
		}
		defer resp.Body.Close()
		ready = resp.StatusCode == http.StatusOK
	})
	if err != nil || !ready {
		t.Fatal(err, ready)
	}
}
