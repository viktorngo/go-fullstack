package main

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/server"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

const traceEchoMethod = "/trace.v1.TraceService/Echo"

// traceEchoDesc is a bidirectional stream that answers each message with the
// trace headers a handler would write next to its event (an outbox row, a
// Kafka record): the context the server span hands to the usecase.
var traceEchoDesc = grpc.ServiceDesc{
	ServiceName: "trace.v1.TraceService",
	HandlerType: (*any)(nil),
	Streams: []grpc.StreamDesc{{
		StreamName:    "Echo",
		ServerStreams: true,
		ClientStreams: true,
		Handler: func(_ any, stream grpc.ServerStream) error {
			for {
				var in wrapperspb.StringValue
				if err := stream.RecvMsg(&in); errors.Is(err, io.EOF) {
					return nil
				} else if err != nil {
					return err
				}
				headers := propagation.MapCarrier{}
				otel.GetTextMapPropagator().Inject(stream.Context(), headers)
				if err := stream.SendMsg(wrapperspb.String(headers.Get("traceparent"))); err != nil {
					return err
				}
			}
		},
	}},
}

// TestGRPCStreamPropagatesTraceToHandler checks that a gRPC stream continues the
// caller's W3C trace in one server span and that the handler's context carries
// that span, so headers stored for later hops point to it.
func TestGRPCStreamPropagatesTraceToHandler(t *testing.T) {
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

	srv := server.NewGRPCServer(&conf.Server{Grpc: &conf.Server_GRPC{Addr: "127.0.0.1:0"}}, nil)
	srv.RegisterService(&traceEchoDesc, struct{}{})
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
	stream, err := conn.NewStream(metadata.AppendToOutgoingContext(ctx, "traceparent", traceparent),
		&traceEchoDesc.Streams[0], traceEchoMethod)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.SendMsg(wrapperspb.String("ping")); err != nil {
		t.Fatal(err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	var reply wrapperspb.StringValue
	if err := stream.RecvMsg(&reply); err != nil {
		t.Fatal(err)
	}
	if err := stream.RecvMsg(&wrapperspb.StringValue{}); !errors.Is(err, io.EOF) {
		t.Fatalf("stream close returned %v, want EOF", err)
	}

	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].Name() != traceEchoMethod {
		t.Fatalf("expected one Echo server span, got %v", spans)
	}
	span := spans[0]
	remote := trace.SpanContextFromContext(propagator.Extract(ctx, propagation.MapCarrier{"traceparent": traceparent}))
	if !span.Parent().Equal(remote) || span.SpanKind() != trace.SpanKindServer {
		t.Fatalf("span parent = %v, kind = %v; want the client parent and server kind", span.Parent(), span.SpanKind())
	}
	stored := trace.SpanContextFromContext(propagator.Extract(ctx, propagation.MapCarrier{"traceparent": reply.GetValue()}))
	if stored.TraceID() != remote.TraceID() || stored.SpanID() != span.SpanContext().SpanID() {
		t.Fatalf("handler trace headers %q do not point to the Echo server span", reply.GetValue())
	}
}
