package cli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

//go:embed universe.html
var universePage string

//go:embed universe.js
var universeBridge string

const universeBodyLimit = 64 << 10

// universeLaneMetrics is one lane's row in the page's metrics panel.
type universeLaneMetrics struct {
	Agent          string  `json:"agent"`
	SessionID      string  `json:"sessionId"`
	Status         string  `json:"status,omitempty"`
	Files          int     `json:"files"`
	Added          int     `json:"added"`
	Removed        int     `json:"removed"`
	Commits        int     `json:"commits"`
	TestStatus     string  `json:"testStatus,omitempty"`
	TestExitCode   int     `json:"testExitCode,omitempty"`
	TestDurationMs int64   `json:"testDurationMs,omitempty"`
	TestOutput     string  `json:"testOutput,omitempty"`
	Reachable      bool    `json:"reachable"`
	LatencyMs      float64 `json:"latencyMs"`
	Bytes          int64   `json:"bytes"`
	MemoryMB       float64 `json:"memoryMB"`
}

type universeMetricsResponse struct {
	Lanes []universeLaneMetrics `json:"lanes"`
}

type universeRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

type universeRequestLane struct {
	Agent     string  `json:"agent"`
	Status    int     `json:"status"`
	LatencyMs float64 `json:"latencyMs"`
	Body      string  `json:"body"`
	Truncated bool    `json:"truncated,omitempty"`
	Error     string  `json:"error,omitempty"`
}

type universeRequestResponse struct {
	Lanes []universeRequestLane `json:"lanes"`
	Same  bool                  `json:"same"`
}

func universeHandler(host, id string, lanes []universeLane, pids []int, opt universeOptions) (http.Handler, error) {
	t, err := template.New("comparison").Parse(universePage)
	if err != nil {
		return nil, err
	}
	var page bytes.Buffer
	if err := t.Execute(&page, struct {
		ID    string
		Lanes []universeLane
	}{id, lanes}); err != nil {
		return nil, err
	}
	origin := "http://" + host
	bridge := fmt.Sprintf("<script>(()=>{const controller=%q;\n%s\n})();</script>", origin, universeBridge)
	proxies := make(map[string]http.Handler, len(lanes))
	for _, lane := range lanes {
		target := &url.URL{Scheme: "http", Host: lane.upstream}
		proxies[lane.Host] = &httputil.ReverseProxy{
			Rewrite: func(p *httputil.ProxyRequest) {
				p.SetURL(target)
				p.Out.Header.Set("Accept-Encoding", "identity")
				if p.In.Header.Get("Origin") == "http://"+lane.Host {
					p.Out.Header.Set("Origin", target.String())
				}
			},
			ModifyResponse: func(res *http.Response) error {
				media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
				if media == "text/html" && res.Request.Method == http.MethodGet && res.StatusCode == http.StatusOK && res.Header.Get("Content-Encoding") == "" {
					res.Header.Del("Content-Length")
					res.Header.Del("ETag")
					res.Header.Set("Cache-Control", "no-store")
					res.ContentLength = -1
					res.Body = struct {
						io.Reader
						io.Closer
					}{io.MultiReader(res.Body, strings.NewReader(bridge)), res.Body}
				}
				return nil
			},
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == host {
			switch {
			case r.URL.Path == "/" && r.Method == http.MethodGet:
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("X-Frame-Options", "DENY")
				w.Header().Set("Cache-Control", "no-store")
				w.Write(page.Bytes())
				return
			case r.URL.Path == "/universe/metrics" && r.Method == http.MethodGet:
				writeJSON(w, universeMetrics(lanes, pids), http.StatusOK)
				return
			case r.URL.Path == "/universe/request" && r.Method == http.MethodPost:
				var req universeRequest
				if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
					writeJSON(w, map[string]string{"error": err.Error()}, http.StatusBadRequest)
					return
				}
				writeJSON(w, compareRequest(lanes, req), http.StatusOK)
				return
			case r.URL.Path == "/universe/combine" && r.Method == http.MethodPost:
				var req struct {
					Request string `json:"request"`
				}
				if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
					writeJSON(w, map[string]string{"error": err.Error()}, http.StatusBadRequest)
					return
				}
				if strings.TrimSpace(req.Request) == "" {
					writeJSON(w, map[string]string{"error": "say which parts of which lanes to combine"}, http.StatusBadRequest)
					return
				}
				if opt.Combine == nil {
					writeJSON(w, map[string]string{"error": "combine is not available"}, http.StatusNotImplemented)
					return
				}
				res, err := opt.Combine(req.Request)
				if err != nil {
					writeJSON(w, map[string]string{"error": err.Error()}, http.StatusInternalServerError)
					return
				}
				writeJSON(w, res, http.StatusOK)
				return
			}
		}
		if proxy := proxies[r.Host]; proxy != nil {
			proxy.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	}), nil
}

