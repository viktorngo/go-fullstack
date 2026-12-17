package data

import (
	"context"
	"fmt"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/data/ent"
	"github.com/go-kratos/kratos-layout/internal/data/ent/todo"

	"github.com/go-kratos/aip-go/ents"
	"github.com/google/uuid"
)

// toBiz converts a persisted todo into its domain representation. The status
// column is bound to biz.TodoStatus, so it carries over as-is.
func toBiz(po *ent.Todo) *biz.Todo {
	if po == nil {
		return nil
	}
	return &biz.Todo{
		ID:        po.ID,
		Title:     po.Title,
		Content:   po.Content,
		Completed: po.Completed,
		Status:    po.Status,
		CreatedAt: po.CreatedAt,
		UpdatedAt: po.UpdatedAt,
	}
}

type todoRepo struct {
	data   *Data
	outbox bool
}

// NewTodoRepo creates a new TodoRepo instance.
func NewTodoRepo(data *Data) biz.TodoRepo {
	return &todoRepo{data: data, outbox: true}
}

// NewConfiguredTodoRepo enables the outbox when a Kafka topic is configured.
func NewConfiguredTodoRepo(data *Data) biz.TodoRepo {
	return &todoRepo{data: data, outbox: todoOutboxConfigured(data)}
}

func todoOutboxConfigured(d *Data) bool {
	return d.todoEventsTopic != ""
}

// TodoReadiness checks the schema for runtimes that require the outbox.
func TodoReadiness(d *Data) func(context.Context) error {
	return todoReadiness(d, true)
}

// ConfiguredTodoReadiness checks the schema selected by NewConfiguredTodoRepo.
func ConfiguredTodoReadiness(d *Data) func(context.Context) error {
	return todoReadiness(d, todoOutboxConfigured(d))
}

func todoReadiness(d *Data, outbox bool) func(context.Context) error {
	return func(ctx context.Context) error {
		empty := func(s *entsql.Selector) { s.Where(entsql.ExprP("1 = 0")) }
		if _, err := d.db.Todo.Query().Where(empty).All(ctx); err != nil {
			return fmt.Errorf("todo schema: %w", err)
		}
		if !outbox {
			return nil
		}
		_, err := d.db.TodoOutbox.Query().Where(empty).All(ctx)
		return err
	}
}

func (r *todoRepo) FindByID(ctx context.Context, id uuid.UUID) (*biz.Todo, error) {
	po, err := r.data.db.Todo.Query().
		Where(todo.IDEQ(id), todo.StatusEQ(biz.TodoStatusActive)).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, biz.ErrTodoNotFound
		}
		return nil, err
	}
	return toBiz(po), nil
}

func (r *todoRepo) ListTodos(ctx context.Context, opts ...biz.ListOption) ([]*biz.Todo, error) {
	options := biz.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 || options.Limit <= 0 {
		return nil, biz.ErrTodoInvalidArgument
	}
	// Offset pagination needs a total order, so id is always appended as the
	// last sort key: without it rows that tie on the requested field may be
	// returned in a different order per query, duplicating or skipping records
	// across pages. UUIDv7 ids are time-ordered, so id alone is a sensible
	// default when the caller asks for nothing.
	applyFilter := ents.ApplyFilter(options.Filter)
	var filterErr error
	pos, err := r.data.db.Todo.Query().
		Where(todo.StatusEQ(biz.TodoStatusActive)).
		Where(func(selector *entsql.Selector) {
			applyFilter(selector)
			filterErr = selector.Err()
		}).
		Order(ents.ApplyOrderBy(options.OrderBy), todo.ByID()).
		Offset(options.Offset).
		Limit(options.Limit).
		All(ctx)
	if filterErr != nil {
		return nil, biz.ErrTodoInvalidArgument.WithCause(filterErr)
	}
	if err != nil {
		return nil, err
	}
	todos := make([]*biz.Todo, 0, len(pos))
	for _, po := range pos {
		todos = append(todos, toBiz(po))
	}
	return todos, nil
}

func (r *todoRepo) CreateTodo(ctx context.Context, t *biz.Todo) (*biz.Todo, error) {
	return r.writeTodo(ctx, biz.TodoActionCreated, func(tx *ent.Tx) (*biz.Todo, error) {
		po, err := tx.Todo.Create().
			SetTitle(t.Title).
			SetContent(t.Content).
			SetCompleted(t.Completed).
			SetStatus(biz.TodoStatusActive).
			Save(ctx)
		return toBiz(po), err
	})
}

func (r *todoRepo) UpdateTodo(ctx context.Context, t *biz.Todo, fields biz.TodoUpdateFields) (*biz.Todo, error) {
	return r.writeTodo(ctx, biz.TodoActionUpdated, func(tx *ent.Tx) (*biz.Todo, error) {
		// Only DeleteTodo changes status.
		update := tx.Todo.UpdateOneID(t.ID).Where(todo.StatusEQ(biz.TodoStatusActive))
		if fields.Title {
			update.SetTitle(t.Title)
		}
		if fields.Content {
			update.SetContent(t.Content)
		}
		if fields.Completed {
			update.SetCompleted(t.Completed)
		}
		po, err := update.Save(ctx)
		if ent.IsNotFound(err) {
			return nil, biz.ErrTodoNotFound
		}
		return toBiz(po), err
	})
}

// DeleteTodo soft-deletes a todo by flipping its status to deleted. The row is
// kept so it stays auditable, and every read path filters it out.
func (r *todoRepo) DeleteTodo(ctx context.Context, id uuid.UUID) error {
	_, err := r.writeTodo(ctx, biz.TodoActionDeleted, func(tx *ent.Tx) (*biz.Todo, error) {
		affected, err := tx.Todo.Update().
			Where(todo.IDEQ(id), todo.StatusEQ(biz.TodoStatusActive)).
			SetStatus(biz.TodoStatusDeleted).
			Save(ctx)
		if err != nil {
			return nil, err
		}
		if affected == 0 {
			return nil, biz.ErrTodoNotFound
		}
		return &biz.Todo{ID: id, Status: biz.TodoStatusDeleted}, nil
	})
	return err
}

func (r *todoRepo) writeTodo(ctx context.Context, action biz.TodoAction, write func(*ent.Tx) (*biz.Todo, error)) (*biz.Todo, error) {
	tx, err := r.data.db.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	updated, err := write(tx)
	if err != nil {
		return nil, err
	}
	if r.outbox {
		publisher := todoOutboxWriter{table: tx.TodoOutbox}
		if err := publisher.PublishTodoEvent(ctx, &biz.TodoEvent{Action: action, Todo: updated, OccurredAt: time.Now()}); err != nil {
			return nil, fmt.Errorf("enqueue todo event: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit todo transaction: %w", err)
	}
	return updated, nil
}
