package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/middleware"
	v1 "github.com/viktorngo/go-fullstack/api/todo/v1"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type grpcOAuth2TodoService struct {
	v1.UnimplementedTodoServiceServer
}

func (grpcOAuth2TodoService) ListTodos(context.Context, *v1.ListTodosRequest) (*v1.TodoSet, error) {
	return &v1.TodoSet{}, nil
}

func (grpcOAuth2TodoService) SyncTodos(stream v1.TodoService_SyncTodosServer) error {
	return stream.Send(&v1.TodoEvent{Action: "authorized"})
}

func TestGRPCOAuth2Scopes(t *testing.T) {
	auth, key, _ := newTestOAuth2Authorizer(t)
	srv := newGRPCServer(&conf.Server{Grpc: &conf.Server_GRPC{Addr: "127.0.0.1:0"}}, auth)
	v1.RegisterTodoServiceServer(srv, grpcOAuth2TodoService{})
	endpoint, err := srv.Endpoint()
	if err != nil {
		t.Fatal(err)
	}
	exit := make(chan error, 1)
	go func() { exit <- srv.Start(t.Context()) }()
	t.Cleanup(func() {
		_ = srv.Stop(context.Background())
		if err := <-exit; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	})
	conn, err := grpc.NewClient(endpoint.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := health.NewHealthClient(conn).Check(ctx, &health.HealthCheckRequest{}); err != nil {
		t.Fatalf("health check without token failed: %v", err)
	}
	todo := v1.NewTodoServiceClient(conn)
	if _, err := todo.ListTodos(ctx, &v1.ListTodosRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("ListTodos without token = %v", err)
	}
	readCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+signTestAccessToken(t, key, "todo.read"))
	if _, err := todo.ListTodos(readCtx, &v1.ListTodosRequest{}); err != nil {
		t.Fatalf("ListTodos with read scope = %v", err)
	}
	for _, tc := range []struct {
		ctx  context.Context
		want codes.Code
	}{
		{ctx, codes.Unauthenticated},
		{readCtx, codes.PermissionDenied},
		{metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+signTestAccessToken(t, key, "todo.write")), codes.OK},
	} {
		stream, err := todo.SyncTodos(tc.ctx)
		if err == nil {
			_, err = stream.Recv()
		}
		if status.Code(err) != tc.want {
			t.Fatalf("SyncTodos = %v, want %s", err, tc.want)
		}
	}
}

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
