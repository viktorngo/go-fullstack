package server

import (
	"context"
	"errors"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/observability"
	"github.com/go-kratos/kratos-layout/internal/service"
	"github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport/http"

	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/protobuf/proto"
)

type HTTPServer struct {
	*http.Server
	streams *webSockets
}

// NewHTTPServer new an HTTP server.
func NewHTTPServer(c *conf.Server, todo *service.TodoService) *HTTPServer {
	srv := newHTTPServer(c)
	srv.registerTodo(todo)
	return srv
}

func newHTTPServer(c *conf.Server) *HTTPServer {
	streams := newWebSockets()
	var opts = []http.ServerOption{
		http.Filter(streams.track),
		http.Middleware(
			// Starts the server span (continuing any incoming traceparent);
			// its context flows into usecases and on to Kafka and Temporal.
			tracing.Server(),
			observability.Server("http"),
			recovery.Recovery(),
			validate.Validator(func(req any) error {
				if msg, ok := req.(proto.Message); ok {
					if err := fieldbehavior.ValidateRequiredFields(msg); err != nil {
						return err
					}
				}
				return nil
			}),
		),
	}
	settings := c.GetHttp()
	if settings.GetNetwork() != "" {
		opts = append(opts, http.Network(settings.GetNetwork()))
	}
	if settings.GetAddr() != "" {
		opts = append(opts, http.Address(settings.GetAddr()))
	}
	if settings.GetTimeout() != nil {
		opts = append(opts, http.Timeout(settings.GetTimeout().AsDuration()))
	}
	return &HTTPServer{Server: http.NewServer(opts...), streams: streams}
}

func (s *HTTPServer) registerTodo(todo v1.TodoServiceHTTPServer) {
	v1.RegisterTodoServiceHTTPServer(s.Server, httpTodoService{TodoServiceHTTPServer: todo, closing: s.streams.ctx})
}

func (s *HTTPServer) Stop(ctx context.Context) error {
	// net/http shutdown does not own the connections hijacked by WebSocket handlers.
	s.streams.drain()
	err := s.Server.Stop(ctx)
	select {
	case <-s.streams.done:
		return err
	case <-ctx.Done():
		select {
		case <-s.streams.done:
			return err
		default:
			return errors.Join(err, ctx.Err())
		}
	}
}
