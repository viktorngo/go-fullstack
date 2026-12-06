package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/observability"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// TodoReminderWorkflow waits for delay, then reminds about the todo if it is
// still open. Workflow code must stay deterministic: no I/O, clocks or
// randomness here — all of that lives in activities.
//
// It is registered as biz.TodoReminderWorkflowName.
func TodoReminderWorkflow(ctx workflow.Context, todoID string, delay time.Duration) error {
	if err := workflow.Sleep(ctx, delay); err != nil {
		return err
	}
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumInterval:    time.Minute,
			MaximumAttempts:    10,
		},
	})
	var a *TodoActivities
	return workflow.ExecuteActivity(ctx, a.SendTodoReminder, todoID).Get(ctx, nil)
}

// TodoActivities adapts Temporal activity calls to the TodoEventUsecase.
// Activities are registered by method name.
type TodoActivities struct {
	uc *biz.TodoEventUsecase
}

// NewTodoActivities creates TodoActivities.
func NewTodoActivities(uc *biz.TodoEventUsecase) *TodoActivities {
	return &TodoActivities{uc: uc}
}

// SendTodoReminder runs the reminder step. An invalid id is not retried.

func (a *TodoActivities) SendTodoReminder(ctx context.Context, todoID string) error {
	finish := observability.StartOperation(ctx, slog.Default(), "temporal")
	success := false
	defer func() { finish(success) }()
	id, err := parseTodoID(todoID)
	if err != nil {
		return temporal.NewNonRetryableApplicationError("invalid todo id", "InvalidArgument", err)
	}
	err = a.uc.SendTodoReminder(ctx, id)
	success = err == nil
	return err
}
