package data

import (
	"log/slog"

	"github.com/go-kratos/kratos-layout/internal/conf"

	"go.temporal.io/sdk/client"
	temporalotel "go.temporal.io/sdk/contrib/opentelemetry"
	"go.temporal.io/sdk/interceptor"
	tlog "go.temporal.io/sdk/log"
)

// NewTemporalClient creates the Temporal client shared by workflow starters
// and the worker. The client is lazy: it connects on first use, so a process
// that never touches Temporal does not need the server to be up.
//
// The OpenTelemetry interceptor carries the caller's trace context in the
// workflow headers when starting a workflow, and, because it also implements
// the worker interceptor, continues it in workflow and activity spans on any
// worker built from this client.
func NewTemporalClient(c *conf.Data, logger *slog.Logger) (client.Client, func(), error) {
	tracing, err := temporalotel.NewTracingInterceptor(temporalotel.TracerOptions{})
	if err != nil {
		return nil, nil, err
	}
	tc := c.GetTemporal()
	cl, err := client.NewLazyClient(client.Options{
		HostPort:     tc.GetHostPort(),
		Namespace:    tc.GetNamespace(),
		Logger:       tlog.NewStructuredLogger(logger),
		Interceptors: []interceptor.ClientInterceptor{tracing},
	})
	if err != nil {
		return nil, nil, err
	}
	return cl, cl.Close, nil
}
