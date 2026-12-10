package cronjob

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"

	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos/v3"
)

func newCronjobApp(logger *slog.Logger, job *biz.MaintenanceUsecase) (*kratos.App, func(), error) {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	var app *kratos.App
	app = kratos.New(
		kratos.Context(ctx),
		kratos.Logger(logger),
		kratos.BeforeStart(job.Run),
		kratos.AfterStart(func(context.Context) error { return app.Stop() }),
	)
	return app, cancel, nil
}
