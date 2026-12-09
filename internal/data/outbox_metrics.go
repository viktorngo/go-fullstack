package data

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-kratos/kratos-layout/internal/data/ent"
	"github.com/go-kratos/kratos-layout/internal/data/ent/todooutbox"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

var outboxMeter = otel.Meter("todo-service")

var oldestPendingAge, _ = outboxMeter.Float64ObservableGauge("todo.outbox.oldest.pending.age",
	metric.WithDescription("Age of the oldest persisted Todo outbox event still awaiting delivery"),
	metric.WithUnit("s"))

func registerOutboxMetrics(db *ent.Client, logger *slog.Logger) func() {
	registration, err := outboxMeter.RegisterCallback(func(ctx context.Context, observer metric.Observer) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		age, err := oldestOutboxAge(ctx, db, time.Now())
		if err != nil {
			logger.WarnContext(ctx, "could not measure oldest outbox event", "err", err)
			return nil
		}
		observer.ObserveFloat64(oldestPendingAge, age.Seconds())
		return nil
	}, oldestPendingAge)
	if err != nil {
		logger.Warn("could not register outbox age metric", "err", err)
		return func() {}
	}
	return func() {
		if err := registration.Unregister(); err != nil {
			logger.Warn("could not unregister outbox age metric", "err", err)
		}
	}
}

func oldestOutboxAge(ctx context.Context, db *ent.Client, now time.Time) (time.Duration, error) {
	// The indexed UUIDv7 preserves enqueue time when retries change available_at.
	ids, err := db.TodoOutbox.Query().Order(todooutbox.ByEventID()).Limit(1).Select(todooutbox.FieldEventID).Strings(ctx)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	id, err := uuid.Parse(ids[0])
	if err != nil || id.Version() != 7 {
		return 0, fmt.Errorf("oldest outbox event ID %q is not a UUIDv7", ids[0])
	}
	sec, nsec := id.Time().UnixTime()
	return max(0, now.Sub(time.Unix(sec, nsec))), nil
}
