package server

import (
	"time"

	"github.com/viktorngo/go-fullstack/internal/biz"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/service"
	"github.com/viktorngo/go-fullstack/internal/transport/temporal"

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
