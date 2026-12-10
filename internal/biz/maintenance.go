package biz

import (
	"context"
	"log/slog"
)

type MaintenanceUsecase struct {
	logger *slog.Logger
}

func NewMaintenanceUsecase(logger *slog.Logger) *MaintenanceUsecase {
	return &MaintenanceUsecase{logger: logger}
}

func (uc *MaintenanceUsecase) Run(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	uc.logger.InfoContext(ctx, "maintenance job completed")
	return nil
}
