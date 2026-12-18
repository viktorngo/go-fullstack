package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	v1 "github.com/viktorngo/go-fullstack/api/todo/v1"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/typepb"
)

type streamingTodoService struct {
	v1.UnimplementedTodoServiceServer
}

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

type idleSyncService struct {
	streamingTodoService
	entered  chan struct{}
	canceled chan struct{}
}

func (s idleSyncService) SyncTodos(stream v1.TodoService_SyncTodosServer) error {
	close(s.entered)
	_, err := stream.Recv()
	if stream.Context().Err() == nil {
		<-stream.Context().Done()
	}
	close(s.canceled)
	return err
}

func (streamingTodoService) WatchTodos(_ *v1.WatchTodosRequest, stream v1.TodoService_WatchTodosServer) error {
	return stream.Send(&v1.TodoEvent{Action: "snapshot"})
}

func (streamingTodoService) SyncTodos(stream v1.TodoService_SyncTodosServer) error {
	req, err := stream.Recv()
	if err != nil {
		return err
	}
	if req.GetAction() == "invalid" {
		return errors.New("invalid action")
	}
	return stream.Send(&v1.TodoEvent{Action: req.GetAction()})
}

func TestSwaggerUI(t *testing.T) {
	t.Setenv("KRATOS_SWAGGER_ENABLED", "true")
	srv := newHTTPServer(&conf.Server{}, nil)
	for _, tc := range []struct {
		path, contentType, content string
	}{
		{"/api/docs", "text/html", "url: '/api/docs/openapi.yaml'"},
		{"/api/docs/openapi.yaml", "application/yaml", "/v1/todos/list:"},
		{"/api/docs/swagger-ui.css", "text/css", ".swagger-ui"},
		{"/api/docs/swagger-ui-bundle.js", "javascript", "SwaggerUIBundle"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), tc.contentType) ||
				!strings.Contains(rec.Body.String(), tc.content) {
				t.Fatalf("GET %s = status %d, content type %q, expected content %q", tc.path, rec.Code, rec.Header().Get("Content-Type"), tc.content)
			}
		})
	}
}

