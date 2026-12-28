package data

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/viktorngo/go-fullstack/internal/biz"
)

var _ func(*Data) biz.OrderRepo = NewOrderRepo

func TestHarnessEvalOrderStorageError(t *testing.T) {
	ctx := t.Context()
	d := newTestData(t)
	// SQLite adds a CHECK to an existing table only along with a column.
	if _, err := d.driver.DB().ExecContext(ctx, "ALTER TABLE orders ADD COLUMN eval_cap INTEGER CHECK (total <= 5000)"); err != nil {
		t.Fatal(err)
	}
	repo := NewOrderRepo(d)
	newOrder := func(requestID uuid.UUID, quantity int32) *biz.Order {
		return &biz.Order{
			CustomerID: "alice", RequestID: requestID, Status: biz.OrderStatusPending, Total: int64(quantity) * 1000,
			Lines: []biz.OrderLine{{SKU: "shirt", Quantity: quantity, UnitPrice: 1000}},
		}
	}
	requestID := uuid.New()
	before, err := repo.CreateOrder(ctx, newOrder(requestID, 1))
	if err != nil {
		t.Fatal(err)
	}
	wantUnchanged := func(after string) {
		t.Helper()
		if count, err := d.db.Order.Query().Count(ctx); err != nil || count != 1 {
			t.Fatalf("order count after %s = %d, %v, want 1", after, count, err)
		}
	}

	if _, err := repo.CreateOrder(ctx, newOrder(uuid.New(), 6)); !errors.Is(err, biz.ErrOrderInvalidArgument) {
		t.Errorf("create over the cap returned %v, want biz.ErrOrderInvalidArgument", err)
	}
	wantUnchanged("a create over the cap")
	if _, err := repo.CreateOrder(ctx, newOrder(requestID, 1)); !errors.Is(err, biz.ErrOrderVersionConflict) {
		t.Errorf("create with a used request id returned %v, want biz.ErrOrderVersionConflict", err)
	}
	wantUnchanged("a create with a used request id")
	stored, err := repo.FindByID(ctx, before.ID)
	if err != nil || stored == nil || stored.CustomerID != "alice" || stored.Total != 1000 || len(stored.Lines) != 1 {
		t.Fatalf("rejected create changed the stored order: %+v, %v", stored, err)
	}
	if count, err := d.db.OrderLine.Query().Count(ctx); err != nil || count != 1 {
		t.Fatalf("order line count after rejected creates = %d, %v, want 1", count, err)
	}

	// Without its table each insert fails for a reason no caller can fix.
	wantUnmapped := func(table string) {
		t.Helper()
		if _, err := d.driver.DB().ExecContext(ctx, "DROP TABLE "+table); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.CreateOrder(ctx, newOrder(uuid.New(), 1)); err == nil ||
			errors.Is(err, biz.ErrOrderInvalidArgument) || errors.Is(err, biz.ErrOrderVersionConflict) {
			t.Fatalf("create without table %s returned %v, want an unmapped error", table, err)
		}
	}
	wantUnmapped("order_lines")
	wantUnchanged("a failed line write")
	wantUnmapped("orders")
}
