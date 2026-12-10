package server

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
)

//go:embed frontend/*
var frontendFiles embed.FS

// NewFrontendServer serves the starter UI and forwards its Todo requests to REST.
func NewFrontendServer() (*kratoshttp.Server, error) {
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
	assets, err := fs.Sub(frontendFiles, "frontend")
	if err != nil {
		return nil, err
	}
	srv := kratoshttp.NewServer(kratoshttp.Address(addr))
	srv.Handle("/v1/todos/list", proxy)
	srv.Handle("/v1/todos/create", proxy)
	srv.HandlePrefix("/", http.FileServerFS(assets))
	return srv, nil
}
