package main

import (
	"context"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const defaultServiceName = "todo-service"

// setupTracing installs the global OpenTelemetry propagator and tracer
// provider. It must run before Wire builds the app: the Kratos tracing
// middleware, the franz-go kotel hooks and the Temporal tracing interceptor
// all read these globals, and the shared W3C trace context is what links an
// HTTP/gRPC request, the Kafka record it produces, the consumer that handles
// it and the Temporal workflow and activities it starts into one trace.
//
// Spans are always created, so trace ids reach logs and record / workflow
// headers even locally. They are exported over OTLP only when an endpoint is
// configured through the standard OTEL_EXPORTER_OTLP_* variables (the
// Datadog Agent accepts OTLP on :4317).
func setupTracing(ctx context.Context, mode string) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	name := Name
	if name == "" {
		name = defaultServiceName
	}
	// Attributes first, environment last: OTEL_SERVICE_NAME and
	// OTEL_RESOURCE_ATTRIBUTES override the defaults.
	res, err := resource.New(ctx,
		resource.WithAttributes(
			attribute.String("service.name", name),
			attribute.String("service.version", Version),
			attribute.String("service.instance.id", id),
			attribute.String("service.mode", mode),
		),
		resource.WithTelemetrySDK(),
		resource.WithFromEnv(),
	)
	if err != nil {
		return nil, err
	}

	opts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if otlpConfigured() {
		exporter, err := otlptracegrpc.New(ctx)
		if err != nil {
			return nil, err
		}
		opts = append(opts, sdktrace.WithBatcher(exporter))
	}
	tp := sdktrace.NewTracerProvider(opts...)
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}

func otlpConfigured() bool {
	return os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != ""
}
