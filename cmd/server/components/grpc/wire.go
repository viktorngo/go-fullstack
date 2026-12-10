//go:build wireinject

package grpcmode

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data"
	"github.com/go-kratos/kratos-layout/internal/server"
	"github.com/go-kratos/kratos-layout/internal/service"
	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

func Build(*conf.Server, *conf.Data, *slog.Logger, components.AppFactory) (*kratos.App, func(), error) {
	panic(wire.Build(
		data.NewData,
		data.NewConfiguredTodoRepo,
		biz.NewTodoUsecase,
		service.NewTodoService,
		server.NewGRPCServer,
		newGRPCApp,
	))
}
