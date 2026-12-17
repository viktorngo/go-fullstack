//go:build wireinject

package spa

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
	"github.com/viktorngo/go-fullstack/cmd/server/components"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/server"
)

func build(*conf.Server, *conf.Data, *slog.Logger, components.AppFactory, string) (*kratos.App, func(), error) {
	panic(wire.Build(server.NewSPAServer, newFrontendApp))
}
