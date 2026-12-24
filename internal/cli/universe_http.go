package cli

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

//go:embed universe.html
var universePage string

//go:embed universe.js
var universeBridge string

func universeHandler(host, id string, lanes []universeLane) (http.Handler, error) {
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
		if r.Host == host && r.URL.Path == "/" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(page.Bytes())
			return
		}
		if proxy := proxies[r.Host]; proxy != nil {
			proxy.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	}), nil
}
