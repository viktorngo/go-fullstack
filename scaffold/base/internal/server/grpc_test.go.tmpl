package server

import (
	"context"
	"errors"
	"testing"

	"github.com/go-kratos/kratos/v3/middleware"
	"google.golang.org/grpc"
)

func TestGRPCStreamInterceptorForwardsMiddlewareContextForAnyService(t *testing.T) {
	type contextKey struct{}
	apply := grpcStreamInterceptor(func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			return next(context.WithValue(ctx, contextKey{}, "traced"), req)
		}
	})
	server := new(struct{})
	stream := grpcStream{ctx: t.Context()}
	wantErr := errors.New("stream failed")
	err := apply(server, stream, &grpc.StreamServerInfo{FullMethod: "/example.OtherService/Watch"},
		func(srv any, stream grpc.ServerStream) error {
			if srv != server || stream.Context().Value(contextKey{}) != "traced" {
				t.Error("stream handler did not receive the server and middleware context")
			}
			return wantErr
		})
	if !errors.Is(err, wantErr) {
		t.Fatalf("stream error = %v, want %v", err, wantErr)
	}
}
