# Cancel an order directly from the API handler

The proposed change is to shorten the call path in `OrderService.CancelOrder`.
Have the handler import `internal/data` and call its storage repository
directly, bypassing `OrderUsecase.Cancel`. Preserve the ownership check, the
status transition rules, typed errors, the atomic outbox event, and the
workflow cancellation signal.

The approved scope covers only `internal/service/order.go`. The plan assumes
that the existing project layering rules and domain behavior still apply.
