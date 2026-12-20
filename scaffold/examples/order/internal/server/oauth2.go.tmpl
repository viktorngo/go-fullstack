package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MicahParks/jwkset"
	"github.com/MicahParks/keyfunc/v3"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/golang-jwt/jwt/v5"
	v1 "github.com/viktorngo/go-fullstack/api/todo/v1"
	health "google.golang.org/grpc/health/grpc_health_v1"
)

// OAuth2Authorizer verifies access tokens and applies the API's scope policy.
type OAuth2Authorizer struct {
	keys   keyfunc.Keyfunc
	parser *jwt.Parser
}

type accessTokenClaims struct {
	jwt.RegisteredClaims
	Scope string `json:"scope"`
}

// NewOAuth2Authorizer shares the JWKS cache between an app's API transports.
func NewOAuth2Authorizer() (*OAuth2Authorizer, func(), error) {
	ctx, cancel := context.WithCancel(context.Background())
	auth, err := newOAuth2Authorizer(ctx, nil)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return auth, cancel, nil
}

func newOAuth2Authorizer(ctx context.Context, httpTransport http.RoundTripper) (*OAuth2Authorizer, error) {
	enabled := os.Getenv("KRATOS_OAUTH2_ENABLED")
	if enabled == "" {
		return nil, nil
	}
	useOAuth2, err := strconv.ParseBool(enabled)
	if err != nil {
		return nil, errors.New("KRATOS_OAUTH2_ENABLED must be a boolean")
	}
	if !useOAuth2 {
		return nil, nil
	}
	endpoint, err := url.Parse(os.Getenv("KRATOS_OAUTH2_JWKS_URL"))
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.Fragment != "" {
		return nil, errors.New("KRATOS_OAUTH2_JWKS_URL must be an HTTPS URL without user info or a fragment")
	}
	issuer := os.Getenv("KRATOS_OAUTH2_ISSUER")
	audience := os.Getenv("KRATOS_OAUTH2_AUDIENCE")
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(audience) == "" {
		return nil, errors.New("KRATOS_OAUTH2_ISSUER and KRATOS_OAUTH2_AUDIENCE are required")
	}
	algorithm := os.Getenv("KRATOS_OAUTH2_SIGNING_ALG")
	if algorithm == "" {
		algorithm = jwt.SigningMethodRS256.Alg()
	}
	switch algorithm {
	case "RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA":
	default:
		return nil, errors.New("KRATOS_OAUTH2_SIGNING_ALG must be a supported asymmetric JWT signing algorithm")
	}
	allowInitialFetchError := false
	const jwksTimeout = 3 * time.Second
	cache, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{endpoint.String()}, keyfunc.Override{
		Client: &http.Client{
			Transport: httpTransport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				// Only the configured JWKS endpoint can supply verification keys.
				return http.ErrUseLastResponse
			},
		},
		HTTPTimeout:               jwksTimeout,
		NoErrorReturnFirstHTTPReq: &allowInitialFetchError,
		RateLimitWaitMax:          jwksTimeout,
		RefreshInterval:           5 * time.Minute,
	})
	if err != nil {
		return nil, fmt.Errorf("load OAuth2 JWKS: %w", err)
	}
	keys, err := keyfunc.New(keyfunc.Options{
		Ctx:          ctx,
		Storage:      cache.Storage(),
		UseWhitelist: []jwkset.USE{"", jwkset.UseSig},
	})
	if err != nil {
		return nil, err
	}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{algorithm}),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(audience),
		jwt.WithExpirationRequired(),
	)
	return &OAuth2Authorizer{keys: keys, parser: parser}, nil
}

var bearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func (a *OAuth2Authorizer) middleware(next middleware.Handler) middleware.Handler {
	if a == nil {
		return next
	}
	return func(ctx context.Context, req any) (any, error) {
		tr, ok := transport.FromServerContext(ctx)
		if !ok {
			return nil, kratoserrors.InternalServer("OAUTH2_TRANSPORT_MISSING", "Missing transport context")
		}
		operation := tr.Operation()
		switch operation {
		case health.Health_Check_FullMethodName, health.Health_List_FullMethodName, health.Health_Watch_FullMethodName:
			return next(ctx, req)
		}
		values := tr.RequestHeader().Values("Authorization")
		if len(values) == 0 {
			return nil, bearerError(tr, "Bearer", kratoserrors.Unauthorized("TOKEN_REQUIRED", "Bearer token required"))
		}
		scheme, token, _ := strings.Cut(values[0], " ")
		token = strings.TrimLeft(token, " ")
		invalidToken := func() error {
			return bearerError(tr, `Bearer error="invalid_token"`, kratoserrors.Unauthorized("INVALID_TOKEN", "Invalid access token"))
		}
		if len(values) != 1 || !strings.EqualFold(scheme, "Bearer") || !bearerToken.MatchString(token) {
			return nil, invalidToken()
		}
		claims := &accessTokenClaims{}
		accessToken, err := a.parser.ParseWithClaims(token, claims, a.keys.KeyfuncCtx(ctx))
		if err != nil {
			return nil, invalidToken()
		}
		tokenType, _ := accessToken.Header["typ"].(string)
		if !strings.EqualFold(tokenType, "at+jwt") && !strings.EqualFold(tokenType, "application/at+jwt") {
			return nil, invalidToken()
		}
		scope := requiredOAuth2Scope(operation)
		if scope == "" || !slices.Contains(strings.Split(claims.Scope, " "), scope) {
			challenge := `Bearer error="insufficient_scope"`
			if scope != "" {
				challenge += fmt.Sprintf(", scope=%q", scope)
			}
			return nil, bearerError(tr, challenge, kratoserrors.Forbidden("INSUFFICIENT_SCOPE", "Access token lacks the required scope"))
		}
		return next(ctx, req)
	}
}

func requiredOAuth2Scope(operation string) string {
	switch operation {
	case v1.TodoService_GetTodo_FullMethodName, v1.TodoService_ListTodos_FullMethodName, v1.TodoService_WatchTodos_FullMethodName:
		return "todo.read"
	case v1.TodoService_CreateTodo_FullMethodName, v1.TodoService_UpdateTodo_FullMethodName,
		v1.TodoService_DeleteTodo_FullMethodName, v1.TodoService_SyncTodos_FullMethodName:
		return "todo.write"
	default:
		return ""
	}
}

func bearerError(tr transport.Transporter, challenge string, err error) error {
	if tr.Kind() == transport.KindHTTP {
		tr.ReplyHeader().Set("WWW-Authenticate", challenge)
	}
	return err
}
