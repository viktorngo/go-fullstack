package data

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/conf"

	"github.com/google/uuid"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

const defaultReminderDelay = 24 * time.Hour

// NewOptionalTodoReminderScheduler enables workflow starters when Temporal
// has been configured alongside the consumer.
func NewOptionalTodoReminderScheduler(c *conf.Data, logger *slog.Logger) (biz.TodoReminderScheduler, func(), error) {
	if c.GetTemporal().GetTaskQueue() == "" {
		return nil, func() {}, nil
	}
	tc, cleanup, err := NewTemporalClient(c, logger)
	if err != nil {
		return nil, nil, err
	}
	return NewTodoReminderScheduler(c, tc), cleanup, nil
}

type todoReminderScheduler struct {
	client    client.Client
	taskQueue string
	delay     time.Duration
}

// NewTodoReminderScheduler creates the Temporal-backed
// biz.TodoReminderScheduler.
func NewTodoReminderScheduler(c *conf.Data, tc client.Client) biz.TodoReminderScheduler {
	delay := defaultReminderDelay
	if d := c.GetTemporal().GetReminderDelay(); d != nil {
		delay = d.AsDuration()
	}
	return &todoReminderScheduler{
		client:    tc,
		taskQueue: c.GetTemporal().GetTaskQueue(),
		delay:     delay,
	}
}

// ScheduleTodoReminder starts one reminder workflow per todo. The workflow id
// is derived from the todo id, so a re-delivered event finds the running (or
// finished) workflow instead of starting a second one.
func (s *todoReminderScheduler) ScheduleTodoReminder(ctx context.Context, id uuid.UUID) error {
	_, err := s.client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:                       "todo-reminder-" + id.String(),
		TaskQueue:                s.taskQueue,
		WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING,
		WorkflowIDReusePolicy:    enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,
	}, biz.TodoReminderWorkflowName, id.String(), s.delay)
	var started *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(err, &started) {
		return nil
	}
	return err
}
