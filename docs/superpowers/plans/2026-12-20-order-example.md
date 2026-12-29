# Order example replaces Todo — Implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task.

**Goal:** Replace the Todo overlay with an Order + Inventory overlay (`--example order`), together with the harness, evals, CI and docs.

**Architecture:** The `scaffold/examples/order` overlay is laid over `scaffold/base`. Order is built next to Todo (Tasks 2-7) so that every commit stays green, then Todo is deleted in Task 8. The usecase performs every state transition; events go through one outbox; the Temporal saga calls the usecase.

**Tech Stack:** Go/Kratos, Ent + Atlas (MySQL), protobuf/buf, Wire, franz-go (Kafka), Temporal SDK, OAuth2, 3 SPAs (vanilla/React/Vue), TypeScript SDK.

**Spec:** docs/superpowers/specs/2026-12-20-order-example-design.md (approved 20/12/2026, including the section "Additional decisions"). The spec is authoritative; conflicts in the plan are resolved according to the spec.

## Global Constraints
- Repo conventions: AGENTS.md (CLAUDE.md is a symlink). Overlay Go files have the suffix `.go.tmpl` and are gofmt-clean; generated code (`*.pb.go`, Ent, `wire_gen.go`, OpenAPI, TypeScript SDK) is regenerated in the materialized project (`make example-order DIR=...`) and copied back, never hand-edited. Shared files are changed in `scaffold/base`, not copied into the overlay. The root `go.mod`/`go.sum` are the pins; `internal/tools/tools.go` must still have all its imports.
- DTO/DO/PO layering (AGENTS.md). Names: `Order`, `OrderRepo`, `OrderUsecase`, `OrderService`, errors `Err<Resource><Cause>`; POs live in `internal/data`.
- Money is an `int64` in the smallest unit of VNĐ. IDs are UUIDv7.
- Each feature has exactly one pattern, in one place (see the table "Flows and where each feature lives" in the spec). Do not add features outside the spec (no promotions, payment gateway or shipping).
- The generated `none` project must not change by a single byte from before the plan (the BASE of this plan); the `order` project with all 9 components must pass `go vet`, `go test` (with MySQL), `go-arch-lint` v1.19.3, `gofmt -l`, and have no drift after `make generate`.
- Root: `go build ./... && go vet ./... && go test ./...` is green after every commit; `make test-skeleton` is green. Do not push. Do not commit secrets; configuration uses fake values.
- Vietnamese docs use complete sentences; `vietnamizer` is not installed, so state in the report that they have not been edited.

## Review Focus
- Two paths that change state for the same thing (an activity writes `status` directly, or a service calls the repo instead of the usecase).
- Customer A reads/cancels/pays customer B's order through REST, gRPC or `WatchOrder`.
- Stock is reserved or released twice (event redelivered, activity retried), which makes `reserved` wrong.
- Concurrent updates to the same order or the same sku (optimistic locking, negative `reserved`, overselling).
- A `PLACED` event is lost, or `context.Background()` breaks the trace; events are written outside the transaction.

## Tasks

