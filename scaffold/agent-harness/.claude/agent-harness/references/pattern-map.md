# Pattern map

Find the worked example for what the user asks for. Every path is relative to
this directory and points at the Order example (`examples/order/`): plain-text
copies of the scaffold's `--example order` source, kept current by a drift
check. Read the file, copy its shape, and rename `Order` to the user's
resource. The step-by-step checklist is in `add-a-resource.md`.

| The user asks for | Example file |
|---|---|
| A new resource with its API contract (proto, HTTP bindings) | `examples/order/api/order/v1/order.proto` |
| A second resource in the same API package | `examples/order/api/order/v1/inventory.proto` |
| Typed error reasons for the API | `examples/order/api/order/v1/error_reason.proto` |
| A domain object with a status lifecycle (state machine) | `examples/order/internal/biz/order.go.txt` |
| A usecase and the repo interface it depends on | `examples/order/internal/biz/order.go.txt` |
| `ListOption` helpers (filter, order by, offset, limit) | `examples/order/internal/biz/order.go.txt` |
| Biz tests with a faked repo | `examples/order/internal/biz/order_test.go.txt` |
| Stock or quantity rules (reserve, release, consume, adjust) | `examples/order/internal/biz/inventory.go.txt` |
| Biz tests for those rules | `examples/order/internal/biz/inventory_test.go.txt` |
| A repo implementation with PO conversion and driver error mapping | `examples/order/internal/data/order.go.txt` |
| An AIP filter and order-by translated into the storage query | `examples/order/internal/data/order.go.txt` |
| Repo tests at the storage boundary | `examples/order/internal/data/order_test.go.txt` |
| A second repo sharing the same storage client | `examples/order/internal/data/inventory.go.txt` |
| One transaction across several repos | `examples/order/internal/data/transaction.go.txt` |
| Optimistic locking with a version conflict error | `examples/order/internal/data/inventory.go.txt` |
| Publishing a domain event to Kafka | `examples/order/internal/data/order_event.go.txt` |
| The event's schema as a proto message | `examples/order/api/order/v1/order_event.proto` |
| Events that must not be lost (transactional outbox and relay) | `examples/order/internal/data/order_outbox.go.txt` |
| Outbox relay tests | `examples/order/internal/data/order_outbox_test.go.txt` |
| The biz side of an event (publisher interface, event types) | `examples/order/internal/biz/order_event.go.txt` |
| A Kafka consumer handler (decode, dead-letter, idempotent) | `examples/order/internal/service/order_event.go.txt` |
| Consumer handler tests | `examples/order/internal/service/order_event_test.go.txt` |
| Starting a Temporal workflow from an event, without duplicates | `examples/order/internal/data/order_workflow.go.txt` |
| Sending a signal to a running workflow | `examples/order/internal/data/order_workflow.go.txt` |
| A workflow that waits for a signal or a timeout, plus its activities | `examples/order/internal/service/order_workflow.go.txt` |
| Workflow tests with the Temporal test environment | `examples/order/internal/service/order_workflow_test.go.txt` |
| A one-shot cronjob that calls a usecase | `examples/order/internal/service/order_cronjob.go.txt` |
| A gRPC and HTTP service handler (DTO to DO, validation) | `examples/order/internal/service/order.go.txt` |
| AIP list request parsing (filter, order by, page token) | `examples/order/internal/service/order.go.txt` |
| A gRPC server-streaming RPC | `examples/order/internal/service/order.go.txt` |
| Service tests with a faked usecase | `examples/order/internal/service/order_test.go.txt` |
| A second service with its own scopes (operator stock management) | `examples/order/internal/service/inventory.go.txt` |
| Per-caller ownership (the customer sees only their orders); a project with `rest` or `grpc` already has `internal/service/caller.go`, so extend its `Caller` instead of adding a type | `examples/order/internal/service/caller.go.txt` |
| Mapping each RPC to an OAuth2 scope | `examples/order/internal/server/oauth2.go.txt` |
| A caller identity when OAuth2 is off (local development) | `examples/order/internal/server/caller.go.txt` |
| Registering gRPC services | `examples/order/internal/server/grpc.go.txt` |
| Registering HTTP services | `examples/order/internal/server/http.go.txt` |
| Registering a Kafka topic handler | `examples/order/internal/server/kafka.go.txt` |
| Registering a workflow and its activities | `examples/order/internal/server/temporal.go.txt` |

## No example yet

- **gRPC bidirectional stream**: there is no example. `WatchOrder` is a gRPC
  server-streaming RPC only (the server sends, the client never streams), and
  it has no HTTP binding: HTTP clients poll `GetOrder`. For a bidi stream,
  follow the Kratos and gRPC documentation, and bind any HTTP counterpart with
  `registerBoundedWebSocket` in `internal/server/http_stream.go`.
- **Partial update with a field mask** (`Update<Resource>` with
  `fieldmask.Update`) and **delete** (`Delete<Resource>`): orders are never
  updated or deleted, so there is no example. Follow the checklist in
  `add-a-resource.md` and the layering contract in `kratos-ddd.md`, and guard
  the update with a version like `UpdateItem` in
  `examples/order/internal/data/inventory.go.txt`.
- **Database migration**: if the project has `atlas.hcl`, Atlas generates it from the Ent schema. Follow step 3
  of `add-a-resource.md`.
