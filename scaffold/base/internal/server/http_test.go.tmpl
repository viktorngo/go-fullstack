package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/gorilla/websocket"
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

func TestSwaggerUI(t *testing.T) {
	t.Setenv("KRATOS_SWAGGER_ENABLED", "true")
	srv := newHTTPServer(&conf.Server{}, nil)
	for _, tc := range []struct {
		path, contentType, content string
	}{
		{"/api/docs", "text/html", "url: '/api/docs/openapi.yaml'"},
		{"/api/docs/openapi.yaml", "application/yaml", "openapi:"},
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
