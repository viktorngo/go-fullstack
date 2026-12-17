package consumer

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/viktorngo/go-fullstack/cmd/server/components"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/data"
	"github.com/viktorngo/go-fullstack/internal/transport/kafka"
)

func newConsumerApp(c *conf.Server, logger *slog.Logger, factory components.AppFactory, d *data.Data, ks *kafka.Server, relay *data.TodoOutboxRelay) *kratos.App {
	return factory(c, logger, components.Health(c, ":8083", data.TodoReadiness(d), ks.Ready, relay.Ready), ks, relay)
}
