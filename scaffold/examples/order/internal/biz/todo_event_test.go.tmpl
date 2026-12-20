package biz

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"
)

type fakeScheduler struct{ scheduled []uuid.UUID }

func (s *fakeScheduler) ScheduleTodoReminder(_ context.Context, id uuid.UUID) error {
	s.scheduled = append(s.scheduled, id)
	return nil
}

// fakeRepo implements only FindByID; the other methods are not reached.
type fakeRepo struct {
	TodoRepo
	todos map[uuid.UUID]*Todo
}

func (r *fakeRepo) FindByID(_ context.Context, id uuid.UUID) (*Todo, error) {
	t, ok := r.todos[id]
	if !ok {
		return nil, ErrTodoNotFound
	}
	return t, nil
}

func newTestEventUsecase(todos ...*Todo) (*TodoEventUsecase, *fakeScheduler) {
	repo := &fakeRepo{todos: make(map[uuid.UUID]*Todo)}
	for _, t := range todos {
		repo.todos[t.ID] = t
	}
	s := &fakeScheduler{}
	return NewTodoEventUsecase(repo, s, slog.New(slog.DiscardHandler)), s
}

func TestHandleTodoEventSchedulesOnlyOpenCreatedTodos(t *testing.T) {
	uc, s := newTestEventUsecase()
	open, done := uuid.New(), uuid.New()
	events := []*TodoEvent{
		{Action: TodoActionCreated, Todo: &Todo{ID: open}},
		{Action: TodoActionCreated, Todo: &Todo{ID: done, Completed: true}},
		{Action: TodoActionUpdated, Todo: &Todo{ID: open}},
		{Action: TodoActionDeleted, Todo: &Todo{ID: open}},
		{Action: "renamed", Todo: &Todo{ID: open}},
	}
	for _, e := range events {
		if err := uc.HandleTodoEvent(context.Background(), e); err != nil {
			t.Fatalf("HandleTodoEvent(%s): %v", e.Action, err)
		}
	}
	if len(s.scheduled) != 1 || s.scheduled[0] != open {
		t.Fatalf("scheduled = %v, want [%s]", s.scheduled, open)
	}
}

func TestHandleTodoEventRejectsMissingID(t *testing.T) {
	uc, _ := newTestEventUsecase()
	for _, e := range []*TodoEvent{nil, {Action: TodoActionCreated}, {Action: TodoActionCreated, Todo: &Todo{}}} {
		if err := uc.HandleTodoEvent(context.Background(), e); !errors.Is(err, ErrTodoInvalidArgument) {
			t.Fatalf("HandleTodoEvent(%+v) = %v, want ErrTodoInvalidArgument", e, err)
		}
	}
}

func TestSendTodoReminderSkipsMissingAndCompleted(t *testing.T) {
	done := &Todo{ID: uuid.New(), Completed: true}
	open := &Todo{ID: uuid.New(), Title: "write tests"}
	uc, _ := newTestEventUsecase(done, open)
	for _, id := range []uuid.UUID{uuid.New(), done.ID, open.ID} {
		if err := uc.SendTodoReminder(context.Background(), id); err != nil {
			t.Fatalf("SendTodoReminder(%s): %v", id, err)
		}
	}
	if err := uc.SendTodoReminder(context.Background(), uuid.Nil); !errors.Is(err, ErrTodoInvalidArgument) {
		t.Fatalf("SendTodoReminder(nil) = %v, want ErrTodoInvalidArgument", err)
	}
}
