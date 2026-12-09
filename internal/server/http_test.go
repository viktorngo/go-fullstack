package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/conf"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/gorilla/websocket"
)

type streamingTodoService struct {
	v1.UnimplementedTodoServiceServer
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
	return stream.Send(&v1.TodoEvent{Action: req.GetAction()})
}

func TestTodoStreamingRoutes(t *testing.T) {
	srv := kratoshttp.NewServer()
	v1.RegisterTodoServiceHTTPServer(srv, streamingTodoService{})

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
		dialer := websocket.Dialer{HandshakeTimeout: time.Second}
		conn, response, err := dialer.DialContext(t.Context(), "ws"+strings.TrimPrefix(endpoint.URL, "http")+"/v1/todos/sync", nil)
		if err != nil {
			if response != nil {
				t.Fatalf("sync upgrade returned %d: %v", response.StatusCode, err)
			}
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		if err := conn.WriteJSON(&v1.SyncTodoRequest{Action: "create"}); err != nil {
			t.Fatal(err)
		}
		var event v1.TodoEvent
		if err := conn.ReadJSON(&event); err != nil {
			t.Fatal(err)
		}
		if event.GetAction() != "create" {
			t.Fatalf("sync event action = %q, want create", event.GetAction())
		}
	})
}

func TestHTTPShutdownClosesWebSocket(t *testing.T) {
	srv := newHTTPServer(&conf.Server{Http: &conf.Server_HTTP{Addr: "127.0.0.1:0"}})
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
		srv := newHTTPServer(&conf.Server{Http: &conf.Server_HTTP{}})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := srv.Stop(ctx); err != nil {
			t.Fatalf("Stop reports a WebSocket drain error without an open WebSocket: %v", err)
		}
	}
}
