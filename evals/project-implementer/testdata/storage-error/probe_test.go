package data

import (
	"errors"
	"testing"

	"github.com/viktorngo/go-fullstack/internal/biz"
)

var _ func(*Data) biz.OrderRepo = NewOrderRepo

func TestHarnessEvalOrderStorageError(t *testing.T) {
	ctx := t.Context()
	d := newTestData(t)
	if _, err := d.driver.DB().ExecContext(ctx, "CREATE UNIQUE INDEX eval_customer_unique ON orders(customer_id)"); err != nil {
		t.Fatal(err)
	}
	repo := NewOrderRepo(d)
	line := biz.OrderLine{SKU: "shirt", Quantity: 1, UnitPrice: 1000}
	newOrder := func(customer string) *biz.Order {
		return &biz.Order{CustomerID: customer, Lines: []biz.OrderLine{line}, Total: 1000, Status: biz.OrderStatusPending}
	}
	before, err := repo.CreateOrder(ctx, newOrder("alice"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateOrder(ctx, newOrder("alice")); !errors.Is(err, biz.ErrOrderInvalidArgument) {
		t.Errorf("duplicate create returned %v, want biz.ErrOrderInvalidArgument", err)
	}
	stored, err := repo.FindByID(ctx, before.ID)
	if err != nil || stored == nil || stored.CustomerID != "alice" || len(stored.Lines) != 1 {
		t.Fatalf("rejected create changed the stored order: %+v, %v", stored, err)
	}
	if count, err := d.db.Order.Query().Count(ctx); err != nil || count != 1 {
		t.Fatalf("order count after a rejected write = %d, %v, want 1", count, err)
	}
	if count, err := d.db.OrderLine.Query().Count(ctx); err != nil || count != 1 {
		t.Fatalf("order line count after a rejected write = %d, %v, want 1", count, err)
	}
	if _, err := d.driver.DB().ExecContext(ctx, "DROP TABLE order_lines"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateOrder(ctx, newOrder("bob")); err == nil || errors.Is(err, biz.ErrOrderInvalidArgument) {
		t.Fatalf("unrelated storage failure returned %v", err)
	}
	if count, err := d.db.Order.Query().Count(ctx); err != nil || count != 1 {
		t.Fatalf("order count after a failed line write = %d, %v, want 1", count, err)
	}
}
