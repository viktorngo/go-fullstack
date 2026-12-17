package worker

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/viktorngo/go-fullstack/cmd/server/components"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/data"
	"github.com/viktorngo/go-fullstack/internal/transport/temporal"
)

func newWorkerApp(c *conf.Server, logger *slog.Logger, factory components.AppFactory, d *data.Data, ts *temporal.Server) *kratos.App {
	return factory(c, logger, components.Health(c, ":8084", data.ConfiguredTodoReadiness(d), ts.Ready), ts)
}