### Task 1: Rename the infrastructure `todo` → `order` (overlay content is still Todo)
**Files:** `scaffold/examples/todo/` → `scaffold/examples/order/` (git mv, content not changed yet); `scaffold/embed.go`; `internal/project/*` and `internal/cli/*` (flag `--example order`, drop `todo`; drop the rule "no `example` key = Todo"; `todoAPITests` → `exampleAPITests`; the example's Compose prefix `ORDER`); `scripts/example_todo*.go` → `example_order*.go`, `scripts/harness_examples*.go` (new overlay path; the harness sources are still the Todo files until Task 8); `Makefile` (`example-order`); `.github/workflows/go.yml` (job `example-order`); `.gitattributes`, `.gitignore`; docs that mention the flag/target name (README, AGENTS.md, docs/cli.md, overlay README, `docs/` outside `superpowers/`); the `skeleton_*`, overlay and drift tests (`TestRootTreeHasNoTodo` → `TestRootTreeHasNoOrder` scans for Order keywords).
**Interfaces:** Produces: CLI `go-fullstack new X --example order`; `make example-order [DIR=]`; `go run ./scripts example_order materialize <dir>`; overlay logical root `scaffold/examples/order`.
- [ ] Rename and fix references; the materialized project still contains Todo code but is invoked with `--example order` (temporary note in the overlay README: "the Todo content is being replaced gradually, see the plan").
- [ ] Test: `--example todo` is rejected with a message that lists the valid values; the `none` project does not change by a single byte from BASE; `add`/`update` follow the new `example` key.
- [ ] Verify: root build/vet/test, `make test-skeleton`, `make example-order` then vet+test in the project, `harness_examples --check`, valid YAML, `git grep -in "example.todo\|example_todo\|examples/todo"` outside `docs/superpowers` is clean.
- [ ] Commit `refactor: rename the Todo example to order`.

### Task 2: API contract and storage schema of Order
**Files (in the `order` overlay):** Create `api/order/v1/{order.proto,inventory.proto,error_reason.proto,order_event.proto}` and the generated code `*.pb.go.tmpl`, `*_grpc.pb.go.tmpl`, `*_http.pb.go.tmpl`; `openapi.yaml`; Ent schemas `order`, `order_line`, `inventory_item`, `stock_reservation`, extending `outbox` if needed, the generated Ent code, migrations and `atlas.hcl`; `buf` config if needed.
**Interfaces:** Produces: the RPCs, messages and enums exactly as in the "API" section of the spec (`OrderService`: CreateOrder, GetOrder, ListOrders, CancelOrder, PayOrder, WatchOrder; `InventoryService`: GetInventoryItem, ListInventoryItems, AdjustStock; enums `OrderStatus`, `CancelReason`, `OrderEventType`; error reasons `ORDER_NOT_FOUND`, `ORDER_INVALID_TRANSITION`, `ORDER_OUT_OF_STOCK`, `ORDER_VERSION_CONFLICT`, `INVENTORY_NOT_FOUND`, `INVENTORY_INVALID_ADJUSTMENT`); the `version` column; the unique constraint `(order_id, sku)` on `stock_reservations`; `unit_price` on `inventory_items`.
- [ ] Write the protos following AIP (field behavior, HTTP binding as in Todo); `customer_id` is output only; run code generation in the materialized project and copy the generated output back to the overlay.
- [ ] Verify: CI-style comparison of the `*.pb.go.tmpl`/`openapi.yaml` copies with a fresh generation, Ent drift clean, `make generate` has no drift.

### Task 3: The biz layer of Order and Inventory
**Files:** overlay `internal/biz/{order.go,order_test.go,inventory.go,inventory_test.go,order_event.go}.tmpl`, `biz.go` ProviderSet.
**Interfaces:** Consumes: Task 2 (error enums). Produces (exact names): DOs `Order`, `OrderLine`, `InventoryItem`, `StockReservation`; state transition methods on `Order` (a single transition table, error `ErrOrderInvalidTransition`); `OrderRepo`, `InventoryRepo` (with in-transaction operations through the transaction interface described in `references/resources-and-transactions.md`); `OrderUsecase{Create,Get,List,Cancel,Pay,Reserve,Fulfill,ExpireStale}`, `InventoryUsecase{Get,List,Adjust,Reserve,Release}`; `OrderEventPublisher`, `OrderWorkflowStarter`, `OrderWorkflowSignaler`; `ListOption` helpers; the workflow name `OrderFulfillmentWorkflowName`.
- [ ] Tests first: the full state transition table (every pair), total calculation, available = `on_hand - reserved`, `Create` takes the price from Inventory and freezes it, `INVENTORY_NOT_FOUND` at Create, a customer's `Cancel` only when `PENDING`/`RESERVED`; fake repo/publisher/signaler.
- [ ] Verify: biz tests in the materialized project; archtest/lint-arch green.

### Task 4: The data layer (repo, transactions, outbox)
**Files:** overlay `internal/data/{order.go,inventory.go,order_event.go,...}.tmpl` and tests (including MySQL), `data.go` ProviderSet; reuse Todo's existing outbox/relay mechanism if it can be generalized, otherwise one new mechanism for `OrderEvent`; do not leave two parallel mechanisms after Task 8.
**Interfaces:** Consumes: Task 3. Produces: implementations of `OrderRepo`, `InventoryRepo`, `OrderEventPublisher` (writes the outbox in the same transaction as the state change), the Temporal starter and signaler (workflow id = order id), `NewOrderRepo(d *Data) biz.OrderRepo`-style constructors that return the interface.
- [ ] Tests first: optimistic locking (`UPDATE ... WHERE version`) returns `ErrOrderVersionConflict`; reserving stock is idempotent and does not oversell under two goroutines; releasing stock is idempotent; each state change writes exactly one event in the same transaction (on rollback there is no event); driver errors map to biz errors.
- [ ] Verify: `go test` in a project with MySQL (like the `example-todo` job).

### Task 5: Service, server, OAuth2 and REST/gRPC wiring
**Files:** overlay `internal/service/{order.go,inventory.go}*.tmpl` + tests, `internal/server/*` (service registration, scopes), `cmd/server/components/{rest,grpc}/*` (Wire + regenerated `wire_gen.go.tmpl`), config.
**Interfaces:** Consumes: Tasks 2-4. Produces: `OrderService` (convert DTO↔DO, parse AIP, check ownership: `customer_id` = the token's subject, `orders.admin` sees everything), `InventoryService`, `WatchOrder` (queries the DB periodically, ends at a final state), 5 scopes `inventory.read|write`, `orders.read|write|admin` following Todo's method→scope mapping.
- [ ] Tests first: customer A cannot GET/Cancel/Pay/Watch B's order (REST and gRPC) → NOT_FOUND; admin sees everything; a missing scope is rejected on both HTTP and gRPC (convert the `oauth2_*_test` set); ListOrders filter `status`, order_by, pagination; PayOrder and CancelOrder call the signaler through the usecase.
- [ ] Verify: service/server tests, Wire drift, `make generate`.

### Task 6: Consumer, Temporal workflow and cronjob
**Files:** overlay `internal/service/{order_event.go,order_workflow.go}.tmpl` + tests, `cmd/server/components/{consumer,worker,cronjob}/*` (Wire, `wire_gen.go.tmpl`), config (topic, TTL, payment deadline, cron interval).
**Interfaces:** Consumes: Tasks 3-5. Produces: `OrderEventHandler` (only `PLACED` starts the workflow; other types are explicitly ignored; decode failure → `kafka.Permanent`; idempotent); a deterministic `OrderFulfillmentWorkflow(ctx, orderID)`: ReserveStock → wait for `payment-received` | `cancelled` | timeout → FulfillOrder; compensation calls `InventoryUsecase.Release` then `OrderUsecase.Cancel` (reason `OUT_OF_STOCK`/`PAYMENT_TIMEOUT`/`CUSTOMER`); activities only call usecases; the cron task `ExpireStaleOrders` calls `OrderUsecase.ExpireStale` (cancels `PENDING` orders past the TTL, reason `EXPIRED`, rerunning does not change the result).
- [ ] Tests first: the workflow with the SDK's test suite on three paths (success; out of stock; payment timeout with stock release) plus the customer cancellation path; the handler is idempotent (redelivery does not change the result) and ignores the other four event types; cron cancels exactly the orders past the TTL, skips new orders, and running twice equals running once; the trace `ctx` is passed down (no `context.Background()`).
- [ ] Verify: tests in the project; archtest; `make generate` has no drift.

### Task 7: Three web UIs and the TypeScript SDK
**Files:** overlay `web/{frontend,frontend-react,frontend-vue}/src/*`, `web/.lint/*` tests, `clients/typescript/generated/*` (regenerated), `internal/server/spa*` if it has hardcoded Todo.
**Interfaces:** Consumes: `openapi.yaml` from Task 2. Produces: three screens in each SPA: order list (filter by status, pagination), order form (choose `sku`, `quantity`), order detail (pay/cancel buttons, polling `GetOrder` every few seconds and stopping at a final state); money is displayed as `1.234.567 VNĐ`.
- [ ] Verify: lint all three SPAs, `.lint` tests, TypeScript SDK drift, build; no `todo` reference left in web.

### Task 8: Delete Todo, harness, evals, CI and docs
**Files:** delete every remaining Todo file in the overlay (including the dormant Keycloak/rollout/observability files tied to the Todo API); `scripts/harness_examples.go` (lists the Order files explicitly) and the harness directory `references/examples/todo` → `examples/order` in both roots (Claude Code, Codex); create `references/pattern-map.md` (a table "what the user asks for → sample file", stating clearly that gRPC bidi streaming has no sample and that `WatchOrder` is gRPC only) and link to it from `add-a-resource.md`; a "the map does not drift" test (every file in the table exists); `evals/*` change Todo→Order; `.github/workflows/go.yml`; README, AGENTS.md, docs/cli.md, overlay README, harness README, `docs/` (except the historical `docs/superpowers`); the `demos/` README notes that the demos have not caught up.
- [ ] Verify (final acceptance): root `go build/vet/test ./...`; `make test-skeleton`; `make example-order` (9 components) vet+test+MySQL, `go-arch-lint`, `gofmt -l`, ent/wire/protobuf/OpenAPI/SDK drift; `harness_examples --check`; the `none` project is byte-identical to BASE; `git grep -in todo` outside `docs/superpowers` and `go.mod/go.sum` leaves only intentional places (listed in the report); valid YAML.
- [ ] Commit by area.
