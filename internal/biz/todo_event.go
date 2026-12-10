package biz

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// TodoReminderWorkflowName is the registered name of the reminder workflow.
// The scheduler (data) starts it by this name and the worker (server)
// registers it under the same name, so neither side imports the other.
const TodoReminderWorkflowName = "TodoReminder"

// TodoAction is the kind of change a TodoEvent describes. The values are the
// wire values of the api TodoEvent.action field.
type TodoAction string

const (
	// TodoActionCreated is emitted after a todo is created.
	TodoActionCreated TodoAction = "created"
	// TodoActionUpdated is emitted after a todo is updated.
	TodoActionUpdated TodoAction = "updated"
	// TodoActionDeleted is emitted after a todo is soft-deleted. Only Todo.ID
	// is guaranteed to be set.
	TodoActionDeleted TodoAction = "deleted"
)

// TodoEvent is a change that happened to a todo.
type TodoEvent struct {
	Action     TodoAction
	Todo       *Todo
	OccurredAt time.Time
}

// TodoEventPublisher records a change event for durable delivery.
type TodoEventPublisher interface {
	PublishTodoEvent(context.Context, *TodoEvent) error
}

// TodoReminderScheduler schedules a reminder for an unfinished todo.
// Implementations must be idempotent per todo: events are delivered at least
// once, so the same todo can be scheduled more than once.
type TodoReminderScheduler interface {
	ScheduleTodoReminder(ctx context.Context, id uuid.UUID) error
}

// TodoEventUsecase reacts to todo change events (consumer side) and runs the
// steps of the reminder workflow (worker side).
type TodoEventUsecase struct {
	repo      TodoRepo
	scheduler TodoReminderScheduler
	log       *slog.Logger
}

// NewTodoEventUsecase creates a TodoEventUsecase.
func NewTodoEventUsecase(repo TodoRepo, scheduler TodoReminderScheduler, logger *slog.Logger) *TodoEventUsecase {
	return &TodoEventUsecase{repo: repo, scheduler: scheduler, log: logger}
}

// NewTodoReminderUsecase builds the workflow side without a workflow starter.
func NewTodoReminderUsecase(repo TodoRepo, logger *slog.Logger) *TodoEventUsecase {
	return NewTodoEventUsecase(repo, nil, logger)
}

// HandleTodoEvent applies the side effects of a change event. A newly created,
// unfinished todo gets a reminder scheduled.
func (uc *TodoEventUsecase) HandleTodoEvent(ctx context.Context, event *TodoEvent) error {
	if event == nil || event.Todo == nil || event.Todo.ID == uuid.Nil {
		return ErrTodoInvalidArgument
	}
	switch event.Action {
	case TodoActionCreated:
		if event.Todo.Completed || uc.scheduler == nil {
			return nil
		}
		return uc.scheduler.ScheduleTodoReminder(ctx, event.Todo.ID)
	case TodoActionUpdated, TodoActionDeleted:
		// Nothing to do yet: the reminder re-reads the todo before firing, so
		// a todo completed or deleted in the meantime is skipped there.
		return nil
	default:
		uc.log.WarnContext(ctx, "ignoring todo event with unknown action",
			"action", event.Action, "todo_id", event.Todo.ID)
		return nil
	}
}

// SendTodoReminder reminds about a todo if it still exists and is unfinished.
// It is safe to run more than once.
func (uc *TodoEventUsecase) SendTodoReminder(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrTodoInvalidArgument
	}
	todo, err := uc.repo.FindByID(ctx, id)
	if errors.Is(err, ErrTodoNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if todo.Completed {
		return nil
	}
	// Replace with a real notification channel (email, push, chat).
	uc.log.InfoContext(ctx, "todo reminder", "todo_id", todo.ID, "title", todo.Title)
	return nil
}
