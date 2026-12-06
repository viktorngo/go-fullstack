package biz

import (
	"context"
	"log/slog"
	"strings"
	"time"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"go.einride.tech/aip/filtering"
	"go.einride.tech/aip/ordering"
)

var (
	// ErrTodoNotFound is returned when a todo does not exist.
	ErrTodoNotFound = errors.NotFound(v1.ErrorReason_TODO_NOT_FOUND.String(), "todo not found")
	// ErrTodoInvalidArgument is returned when a todo request is invalid.
	ErrTodoInvalidArgument = errors.BadRequest(v1.ErrorReason_TODO_INVALID_ARGUMENT.String(), "invalid todo argument")
)

// TodoStatus is the lifecycle state of a todo. Values match the api enum so
// the two can be mapped without a lookup table.
type TodoStatus int32

const (
	// TodoStatusUnspecified is the zero value; it is never persisted.
	TodoStatusUnspecified TodoStatus = 0
	// TodoStatusActive marks a live todo.
	TodoStatusActive TodoStatus = 1
	// TodoStatusDeleted marks a soft-deleted todo. The record is retained but
	// hidden from reads.
	TodoStatusDeleted TodoStatus = 2
)

// Todo is a Todo model.
type Todo struct {
	ID        uuid.UUID
	Title     string
	Content   string
	Completed bool
	Status    TodoStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

// TodoUpdateFields selects which mutable values to persist from a Todo.
type TodoUpdateFields struct {
	Title     bool
	Content   bool
	Completed bool
}

// TodoRepo is a todo repo.
type TodoRepo interface {
	FindByID(context.Context, uuid.UUID) (*Todo, error)
	ListTodos(context.Context, ...ListOption) ([]*Todo, error)
	CreateTodo(context.Context, *Todo) (*Todo, error)
	UpdateTodo(context.Context, *Todo, TodoUpdateFields) (*Todo, error)
	DeleteTodo(context.Context, uuid.UUID) error
}

// ListOption configures todo list queries.
type ListOption func(*ListOptions)

// ListOptions are todo list query options.
type ListOptions struct {
	Filter  filtering.Filter
	OrderBy ordering.OrderBy
	Offset  int
	Limit   int
}

// ListFilter sets a standard AIP filter.
func ListFilter(filter filtering.Filter) ListOption {
	return func(o *ListOptions) {
		o.Filter = filter
	}
}

// ListOrderBy sets a standard AIP order_by value.
func ListOrderBy(orderBy ordering.OrderBy) ListOption {
	return func(o *ListOptions) {
		o.OrderBy = orderBy
	}
}

// ListOffset sets an offset.
func ListOffset(offset int) ListOption {
	return func(o *ListOptions) {
		o.Offset = offset
	}
}

// ListLimit sets a limit.
func ListLimit(limit int) ListOption {
	return func(o *ListOptions) {
		o.Limit = limit
	}
}

// TodoUsecase is a Todo usecase.
type TodoUsecase struct {
	repo   TodoRepo
	events TodoEventPublisher
	log    *slog.Logger
}

// NewTodoUsecase new a Todo usecase.
func NewTodoUsecase(repo TodoRepo, events TodoEventPublisher, logger *slog.Logger) *TodoUsecase {
	return &TodoUsecase{repo: repo, events: events, log: logger}
}

// GetTodo returns a todo by ID.
func (uc *TodoUsecase) GetTodo(ctx context.Context, id uuid.UUID) (*Todo, error) {
	if id == uuid.Nil {
		return nil, ErrTodoInvalidArgument
	}
	return uc.repo.FindByID(ctx, id)
}

// ListTodos lists todos.
func (uc *TodoUsecase) ListTodos(ctx context.Context, opts ...ListOption) ([]*Todo, error) {
	return uc.repo.ListTodos(ctx, opts...)
}

// CreateTodo creates a todo.
func (uc *TodoUsecase) CreateTodo(ctx context.Context, todo *Todo) (*Todo, error) {
	if err := validateTodo(todo); err != nil {
		return nil, err
	}
	created, err := uc.repo.CreateTodo(ctx, todo)
	if err != nil {
		return nil, err
	}
	uc.publish(ctx, TodoActionCreated, created)
	return created, nil
}

// UpdateTodo updates a todo.
func (uc *TodoUsecase) UpdateTodo(ctx context.Context, todo *Todo, fields TodoUpdateFields) (*Todo, error) {
	if todo == nil || todo.ID == uuid.Nil {
		return nil, ErrTodoInvalidArgument
	}
	if err := validateTodo(todo); err != nil {
		return nil, err
	}
	updated, err := uc.repo.UpdateTodo(ctx, todo, fields)
	if err != nil {
		return nil, err
	}
	uc.publish(ctx, TodoActionUpdated, updated)
	return updated, nil
}

// DeleteTodo soft-deletes a todo.
func (uc *TodoUsecase) DeleteTodo(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return ErrTodoInvalidArgument
	}
	if err := uc.repo.DeleteTodo(ctx, id); err != nil {
		return err
	}
	uc.publish(ctx, TodoActionDeleted, &Todo{ID: id, Status: TodoStatusDeleted})
	return nil
}

// publish emits a change event after the write has been committed.
//
// This is a dual write: if the process dies or the broker is unreachable
// between the commit and the publish, the event is lost while the change is
// kept. A failed publish is logged rather than returned, because the change is
// already durable and failing the request would make clients retry a write
// that succeeded. Where losing an event is not acceptable, replace this with a
// transactional outbox: write the event in the same transaction as the change
// and let a relay publish it.
func (uc *TodoUsecase) publish(ctx context.Context, action TodoAction, todo *Todo) {
	event := &TodoEvent{Action: action, Todo: todo, OccurredAt: time.Now()}
	if err := uc.events.PublishTodoEvent(ctx, event); err != nil {
		uc.log.ErrorContext(ctx, "publish todo event failed",
			"action", action, "todo_id", todo.ID, "err", err)
	}
}

func validateTodo(todo *Todo) error {
	if todo == nil || strings.TrimSpace(todo.Title) == "" {
		return ErrTodoInvalidArgument
	}
	return nil
}
