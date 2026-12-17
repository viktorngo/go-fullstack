package data

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"entgo.io/ent/dialect/sql/schema"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data/ent"
	"github.com/go-kratos/kratos-layout/internal/data/ent/migrate"
)

func TestMySQLOutboxReplicasSkipLockedTodo(t *testing.T) {
	dsn := os.Getenv("TODO_OUTBOX_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set TODO_OUTBOX_TEST_MYSQL_DSN to an empty disposable MySQL database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	logger := slog.New(slog.DiscardHandler)
	d, cleanup, err := NewData(&conf.Data{
		Database: &conf.Data_Database{Driver: "mysql", Source: dsn},
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	// The release migration runs against an existing Todo table and owns the outbox schema.
	if err := migrate.Create(ctx, d.db.Schema, []*schema.Table{migrate.TodosTable}); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../deploy/migrations/001_create_todo_outbox.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.driver.DB().ExecContext(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	if err := TodoReadiness(d)(ctx); err != nil {
		t.Fatal(err)
	}
	if count, err := d.db.TodoOutbox.Query().Count(ctx); err != nil || count != 0 {
		t.Fatalf("test requires an empty outbox, found %d rows, error %v", count, err)
	}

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

	inFlight := make(chan *ent.TodoOutbox, 1)
	release := make(chan struct{})
	first := &TodoOutboxRelay{
		data: d, logger: logger,
		publish: func(ctx context.Context, row *ent.TodoOutbox) error {
			inFlight <- row
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}
	finished := make(chan error, 1)
	go func() {
		_, err := first.deliverOne(ctx)
		finished <- err
	}()
	defer func() {
		close(release)
		if err := <-finished; err != nil {
			t.Errorf("first relay: %v", err)
		}
	}()
	select {
	case firstRow := <-inFlight:
		if firstRow.TodoID != a.ID {
			t.Fatalf("first relay got Todo %s, want %s", firstRow.TodoID, a.ID)
		}
	case <-ctx.Done():
		t.Fatal("first relay did not pick a row")
	}
	var secondRow *ent.TodoOutbox
	second := &TodoOutboxRelay{
		data: d, logger: logger,
		publish: func(_ context.Context, row *ent.TodoOutbox) error {
			secondRow = row
			return nil
		},
	}
	if worked, err := second.deliverOne(ctx); err != nil || !worked {
		t.Fatalf("second relay was blocked by the first: worked %v, error %v", worked, err)
	}
	if secondRow == nil || secondRow.TodoID != b.ID {
		t.Fatalf("second relay got %+v, want independent Todo %s", secondRow, b.ID)
	}
}