func TestSwaggerDisabledByDefault(t *testing.T) {
	t.Setenv("KRATOS_SWAGGER_ENABLED", "")
	srv := newHTTPServer(&conf.Server{}, nil)
	for _, path := range []string{"/api/docs", "/api/docs/openapi.yaml", "/api/docs/swagger-ui.css", "/api/docs/swagger-ui-bundle.js"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestTodoStreamingRoutes(t *testing.T) {
	srv := newHTTPServer(&conf.Server{}, nil)
	srv.registerTodo(streamingTodoService{})

	t.Run("SSE", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/todos/watch", nil)
		req.Header.Set("Accept", "text/event-stream")
		srv.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "snapshot") {
			t.Fatalf("watch returned %d: %s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("WebSocket", func(t *testing.T) {
		endpoint := httptest.NewServer(srv)
		defer endpoint.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		client, err := kratoshttp.NewClient(ctx, kratoshttp.WithEndpoint(endpoint.URL))
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		stream, err := v1.NewTodoServiceHTTPClient(client).SyncTodos(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := stream.Send(&v1.SyncTodoRequest{Action: "create"}); err != nil {
			t.Fatal(err)
		}
		event, err := stream.Recv()
		if err != nil {
			t.Fatal(err)
		}
		if event.GetAction() != "create" {
			t.Fatalf("sync event action = %q, want create", event.GetAction())
		}
		if err := stream.CloseSend(); err != nil {
			t.Fatal(err)
		}
		if _, err := stream.Recv(); err != io.EOF {
			t.Fatalf("stream ended with %v, want EOF", err)
		}
		stream, err = v1.NewTodoServiceHTTPClient(client).SyncTodos(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := stream.Send(&v1.SyncTodoRequest{Action: "invalid"}); err != nil {
			t.Fatal(err)
		}
		if _, err := stream.Recv(); err == nil || err.Error() != "invalid action" {
			t.Fatalf("invalid action returned %v, want the original service error", err)
		}
		stream, err = v1.NewTodoServiceHTTPClient(client).SyncTodos(ctx)
		if err != nil {
			t.Fatal(err)
		}
		writeErr := stream.Send(&v1.SyncTodoRequest{Action: strings.Repeat(" ", maxHTTPPayloadBytes)})
		if _, err := stream.Recv(); !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
			t.Fatalf("oversized message on the generated route: write=%v read=%v, want close code 1009", writeErr, err)
		}
	})
}

type payloadTodoService struct {
	streamingTodoService
	calls int
}

func (s *payloadTodoService) CreateTodo(_ context.Context, req *v1.CreateTodoRequest) (*v1.Todo, error) {
	s.calls++
	return req.GetTodo(), nil
}

func TestHTTPPayloadLimit(t *testing.T) {
	todo := &payloadTodoService{}
	srv := newHTTPServer(&conf.Server{}, nil)
	srv.registerTodo(todo)
	const payload = `{"title":"bounded"}`
	for _, tc := range []struct {
		name    string
		size    int
		unknown bool
		want    int
	}{
		{"at limit", maxHTTPPayloadBytes, true, http.StatusOK},
		{"above declared limit", maxHTTPPayloadBytes + 1, false, http.StatusRequestEntityTooLarge},
		{"above streamed limit", maxHTTPPayloadBytes + 1, true, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/todos/create", strings.NewReader(payload+strings.Repeat(" ", tc.size-len(payload))))
			if tc.unknown {
				req.ContentLength = -1
			}
			req.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			before := todo.calls
			srv.ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Fatalf("response = %d, want %d", response.Code, tc.want)
			}
			if tc.want == http.StatusOK {
				if todo.calls != before+1 {
					t.Fatal("bounded body did not reach the service")
				}
			} else if todo.calls != before {
				t.Fatal("rejected body reached the service")
			}
		})
	}
}

func TestWebSocketPayloadLimit(t *testing.T) {
	const readLimit = 128
	streams := newWebSockets(readLimit)
	srv := &HTTPServer{Server: kratoshttp.NewServer(kratoshttp.Filter(streams.track)), streams: streams}
	options := &descriptorpb.MethodOptions{}
	proto.SetExtension(options, annotations.E_Http, &annotations.HttpRule{
		Pattern: &annotations.HttpRule_Get{Get: "/fixtures/echo"},
		Body:    "source_context",
		AdditionalBindings: []*annotations.HttpRule{{
			Pattern: &annotations.HttpRule_Get{Get: "/fixtures/{name=workspaces/*}/echo"},
			Body:    "source_context",
		}},
	})
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:       proto.String("fixtures.proto"),
		Package:    proto.String("fixtures"),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"google/protobuf/type.proto"},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: proto.String("Echo"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name:            proto.String("Exchange"),
				InputType:       proto.String(".google.protobuf.Type"),
				OutputType:      proto.String(".google.protobuf.Type"),
				ClientStreaming: proto.Bool(true),
				ServerStreaming: proto.Bool(true),
				Options:         options,
			}},
		}},
	}, protoregistry.GlobalFiles)
	if err != nil {
		t.Fatal(err)
	}
	method := file.Services().Get(0).Methods().Get(0)
	if err := registerBoundedWebSocket(srv, method, func(stream grpc.BidiStreamingServer[typepb.Type, typepb.Type]) error {
		message, err := stream.Recv()
		if err != nil {
			return err
		}
		return stream.Send(message)
	}); err != nil {
		t.Fatal(err)
	}
	endpoint := httptest.NewServer(srv)
	defer endpoint.Close()
	dialer := websocket.Dialer{HandshakeTimeout: time.Second, WriteBufferSize: 32}
	const payload = `{"fileName":"fixture.proto"}`
	for _, tc := range []struct {
		name string
		path string
		size int
		want string
	}{
		{"primary at limit", "/fixtures/echo?name=from-query", readLimit, "from-query"},
		{"alias binds path", "/fixtures/workspaces/from-path/echo?name=from-query", readLimit, "workspaces/from-path"},
		{"primary over limit", "/fixtures/echo", readLimit + 1, ""},
		{"fragmented alias over limit", "/fixtures/workspaces/from-path/echo", readLimit + 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url := "ws" + strings.TrimPrefix(endpoint.URL, "http") + tc.path
			conn, _, err := dialer.DialContext(t.Context(), url, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			deadline := time.Now().Add(3 * time.Second)
			if err := conn.SetReadDeadline(deadline); err != nil {
				t.Fatal(err)
			}
			if err := conn.SetWriteDeadline(deadline); err != nil {
				t.Fatal(err)
			}
			writer, err := conn.NextWriter(websocket.TextMessage)
			if err != nil {
				t.Fatal(err)
			}
			_, writeErr := io.WriteString(writer, payload+strings.Repeat(" ", tc.size-len(payload)))
			closeErr := writer.Close()
			_, reply, err := conn.ReadMessage()
			if tc.size > readLimit {
				if !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
					t.Fatalf("oversized message returned %s, %v, want close code 1009", reply, err)
				}
				return
			}
			if writeErr != nil || closeErr != nil || err != nil {
				t.Fatalf("bounded message failed: write=%v close=%v read=%v", writeErr, closeErr, err)
			}
			var event typepb.Type
			if err := protojson.Unmarshal(reply, &event); err != nil || event.GetName() != tc.want ||
				event.GetSourceContext().GetFileName() != "fixture.proto" {
				t.Fatalf("bounded message returned %s, %v", reply, err)
			}
		})
	}
}

func TestHTTPShutdownClosesWebSocket(t *testing.T) {
	srv := newHTTPServer(&conf.Server{Http: &conf.Server_HTTP{Addr: "127.0.0.1:0"}}, nil)
	handler := idleSyncService{entered: make(chan struct{}), canceled: make(chan struct{})}
	srv.registerTodo(handler)
	endpoint, err := srv.Endpoint()
	if err != nil {
		t.Fatal(err)
	}
	exit := make(chan error, 1)
	go func() { exit <- srv.Start(t.Context()) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Stop(ctx)
	})

	dialer := websocket.Dialer{HandshakeTimeout: time.Second}
	conn, _, err := dialer.DialContext(t.Context(), "ws://"+endpoint.Host+"/v1/todos/sync", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	select {
	case <-handler.entered:
	case <-ctx.Done():
		t.Fatal("SyncTodos did not start")
	}
	if err := srv.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-handler.canceled:
	default:
		t.Fatal("Stop returned before the stream handler exited")
	}
	select {
	case err := <-exit:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("HTTP server did not exit")
	}
}

func TestHTTPStopWithExpiredContextAndNoWebSocket(t *testing.T) {
	for range 20 {
		srv := newHTTPServer(&conf.Server{Http: &conf.Server_HTTP{}}, nil)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := srv.Stop(ctx); err != nil {
			t.Fatalf("Stop reports a WebSocket drain error without an open WebSocket: %v", err)
		}
	}
}
