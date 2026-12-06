package data

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data/ent"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/wire"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(
	NewData,
	NewTodoRepo,
	NewTodoEventPublisher,
	NewTemporalClient,
	NewTodoReminderScheduler,
)

// Data holds the long-lived storage clients shared by repos.
type Data struct {
	db *ent.Client

	// producer is nil when no Kafka broker is configured.
	producer        *kgo.Client
	todoEventsTopic string
}

// NewData opens the database client and the Kafka producer and returns them
// with a cleanup function.
func NewData(c *conf.Data, logger *slog.Logger) (*Data, func(), error) {
	dc := c.GetDatabase()
	db, err := ent.Open(dc.GetDriver(), dc.GetSource())
	if err != nil {
		return nil, nil, err
	}
	if dc.GetDebug() {
		db = db.Debug()
	}
	// Auto migration is a convenience for local development. In production,
	// apply schema changes as a separate reviewed step instead.
	if dc.GetAutoMigrate() {
		if err := db.Schema.Create(context.Background()); err != nil {
			db.Close()
			return nil, nil, err
		}
	}

	producer, err := newProducer(c.GetKafka())
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	if producer == nil {
		logger.Warn("data.kafka.brokers is empty: todo events will not be published")
	}

	cleanup := func() {
		logger.Info("closing the data resources")
		if producer != nil {
			// Close flushes buffered records before returning.
			producer.Close()
		}
		if err := db.Close(); err != nil {
			logger.Error("failed closing the database", "err", err)
		}
	}
	return &Data{
		db:              db,
		producer:        producer,
		todoEventsTopic: c.GetKafka().GetTodoEventsTopic(),
	}, cleanup, nil
}

// newProducer builds the shared producer. franz-go defaults to acks=all and
// an idempotent producer, so retries do not duplicate or reorder records
// within a partition. The kotel hook injects the caller's trace context into
// record headers so consumers continue the same trace.
func newProducer(c *conf.Data_Kafka) (*kgo.Client, error) {
	if len(c.GetBrokers()) == 0 {
		return nil, nil
	}
	tracer := kotel.NewTracer()
	client, err := kgo.NewClient(
		kgo.SeedBrokers(c.GetBrokers()...),
		kgo.ProducerBatchCompression(kgo.ZstdCompression(), kgo.NoCompression()),
		kgo.WithHooks(kotel.NewKotel(kotel.WithTracer(tracer)).Hooks()...),
	)
	if err != nil {
		return nil, fmt.Errorf("kafka producer: %w", err)
	}
	return client, nil
}
