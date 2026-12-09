package server

import (
	"time"

	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/service"
	"github.com/go-kratos/kratos-layout/internal/transport/temporal"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// NewTemporalServer creates the workflow worker and registers workflows and
// activities.
func NewTemporalServer(c *conf.Server, tc client.Client, todoActivities *service.TodoActivities) *temporal.Server {
	srv := temporal.NewServer(tc, c.GetTemporal().GetTaskQueue(), worker.Options{WorkerStopTimeout: 5 * time.Second})
	srv.RegisterWorkflowWithOptions(service.TodoReminderWorkflow, workflow.RegisterOptions{
		Name: biz.TodoReminderWorkflowName,
	})
	srv.RegisterActivity(todoActivities)
	return srv
}
