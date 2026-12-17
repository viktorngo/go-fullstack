package grpcmode

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/cmd/server/components"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

func newGRPCApp(c *conf.Server, logger *slog.Logger, factory components.AppFactory, d *data.Data, gs *grpc.Server) *kratos.App {
	return factory(c, logger, components.Health(c, ":8082", data.ConfiguredTodoReadiness(d)), gs)
}
