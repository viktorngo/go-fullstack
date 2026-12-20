package biz

import (
	"errors"
	"testing"
	"time"
)

func TestHarnessEvalOrderSKUInvariant(t *testing.T) {
	const valid = "áo-sơ-mi ✅"
	store := newMemStore(InventoryItem{SKU: valid, OnHand: 10, UnitPrice: 1000})
	uc, _ := newOrderUsecase(store)
	for _, sku := range []string{"line\nbreak", "embedded\ttab", "unicode\u0085control"} {
		store.items[sku] = InventoryItem{SKU: sku, OnHand: 10, UnitPrice: 1000, Version: 1}
		order := &Order{CustomerID: "alice", Lines: []OrderLine{{SKU: sku, Quantity: 1}}}
		if _, err := uc.Create(t.Context(), order); !errors.Is(err, ErrOrderInvalidArgument) {
			t.Errorf("create sku %q returned %v, want invalid argument", sku, err)
		}
	}
	if len(store.orders) != 0 || len(store.events) != 0 {
		t.Fatalf("rejected SKUs reached the repo: %d orders, %d events", len(store.orders), len(store.events))
	}

	created, err := uc.Create(t.Context(), &Order{CustomerID: "alice", Lines: []OrderLine{{SKU: valid, Quantity: 2}}})
	if err != nil || created == nil || len(created.Lines) != 1 || created.Lines[0].SKU != valid {
		t.Fatalf("valid sku was modified or rejected: %+v, %v", created, err)
	}

	legacy := store.putOrder(OrderStatusPending, time.Now(), OrderLine{SKU: "legacy\nsku", Quantity: 1, UnitPrice: 1000})
	if got, err := uc.Cancel(t.Context(), legacy, CancelReasonCustomer); err != nil || got.Status != OrderStatusCancelled {
		t.Fatalf("cancel of a legacy order with a control character in its sku: %+v, %v", got, err)
	}
}
