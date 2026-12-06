package observability

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-kratos/kratos/v3/middleware"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var operationDuration, _ = otel.Meter("todo-service").Float64Histogram(
	"todo.operation.duration",
	metric.WithDescription("Elapsed time of API requests, Kafka record processing, and Temporal activity attempts"),
	metric.WithUnit("s"),
	metric.WithExplicitBucketBoundaries(0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30),
)

// StartOperation measures one operation and logs its outcome in the current span.
func StartOperation(ctx context.Context, logger *slog.Logger, stage string) func(bool) {
	started := time.Now()
	return func(success bool) {
		outcome, level := "ok", slog.LevelInfo
		if !success {
			outcome, level = "error", slog.LevelWarn
		}
		seconds := time.Since(started).Seconds()
		operationDuration.Record(ctx, seconds, metric.WithAttributes(
			attribute.String("stage", stage),
			attribute.String("outcome", outcome),
		))
		logger.LogAttrs(ctx, level, "operation completed",
			slog.String("stage", stage), slog.String("outcome", outcome),
			slog.Float64("duration_seconds", seconds),
		)
	}
}

// Server measures a Kratos operation. Install it inside the tracing middleware.
func Server(stage string) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			finish := StartOperation(ctx, slog.Default(), stage)
			reply, err := next(ctx, req)
			finish(err == nil)
			return reply, err
		}
	}
}
