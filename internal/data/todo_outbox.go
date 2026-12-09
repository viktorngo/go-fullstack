package data

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-kratos/kratos-layout/internal/data/ent"
	"github.com/go-kratos/kratos-layout/internal/data/ent/todooutbox"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

const (
	outboxPollInterval = 250 * time.Millisecond
	outboxRetryDelay   = 2 * time.Second
	outboxClaimTimeout = 8 * time.Second
)

// TodoOutboxRelay runs in worker mode. A row stays in MySQL until Kafka
// acknowledges it. A crash between acknowledgement and commit can replay the
// same event ID.
type TodoOutboxRelay struct {
	data    *Data
	logger  *slog.Logger
	publish func(context.Context, *ent.TodoOutbox) error

	mu         sync.Mutex
	stopping   bool
	cancelPoll context.CancelFunc
	cancelWork context.CancelFunc
	done       chan struct{}
}

func NewTodoOutboxRelay(d *Data, logger *slog.Logger) (*TodoOutboxRelay, error) {
	if d.producer == nil || d.todoEventsTopic == "" {
		return nil, errors.New("todo outbox: Kafka producer brokers and topic are required in worker mode")
	}
	return &TodoOutboxRelay{data: d, logger: logger, publish: d.publishOutboxRecord}, nil
}

func (r *TodoOutboxRelay) Ready(ctx context.Context) error {
	r.mu.Lock()
	done, stopping := r.done, r.stopping
	r.mu.Unlock()
	if done == nil || stopping {
		return errors.New("todo outbox: relay not running")
	}
	select {
	case <-done:
		return errors.New("todo outbox: relay stopped")
	default:
		return r.data.producer.Ping(ctx)
	}
}

func (r *TodoOutboxRelay) Start(ctx context.Context) error {
	r.mu.Lock()
	if r.stopping {
		r.mu.Unlock()
		return nil
	}
	if r.done != nil {
		r.mu.Unlock()
		return errors.New("todo outbox: relay already started")
	}
	workCtx, cancelWork := context.WithCancel(ctx)
	pollCtx, cancelPoll := context.WithCancel(workCtx)
	done := make(chan struct{})
	r.cancelPoll, r.cancelWork, r.done = cancelPoll, cancelWork, done
	r.mu.Unlock()
	defer close(done)
	defer cancelWork()
	defer cancelPoll()

	wait := time.NewTimer(outboxPollInterval)
	defer wait.Stop()
	for pollCtx.Err() == nil {
		worked, err := r.deliverOne(workCtx)
		if pollCtx.Err() != nil {
			return nil
		}
		if err != nil {
			r.logger.ErrorContext(workCtx, "todo outbox poll failed", "err", err)
		}
		if worked && err == nil {
			continue
		}
		wait.Reset(outboxPollInterval)
		select {
		case <-wait.C:
		case <-pollCtx.Done():
		}
	}
	return nil
}

func (r *TodoOutboxRelay) Stop(ctx context.Context) error {
	r.mu.Lock()
	r.stopping = true
	cancelPoll, cancelWork, done := r.cancelPoll, r.cancelWork, r.done
	r.mu.Unlock()
	if done == nil {
		return nil
	}
	cancelPoll()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		cancelWork()
		return ctx.Err()
	}
}

func (r *TodoOutboxRelay) deliverOne(ctx context.Context) (bool, error) {
	// Bound the time a relay can hold a row lock, including the DB operations.
	ctx, cancel := context.WithTimeout(ctx, outboxClaimTimeout)
	defer cancel()
	var txOpts *sql.TxOptions
	lock := r.data.driver.Dialect() != dialect.SQLite
	if lock {
		// Avoid InnoDB gap locks while producers append new outbox rows.
		txOpts = &sql.TxOptions{Isolation: sql.LevelReadCommitted}
	}
	tx, err := r.data.db.BeginTx(ctx, txOpts)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	query := tx.TodoOutbox.Query().
		Where(todooutbox.AvailableAtLTE(time.Now()), oldestTodoEvent).
		Order(todooutbox.ByID())
	if lock {
		query.ForUpdate(entsql.WithLockAction(entsql.SkipLocked))
	}
	event, err := query.First(ctx)
	if ent.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	eventCtx := otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(event.TraceHeaders))
	err = r.publish(eventCtx, event)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if retryErr := tx.TodoOutbox.UpdateOneID(event.ID).SetAvailableAt(time.Now().Add(outboxRetryDelay)).Exec(ctx); retryErr != nil {
			return false, fmt.Errorf("defer outbox event %s: %w", event.EventID, errors.Join(err, retryErr))
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return false, fmt.Errorf("commit outbox retry %s: %w", event.EventID, errors.Join(err, commitErr))
		}
		r.logger.WarnContext(eventCtx, "todo outbox publish failed, will retry", "event_id", event.EventID, "todo_id", event.TodoID, "err", err)
		return true, nil
	}
	if err := tx.TodoOutbox.DeleteOneID(event.ID).Exec(ctx); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func oldestTodoEvent(s *entsql.Selector) {
	// A retry or lock on one Todo must not let a later event overtake it.
	earlier := entsql.Table(todooutbox.Table).As("earlier")
	s.Where(entsql.NotExists(entsql.Select(earlier.C(todooutbox.FieldID)).From(earlier).
		Where(entsql.And(
			entsql.ColumnsEQ(earlier.C(todooutbox.FieldTodoID), s.C(todooutbox.FieldTodoID)),
			entsql.ColumnsLT(earlier.C(todooutbox.FieldID), s.C(todooutbox.FieldID)),
		))))
}

func (d *Data) publishOutboxRecord(ctx context.Context, event *ent.TodoOutbox) error {
	record := &kgo.Record{
		Topic: d.todoEventsTopic,
		Key:   []byte(event.TodoID.String()),
		Value: event.Payload,
		Headers: []kgo.RecordHeader{
			{Key: headerContentType, Value: []byte(contentTypeProto)},
			{Key: headerEventType, Value: []byte(event.EventType)},
			{Key: headerEventID, Value: []byte(event.EventID.String())},
			{Key: headerEventSeq, Value: []byte(strconv.FormatInt(event.ID, 10))},
		},
	}
	// An idempotent send can outlive its caller. Keep the row in that case
	// and allow a late callback to finish without blocking the producer.
	result := make(chan error, 1)
	d.producer.Produce(ctx, record, func(_ *kgo.Record, err error) { result <- err })
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
