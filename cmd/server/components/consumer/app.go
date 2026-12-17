package consumer

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data"
	"github.com/go-kratos/kratos-layout/internal/transport/kafka"
	"github.com/go-kratos/kratos/v3"
)

func newConsumerApp(c *conf.Server, logger *slog.Logger, factory components.AppFactory, d *data.Data, ks *kafka.Server, relay *data.TodoOutboxRelay) *kratos.App {
	return factory(c, logger, components.Health(c, ":8083", data.TodoReadiness(d), ks.Ready, relay.Ready), ks, relay)
}
