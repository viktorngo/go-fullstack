package server

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/service"
	"github.com/go-kratos/kratos-layout/internal/transport/kafka"
)

// NewKafkaServer creates the consumer server and registers topic handlers.
func NewKafkaServer(c *conf.Server, logger *slog.Logger, todoEvents *service.TodoEventHandler) *kafka.Server {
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
	srv.Handle(kc.GetTodoEventsTopic(), todoEvents.HandleTodoEvent)
	return srv
}
