package server

import (
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strings"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
)

// NewSPAServer serves the selected build and proxies the REST API on the same origin.
func NewSPAServer(dist string) (*kratoshttp.Server, error) {
	if override := os.Getenv("FRONTEND_DIST"); override != "" {
		dist = override
	}
	assets := os.DirFS(dist)
	index, err := fs.Stat(assets, "index.html")
	if err != nil {
		return nil, fmt.Errorf("open frontend build %q: %w", dist, err)
	}
	if !index.Mode().IsRegular() {
		return nil, fmt.Errorf("frontend build %q needs a regular index.html", dist)
	}
	addr := os.Getenv("FRONTEND_ADDR")
	if addr == "" {
		addr = "127.0.0.1:3000"
	}
	upstream := os.Getenv("FRONTEND_TODO_API")
	if upstream == "" {
		upstream = "http://127.0.0.1:8000"
	}
	target, err := url.Parse(upstream)
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") {
		return nil, fmt.Errorf("FRONTEND_TODO_API must be an HTTP(S) URL")
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
	}}
	srv := kratoshttp.NewServer(kratoshttp.Address(addr))
	srv.Handle("/v1", proxy)
	srv.HandlePrefix("/v1/", proxy)
	srv.HandlePrefix("/", spaHandler(assets))
	return srv, nil
}

func spaHandler(assets fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" && name != "index.html" {
			if info, err := fs.Stat(assets, name); err == nil && info.Mode().IsRegular() {
				http.ServeFileFS(w, r, assets, name)
				return
			}
			if name == "assets" || strings.HasPrefix(name, "assets/") || path.Ext(name) != "" || !strings.Contains(r.Header.Get("Accept"), "text/html") {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, assets, "index.html")
	}
}
