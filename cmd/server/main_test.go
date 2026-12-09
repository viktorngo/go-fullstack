package main

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/server"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestAppBoundsTransportShutdown(t *testing.T) {
	srv := kratosgrpc.NewServer(kratosgrpc.Address("127.0.0.1:0"))
	endpoint, err := srv.Endpoint()
	if err != nil {
		t.Fatal(err)
	}
	cfg := &conf.Server{StopTimeout: durationpb.New(100 * time.Millisecond)}
	app := newApp(cfg, slog.New(slog.DiscardHandler), server.NewHealthServer("127.0.0.1:0"), srv)
	exited := make(chan error, 1)
	go func() { exited <- app.Run() }()
	defer app.Stop()
	conn, err := grpc.NewClient(endpoint.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	startupCtx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	watch, err := healthpb.NewHealthClient(conn).Watch(startupCtx, &healthpb.HealthCheckRequest{}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatal(err)
	}
	status, err := watch.Recv()
	if err != nil || status.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("gRPC started with status %v, error %v", status, err)
	}

	if err := app.Stop(); err != nil {
		t.Fatal(err)
	}
	// Leave the health stream open while waiting for the server to stop.
	select {
	case err := <-exited:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("application did not stop with a gRPC stream open")
	}
}
