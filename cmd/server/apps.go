package main

import (
	"log/slog"

	"github.com/go-kratos/kratos/v3"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/data"
	"github.com/viktorngo/go-fullstack/internal/server"
	"github.com/viktorngo/go-fullstack/internal/transport/kafka"
	"github.com/viktorngo/go-fullstack/internal/transport/temporal"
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
	health := server.NewHealthServer(c.GetHealthAddr(), data.Readiness(d))
	return newApp(c, logger, health, gs, hs)
}

func newWorkerApp(c *conf.Server, logger *slog.Logger, d *data.Data, ks *kafka.Server, ts *temporal.Server) *kratos.App {
	health := server.NewHealthServer(c.GetHealthAddr(), data.Readiness(d), ks.Ready, ts.Ready)
	return newApp(c, logger, health, ks, ts)
}
