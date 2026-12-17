package main

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data"
	"github.com/go-kratos/kratos-layout/internal/server"
	"github.com/go-kratos/kratos-layout/internal/transport/kafka"
	"github.com/go-kratos/kratos-layout/internal/transport/temporal"
	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport/grpc"
)

const (
	defaultMode   = "api"
	defaultConfig = "../../configs"
)

func init() {
	modes["api"] = wireAPI
	modes["worker"] = wireWorker
}

func newAPIApp(c *conf.Server, logger *slog.Logger, d *data.Data, gs *grpc.Server, hs *server.HTTPServer) *kratos.App {
	health := server.NewHealthServer(c.GetHealthAddr(), data.TodoReadiness(d))
	return newApp(c, logger, health, gs, hs)
}

func newWorkerApp(c *conf.Server, logger *slog.Logger, d *data.Data, ks *kafka.Server, ts *temporal.Server, relay *data.TodoOutboxRelay) *kratos.App {
	health := server.NewHealthServer(c.GetHealthAddr(), data.TodoReadiness(d), ks.Ready, ts.Ready, relay.Ready)
	return newApp(c, logger, health, ks, ts, relay)
}
