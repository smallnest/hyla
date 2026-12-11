package feishu

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A token's two hours are the wall clock's: a sleep, which the monotonic
// clock does not count, still ends it.
func TestTokenCacheKeepsTheWallClock(t *testing.T) {
	c := &tokenCache{}
	ctx := context.Background()

	if err := c.Set(ctx, "k", "v", 10*time.Millisecond); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got, _ := c.Get(ctx, "k"); got != "v" {
		t.Fatalf("Get before the token expired = %q, want %q", got, "v")
	}
	v, ok := c.m.Load("k")
	if !ok {
		t.Fatal("the token is not in the cache")
	}
	token := v.(cachedToken)
	if token.expires != token.expires.Round(0) {
		t.Errorf("the expiry %v keeps a monotonic reading, which stops while the machine sleeps", token.expires)
	}

	time.Sleep(20 * time.Millisecond)
	if got, _ := c.Get(ctx, "k"); got != "" {
		t.Errorf("Get after the token expired = %q, want it gone", got)
	}
}

// An answer that refuses the token leaves nothing cached, so the SDK's
// retry signs its request again instead of repeating the refused token.
func TestTokenDropperForgetsARefusedToken(t *testing.T) {
	c := &tokenCache{}
	ctx := context.Background()
	if err := c.Set(ctx, "k", "v", time.Hour); err != nil {
		t.Fatalf("Set: %v", err)
	}
	d := &tokenDropper{
		next: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return jsonAnswer(`{"code":99991663,"msg":"Invalid access token"}`)
		}),
		tokens: c,
	}
	resp, err := d.RoundTrip(&http.Request{})
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the answer: %v", err)
	}
	if !strings.Contains(string(body), "99991663") {
		t.Errorf("the answer the SDK reads = %q, want it as Feishu sent it", body)
	}
	if got, _ := c.Get(ctx, "k"); got != "" {
		t.Errorf("the refused token is still cached: %q", got)
	}
}

// Every other answer leaves the cache alone, and a file's body is handed
// on without being read.
func TestTokenDropperKeepsTheOtherAnswersWhole(t *testing.T) {
	for _, tc := range []struct {
		name        string
		contentType string
		body        string
	}{
		{"a token that works", "application/json; charset=utf-8", `{"code":0,"msg":"ok"}`},
		{"a file", "application/octet-stream", "99991663"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &tokenCache{}
			if err := c.Set(context.Background(), "k", "v", time.Hour); err != nil {
				t.Fatalf("Set: %v", err)
			}
			d := &tokenDropper{
				next: roundTripFunc(func(*http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{tc.contentType}},
						Body:       io.NopCloser(strings.NewReader(tc.body)),
					}, nil
				}),
				tokens: c,
			}
			resp, err := d.RoundTrip(&http.Request{})
			if err != nil {
				t.Fatalf("RoundTrip: %v", err)
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("reading the answer: %v", err)
			}
			if string(body) != tc.body {
				t.Errorf("the body = %q, want %q", body, tc.body)
			}
			if got, _ := c.Get(context.Background(), "k"); got != "v" {
				t.Errorf("the cached token = %q, want it kept", got)
			}
		})
	}
}

func jsonAnswer(body string) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json; charset=utf-8"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
