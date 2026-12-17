package data

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/data/ent"
	"github.com/go-kratos/kratos-layout/internal/data/ent/todooutbox"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

func TestTodoWritesOutbox(t *testing.T) {
	ctx := t.Context()
	d := newTestData(t)
	repo := NewTodoRepo(d)
	created, err := repo.CreateTodo(ctx, &biz.Todo{Title: "original"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateTodo(ctx, &biz.Todo{ID: created.ID, Title: "changed"}, biz.TodoUpdateFields{Title: true}); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteTodo(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := d.db.TodoOutbox.Query().Order(todooutbox.ByID()).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("stored %d events, want 3", len(rows))
	}
	wantActions := []string{"created", "updated", "deleted"}
	wantTitles := []string{"original", "changed", ""}
	for i, row := range rows {
		var event v1.TodoEvent
		if err := proto.Unmarshal(row.Payload, &event); err != nil {
			t.Fatal(err)
		}
		if row.EventID == uuid.Nil || row.TodoID != created.ID ||
			row.EventType != "todo."+wantActions[i] ||
			event.GetAction() != wantActions[i] || event.GetTodo().GetId() != created.ID.String() ||
			event.GetTodo().GetTitle() != wantTitles[i] || event.GetEventTime() == nil {
			t.Fatalf("unexpected event %d: %+v (%v)", i, row, &event)
		}
	}
}

func TestOutboxRetryKeepsEventIDAndOrderPerTodo(t *testing.T) {
	ctx := t.Context()
	d := newTestData(t)
	repo := NewTodoRepo(d)
	a, err := repo.CreateTodo(ctx, &biz.Todo{Title: "A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateTodo(ctx, &biz.Todo{ID: a.ID, Title: "A2"}, biz.TodoUpdateFields{Title: true}); err != nil {
		t.Fatal(err)
	}
	b, err := repo.CreateTodo(ctx, &biz.Todo{Title: "B"})
	if err != nil {
		t.Fatal(err)
	}
	var sent []*ent.TodoOutbox
	relay := &TodoOutboxRelay{
		data: d, logger: slog.New(slog.DiscardHandler),
		publish: func(_ context.Context, event *ent.TodoOutbox) error {
			sent = append(sent, event)
			if len(sent) == 1 {
				return errors.New("broker unavailable")
			}
			return nil
		},
	}
	for _, want := range []bool{true, true, false} {
		got, err := relay.deliverOne(ctx)
		if err != nil || got != want {
			t.Fatalf("deliverOne() = %t, %v, want %t, nil", got, err, want)
		}
	}
	if len(sent) != 2 || sent[0].TodoID != a.ID || sent[1].TodoID != b.ID {
		t.Fatalf("expected to try A and then B while A waits, got %+v", sent)
	}
	if n, err := d.db.TodoOutbox.Query().Count(ctx); err != nil || n != 2 {
		t.Fatalf("retained %d outbox rows, error = %v, want both A events", n, err)
	}
	if err := d.db.TodoOutbox.UpdateOneID(sent[0].ID).SetAvailableAt(time.Now().Add(-time.Second)).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, true, false} {
		got, err := relay.deliverOne(ctx)
		if err != nil || got != want {
			t.Fatalf("deliverOne() = %t, %v, want %t, nil", got, err, want)
		}
	}
	if len(sent) != 4 || sent[0].EventID != sent[2].EventID ||
		!slices.Equal(sent[0].Payload, sent[2].Payload) ||
		sent[3].TodoID != a.ID || sent[3].EventType != "todo.updated" {
		t.Fatalf("expected retry of the same event before A's update, got %+v", sent)
	}
	if n, err := d.db.TodoOutbox.Query().Count(ctx); err != nil || n != 0 {
		t.Fatalf("retained %d outbox rows, error = %v, want none after acknowledgements", n, err)
	}
}

func TestOldestOutboxAgeUsesEnqueueTimeAfterRetry(t *testing.T) {
	ctx := t.Context()
	d := newTestData(t)
	id := uuid.MustParse("01890a5d-ac96-774b-bc9d-22451bcdf5a4")
	sec, nsec := id.Time().UnixTime()
	now := time.Unix(sec, nsec).Add(10 * time.Minute)
	if age, err := oldestOutboxAge(ctx, d.db, now); err != nil || age != 0 {
		t.Fatalf("empty outbox age = %v, error = %v", age, err)
	}
	if err := d.db.TodoOutbox.Create().
		SetEventID(id).
		SetTodoID(uuid.New()).
		SetEventType("todo.created").
		SetPayload([]byte("event")).
		SetTraceHeaders(map[string]string{}).
		SetAvailableAt(time.Now().Add(time.Hour)).
		Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTodoRepo(d).CreateTodo(ctx, &biz.Todo{Title: "new event ready immediately"}); err != nil {
		t.Fatal(err)
	}
	if age, err := oldestOutboxAge(ctx, d.db, now); err != nil || age != 10*time.Minute {
		t.Fatalf("outbox age = %v, error = %v, want 10 minutes", age, err)
	}
}

func TestOutboxShutdownDuringDelivery(t *testing.T) {
	t.Run("waits for acknowledgement", func(t *testing.T) { testOutboxStop(t, true) })
	t.Run("deadline retains the event", func(t *testing.T) { testOutboxStop(t, false) })
}

func testOutboxStop(t *testing.T, acknowledge bool) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	d := newTestData(t)
	if _, err := NewTodoRepo(d).CreateTodo(ctx, &biz.Todo{Title: "keep for retry"}); err != nil {
		t.Fatal(err)
	}
	inFlight := make(chan struct{})
	ack := make(chan struct{})
	relay := &TodoOutboxRelay{
		data: d, logger: slog.New(slog.DiscardHandler),
		publish: func(ctx context.Context, _ *ent.TodoOutbox) error {
			close(inFlight)
			select {
			case <-ack:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}
	exited := make(chan error, 1)
	go func() { exited <- relay.Start(ctx) }()
	select {
	case <-inFlight:
	case <-ctx.Done():
		t.Fatal("relay did not attempt delivery")
	}
	wantRows := 0
	if acknowledge {
		stoppedPolling := make(chan struct{})
		relay.mu.Lock()
		cancelPoll := relay.cancelPoll
		relay.cancelPoll = func() {
			cancelPoll()
			close(stoppedPolling)
		}
		relay.mu.Unlock()
		stopped := make(chan error, 1)
		go func() { stopped <- relay.Stop(ctx) }()
		select {
		case <-stoppedPolling:
			close(ack)
		case <-ctx.Done():
			t.Fatal("relay did not stop polling")
		}
		if err := <-stopped; err != nil {
			t.Fatal(err)
		}
	} else {
		stopCtx, cancelStop := context.WithTimeout(ctx, 20*time.Millisecond)
		defer cancelStop()
		if err := relay.Stop(stopCtx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Stop() = %v, want deadline exceeded", err)
		}
		wantRows = 1
	}
	if err := <-exited; err != nil {
		t.Fatal(err)
	}
	if count, err := d.db.TodoOutbox.Query().Count(ctx); err != nil || count != wantRows {
		t.Fatalf("outbox row count after stop = %d, %v, want %d", count, err, wantRows)
	}
}

func TestDataReadinessRequiresWriteSchema(t *testing.T) {
	for _, tc := range []struct{ name, breakSchema string }{
		{"missing Todo table", "DROP TABLE todos"},
		{"missing outbox table", "DROP TABLE todo_outbox"},
		{"missing outbox column", "ALTER TABLE todo_outbox DROP COLUMN payload"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			d := newTestData(t)
			ready := TodoReadiness(d)
			if err := ready(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err := d.driver.DB().ExecContext(ctx, tc.breakSchema); err != nil {
				t.Fatal(err)
			}
			if err := ready(ctx); err == nil {
				t.Fatalf("database reported ready with %s", tc.name)
			}
		})
	}
}

func TestTodoRollsBackWhenOutboxInsertFails(t *testing.T) {
	ctx := t.Context()
	d := newTestData(t)
	repo := NewTodoRepo(d)
	created, err := repo.CreateTodo(ctx, &biz.Todo{Title: "original"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.driver.DB().ExecContext(ctx, `
		CREATE TRIGGER reject_outbox BEFORE INSERT ON todo_outbox
		BEGIN SELECT RAISE(ABORT, 'outbox unavailable'); END
	`); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.CreateTodo(ctx, &biz.Todo{Title: "rollback create"}); err == nil {
		t.Error("CreateTodo succeeded with a failed outbox insert")
	}
	if _, err := repo.UpdateTodo(ctx, &biz.Todo{ID: created.ID, Title: "rollback update"}, biz.TodoUpdateFields{Title: true}); err == nil {
		t.Error("UpdateTodo succeeded with a failed outbox insert")
	}
	if err := repo.DeleteTodo(ctx, created.ID); err == nil {
		t.Error("DeleteTodo succeeded with a failed outbox insert")
	}
	todos, err := repo.ListTodos(ctx)
	if err != nil || len(todos) != 1 || todos[0].ID != created.ID || todos[0].Title != "original" {
		t.Fatalf("todos after rollback = %+v, %v", todos, err)
	}
	if n, err := d.db.TodoOutbox.Query().Count(ctx); err != nil || n != 1 {
		t.Fatalf("outbox rows after rollback = %d, %v, want 1", n, err)
	}
}
