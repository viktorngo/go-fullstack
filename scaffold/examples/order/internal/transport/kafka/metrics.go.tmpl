package kafka

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var kafkaMeter = otel.Meter("todo-service")

var consumerLagMetric, _ = kafkaMeter.Int64ObservableGauge("todo.kafka.consumer.lag",
	metric.WithDescription("Kafka end offset minus the consumer group's committed offset, summed over topic partitions"))

var dlqMessages, _ = kafkaMeter.Int64Counter("todo.kafka.dlq.messages",
	metric.WithDescription("Kafka records acknowledged by the broker on a dead-letter topic"))

var dlqLastPublished, _ = kafkaMeter.Int64Gauge("todo.kafka.dlq.last.published.timestamp",
	metric.WithDescription("Unix time of the latest broker-acknowledged dead-letter write"), metric.WithUnit("s"))

func (s *Server) registerMetrics(ctx context.Context, client *kgo.Client, topics []string) func() {
	if s.dlqSuffix != "" {
		for _, topic := range topics {
			dlqMessages.Add(ctx, 0, s.metricLabels(topic))
		}
	}
	admin := kadm.NewClient(client)
	registration, err := kafkaMeter.RegisterCallback(func(ctx context.Context, observer metric.Observer) error {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		lag, err := fetchConsumerLag(ctx, admin, s.group, topics)
		if err != nil {
			s.logger.WarnContext(ctx, "kafka: could not measure consumer lag", "consumer_group", s.group, "err", err)
			return nil
		}
		for topic, value := range lag {
			observer.ObserveInt64(consumerLagMetric, value, s.metricLabels(topic))
		}
		return nil
	}, consumerLagMetric)
	if err != nil {
		s.logger.Warn("kafka: could not register consumer lag metric", "err", err)
		return func() {}
	}
	return func() {
		if err := registration.Unregister(); err != nil {
			s.logger.Warn("kafka: could not unregister consumer lag metric", "err", err)
		}
	}
}

func fetchConsumerLag(ctx context.Context, admin *kadm.Client, group string, topics []string) (map[string]int64, error) {
	commits, err := admin.FetchOffsets(ctx, group)
	if err != nil && !errors.Is(err, kerr.GroupIDNotFound) {
		return nil, err
	}
	starts, err := admin.ListStartOffsets(ctx, topics...)
	if err != nil {
		return nil, err
	}
	ends, err := admin.ListEndOffsets(ctx, topics...)
	if err != nil {
		return nil, err
	}
	return lagByTopic(topics, commits, starts, ends)
}

func lagByTopic(topics []string, commits kadm.OffsetResponses, starts, ends kadm.ListedOffsets) (map[string]int64, error) {
	lag := make(map[string]int64, len(topics))
	for _, topic := range topics {
		if len(ends[topic]) == 0 || len(starts[topic]) != len(ends[topic]) {
			return nil, fmt.Errorf("incomplete offset listing for topic %q", topic)
		}
		for partition, end := range ends[topic] {
			start, hasStart := starts.Lookup(topic, partition)
			commit, hasCommit := commits.Lookup(topic, partition)
			if err := errors.Join(start.Err, end.Err, commit.Err); err != nil {
				return nil, fmt.Errorf("offsets for %s/%d: %w", topic, partition, err)
			}
			if !hasStart || start.Offset < 0 || end.Offset < 0 {
				return nil, fmt.Errorf("missing offsets for %s/%d", topic, partition)
			}
			// Count retained offsets for new groups and after retention truncates the log.
			next := start.Offset
			if hasCommit {
				next = max(next, commit.At)
			}
			lag[topic] += max(0, end.Offset-next)
		}
	}
	return lag, nil
}

func (s *Server) recordDLQ(ctx context.Context, topic string) {
	labels := s.metricLabels(topic)
	dlqMessages.Add(ctx, 1, labels)
	// A write before the first export still has an observable occurrence time.
	dlqLastPublished.Record(ctx, time.Now().Unix(), labels)
}

func (s *Server) metricLabels(topic string) metric.MeasurementOption {
	return metric.WithAttributes(attribute.String("consumer_group", s.group), attribute.String("topic", topic))
}
