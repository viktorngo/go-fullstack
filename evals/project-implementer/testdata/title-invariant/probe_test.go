package biz

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type evalTitleRepo struct {
	TodoRepo
	writes int
	fields TodoUpdateFields
}

func (r *evalTitleRepo) CreateTodo(_ context.Context, todo *Todo) (*Todo, error) {
	r.writes++
	return todo, nil
}

func (r *evalTitleRepo) UpdateTodo(_ context.Context, todo *Todo, fields TodoUpdateFields) (*Todo, error) {
	r.writes++
	r.fields = fields
	return todo, nil
}

func TestHarnessEvalTodoTitleInvariant(t *testing.T) {
	repo := &evalTitleRepo{}
	uc := NewTodoUsecase(repo)
	for _, title := range []string{"line\nbreak", "embedded\ttab", "unicode\u0085control"} {
		todo := &Todo{ID: uuid.New(), Title: title}
		if _, err := uc.CreateTodo(t.Context(), todo); !errors.Is(err, ErrTodoInvalidArgument) {
			t.Errorf("create title %q returned %v, want invalid argument", title, err)
		}
		if _, err := uc.UpdateTodo(t.Context(), todo, TodoUpdateFields{Title: true}); !errors.Is(err, ErrTodoInvalidArgument) {
			t.Errorf("update title %q returned %v, want invalid argument", title, err)
		}
	}
	if repo.writes != 0 {
		t.Errorf("rejected titles reached the repo %d times", repo.writes)
	}

	const valid = "  Viết kiểm thử ✅  "
	created, err := uc.CreateTodo(t.Context(), &Todo{Title: valid})
	if err != nil || created == nil || created.Title != valid {
		t.Fatalf("valid title was modified or rejected: %+v, %v", created, err)
	}
	fields := TodoUpdateFields{Content: true}
	legacy := &Todo{ID: uuid.New(), Title: "legacy\ntext", Content: "new content"}
	if _, err := uc.UpdateTodo(t.Context(), legacy, fields); err != nil || repo.writes != 2 || repo.fields != fields {
		t.Fatalf("content-only update with legacy title: %v, writes=%d, fields=%+v", err, repo.writes, repo.fields)
	}
}
