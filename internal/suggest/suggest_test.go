package suggest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEndpoint(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://api.openai.com/v1", "https://api.openai.com/v1/chat/completions"},
		{"https://api.openai.com/v1/", "https://api.openai.com/v1/chat/completions"},
		{"https://host/v1/chat/completions", "https://host/v1/chat/completions"},
		{"https://host/v1/completions", "https://host/v1/completions"},
	}
	for _, c := range cases {
		if got := endpoint(c.in); got != c.want {
			t.Errorf("endpoint(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestClean(t *testing.T) {
	fenced := "\x60\x60\x60\n status\n\x60\x60\x60"
	cases := []struct{ in, want string }{
		{" status --short", "status --short"},
		{fenced, "status"},
		{" status\nand more", "status"},
		{"  ", ""},
	}
	for _, c := range cases {
		if got := clean(c.in); got != c.want {
			t.Errorf("clean(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestAskReadsTheCompletion(t *testing.T) {
	var gotAuth, gotModel, gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding the request: %v", err)
		}
		gotModel, _ = body["model"].(string)
		if msgs, ok := body["messages"].([]any); ok && len(msgs) > 0 {
			if m, ok := msgs[len(msgs)-1].(map[string]any); ok {
				gotUser, _ = m["content"].(string)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": " --short"}}},
		})
	}))
	defer srv.Close()

	cfg := Config{URL: srv.URL + "/v1", Key: "sk-test", Model: "gpt-test", Dir: "/tmp/w"}
	got, err := Ask(context.Background(), cfg, "git status")
	if err != nil {
		t.Fatalf("Ask = %v", err)
	}
	if got != "--short" {
		t.Fatalf("Ask = %q, want %q", got, "--short")
	}
	if gotAuth != "Bearer sk-test" {
		t.Errorf("Authorization = %q, want Bearer sk-test", gotAuth)
	}
	if gotModel != "gpt-test" {
		t.Errorf("model = %q, want gpt-test", gotModel)
	}
	if !strings.Contains(gotUser, "git status") || !strings.Contains(gotUser, "/tmp/w") {
		t.Errorf("user message = %q, want the draft and the directory", gotUser)
	}
}

func TestAskReportsTheEndpointsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{"message": "bad key"},
		})
	}))
	defer srv.Close()

	_, err := Ask(context.Background(), Config{URL: srv.URL, Model: "m"}, "ls")
	if err == nil {
		t.Fatal("Ask = nil, want an error")
	}
	if !strings.Contains(err.Error(), "bad key") {
		t.Fatalf("error = %v, want it to name bad key", err)
	}
}

func TestAskNeedsAnEndpointAndModel(t *testing.T) {
	if _, err := Ask(context.Background(), Config{Model: "m"}, "ls"); err == nil {
		t.Fatal("Ask without a URL = nil, want an error")
	}
	if _, err := Ask(context.Background(), Config{URL: "https://x"}, "ls"); err == nil {
		t.Fatal("Ask without a model = nil, want an error")
	}
}

func TestAskSkipsAnEmptyDraft(t *testing.T) {
	got, err := Ask(context.Background(), Config{URL: "https://x", Model: "m"}, "   ")
	if err != nil || got != "" {
		t.Fatalf("Ask(blank) = %q, %v, want empty and no error", got, err)
	}
}

func TestAskSendsTheScreenOnlyWhenAsked(t *testing.T) {
	var user string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if msgs, ok := body["messages"].([]any); ok && len(msgs) > 0 {
			if m, ok := msgs[len(msgs)-1].(map[string]any); ok {
				user, _ = m["content"].(string)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": ""}}}})
	}))
	defer srv.Close()

	cfg := Config{URL: srv.URL, Model: "m", Output: ""}
	if _, err := Ask(context.Background(), cfg, "ls"); err != nil {
		t.Fatalf("Ask = %v", err)
	}
	if strings.Contains(user, "the end of the terminal") {
		t.Errorf("user message = %q, want no screen", user)
	}
	cfg.Output = "ls\nfile1 file2"
	if _, err := Ask(context.Background(), cfg, "ls"); err != nil {
		t.Fatalf("Ask = %v", err)
	}
	if !strings.Contains(user, "file1 file2") {
		t.Errorf("user message = %q, want the screen", user)
	}
}
