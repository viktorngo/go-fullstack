package server

import (
	"context"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/observability"
	"github.com/go-kratos/kratos-layout/internal/service"

	"github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	ggrpc "google.golang.org/grpc"
)

// NewGRPCServer new a gRPC server.
func NewGRPCServer(c *conf.Server, todo *service.TodoService) *grpc.Server {
	traceMiddleware := tracing.Server()
	opts := []grpc.ServerOption{
		grpc.Middleware(traceMiddleware, observability.Server("grpc"), recovery.Recovery()),
		grpc.StreamInterceptor(todoStreamInterceptor(traceMiddleware)),
	}
	if c.Grpc.Network != "" {
		opts = append(opts, grpc.Network(c.Grpc.Network))
	}
	if c.Grpc.Addr != "" {
		opts = append(opts, grpc.Address(c.Grpc.Addr))
	}
	if c.Grpc.Timeout != nil {
		opts = append(opts, grpc.Timeout(c.Grpc.Timeout.AsDuration()))
	}
	srv := grpc.NewServer(opts...)
	v1.RegisterTodoServiceServer(srv, todo)
	return srv
}

func todoStreamInterceptor(traceMiddleware middleware.Middleware) ggrpc.StreamServerInterceptor {
	return func(srv any, stream ggrpc.ServerStream, _ *ggrpc.StreamServerInfo, handler ggrpc.StreamHandler) error {
		if _, ok := srv.(v1.TodoServiceServer); !ok {
			return handler(srv, stream)
		}
		// Run the middleware around the RPC so writes use its span via stream.Context().
		_, err := traceMiddleware(func(ctx context.Context, _ any) (any, error) {
			return nil, handler(srv, grpcTodoStream{ServerStream: stream, ctx: ctx})
		})(stream.Context(), nil)
		return err
	}
}

type grpcTodoStream struct {
	ggrpc.ServerStream
	ctx context.Context
}

func (s grpcTodoStream) Context() context.Context { return s.ctx }
