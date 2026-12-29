# Order example replacing Todo — design

**Date:** 20/12/2026. **Status:** awaiting user approval.

## Purpose

By default, a generated project has no business code. Users ask AI to write the code (vibe coding) and hardly touch the code themselves. The AI learns the right way to work from a reference example: the Agent Harness Kit already contains the Todo code in `references/examples/`, and `--example todo` generates a runnable project from that same code.

Todo is a contrived example: one resource, no state lifecycle, no relationships between aggregates, Temporal is only a timer, and the cronjob has no natural job. The AI learns a poor pattern from it, and when it meets real work (placing orders, inventory, rollback) it has to make things up.

This design replaces Todo with the **orders and inventory** domain (Order and Inventory). The user chose this direction and confirmed that the reader is the AI itself (20/12/2026). The user also dropped the compatibility constraint with old projects.

## Goals, non-goals, anti-goals

**Goals**
- Each feature of the stack has exactly one clear pattern, in one natural business place, so the AI finds and imitates the right one.
- A pattern map, "what the user asks for → pattern file to read", lives in the harness.
- All existing guardrails (arch lint, archtest, per-layer tests, CI `example-*`) still apply to the new example.

**Non-goals**
- Not a real sales product: no promotional prices, no multiple currencies, no real payment gateway, no shipping.
- Do not keep Todo, do not keep the flag `--example todo`, do not keep the rule "an old project without the `example` key is treated as Todo".
- Do not change `scaffold/base` (the empty skeleton) beyond what the example strictly requires.

**Anti-goals** (a failure even if it works)
- The example bloats: the AI imitates the excess too. Every line of business code must serve a pattern named in the pattern map.
- Two different patterns for the same job (for example two ways to publish events).

## Options considered

| Option | Pros | Cons |
|---|---|---|
| **A. Replace Todo with Order + Inventory (chosen)** | Covers all the features naturally; a single code base to maintain | More code than Todo; needs the pattern map and tests as guardrails |
| B. Keep Todo and enrich it | Least work | Still contrived; the AI learns an artificial pattern |
| C. Keep a small Todo and add an advanced Order | The AI has a minimal pattern | Two overlays, two test suites; the CRUD part of Order is already enough as a minimal pattern |

## Business domain

Two aggregates, with one supporting resource inside Inventory:

**Order** (`order.v1.Order`)
- Fields: `id` (UUIDv7), `customer_id` (taken from the token, not accepted from the client), `lines[]` (`sku`, `quantity`, `unit_price`), `total` (computed in biz), `status`, `cancel_reason`, `created_at`, `updated_at`, `version`.
- Money is an integer in the smallest unit of VNĐ (`int64`, no decimal part). The UI displays it in the format `1.234.567 VNĐ`.
- The lifecycle is defined in the DO by a state transition table; every state transition goes through one method of the DO, and nobody writes `status` directly:

```
PENDING ──reserve ok──► RESERVED ──payment──► PAID ──fulfill──► FULFILLED
   │                       │                    
   └─ out of stock ──┐     └─ payment timeout ─┐
                     ▼                         ▼
                  CANCELLED (cancel_reason: OUT_OF_STOCK | PAYMENT_TIMEOUT | EXPIRED | CUSTOMER)
```
A customer may cancel only while the order is `PENDING` or `RESERVED`. An invalid state transition returns `ErrOrderInvalidTransition`.

**Inventory** (`order.v1.InventoryItem`, keyed by `sku`)
- Fields: `sku`, `on_hand`, `reserved`, `version`. Available = `on_hand - reserved`, computed in biz.
- Supporting resource `StockReservation(order_id, sku, quantity)` with the unique constraint `(order_id, sku)`. This is the idempotency key of the saga: reserving or releasing stock twice for the same order is a no-op.

## API (DTO, in `api/order/v1/`)

