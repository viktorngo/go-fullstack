//go:build wireinject

package worker

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
	"github.com/viktorngo/go-fullstack/cmd/server/components"
	"github.com/viktorngo/go-fullstack/internal/biz"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/data"
	"github.com/viktorngo/go-fullstack/internal/server"
	"github.com/viktorngo/go-fullstack/internal/service"
)

func Build(*conf.Server, *conf.Data, *slog.Logger, components.AppFactory) (*kratos.App, func(), error) {
	panic(wire.Build(
		data.NewData,
		data.NewTodoRepo,
		data.NewTemporalClient,
		biz.NewTodoReminderUsecase,
		service.NewTodoActivities,
		server.NewTemporalServer,
		newWorkerApp,
	))
}