func writeJSON(w http.ResponseWriter, v any, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// probeLane fetches the lane's root page and reports how long it took and
// how many bytes came back.
func probeLane(client *http.Client, upstream string) (latencyMs float64, n int64, ok bool) {
	start := time.Now()
	resp, err := client.Get("http://" + upstream + "/")
	if err != nil {
		return 0, 0, false
	}
	defer resp.Body.Close()
	n, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return float64(time.Since(start).Microseconds()) / 1000, n, true
}

func universeMetrics(lanes []universeLane, pids []int) universeMetricsResponse {
	res := universeMetricsResponse{Lanes: make([]universeLaneMetrics, len(lanes))}
	client := &http.Client{Timeout: 3 * time.Second}
	var wg sync.WaitGroup
	for i, lane := range lanes {
		pid := 0
		if i < len(pids) {
			pid = pids[i]
		}
		wg.Go(func() {
			c := lane.Contestant
			m := universeLaneMetrics{
				Agent: c.Agent, SessionID: c.SessionID, Status: string(c.Status),
				Files: c.Files, Added: c.Added, Removed: c.Removed, Commits: c.Commits,
				TestStatus: c.CheckStatus, TestExitCode: c.CheckExitCode,
				TestDurationMs: c.CheckDurationMs, TestOutput: c.CheckOutput,
				MemoryMB: processMemoryMB(pid),
			}
			m.LatencyMs, m.Bytes, m.Reachable = probeLane(client, lane.upstream)
			res.Lanes[i] = m
		})
	}
	wg.Wait()
	return res
}

func compareRequest(lanes []universeLane, req universeRequest) universeRequestResponse {
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	path := strings.TrimSpace(req.Path)
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		path = "/" + strings.TrimLeft(path, "/")
	}
	res := universeRequestResponse{Lanes: make([]universeRequestLane, len(lanes)), Same: true}
	client := &http.Client{Timeout: 10 * time.Second}
	var wg sync.WaitGroup
	for i, lane := range lanes {
		wg.Go(func() {
			out := universeRequestLane{Agent: lane.Contestant.Agent}
			var body io.Reader
			if req.Body != "" {
				body = strings.NewReader(req.Body)
			}
			httpReq, err := http.NewRequest(method, "http://"+lane.upstream+path, body)
			if err != nil {
				out.Error = err.Error()
				res.Lanes[i] = out
				return
			}
			for k, v := range req.Headers {
				if strings.TrimSpace(k) != "" {
					httpReq.Header.Set(k, v)
				}
			}
			start := time.Now()
			resp, err := client.Do(httpReq)
			out.LatencyMs = float64(time.Since(start).Microseconds()) / 1000
			if err != nil {
				out.Error = err.Error()
				res.Lanes[i] = out
				return
			}
			defer resp.Body.Close()
			data, _ := io.ReadAll(io.LimitReader(resp.Body, universeBodyLimit+1))
			if len(data) > universeBodyLimit {
				data, out.Truncated = data[:universeBodyLimit], true
			}
			out.Status, out.Body = resp.StatusCode, string(data)
			res.Lanes[i] = out
		})
	}
	wg.Wait()
	for i, l := range res.Lanes {
		if l.Error != "" || l.Status != res.Lanes[0].Status || l.Body != res.Lanes[0].Body || l.Truncated != res.Lanes[0].Truncated {
			res.Same = false
		}
		_ = i
	}
	return res
}
