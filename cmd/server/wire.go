//go:build wireinject
// +build wireinject

// The build tag makes sure the stub is not built in the final build.

package main

import (
	"log/slog"

	"github.com/viktorngo/go-fullstack/internal/biz"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/data"
	"github.com/viktorngo/go-fullstack/internal/server"
	"github.com/viktorngo/go-fullstack/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

// wireAPI builds the HTTP/gRPC application.
func wireAPI(*conf.Server, *conf.Data, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newAPIApp))
}

// wireWorker builds the Kafka consumer and Temporal worker application.
func wireWorker(*conf.Server, *conf.Data, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, service.ProviderSet, newWorkerApp))
}
