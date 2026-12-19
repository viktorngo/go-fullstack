package server

import (
	"net/http"
	"os"
	"strings"
	"time"

	swaggerfiles "github.com/swaggo/files/v2"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/openapi"
)

const swaggerPage = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>API documentation</title>
  <link rel="stylesheet" href="/api/docs/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="/api/docs/swagger-ui-bundle.js"></script>
  <script>
    SwaggerUIBundle({
      dom_id: '#swagger-ui',
      url: '/api/docs/openapi.yaml',
      deepLinking: true,
      validatorUrl: null
    });
  </script>
</body>
</html>`

func swaggerEnabled(settings *conf.Server_HTTP) bool {
	if value := os.Getenv("KRATOS_SWAGGER_ENABLED"); value != "" {
		return value == "true"
	}
	// Adding REST to an older scaffold can leave its original config schema in place.
	cfg, ok := any(settings).(interface{ GetSwaggerEnabled() bool })
	return ok && cfg.GetSwaggerEnabled()
}

func withSwaggerUI(srv *HTTPServer, settings *conf.Server_HTTP) *HTTPServer {
	if swaggerEnabled(settings) {
		srv.registerSwaggerUI()
	}
	return srv
}

func (s *HTTPServer) registerSwaggerUI() {
	docs := http.NewServeMux()
	docs.HandleFunc("GET /api/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeContent(w, r, "index.html", time.Time{}, strings.NewReader(swaggerPage))
	})
	docs.HandleFunc("GET /api/docs/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		http.ServeContent(w, r, "openapi.yaml", time.Time{}, strings.NewReader(openapi.OpenAPI))
	})
	for _, asset := range []string{"swagger-ui.css", "swagger-ui-bundle.js"} {
		docs.HandleFunc("GET /api/docs/"+asset, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, swaggerfiles.FS, asset)
		})
	}
	s.Handle("/api/docs", docs)
	s.HandlePrefix("/api/docs/", docs)
}
