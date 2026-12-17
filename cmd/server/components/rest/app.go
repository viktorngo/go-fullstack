package rest

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data"
	"github.com/go-kratos/kratos-layout/internal/server"
	"github.com/go-kratos/kratos/v3"
)

func newRESTApp(c *conf.Server, logger *slog.Logger, factory components.AppFactory, d *data.Data, hs *server.HTTPServer) *kratos.App {
	return factory(c, logger, components.Health(c, ":8081", data.ConfiguredTodoReadiness(d)), hs)
}
