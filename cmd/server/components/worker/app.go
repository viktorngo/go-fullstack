package worker

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data"
	"github.com/go-kratos/kratos-layout/internal/transport/temporal"
	"github.com/go-kratos/kratos/v3"
)

func newWorkerApp(c *conf.Server, logger *slog.Logger, factory components.AppFactory, d *data.Data, ts *temporal.Server) *kratos.App {
	return factory(c, logger, components.Health(c, ":8084", data.ConfiguredTodoReadiness(d), ts.Ready), ts)
}
