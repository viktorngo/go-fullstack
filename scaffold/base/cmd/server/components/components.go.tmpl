package components

import (
	"context"
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/server"
)

// AppFactory applies the entrypoint's metadata and lifecycle to a mode.
type AppFactory func(*conf.Server, *slog.Logger, *server.HealthServer, ...transport.Server) *kratos.App

func Health(c *conf.Server, fallback string, checks ...func(context.Context) error) *server.HealthServer {
	addr := c.GetHealthAddr()
	if addr == "" {
		addr = fallback
	}
	return server.NewHealthServer(addr, checks...)
}