- `OrderService`: `CreateOrder` (place an order), `GetOrder`, `ListOrders` (AIP: filter by `status`, order by `created_at`, pagination), `CancelOrder`, `PayOrder` (simulates payment confirmation, no real gateway), `WatchOrder` (server stream of one order's status).
- `InventoryService`: `GetInventoryItem`, `ListInventoryItems` (AIP), `AdjustStock` (resets `on_hand`, for staff).
- `error_reason.proto`: `ORDER_NOT_FOUND`, `ORDER_INVALID_TRANSITION`, `ORDER_OUT_OF_STOCK`, `ORDER_VERSION_CONFLICT`, `INVENTORY_NOT_FOUND`, `INVENTORY_INVALID_ADJUSTMENT`. Biz builds the errors `Err<Resource><Cause>` following the existing convention.
- Event: `order.v1.OrderEvent` (type `PLACED | RESERVED | PAID | FULFILLED | CANCELLED`, `order_id`, `status`, `occurred_at`). The topic is keyed by `order_id` so that ordering within one order is kept.
- Drop the bidirectional stream `SyncTodos`: the example has no natural business case for it. The bidi stream pattern is lost; the builder states in the pattern map that gRPC bidi streaming has no pattern in the example.

## Flows and where each feature lives

| Feature | Where it appears | Pattern the AI learns |
|---|---|---|
| CRUD + AIP list/filter/order/pagination | `ListOrders`, `ListInventoryItems` | `filtering`/`ordering`/`pagination`, `ListOption` in biz, translated to Ent in data |
| State lifecycle in the DO | `Order` | State transition table, typed errors, no direct writes to `status` |
| Transaction across aggregates | `CreateOrder` writes `orders` + `outbox` in one transaction; `ReserveStock` writes `inventory` + `stock_reservations` | Per `references/resources-and-transactions.md`: biz declares the transaction interface, data implements it |
| Optimistic locking | `version` on Order and Inventory | `UPDATE ... WHERE version = ?`, mapped to `ErrOrderVersionConflict` |
| Outbox → Kafka | `OrderPlaced` is written in the same transaction as the order, the relay publishes it to the topic | A single place that publishes events; outbox metrics |
| Idempotent consumer | The handler `OrderEventHandler` receives `PLACED` and starts the workflow | Decoding failure → `kafka.Permanent`; processing twice does no harm |
| Temporal saga with compensation | `OrderFulfillmentWorkflow`: reserve stock → wait for the `payment-received` signal or a timeout → confirm → fulfill; on failure, release stock and cancel | Deterministic workflow, activities only call usecases, workflow id = order id, signals from biz through the interface `OrderWorkflowSignaler` |
| Cronjob | `ExpireStaleOrders`: cancels `PENDING` orders past the TTL whose workflow never ran | Safety net for lost events; safe to rerun, filters by time, uses the same `CancelOrder` usecase |
| Server stream | `WatchOrder` | Pushes status changes per order |
| OAuth2 scopes + row-level permissions | `orders.read`, `orders.write`, `inventory.write`; customers see only their own orders (`customer_id` = the token's subject) | Scopes in the server layer, ownership checked in service before calling the usecase; staff have a separate scope to view all orders |
| End-to-end tracing | HTTP → outbox → Kafka → consumer → Temporal | Always pass `ctx` down, no `context.Background()` |
| Web UI (3 SPAs) | Order list with a status filter, order form, detail page with pay/cancel buttons and a live-updating status | Uses the TypeScript SDK generated from OpenAPI |

Why the cronjob does not duplicate the workflow: the workflow handles the payment timeout of orders that have been accepted (`RESERVED`); the cron handles `PENDING` orders whose event was lost, so the workflow never started. This is the correct use of both.

## Layers and names (following the existing contract in AGENTS.md)

- biz: `Order`, `OrderLine`, `InventoryItem`, `StockReservation`; usecases `OrderUsecase`, `InventoryUsecase`; repos `OrderRepo`, `InventoryRepo`; `OrderEventPublisher`, `OrderWorkflowSignaler`, `OrderWorkflowStarter`; errors `ErrOrder*`, `ErrInventory*`.
- data: Ent POs (`orders`, `order_lines`, `inventory_items`, `stock_reservations`, `outbox`), `newOrder`/`toBiz`, publisher on the shared producer in `*Data`, outbox relay, Temporal starter/signaler.
- service: `OrderService`, `InventoryService`, `OrderEventHandler`, `OrderFulfillmentWorkflow`, activities, cron task; `convertOrder`.
- Add nothing beyond this list unless a pattern in the table above needs it.

## Testing (guardrails for the AI)

Keep the existing test structure and add these as mandatory:
- biz: the state transition table (every valid and invalid pair), total calculation, stock availability.
- data: repos on MySQL (optimistic locking, idempotent reservation, reservation with insufficient stock), outbox in the same transaction.
- service: ownership (customer A cannot read customer B's order), AIP list, idempotent consumer handler and `kafka.Permanent`.
- Temporal: use the SDK's test suite for three paths: success, out of stock, payment timeout with stock release.
- Cron: cancels exactly the expired orders, skips orders that have a workflow, running twice does not change the result.
- OAuth2: the existing scope test suite over HTTP and gRPC, switched to the new scopes.
- A "map does not drift" test: every file listed in the pattern map must exist.

## Scope of changes in the repo

- Rename the overlay `scaffold/examples/todo` → `scaffold/examples/order`, and replace all Todo content (proto, Ent, migrations, biz/data/service/server, config, three SPAs, regenerated TypeScript SDK, the overlay README and `README.md.tmpl`).
- CLI: flag `--example order`; drop `todo`; `.boilerplate.json` keeps the `example` key; drop the rule "old project without the key → Todo". The Compose environment variable prefix of the example is `ORDER`. `renderComposeFor`, `todoAPITests` and every place in `internal/project` that has the word Todo change accordingly.
- Harness: `references/examples/todo` → `references/examples/order` (both the Claude Code and Codex roots); `scripts/harness_examples.go` lists files explicitly (no glob); add `references/pattern-map.md` (the pattern map) and a link to it from `add-a-resource.md`.
- Repo tests: `TestRootTreeHasNoTodo` → `TestRootTreeHasNoOrder`; the overlay, drift and harness tests change accordingly.
- `scripts/example_todo.go` → `example_order.go`; `make example-todo` → `make example-order`; CI job `example-todo` → `example-order`; all documentation (`README.md`, `AGENTS.md`/`CLAUDE.md`, `docs/cli.md`, the overlay README, the harness README).
- `evals/`: the cases and test data that reference Todo move to Order (project-explorer, project-implementer, project-reviewer). The builder first lists the places that have the word Todo.
- Dormant files tied to the Todo API (Keycloak e2e, Kubernetes rollout, observability tests) are deleted from the overlay; the README states that those `demos/` demos have not caught up. Reconnecting the demos is out of scope.

## Constraints

- Do not edit the content of `scaffold/base` to suit the example; if an edit is unavoidable, make it in base for every project and say so in the report.
- Go files in the overlay end in `.go.tmpl` and are gofmt-clean (`TestOverlayGoIsFormatted`); generated code (`*.pb.go`, Ent, `wire_gen.go`, OpenAPI, TypeScript SDK) is regenerated in a materialized project and copied back, never edited by hand.
- Every generated project (at minimum: `order` with all 9 components) must pass `go vet`, `go test`, `go-arch-lint`, `gofmt -l`, and have no drift after `make generate`; the `none` project does not change by a single byte compared with before this change.
- Do not push, do not commit keys or secrets; configuration uses fake values.
- Vietnamese documentation uses complete sentences; `vietnamizer` is not installed, so the editorial pass has not been done.

## Additional decisions after the builder check (the design author's choices; the user may change them)

1. **Who changes the status.** Only the usecase performs state transitions; the workflow's activities only call usecases and do not write the status. `PENDING → RESERVED` is done by the activity `ReserveStock` (calls `OrderUsecase.Reserve`). `PayOrder`: the usecase checks and changes to `PAID` in a transaction, writes the event, then sends the `payment-received` signal through `OrderWorkflowSignaler`; the workflow uses the signal only to leave the waiting step. `CancelOrder` by the customer (while `PENDING` or `RESERVED`): the usecase cancels in a transaction, writes the event and sends the `cancelled` signal; when the workflow receives the signal, it runs the stock release activity and ends. `RESERVED → CANCELLED` because of a payment timeout: the workflow calls `OrderUsecase.Cancel`, then `ReleaseStock`. `PAID → FULFILLED` happens automatically right after payment, as the activity `FulfillOrder` (there is no manual step). Stock release lives in one place: `InventoryUsecase.Release`, idempotent by `(order_id, sku)`.
2. **Events.** All five `OrderEvent` types go through the same outbox, written in the same transaction as the status change; there is no second publishing path. Only `PLACED` has a consumer (it starts the workflow); the other four types serve `WatchOrder` and external subscribers to the topic, and the consumer in the example skips them explicitly (checked by a test).
3. **`WatchOrder`.** The source of changes is a periodic DB query on each stream (correct with multiple replicas, no in-process pub/sub or Kafka reads needed). Kratos HTTP has no real server streaming, so `WatchOrder` is available only on gRPC; the three SPAs update the status by polling `GetOrder` every few seconds and stop when the order reaches a final state. The TypeScript SDK generated from OpenAPI does not cover streams, and the pattern map says so.
4. **Price and catalog.** `InventoryItem` also gets `unit_price` and is the only product catalog; the client sends only `sku` and `quantity`, and biz takes the price from Inventory and freezes it into `OrderLine` when the order is placed. `AdjustStock` creates the `InventoryItem` if it does not exist. `INVENTORY_NOT_FOUND` is returned immediately by `CreateOrder` when the `sku` does not exist; running out of stock happens only at the reservation step. Migrations do not seed data; tests build their own data, and the example's README has a sample `AdjustStock` command to get stock for a trial run.
5. **Scopes.** `inventory.read`, `inventory.write`, `orders.read`, `orders.write`, `orders.admin` (staff view and cancel all orders). Tokens for tests are self-signed with a fake key by the existing scope test suite; the login flow for dev, and SPAs that attach a token, stay as in today's Todo (the SPAs run with oauth2 off by default) and are outside the scope of this design.
6. **Cron.** Relies only on the TTL: the first activity of the workflow moves `PENDING` to `RESERVED` or `CANCELLED` right after the event is received, so a `PENDING` order older than the TTL (set much larger than that delay, measured by configuration) means the workflow never ran. The cron calls the same `OrderUsecase.Cancel` with the reason `EXPIRED`. It does not query Temporal. The "skips new orders" test checks this by setting the creation time.

## Left to the builder

- The exact names of secondary fields, the default page size, the cron TTL and the payment deadline (set in config, with short values when running tests).
- How exactly to build the cross-repo transaction, following `resources-and-transactions.md`.
- The detailed SPA UI (layout, components), as long as it has the three screens listed.
- The code generation order: proto → Ent → biz → data → service → server → web → harness → evals.
