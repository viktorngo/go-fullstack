package server

import (
	"context"

	v1 "github.com/viktorngo/go-fullstack/api/todo/v1"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/observability"
	"github.com/viktorngo/go-fullstack/internal/service"

	"github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	ggrpc "google.golang.org/grpc"
)

// NewGRPCServer new a gRPC server.
func NewGRPCServer(c *conf.Server, todo *service.TodoService, auth *OAuth2Authorizer) *grpc.Server {
	srv := newGRPCServer(c, auth)
	v1.RegisterTodoServiceServer(srv, todo)
	return srv
}

func newGRPCServer(c *conf.Server, auth *OAuth2Authorizer) *grpc.Server {
	traceMiddleware := tracing.Server()
	recoverMiddleware := recovery.Recovery()
	opts := []grpc.ServerOption{
		grpc.Middleware(traceMiddleware, observability.Server("grpc"), recoverMiddleware, auth.middleware),
		grpc.StreamInterceptor(grpcStreamInterceptor(middleware.Chain(
			traceMiddleware, observability.Server("grpc_stream"), recoverMiddleware, auth.middleware,
		))),
	}
	settings := c.GetGrpc()
	if settings.GetNetwork() != "" {
		opts = append(opts, grpc.Network(settings.GetNetwork()))
	}
	if settings.GetAddr() != "" {
		opts = append(opts, grpc.Address(settings.GetAddr()))
	}
	if settings.GetTimeout() != nil {
		opts = append(opts, grpc.Timeout(settings.GetTimeout().AsDuration()))
	}
	return grpc.NewServer(opts...)
}

func grpcStreamInterceptor(m middleware.Middleware) ggrpc.StreamServerInterceptor {
	return func(srv any, stream ggrpc.ServerStream, _ *ggrpc.StreamServerInfo, handler ggrpc.StreamHandler) error {
		// Kratos stream middleware runs around messages. This measures the whole RPC.
		_, err := m(func(ctx context.Context, _ any) (any, error) {
			return nil, handler(srv, grpcStream{ServerStream: stream, ctx: ctx})
		})(stream.Context(), nil)
		return err
	}
}

type grpcStream struct {
	ggrpc.ServerStream
	ctx context.Context
}

func (s grpcStream) Context() context.Context { return s.ctx }
