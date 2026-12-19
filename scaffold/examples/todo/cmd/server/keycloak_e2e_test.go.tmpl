//go:build keycloak_e2e

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	"github.com/golang-jwt/jwt/v5"
	v1 "github.com/viktorngo/go-fullstack/api/todo/v1"
	"github.com/viktorngo/go-fullstack/internal/biz"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/data"
	"github.com/viktorngo/go-fullstack/internal/server"
	"github.com/viktorngo/go-fullstack/internal/service"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestKeycloakOAuth2(t *testing.T) {
	issuer := os.Getenv("KEYCLOAK_SMOKE_ISSUER")
	if issuer == "" {
		t.Fatal("start Keycloak with bash examples/keycloak/smoke.sh")
	}
	cert, err := os.ReadFile(os.Getenv("KEYCLOAK_SMOKE_CA"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(cert) {
		t.Fatal("invalid Keycloak test certificate")
	}
	// Trust the test container only in this test process, including the API's JWKS client.
	defaultTransport := http.DefaultTransport
	keycloakTransport := defaultTransport.(*http.Transport).Clone()
	keycloakTransport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	http.DefaultTransport = keycloakTransport
	t.Cleanup(func() {
		http.DefaultTransport = defaultTransport
		keycloakTransport.CloseIdleConnections()
	})
	client := &http.Client{Transport: keycloakTransport, Timeout: 5 * time.Second}

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var discovery struct {
		Issuer        string `json:"issuer"`
		JWKSURL       string `json:"jwks_uri"`
		TokenEndpoint string `json:"token_endpoint"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		t.Fatal(err)
	}
	readKeycloakJSON(t, client, req, &discovery)
	if discovery.Issuer != issuer || discovery.JWKSURL == "" || discovery.TokenEndpoint == "" {
		t.Fatalf("unexpected Keycloak discovery response: %+v", discovery)
	}
	readerToken := keycloakAccessToken(t, ctx, client, discovery.TokenEndpoint, "todo-reader", os.Getenv("KEYCLOAK_SMOKE_READER_SECRET"))
	writerToken := keycloakAccessToken(t, ctx, client, discovery.TokenEndpoint, "todo-writer", os.Getenv("KEYCLOAK_SMOKE_WRITER_SECRET"))

	t.Setenv("KRATOS_OAUTH2_ENABLED", "true")
	t.Setenv("KRATOS_OAUTH2_ISSUER", discovery.Issuer)
	t.Setenv("KRATOS_OAUTH2_AUDIENCE", "todo-api")
	t.Setenv("KRATOS_OAUTH2_JWKS_URL", discovery.JWKSURL)
	t.Setenv("KRATOS_OAUTH2_SIGNING_ALG", "RS256")
	auth, stopAuth, err := server.NewOAuth2Authorizer()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stopAuth)

	logger := slog.New(slog.DiscardHandler)
	dsn := "file:" + filepath.Join(t.TempDir(), "todo.db") + "?_pragma=foreign_keys(1)"
	store, closeStore, err := data.NewData(&conf.Data{Database: &conf.Data_Database{
		Driver: dialect.SQLite, Source: dsn, AutoMigrate: true,
	}}, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeStore)
	todo := service.NewTodoService(biz.NewTodoUsecase(data.NewTodoRepo(store)))
	settings := &conf.Server{
		Http:       &conf.Server_HTTP{Addr: "127.0.0.1:0"},
		Grpc:       &conf.Server_GRPC{Addr: "127.0.0.1:0"},
		HealthAddr: "127.0.0.1:0",
	}
	rest := server.NewHTTPServer(settings, todo, auth)
	rpc := server.NewGRPCServer(settings, todo, auth)
	restURL, err := rest.Endpoint()
	if err != nil {
		t.Fatal(err)
	}
	rpcURL, err := rpc.Endpoint()
	if err != nil {
		t.Fatal(err)
	}
	app := newAPIApp(settings, logger, store, rpc, rest)
	done := make(chan error, 1)
	go func() { done <- app.Run() }()
	t.Cleanup(func() {
		if err := app.Stop(); err != nil {
			t.Error(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Todo API did not stop")
		}
	})

	t.Run("REST", func(t *testing.T) {
		for _, tc := range []struct {
			name, method, path, token string
			want                      int
		}{
			{"missing token", http.MethodGet, "/v1/todos/list", "", http.StatusUnauthorized},
			{"reader lists todos", http.MethodGet, "/v1/todos/list", readerToken, http.StatusOK},
			{"reader cannot create a todo", http.MethodPost, "/v1/todos/create", readerToken, http.StatusForbidden},
			{"writer creates a todo", http.MethodPost, "/v1/todos/create", writerToken, http.StatusOK},
		} {
			t.Run(tc.name, func(t *testing.T) {
				body := ""
				if tc.method == http.MethodPost {
					body = `{"title":"Created with a Keycloak access token"}`
				}
				req, err := http.NewRequestWithContext(ctx, tc.method, restURL.String()+tc.path, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				if tc.token != "" {
					req.Header.Set("Authorization", "Bearer "+tc.token)
				}
				req.Header.Set("Content-Type", "application/json")
				res, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer res.Body.Close()
				if res.StatusCode != tc.want {
					t.Fatalf("status = %d, want %d", res.StatusCode, tc.want)
				}
			})
		}
	})

	t.Run("gRPC", func(t *testing.T) {
		conn, err := grpc.NewClient(rpcURL.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		client := v1.NewTodoServiceClient(conn)
		if _, err := client.ListTodos(ctx, &v1.ListTodosRequest{}); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("ListTodos without token = %v, want Unauthenticated", err)
		}
		readCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+readerToken)
		if _, err := client.ListTodos(readCtx, &v1.ListTodosRequest{}); err != nil {
			t.Fatalf("ListTodos with todo.read failed: %v", err)
		}
		create := &v1.CreateTodoRequest{Todo: &v1.Todo{Title: "Created over gRPC"}}
		if _, err := client.CreateTodo(readCtx, create); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("CreateTodo with todo.read = %v, want PermissionDenied", err)
		}
		writeCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+writerToken)
		if _, err := client.CreateTodo(writeCtx, create); err != nil {
			t.Fatalf("CreateTodo with todo.write failed: %v", err)
		}
	})
}

func keycloakAccessToken(t *testing.T, ctx context.Context, client *http.Client, tokenURL, clientID, secret string) string {
	t.Helper()
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(secret))
	var response struct {
		AccessToken string `json:"access_token"`
	}
	readKeycloakJSON(t, client, req, &response)
	// Inspect the issued header here. The protected API verifies the signature.
	token, _, err := jwt.NewParser().ParseUnverified(response.AccessToken, jwt.MapClaims{})
	if err != nil {
		t.Fatalf("parse Keycloak access token header: %v", err)
	}
	if token.Header["typ"] != "at+jwt" {
		t.Fatalf("%s token type = %q, want at+jwt", clientID, token.Header["typ"])
	}
	return response.AccessToken
}

func readKeycloakJSON(t *testing.T, client *http.Client, req *http.Request, dest any) {
	t.Helper()
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("Keycloak %s %s returned HTTP %d", req.Method, req.URL.Path, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(dest); err != nil {
		t.Fatalf("decode Keycloak %s response: %v", req.URL.Path, err)
	}
}
