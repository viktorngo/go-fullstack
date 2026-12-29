# Order example

`go-fullstack new --example order` creates a small but complete application:
customers place orders, stock is reserved, and a workflow fulfills each order after
payment. Use it to see how the layers, events and workflows of the template fit
together, then replace it with your own domain.

- [Create the example](#create-the-example)
- [What it includes](#what-it-includes)
- [How an order flows](#how-an-order-flows)
- [Project layout](#project-layout)
- [API](#api)
- [Change the example](#change-the-example)
- [Run it in production](#run-it-in-production)

## Create the example

This selection runs the whole order flow, from the web UI to the workflow:

```sh
go-fullstack new order-demo --module example.com/order-demo --components rest,consumer,worker,frontend-react --example order
cd order-demo
docker compose up --build -d
```

Open the [Order app](http://127.0.0.1:3000). There is no stock yet; the project's
`README.md` has the `curl` commands that add some and place an order. It also covers
ports, scopes, payments and every environment variable.

With only `rest` and a frontend, you can place orders, but they stay `PENDING`:
`consumer` and `worker` move them forward.

The commands on this page run in the generated project, not in this repository.

## What it includes

- HTTP and gRPC APIs for orders and inventory, with OpenAPI.
- An order lifecycle with stock reservations and optimistic locking.
- An Ent repository on MySQL with a transactional outbox for order events. The
  example supports only MySQL; a project without it can also use
  [PostgreSQL or no database](cli.md#choose-a-database).
- A Kafka consumer that starts the `OrderFulfillment` Temporal workflow.
- A cronjob that recovers or expires stuck `PENDING` orders.
- A gRPC server stream, `WatchOrder`.
- A web UI that calls the API through a generated TypeScript SDK.
- Unit tests for `biz`, `service` and `data`.

## How an order flows

```text
CreateOrder -> MySQL (order + outbox event) -> consumer -> Kafka
            -> consumer -> Temporal workflow -> worker -> order status
```

1. An API call saves the order and its `PLACED` event in one transaction. If Kafka
   is down, the order is still accepted and its event waits in MySQL.
2. The consumer publishes the pending event to `order.events` and deletes the row
   once Kafka acknowledges it.
3. The consumer reads the event back and starts the `OrderFulfillment` workflow.
4. The worker runs the workflow, which moves the order through its statuses.

An order is `PENDING`, `RESERVED`, `PAID`, `FULFILLED` or `CANCELLED`.

What you can rely on:

- **Delivery is at least once.** The same event can arrive twice, so consumers must
  tolerate duplicates. The workflow ID is the order ID, so a repeated `PLACED`
  event does not start a second workflow.
- **Events of one order stay in order.** The record key is the order ID, and the
  pending events of an order are claimed in sequence.
- **Records can be told apart.** The `event-id` header stays the same on retries,
  and `event-sequence` holds the position in the outbox.

## Project layout

```text
api/order/v1/         Protobuf APIs and generated bindings
cmd/server/           Entrypoint and one Wire injector per mode
configs/              Local configuration
internal/server/      HTTP, gRPC, Kafka and Temporal server construction
internal/service/     Transport-facing service methods, consumer handler, workflow
internal/biz/         Usecases, entities, errors, repository interfaces
internal/data/        Repository implementations, outbox and storage clients
internal/data/ent/    Ent schema and generated code
internal/transport/   Kafka consumer and Temporal worker adapters
deploy/migrations/    Atlas migration history
openapi.yaml          Generated OpenAPI document
openapi.go            Embed of openapi.yaml for Swagger UI
```

The [repository guidelines](../AGENTS.md#layering--dependency-rules) explain what
each layer may do.

## API

| Method | HTTP |
| --- | --- |
| `CreateOrder` | `POST /v1/orders/create` |
| `ListOrders` | `GET /v1/orders/list` |
| `GetOrder` | `GET /v1/orders/{id}` |
| `CancelOrder` | `POST /v1/orders/{id}/cancel` |
| `PayOrder` | `POST /v1/orders/{id}/pay` |
| `WatchOrder` | gRPC only; HTTP clients poll `GetOrder` |
| `ListInventoryItems` | `GET /v1/inventory-items/list` |
| `GetInventoryItem` | `GET /v1/inventory-items/{sku}` |
| `AdjustStock` | `POST /v1/inventory-items/{sku}/adjust` |

The protos show these conventions:

- HTTP routes with `google.api.http` and required fields with
  `google.api.field_behavior`.
- Lists with `page_size`, `page_token`, `filter` and `order_by`. A page has 20 items
  by default and at most 100. Paging uses `go.einride.tech/aip/pagination`, and the
  Ent repository translates filters and ordering into SQL.
- Typed error reasons in `error_reason.proto`.

The example never updates or deletes an order, so it does not show a field-mask
update, a delete or a bidirectional stream.

### Call it from code

In Go, use `v1.NewOrderServiceClient(conn)` with a gRPC connection. In TypeScript,
use the SDK in `web/src/api/generated/`, which covers every method except
`WatchOrder`:

```ts
// In web/src/api/.
import { orderServiceListOrders } from './generated/index.js';

const { data } = await orderServiceListOrders({
  baseUrl: 'http://127.0.0.1:8000',
  query: { pageSize: 20 },
  throwOnError: true,
});
```

In the SPA, route Order calls through `web/src/api/orders.ts`. `make lint-frontend`
rejects network calls outside `web/src/api/`.

## Change the example

| After you change | Run |
| --- | --- |
| A proto in `api/` | `make api`, and `make client-ts` if the project has `rest` and a frontend |
| `internal/conf/conf.proto` | `make config` |
| A Wire injector or provider set | `make generate` |
| Several of these | `make all` |

Then run `make build` and `go test ./...`. `make test-db` starts the MySQL of
Compose and runs the storage tests on it. Commit the generated files together with
their source.

### Change the database schema

1. Edit `internal/data/ent/schema/`.
2. Regenerate the Ent code and create a migration. This needs Docker and the
   standard Atlas CLI, because the Community build cannot read `ent://` schemas.

   ```bash
   go generate ./internal/data/ent
   atlas migrate diff add_order_field --env ent
   ```

3. Review the new SQL file and commit it together with `atlas.sum`.

Atlas compares the schema with the committed migrations on a disposable MySQL 8.4.
The first migration creates `inventory_items`, `orders`, `order_lines`,
`stock_reservations` and `outbox`.

### Run a mode without Compose

Each mode is a separate process:

```bash
go run ./cmd/server rest -conf ./configs
go run ./cmd/server consumer -conf ./configs
go run ./cmd/server worker -conf ./configs
```

- Every mode except `frontend` needs `KRATOS_DATABASE_SOURCE` and stops at startup
  without it. "Run components directly" in the project's README shows how to take
  the value from the MySQL of Compose.
- `consumer` also needs Kafka with the topics `order.events` and
  `order.events.dlq`.
- `worker` also needs Temporal. Start one with `temporal server start-dev`.

## Run it in production

The project's `deploy/kubernetes/` has a manifest for each component and a migration
Job. The [Kubernetes guide](../scaffold/base/deploy/kubernetes/README.md) covers the
settings, Secrets and Kafka topics to prepare, and what your platform must provide:
Ingress or Gateway, TLS, NetworkPolicy and autoscaling.

### Migrate the database

Apply `deploy/migrations/` before you deploy a release
([source of the example's migrations](../scaffold/examples/order/deploy/migrations)):

```bash
go run ./cmd/server migrate
```

This needs the Atlas CLI and `ATLAS_DATABASE_URL`, the MySQL URL of a migration
account. That account must be able to create and change the application tables and
maintain `atlas_schema_revisions`. The Dockerfile's `migration` target builds an image
that already contains Atlas Community 1.4.0; Compose and the Kubernetes Job use it.

If the database already has a matching schema, add `-baseline <version>` to mark it
at that version before the pending migrations run.

Keep `data.database.auto_migrate` and `data.database.debug` off in production.

### Health checks and shutdown

Point the Kubernetes probes at the health port of the mode:

- `/livez` checks that the process responds.
- `/readyz` checks the order and outbox tables in MySQL. `consumer` also checks
  Kafka, and `worker` checks Temporal.

After SIGTERM:

1. `/readyz` starts to fail while REST, gRPC and the frontend keep serving for
   `server.drain_delay` (`KRATOS_DRAIN_DELAY`, 5 seconds by default), so that load
   balancers stop sending traffic. A second signal ends this delay.
2. The servers finish their open requests within `server.stop_timeout` (15 seconds
   by default). HTTP WebSockets are closed and their handler contexts canceled.
3. The process closes its clients and flushes telemetry.

With the default settings, give a pod at least 30 seconds to terminate. Compose has
no load balancer, so it uses no drain delay and a grace period of 25 seconds.

### Traces, metrics and logs

Set `OTEL_EXPORTER_OTLP_ENDPOINT` to the OTLP/gRPC address of your OpenTelemetry
Collector to export all three. `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES`
identify the service and the environment.

- **Traces.** One trace follows an order from the API through the outbox and Kafka to
  the Temporal workflow and its activities. Each SQL statement is a span, without its
  arguments. A gRPC stream is traced for as long as it is open.
- **Metrics.** They cover the duration and outcome of every operation, consumer lag,
  dead-letter writes, the age of pending outbox events, the database pool and the Go
  runtime. Alert on the outcome `error`; `client_error` is a request that the service
  refused.
- **Logs.** JSON lines with trace and span IDs. `LOG_LEVEL` sets the level, and
  `LOG_FORMAT=text` is easier to read in a terminal.

The project has Prometheus alert rules and a Grafana dashboard in
[`deploy/observability/`](../scaffold/base/deploy/observability), and the example adds
[rules for its outbox](../scaffold/examples/order/deploy/observability/outbox-alerts.yaml).
Set the thresholds from what the service does on a normal day.
[List of metrics](../scaffold/base/README.md#observability)
