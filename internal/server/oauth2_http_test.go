package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	v1 "github.com/viktorngo/go-fullstack/api/todo/v1"
	"github.com/viktorngo/go-fullstack/internal/conf"
)

func (streamingTodoService) ListTodos(context.Context, *v1.ListTodosRequest) (*v1.TodoSet, error) {
	return &v1.TodoSet{}, nil
}

func TestHTTPOAuth2Scopes(t *testing.T) {
	auth, key, jwksRequests := newTestOAuth2Authorizer(t)
	srv := newHTTPServer(&conf.Server{}, auth)
	srv.registerTodo(streamingTodoService{})
	readToken := func(modify func(*jwt.Token, *accessTokenClaims)) string {
		return signTestAccessToken(t, key, "todo.read", modify)
	}
	wrongIssuer := readToken(func(_ *jwt.Token, claims *accessTokenClaims) { claims.Issuer += "/other" })
	wrongAudience := readToken(func(_ *jwt.Token, claims *accessTokenClaims) { claims.Audience = []string{"another-api"} })
	expired := readToken(func(_ *jwt.Token, claims *accessTokenClaims) {
		claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	})
	missingExpiry := readToken(func(_ *jwt.Token, claims *accessTokenClaims) { claims.ExpiresAt = nil })
	notYetValid := readToken(func(_ *jwt.Token, claims *accessTokenClaims) {
		claims.NotBefore = jwt.NewNumericDate(time.Now().Add(time.Minute))
	})
	idToken := readToken(func(token *jwt.Token, _ *accessTokenClaims) { token.Header["typ"] = "JWT" })
	wrongAlgorithm := readToken(func(token *jwt.Token, _ *accessTokenClaims) {
		token.Method = jwt.SigningMethodRS512
		token.Header["alg"] = token.Method.Alg()
	})
	valid := signTestAccessToken(t, key, "profile todo.read")
	wrongSignature := signTestAccessToken(t, testSigningKey(t), "todo.read")
	const invalidToken = `Bearer error="invalid_token"`
	for _, tc := range []struct {
		name, token, challenge string
		status                 int
	}{
		{"missing", "", "Bearer", http.StatusUnauthorized},
		{"malformed", "bad,token", invalidToken, http.StatusUnauthorized},
		{"wrong issuer", wrongIssuer, invalidToken, http.StatusUnauthorized},
		{"wrong audience", wrongAudience, invalidToken, http.StatusUnauthorized},
		{"ID token", idToken, invalidToken, http.StatusUnauthorized},
		{"expired", expired, invalidToken, http.StatusUnauthorized},
		{"missing expiration", missingExpiry, invalidToken, http.StatusUnauthorized},
		{"not yet valid", notYetValid, invalidToken, http.StatusUnauthorized},
		{"wrong algorithm", wrongAlgorithm, invalidToken, http.StatusUnauthorized},
		{"wrong signature", wrongSignature, invalidToken, http.StatusUnauthorized},
		{"write only", signTestAccessToken(t, key, "todo.write"), `Bearer error="insufficient_scope", scope="todo.read"`, http.StatusForbidden},
		{"scope prefix", signTestAccessToken(t, key, "todo.read.extra"), `Bearer error="insufficient_scope", scope="todo.read"`, http.StatusForbidden},
		{"read granted", valid, "", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/todos/list", nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			srv.ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("WWW-Authenticate") != tc.challenge {
				t.Fatalf("status = %d, challenge = %q, body = %s", rec.Code, rec.Header().Get("WWW-Authenticate"), rec.Body.String())
			}
		})
	}
	if got := jwksRequests.Load(); got != 1 {
		t.Fatalf("JWKS fetched %d times for the same known key, want 1", got)
	}
}

func TestHTTPOAuth2Streaming(t *testing.T) {
	auth, key, _ := newTestOAuth2Authorizer(t)
	srv := newHTTPServer(&conf.Server{}, auth)
	srv.registerTodo(streamingTodoService{})
	readToken := signTestAccessToken(t, key, "todo.read")
	writeToken := signTestAccessToken(t, key, "todo.write")
	for _, token := range []string{"", readToken} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/todos/watch", nil)
		req.Header.Set("Accept", "text/event-stream")
		want := http.StatusUnauthorized
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
			want = http.StatusOK
		}
		srv.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("watch returned %d, want %d: %s", rec.Code, want, rec.Body)
		}
	}

	endpoint := httptest.NewServer(srv)
	t.Cleanup(endpoint.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	dialer := websocket.Dialer{}
	wsURL := "ws" + strings.TrimPrefix(endpoint.URL, "http") + "/v1/todos/sync"
	for _, tc := range []struct {
		token string
		want  int
	}{
		{"", http.StatusUnauthorized},
		{readToken, http.StatusForbidden},
		{writeToken, http.StatusSwitchingProtocols},
	} {
		header := http.Header{}
		if tc.token != "" {
			header.Set("Authorization", "Bearer "+tc.token)
		}
		conn, res, err := dialer.DialContext(ctx, wsURL, header)
		if conn != nil {
			conn.Close()
		}
		if res == nil {
			t.Fatalf("WebSocket handshake got no response: %v", err)
		}
		res.Body.Close()
		if res.StatusCode != tc.want {
			t.Fatalf("WebSocket handshake status = %d, want %d: %v", res.StatusCode, tc.want, err)
		}
	}
}
