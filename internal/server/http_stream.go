package server

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"sync"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/gorilla/websocket"
)

type webSockets struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	mu     sync.Mutex
	open   map[net.Conn]struct{}
}

func newWebSockets() *webSockets {
	ctx, cancel := context.WithCancel(context.Background())
	return &webSockets{ctx: ctx, cancel: cancel, done: make(chan struct{}), open: make(map[net.Conn]struct{})}
}

func (s *webSockets) track(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !websocket.IsWebSocketUpgrade(r) {
			next.ServeHTTP(w, r)
			return
		}
		if s.ctx.Err() != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		upgrade := &webSocketWriter{ResponseWriter: w, owner: s}
		defer func() {
			if upgrade.conn != nil {
				s.end(upgrade.conn)
			}
		}()
		next.ServeHTTP(upgrade, r)
	})
}

func (s *webSockets) drain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return
	}
	s.cancel()
	for conn := range s.open {
		_ = conn.Close()
	}
	if len(s.open) == 0 {
		close(s.done)
	}
}

func (s *webSockets) end(conn net.Conn) {
	_ = conn.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.open, conn)
	if s.ctx.Err() != nil && len(s.open) == 0 {
		close(s.done)
	}
}

type webSocketWriter struct {
	http.ResponseWriter
	owner *webSockets
	conn  net.Conn
}

func (w *webSocketWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *webSocketWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.owner.mu.Lock()
	defer w.owner.mu.Unlock()
	if w.owner.ctx.Err() != nil {
		return nil, nil, net.ErrClosed
	}
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.conn = conn
		w.owner.open[conn] = struct{}{}
	}
	return conn, rw, err
}

type httpTodoService struct {
	v1.TodoServiceHTTPServer
	closing context.Context
}

func (s httpTodoService) SyncTodos(stream v1.TodoService_SyncTodosServer) error {
	// Kratos detaches the unary HTTP deadline from the WebSocket context.
	// Keep the trace and cancel DB work as well as socket I/O during shutdown.
	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()
	stop := context.AfterFunc(s.closing, cancel)
	defer stop()
	return s.TodoServiceHTTPServer.SyncTodos(httpTodoSyncStream{TodoService_SyncTodosServer: stream, ctx: ctx})
}

type httpTodoSyncStream struct {
	v1.TodoService_SyncTodosServer
	ctx context.Context
}

func (s httpTodoSyncStream) Context() context.Context { return s.ctx }
