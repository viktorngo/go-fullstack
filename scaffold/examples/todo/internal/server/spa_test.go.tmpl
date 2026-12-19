package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSPAServerServesBuildAndProxiesREST(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	for file, contents := range map[string]string{
		"index.html":    "<!doctype html><title>Todo SPA</title>",
		"assets/app.js": "console.log('client');",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/todos/create" {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/protojson" || string(body) != `{"title":"Todo"}` {
			http.Error(w, "incorrect SDK request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/protojson")
		_, _ = io.WriteString(w, `{"id":"1"}`)
	}))
	t.Cleanup(upstream.Close)
	t.Setenv("FRONTEND_TODO_API", upstream.URL)
	t.Setenv("FRONTEND_DIST", "")
	srv, err := NewSPAServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		method, path, accept, body string
		status                     int
		want                       string
	}{
		{http.MethodGet, "/", "text/html", "", 200, "Todo SPA"},
		{http.MethodGet, "/todos/today", "text/html", "", 200, "Todo SPA"},
		{http.MethodGet, "/assets/app.js", "*/*", "", 200, "console.log"},
		{http.MethodGet, "/assets/missing.js", "text/html", "", 404, "404"},
		{http.MethodGet, "/missing", "application/json", "", 404, "404"},
		{http.MethodPost, "/todos/today", "text/html", "", 405, "Method Not Allowed"},
		{http.MethodGet, "/v1/unknown", "text/html", "", 404, "404"},
		{http.MethodPost, "/v1/todos/create", "application/protojson", `{"title":"Todo"}`, 200, `{"id":"1"}`},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			req.Header.Set("Accept", test.accept)
			req.Header.Set("Content-Type", "application/protojson")
			recorder := httptest.NewRecorder()
			srv.ServeHTTP(recorder, req)
			if recorder.Code != test.status || !strings.Contains(recorder.Body.String(), test.want) {
				t.Fatalf("got %d %q; want %d containing %q", recorder.Code, recorder.Body, test.status, test.want)
			}
		})
	}
}
