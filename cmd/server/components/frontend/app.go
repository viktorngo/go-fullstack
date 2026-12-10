package frontend

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport/http"
)

func newFrontendApp(c *conf.Server, logger *slog.Logger, factory components.AppFactory, hs *http.Server) *kratos.App {
	return factory(c, logger, components.Health(c, ":8086"), hs)
}
