package spa

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport/http"
)

func Mode(dist string, factory components.AppFactory) func(*conf.Server, *conf.Data, *slog.Logger) (*kratos.App, func(), error) {
	return func(c *conf.Server, d *conf.Data, logger *slog.Logger) (*kratos.App, func(), error) {
		return build(c, d, logger, factory, dist)
	}
}

func newFrontendApp(c *conf.Server, logger *slog.Logger, factory components.AppFactory, hs *http.Server) *kratos.App {
	return factory(c, logger, components.Health(c, ":8086"), hs)
}
