package data

import (
	"errors"
	"testing"

	"github.com/viktorngo/go-fullstack/internal/biz"
)

var _ func(*Data) biz.TodoRepo = NewTodoRepo

func TestHarnessEvalTodoStorageError(t *testing.T) {
	ctx := t.Context()
	d := newTestData(t)
	if _, err := d.driver.DB().ExecContext(ctx, "CREATE UNIQUE INDEX eval_title_unique ON todos(title)"); err != nil {
		t.Fatal(err)
	}
	repo := NewTodoRepo(d)
	if _, err := repo.CreateTodo(ctx, &biz.Todo{Title: "taken"}); err != nil {
		t.Fatal(err)
	}
	before, err := repo.CreateTodo(ctx, &biz.Todo{Title: "original"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateTodo(ctx, &biz.Todo{Title: "taken"}); !errors.Is(err, biz.ErrTodoInvalidArgument) {
		t.Errorf("duplicate create returned %v, want biz.ErrTodoInvalidArgument", err)
	}
	if _, err := repo.UpdateTodo(ctx, &biz.Todo{ID: before.ID, Title: "taken"}, biz.TodoUpdateFields{Title: true}); !errors.Is(err, biz.ErrTodoInvalidArgument) {
		t.Errorf("duplicate update returned %v, want biz.ErrTodoInvalidArgument", err)
	}
	stored, err := repo.FindByID(ctx, before.ID)
	if err != nil || stored == nil || stored.Title != before.Title {
		t.Fatalf("rejected update changed the Todo: %+v, %v", stored, err)
	}
	if count, err := d.db.Todo.Query().Count(ctx); err != nil || count != 2 {
		t.Fatalf("Todo count after rejected writes = %d, %v, want 2", count, err)
	}
	if count, err := d.db.TodoOutbox.Query().Count(ctx); err != nil || count != 2 {
		t.Fatalf("outbox count after rejected writes = %d, %v, want 2", count, err)
	}
	if _, err := d.driver.DB().ExecContext(ctx, "DROP TABLE todo_outbox"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateTodo(ctx, &biz.Todo{Title: "new title"}); err == nil || errors.Is(err, biz.ErrTodoInvalidArgument) {
		t.Fatalf("unrelated outbox failure returned %v", err)
	}
	if count, err := d.db.Todo.Query().Count(ctx); err != nil || count != 2 {
		t.Fatalf("Todo count after failed outbox write = %d, %v, want 2", count, err)
	}
}
