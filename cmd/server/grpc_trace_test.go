package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data"
	"github.com/go-kratos/kratos-layout/internal/server"
	"github.com/go-kratos/kratos-layout/internal/service"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"modernc.org/sqlite"
)

func init() {
	// NewData uses the Ent dialect name when opening its SQL driver.
	sql.Register(dialect.SQLite, &sqlite.Driver{})
}

func TestSyncTodosPropagatesTraceToOutbox(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	propagator := propagation.TraceContext{}
	previousProvider, previousPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagator)
	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
		_ = provider.Shutdown(context.Background())
	})

	dsn := "file:" + filepath.Join(t.TempDir(), "todo.db") + "?_pragma=foreign_keys(1)"
	d, cleanup, err := data.NewData(&conf.Data{Database: &conf.Data_Database{
		Driver: dialect.SQLite, Source: dsn, AutoMigrate: true,
	}}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	todo := service.NewTodoService(biz.NewTodoUsecase(data.NewTodoRepo(d)))
	srv := server.NewGRPCServer(&conf.Server{Grpc: &conf.Server_GRPC{Addr: "127.0.0.1:0"}}, todo)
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
		if err := <-exit; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	})
	conn, err := grpc.NewClient(endpoint.Host, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	stream, err := v1.NewTodoServiceClient(conn).SyncTodos(metadata.AppendToOutgoingContext(ctx, "traceparent", traceparent))
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&v1.SyncTodoRequest{Action: "create", Todo: &v1.Todo{Title: "traced Todo"}}); err != nil {
		t.Fatal(err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	event, err := stream.Recv()
	if err != nil || event.GetAction() != "created" {
		t.Fatalf("SyncTodos returned %v, %v; want created event", event, err)
	}
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("SyncTodos close returned %v, want EOF", err)
	}

	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].Name() != v1.TodoService_SyncTodos_FullMethodName {
		t.Fatalf("expected one SyncTodos server span, got %v", spans)
	}
	span := spans[0]
	remote := trace.SpanContextFromContext(propagator.Extract(ctx, propagation.MapCarrier{"traceparent": traceparent}))
	if !span.Parent().Equal(remote) || span.SpanKind() != trace.SpanKindServer {
		t.Fatalf("span parent = %v, kind = %v; want the client parent and server kind", span.Parent(), span.SpanKind())
	}

	db, err := sql.Open(dialect.SQLite, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var rawHeaders []byte
	if err := db.QueryRowContext(ctx, "SELECT trace_headers FROM todo_outbox WHERE todo_id = ?", event.GetTodo().GetId()).Scan(&rawHeaders); err != nil {
		t.Fatal(err)
	}
	var headers propagation.MapCarrier
	if err := json.Unmarshal(rawHeaders, &headers); err != nil {
		t.Fatal(err)
	}
	stored := trace.SpanContextFromContext(propagator.Extract(ctx, headers))
	if stored.TraceID() != remote.TraceID() || stored.SpanID() != span.SpanContext().SpanID() {
		t.Fatalf("outbox trace headers %v do not point to the SyncTodos server span", headers)
	}
}
