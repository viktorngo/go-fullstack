//go:build wireinject

package spa

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/server"
	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

func build(*conf.Server, *conf.Data, *slog.Logger, components.AppFactory, string) (*kratos.App, func(), error) {
	panic(wire.Build(server.NewSPAServer, newFrontendApp))
}
