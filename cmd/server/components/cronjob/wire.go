//go:build wireinject

package cronjob

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

func Build(*conf.Server, *conf.Data, *slog.Logger, components.AppFactory) (*kratos.App, func(), error) {
	panic(wire.Build(biz.NewMaintenanceUsecase, newCronjobApp))
}
