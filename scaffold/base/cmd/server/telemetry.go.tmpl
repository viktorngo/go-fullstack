package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	"github.com/go-kratos/kratos/v3/log"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const defaultServiceName = "{{SERVICE_NAME}}"

// setupTelemetry installs providers before Wire builds transport middleware and clients.
// A tracer provider is always installed so spans propagate even without an OTLP endpoint.
func setupTelemetry(ctx context.Context, mode string) (_ *slog.Logger, _ func(context.Context) error, err error) {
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
		return nil, nil, err
	}

	var shutdowns []func(context.Context) error
	shutdown := func(ctx context.Context) error {
		var group sync.WaitGroup
		errs := make([]error, len(shutdowns))
		for i, stop := range shutdowns {
			group.Go(func() { errs[i] = stop(ctx) })
		}
		group.Wait()
		return errors.Join(errs...)
	}
	defer func() {
		if err != nil {
			cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			err = errors.Join(err, shutdown(cleanupCtx))
		}
	}()

	opts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if otlpConfigured("TRACES") {
		exporter, err := otlptracegrpc.New(ctx)
		if err != nil {
			return nil, nil, err
		}
		opts = append(opts, sdktrace.WithBatcher(exporter))
	}
	tp := sdktrace.NewTracerProvider(opts...)
	shutdowns = append(shutdowns, tp.Shutdown)

	var mp *sdkmetric.MeterProvider
	if otlpConfigured("METRICS") {
		exporter, err := otlpmetricgrpc.New(ctx)
		if err != nil {
			return nil, nil, err
		}
		mp = sdkmetric.NewMeterProvider(sdkmetric.WithResource(res),
			sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter)))
		shutdowns = append(shutdowns, mp.Shutdown)
	}

	var lp *sdklog.LoggerProvider
	if otlpConfigured("LOGS") {
		exporter, err := otlploggrpc.New(ctx)
		if err != nil {
			return nil, nil, err
		}
		lp = sdklog.NewLoggerProvider(sdklog.WithResource(res),
			sdklog.WithProcessor(sdklog.NewBatchProcessor(exporter)))
		shutdowns = append(shutdowns, lp.Shutdown)
	}

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	otel.SetTracerProvider(tp)
	if mp != nil {
		otel.SetMeterProvider(mp)
	}
	if lp != nil {
		// Exporter errors must bypass the OTLP handler to avoid feeding failed exports back into it.
		diagnostics := slog.New(slog.NewTextHandler(os.Stderr, nil))
		otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
			diagnostics.Error("OpenTelemetry export failed", "err", err)
		}))
	}
	return newLogger(mode, res, lp), shutdown, nil
}

func otlpConfigured(signal string) bool {
	return os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_"+signal+"_ENDPOINT") != ""
}

func newLogger(mode string, res *resource.Resource, provider *sdklog.LoggerProvider) *slog.Logger {
	name, _ := res.Set().Value("service.name")
	stdout := log.NewLogger(
		slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelInfo,
		}),
		log.WithExtractor(tracing.TraceAttrs),
	).With(
		"service.id", id,
		"service.name", name.AsString(),
		"service.version", Version,
		"service.mode", mode,
	)
	if provider == nil {
		return stdout
	}
	otlp := otelslog.NewHandler("{{SERVICE_NAME}}", otelslog.WithLoggerProvider(provider))
	return slog.New(slog.NewMultiHandler(stdout.Handler(), otlp))
}
