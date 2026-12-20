package server

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	oauth2TestIssuer   = "https://idp.example.org"
	oauth2TestAudience = "todo-api"
)

func setTestOAuth2Config(t *testing.T, jwksURL string) {
	t.Helper()
	t.Setenv("KRATOS_OAUTH2_ENABLED", "true")
	t.Setenv("KRATOS_OAUTH2_JWKS_URL", jwksURL)
	t.Setenv("KRATOS_OAUTH2_ISSUER", oauth2TestIssuer)
	t.Setenv("KRATOS_OAUTH2_AUDIENCE", oauth2TestAudience)
	t.Setenv("KRATOS_OAUTH2_SIGNING_ALG", "")
}

func testSigningKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func writeTestJWKS(w http.ResponseWriter, key *rsa.PublicKey, kid, use string) {
	w.Header().Set("Content-Type", "application/json")
	base64url := base64.RawURLEncoding
	fmt.Fprintf(w, `{"keys":[{"kty":"RSA","kid":%q,"use":%q,"n":%q,"e":%q}]}`,
		kid, use, base64url.EncodeToString(key.N.Bytes()), base64url.EncodeToString(big.NewInt(int64(key.E)).Bytes()))
}

func newTestOAuth2Authorizer(t *testing.T) (*OAuth2Authorizer, *rsa.PrivateKey, *atomic.Int32) {
	t.Helper()
	key := testSigningKey(t)
	var requests atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
			t.Error("JWKS must be fetched with an unauthenticated GET")
		}
		writeTestJWKS(w, &key.PublicKey, "todo-key", "sig")
	}))
	t.Cleanup(provider.Close)
	setTestOAuth2Config(t, provider.URL)
	auth, err := newOAuth2Authorizer(t.Context(), provider.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	return auth, key, &requests
}

func signTestAccessToken(t *testing.T, key *rsa.PrivateKey, scope string, modify ...func(*jwt.Token, *accessTokenClaims)) string {
	t.Helper()
	claims := &accessTokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: oauth2TestIssuer, Audience: jwt.ClaimStrings{oauth2TestAudience},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
		Scope: scope,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["typ"] = "at+jwt"
	token.Header["kid"] = "todo-key"
	for _, apply := range modify {
		apply(token, claims)
	}
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestOAuth2RejectsInvalidStartupSettings(t *testing.T) {
	ctx := t.Context()
	setTestOAuth2Config(t, "https://idp.example.org/jwks")
	t.Setenv("KRATOS_OAUTH2_ENABLED", "false")
	if auth, err := newOAuth2Authorizer(ctx, nil); auth != nil || err != nil {
		t.Fatalf("disabled OAuth2 returned %v", err)
	}
	t.Setenv("KRATOS_OAUTH2_ENABLED", "invalid")
	if _, err := newOAuth2Authorizer(ctx, nil); err == nil {
		t.Fatal("invalid enable flag was accepted")
	}
	t.Setenv("KRATOS_OAUTH2_ENABLED", "true")
	t.Setenv("KRATOS_OAUTH2_JWKS_URL", "http://idp.example.org/jwks")
	if _, err := newOAuth2Authorizer(ctx, nil); err == nil {
		t.Fatal("unencrypted JWKS URL was accepted")
	}
	t.Setenv("KRATOS_OAUTH2_JWKS_URL", "https://idp.example.org/jwks")
	t.Setenv("KRATOS_OAUTH2_SIGNING_ALG", "HS256")
	if _, err := newOAuth2Authorizer(ctx, nil); err == nil {
		t.Fatal("symmetric signing algorithm was accepted")
	}
	t.Setenv("KRATOS_OAUTH2_SIGNING_ALG", "")
	t.Setenv("KRATOS_OAUTH2_ISSUER", "")
	if _, err := newOAuth2Authorizer(ctx, nil); err == nil {
		t.Fatal("missing issuer was accepted")
	}
}

func TestOAuth2RejectsJWKSRedirect(t *testing.T) {
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirected" {
			t.Error("JWKS client followed a redirect")
		}
		http.Redirect(w, r, "/redirected", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(provider.Close)
	setTestOAuth2Config(t, provider.URL)
	if _, err := newOAuth2Authorizer(t.Context(), provider.Client().Transport); err == nil {
		t.Fatal("unavailable JWKS was accepted at startup")
	}
}

func TestOAuth2RefreshesRotatedKey(t *testing.T) {
	oldKey, newKey := testSigningKey(t), testSigningKey(t)
	var rotated atomic.Bool
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rotated.Load() {
			writeTestJWKS(w, &newKey.PublicKey, "rotated-key", "sig")
			return
		}
		writeTestJWKS(w, &oldKey.PublicKey, "todo-key", "sig")
	}))
	t.Cleanup(provider.Close)
	setTestOAuth2Config(t, provider.URL)
	auth, err := newOAuth2Authorizer(t.Context(), provider.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	oldToken := signTestAccessToken(t, oldKey, "todo.read")
	verify := func(token string) error {
		_, err := auth.parser.ParseWithClaims(token, &accessTokenClaims{}, auth.keys.KeyfuncCtx(t.Context()))
		return err
	}
	if err := verify(oldToken); err != nil {
		t.Fatal(err)
	}
	rotated.Store(true)
	newToken := signTestAccessToken(t, newKey, "todo.read", func(token *jwt.Token, _ *accessTokenClaims) {
		token.Header["kid"] = "rotated-key"
	})
	if err := verify(newToken); err != nil {
		t.Fatalf("new signing key was not loaded: %v", err)
	}
	if err := verify(oldToken); err == nil {
		t.Fatal("token signed by the removed key was accepted")
	}
}

func TestOAuth2RejectsEncryptionKeyForSignatures(t *testing.T) {
	key := testSigningKey(t)
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeTestJWKS(w, &key.PublicKey, "todo-key", "enc")
	}))
	t.Cleanup(provider.Close)
	setTestOAuth2Config(t, provider.URL)
	auth, err := newOAuth2Authorizer(t.Context(), provider.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	token := signTestAccessToken(t, key, "todo.read")
	if _, err := auth.parser.ParseWithClaims(token, &accessTokenClaims{}, auth.keys.KeyfuncCtx(t.Context())); err == nil {
		t.Fatal("token signed by an encryption key was accepted")
	}
}
