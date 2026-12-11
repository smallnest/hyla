package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
)

// tenantTokenInvalid is Feishu's answer to a request signed with a tenant
// access token it no longer takes.
const tenantTokenInvalid = 99991663

// larkClient is the client the bridge runs its API calls on. It differs
// from lark.NewClient's own in two things, both of which the SDK gets
// wrong for a machine that sleeps: the tenant token's expiry, and a token
// Feishu has stopped taking.
//
// The token is good for two hours, and the SDK hands it out until its own
// clock says otherwise. That clock is monotonic, which stops while the
// machine sleeps: a token that expired during a sleep is served again for
// as long as the sleep lasted, and every request signed with it comes back
// 99991663 (a message, a card, the bot's own identity) until the cache
// runs out. Feishu stops taking a token the moment the app's secret is set
// again too, which no clock predicts.
//
// tokenCache expires by the wall clock, so a sleep counts; tokenDropper
// reads each answer, and drops what is cached when Feishu refuses the
// token, so the SDK's own retry, which signs the request again, takes a
// new one instead of the one just refused.
func larkClient(appID, appSecret string) (*lark.Client, *tokenCache) {
	tokens := &tokenCache{}
	return lark.NewClient(appID, appSecret,
		lark.WithLogLevel(larkcore.LogLevelError),
		lark.WithTokenCache(tokens),
		lark.WithHttpClient(&http.Client{
			Transport: &tokenDropper{next: http.DefaultTransport, tokens: tokens},
		})), tokens
}

// tokenCache is the SDK's cache of the tokens it takes, expired by the
// wall clock rather than the monotonic one.
type tokenCache struct {
	m sync.Map // key: string, value: cachedToken
}

type cachedToken struct {
	value string
	// expires has no monotonic reading, which time.Now's does: the two
	// hours a token lives are the wall clock's, and a sleep moves it.
	expires time.Time
}

func (c *tokenCache) Get(_ context.Context, key string) (string, error) {
	v, ok := c.m.Load(key)
	if !ok {
		return "", nil
	}
	token := v.(cachedToken)
	if token.expires.After(time.Now()) {
		return token.value, nil
	}
	c.m.Delete(key)
	return "", nil
}

func (c *tokenCache) Set(_ context.Context, key, value string, ttl time.Duration) error {
	// Round(0) takes away the monotonic reading: without it, a token
	// handed out an hour before a sleep would still look fresh an hour
	// after it, when Feishu has long expired it.
	c.m.Store(key, cachedToken{value: value, expires: time.Now().Add(ttl).Round(0)})
	return nil
}

// Drop forgets every token, so the next request takes a new one.
func (c *tokenCache) Drop() {
	c.m.Range(func(key, _ any) bool {
		c.m.Delete(key)
		return true
	})
}

// tokenDropper is the HTTP the client runs on: it hands Feishu's answer on
// as it came, and when that answer is 99991663, it drops the cached
// tokens. The SDK's retry then signs the request with a token it takes
// from Feishu again, rather than the one that was just refused.
type tokenDropper struct {
	next   http.RoundTripper
	tokens *tokenCache
}

func (d *tokenDropper) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := d.next.RoundTrip(req)
	if err != nil {
		return resp, err
	}
	// Only Feishu's JSON answers carry a code, and a file download's body
	// is too big to read here and not worth it.
	if resp == nil || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		return resp, nil
	}
	body, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	if readErr == nil && refused(body) {
		d.tokens.Drop()
	}
	return resp, nil
}

// refused says whether an answer is the 99991663 the tenant token it was
// signed with earns once Feishu stops taking it.
func refused(body []byte) bool {
	var out struct {
		Code int `json:"code"`
	}
	return json.Unmarshal(body, &out) == nil && out.Code == tenantTokenInvalid
}
