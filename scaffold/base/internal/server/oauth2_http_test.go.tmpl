package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"google.golang.org/grpc"
)

// Operations of a fake resource. The skeleton requiredOAuth2Scope maps no
// operation to a scope, so every token must be rejected for them.
const (
	fakeListOperation = "/items.v1.ItemService/ListItems"
	fakeSyncOperation = "/items.v1.ItemService/SyncItems"
)

// registerFakeItems binds a unary route the way generated HTTP handlers do and
// a WebSocket route through the bounded stream handler. It counts the streams
// that reached the handler.
func registerFakeItems(srv *HTTPServer) *atomic.Int32 {
	var streams atomic.Int32
	srv.Route("/").GET("/v1/items/list", func(ctx kratoshttp.Context) error {
		kratoshttp.SetOperation(ctx, fakeListOperation)
		h := ctx.Middleware(func(context.Context, any) (any, error) { return "listed", nil })
		if _, err := h(ctx, nil); err != nil {
			return err
		}
		return ctx.String(http.StatusOK, "listed")
	})
	srv.Route("/").GET("/v1/items/sync", srv.streams.handler(fakeSyncOperation, nil, func(grpc.ServerStream) error {
		streams.Add(1)
		return nil
	}))
	return &streams
}

func TestHTTPOAuth2Scopes(t *testing.T) {
	auth, key, jwksRequests := newTestOAuth2Authorizer(t)
	srv := newHTTPServer(&conf.Server{}, auth)
	registerFakeItems(srv)
	readToken := func(modify func(*jwt.Token, *accessTokenClaims)) string {
		return signTestAccessToken(t, key, "api.read", modify)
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
	wrongSignature := signTestAccessToken(t, testSigningKey(t), "api.read")
	const (
		invalidToken      = `Bearer error="invalid_token"`
		insufficientScope = `Bearer error="insufficient_scope"`
	)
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
		// A valid token reaches the scope check, which denies an operation
		// without a scope whatever the token grants.
		{"valid token, unmapped operation", signTestAccessToken(t, key, "profile api.read api.write"), insufficientScope, http.StatusForbidden},
		{"valid token without scopes", signTestAccessToken(t, key, ""), insufficientScope, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/v1/items/list", nil)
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
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	dial := func(auth *OAuth2Authorizer, token string) (int, int32) {
		t.Helper()
		srv := newHTTPServer(&conf.Server{}, auth)
		streams := registerFakeItems(srv)
		endpoint := httptest.NewServer(srv)
		defer endpoint.Close()
		header := http.Header{}
		if token != "" {
			header.Set("Authorization", "Bearer "+token)
		}
		conn, res, err := (&websocket.Dialer{}).DialContext(ctx, "ws"+strings.TrimPrefix(endpoint.URL, "http")+"/v1/items/sync", header)
		if conn != nil {
			conn.Close()
		}
		if res == nil {
			t.Fatalf("WebSocket handshake got no response: %v", err)
		}
		res.Body.Close()
		return res.StatusCode, streams.Load()
	}
	// Without OAuth2 the route upgrades, so the rejections below come from
	// the middleware, not from the route.
	if code, _ := dial(nil, ""); code != http.StatusSwitchingProtocols {
		t.Fatalf("WebSocket handshake without OAuth2 = %d, want %d", code, http.StatusSwitchingProtocols)
	}
	for _, tc := range []struct {
		token string
		want  int
	}{
		{"", http.StatusUnauthorized},
		{"bad,token", http.StatusUnauthorized},
		{signTestAccessToken(t, key, "api.write"), http.StatusForbidden},
	} {
		code, streams := dial(auth, tc.token)
		if code != tc.want || streams != 0 {
			t.Fatalf("WebSocket handshake status = %d with %d streams served, want %d and none", code, streams, tc.want)
		}
	}
}
