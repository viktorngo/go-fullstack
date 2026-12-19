package data

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/viktorngo/go-fullstack/internal/conf"

	_ "github.com/go-sql-driver/mysql"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
)

// Data holds the long-lived storage clients shared by repos.
type Data struct {
	// driver is nil when no database is configured. Once the project defines
	// an ent schema, build the generated *ent.Client on top of it here.
	driver *entsql.Driver

	// producer is nil when no Kafka broker is configured.
	producer *kgo.Client
}

// NewData opens the database driver and the Kafka producer when they are
// configured and returns them with a cleanup function.
func NewData(c *conf.Data, logger *slog.Logger) (*Data, func(), error) {
	var driver *entsql.Driver
	if dc := c.GetDatabase(); dc.GetDriver() != "" {
		var err error
		driver, err = entsql.Open(dc.GetDriver(), dc.GetSource())
		if err != nil {
			return nil, nil, err
		}
	}
	producer, err := newProducer(c.GetKafka())
	if err != nil {
		if driver != nil {
			driver.Close()
		}
		return nil, nil, err
	}
	cleanup := func() {
		logger.Info("closing the data resources")
		if producer != nil {
			producer.Close()
		}
		if driver != nil {
			if err := driver.Close(); err != nil {
				logger.Error("failed closing the database", "err", err)
			}
		}
	}
	return &Data{driver: driver, producer: producer}, cleanup, nil
}

// Readiness reports whether the configured storage is reachable. It succeeds
// when no database is configured.
func Readiness(d *Data) func(context.Context) error {
	return func(ctx context.Context) error {
		if d.driver == nil {
			return nil
		}
		return d.driver.DB().PingContext(ctx)
	}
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
		kgo.RecordDeliveryTimeout(5*time.Second),
		kgo.WithHooks(kotel.NewKotel(kotel.WithTracer(tracer)).Hooks()...),
	)
	if err != nil {
		return nil, fmt.Errorf("kafka producer: %w", err)
	}
	return client, nil
}
