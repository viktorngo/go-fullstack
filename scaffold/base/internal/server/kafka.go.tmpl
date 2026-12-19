package server

import (
	"log/slog"

	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/transport/kafka"
)

// NewKafkaServer creates the consumer server. It registers no handler yet.
func NewKafkaServer(c *conf.Server, logger *slog.Logger) *kafka.Server {
	kc := c.GetKafka()
	opts := []kafka.Option{
		kafka.Brokers(kc.GetBrokers()...),
		kafka.Group(kc.GetGroup()),
		kafka.Logger(logger),
	}
	if n := kc.GetMaxPollRecords(); n > 0 {
		opts = append(opts, kafka.MaxPollRecords(int(n)))
	}
	if n := kc.GetMaxRetries(); n > 0 {
		opts = append(opts, kafka.MaxRetries(int(n)))
	}
	if d := kc.GetRetryBackoff(); d != nil {
		opts = append(opts, kafka.RetryBackoff(d.AsDuration()))
	}
	if s := kc.GetDlqSuffix(); s != "" {
		opts = append(opts, kafka.DLQSuffix(s))
	}
	srv := kafka.NewServer(opts...)
	// Register topic handlers here: srv.Handle(topic, handler.Handle<Event>).
	return srv
}
