package server

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/viktorngo/go-fullstack/internal/conf"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// fakeItemsDesc is a hand-written gRPC service with one unary and one
// bidirectional method. The skeleton requiredOAuth2Scope maps neither to a
// scope, so every token must be rejected for both.
func fakeItemsDesc(calls *atomic.Int32) *grpc.ServiceDesc {
	return &grpc.ServiceDesc{
		ServiceName: "items.v1.ItemService",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "ListItems",
			Handler: func(_ any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				in := new(emptypb.Empty)
				if err := dec(in); err != nil {
					return nil, err
				}
				handler := func(context.Context, any) (any, error) {
					calls.Add(1)
					return &emptypb.Empty{}, nil
				}
				if interceptor == nil {
					return handler(ctx, in)
				}
				return interceptor(ctx, in, &grpc.UnaryServerInfo{FullMethod: "/items.v1.ItemService/ListItems"}, handler)
			},
		}},
		Streams: []grpc.StreamDesc{{
			StreamName:    "SyncItems",
			ServerStreams: true,
			ClientStreams: true,
			Handler: func(_ any, stream grpc.ServerStream) error {
				calls.Add(1)
				return stream.SendMsg(&emptypb.Empty{})
			},
		}},
	}
}

func TestGRPCOAuth2Scopes(t *testing.T) {
	auth, key, _ := newTestOAuth2Authorizer(t)
	// start serves the fake service and returns a connection to it.
	start := func(auth *OAuth2Authorizer) (*grpc.ClientConn, *atomic.Int32) {
		t.Helper()
		var calls atomic.Int32
		srv := newGRPCServer(&conf.Server{Grpc: &conf.Server_GRPC{Addr: "127.0.0.1:0"}}, auth)
		srv.RegisterService(fakeItemsDesc(&calls), struct{}{})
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
		return conn, &calls
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	list := func(conn *grpc.ClientConn, ctx context.Context) error {
		return conn.Invoke(ctx, "/items.v1.ItemService/ListItems", &emptypb.Empty{}, &emptypb.Empty{})
	}
	sync := func(conn *grpc.ClientConn, ctx context.Context) error {
		stream, err := conn.NewStream(ctx, &grpc.StreamDesc{ServerStreams: true, ClientStreams: true}, "/items.v1.ItemService/SyncItems")
		if err == nil {
			err = stream.RecvMsg(&emptypb.Empty{})
		}
		return err
	}

	// Without OAuth2 both methods serve, so the rejections below come from
	// the middleware, not from the fake service.
	open, served := start(nil)
	if err := list(open, ctx); err != nil {
		t.Fatalf("ListItems without OAuth2 = %v", err)
	}
	if err := sync(open, ctx); err != nil {
		t.Fatalf("SyncItems without OAuth2 = %v", err)
	}
	if served.Load() != 2 {
		t.Fatalf("fake service served %d calls without OAuth2, want 2", served.Load())
	}

	conn, calls := start(auth)
	if _, err := health.NewHealthClient(conn).Check(ctx, &health.HealthCheckRequest{}); err != nil {
		t.Fatalf("health check without token failed: %v", err)
	}
	bearer := func(token string) context.Context {
		return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	}
	for _, tc := range []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"no token", ctx, codes.Unauthenticated},
		{"malformed token", bearer("bad,token"), codes.Unauthenticated},
		{"foreign signature", bearer(signTestAccessToken(t, testSigningKey(t), "api.read")), codes.Unauthenticated},
		{"valid token, unmapped operation", bearer(signTestAccessToken(t, key, "api.read api.write")), codes.PermissionDenied},
	} {
		if err := list(conn, tc.ctx); status.Code(err) != tc.want {
			t.Errorf("ListItems with %s = %v, want %s", tc.name, err, tc.want)
		}
		if err := sync(conn, tc.ctx); status.Code(err) != tc.want {
			t.Errorf("SyncItems with %s = %v, want %s", tc.name, err, tc.want)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("fake service served %d rejected calls", calls.Load())
	}
}
