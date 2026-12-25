# go-fullstack

A full-stack Go template built on Kratos, with HTTP and gRPC transports,
protobuf-first APIs, Wire dependency injection, OpenAPI generation, and
optional TypeScript, React, and Vue frontends.

Generated services include OpenTelemetry for production monitoring, with
distributed traces, metrics, and structured logs wired into the selected
components. [OpenTelemetry setup](#opentelemetry-for-production)

This repository holds the `go-fullstack` CLI, which generates a new service
from the templates it embeds. By default, `go-fullstack new` creates an
empty skeleton: the layers, Wire injectors, configs and architecture checks
are in place, but there is no business resource. Pass `--example order` to
include the Order example (orders, inventory, an outbox, a Kafka consumer and a
Temporal workflow) as reference code for API shape, layering, code generation,
and testing.

## Quick Start

Install the CLI with Go 1.27 or later. Creating the project requires Make and
Buf. Run these commands from the directory where you want to create `order-demo`.
[Buf installation](https://buf.build/docs/installation/)

```sh
go install github.com/viktorngo/go-fullstack@latest
go-fullstack new order-demo --module example.com/order-demo --example order
```

`--example order` adds the runnable Order demo. Omit it to start from the empty
skeleton described in [Create a New Project](#create-a-new-project).

Use ↑/↓ to move, Space to select components, and Enter to confirm. Select at
least one runtime component.

If your shell cannot find `go-fullstack`, add the directory reported by
`go env GOBIN` to `PATH`. If it is empty, use `$(go env GOPATH)/bin`.

Start the selected components with Docker Compose v2.20.0 or newer.

```sh
cd order-demo
docker compose up --build -d
docker compose ps
```

See `order-demo/README.md` for the URLs and settings for your components. When
you're done, run `docker compose down` from `order-demo`.

## Create a New Project

See the [CLI user guide (Tiếng Việt)](docs/cli.md) for component selection,
Docker Compose, and recovery after an interrupted add.

Install the CLI from GitHub with Go 1.27 or later. Project generation uses
Make and Buf to generate protobuf bindings with your module path. Go downloads
the pinned generator plugins on first use. [Buf installation](https://buf.build/docs/installation/)

```bash
go install github.com/viktorngo/go-fullstack@latest
go-fullstack new my-service --module github.com/your-org/my-service
```

The CLI binary includes the templates, so you can create projects without
cloning this repository. To build the CLI from a local checkout, run `make cli`
and use `./bin/go-fullstack`.

Use ↑/↓ to move, Space to toggle each component, and Enter to create the
project. Select any combination of `rest`, `grpc`, `consumer` (Kafka),
`worker` (Temporal), `cronjob`, `frontend`, `frontend-react`, and `frontend-vue`.
Select at least one runtime component. The checklist also offers `oauth2`
for REST and gRPC and the Agent Harness Kit for Claude Code.
For scripts, pass a comma-separated list with `--components`.

### Choose the example

Without `--example`, the project is an empty skeleton. `api/` holds no proto,
the `biz`, `data` and `service` provider sets are empty, REST serves health
probes and an empty OpenAPI document, the consumer and worker register no
handlers or workflows, and the SPAs show a static intro page. The generated
README explains the layering contract and how to add your first resource, and
`make lint-arch` plus `internal/archtest` check the layer rules. With an Agent
Harness Kit installed, the Order example is kept as reference files under
`references/examples/order/` for coding agents, outside the build, and
`references/pattern-map.md` maps common requests to the example file to copy.

```bash
go-fullstack new my-service --module example.com/my-service --components rest,grpc
go-fullstack new order-demo --module example.com/order-demo --components rest,frontend-react --example order
```

`--example order` generates the full Order project: the order and inventory
protos, the Ent schema and migration, the transactional outbox, the Kafka
consumer, the `OrderFulfillment` Temporal workflow, a cronjob that expires
stale orders, and the Order SPAs. It accepts only `order` and needs at least
one of `rest`, `grpc`, `consumer`, `worker`, or a frontend. The choice is
recorded as `example` (`none` or `order`) in `.boilerplate.json`, and later
`go-fullstack add` follows it. `list`, `add` and `update` reject a manifest
without the key. A project created before the flag existed holds Todo code
that this CLI no longer ships, so decide how to keep that code before you add
the key by hand.

```bash
cd my-service
go-fullstack list
go-fullstack add grpc worker
go run ./cmd/server -h
```

Run `go-fullstack add` with no arguments to choose from the uninstalled
components. The CLI adds new source, Wire, and config files and preserves
existing application files. It updates the project manifest and can restore
dependencies removed by `go mod tidy`. Repeating an add is safe. The generated
README lists the runtime dependencies and commands for each component.

New projects include `.gitlab-ci.yml`. Push the generated files to a GitLab
repository with a runner that supports container images. The pipeline builds
and tests Go code and checks installed frontends. In a project with `rest`,
`grpc`, `consumer`, or `worker`, it also applies the migrations to a disposable
MySQL. [Generated project guide](scaffold/base/README.md#gitlab-ci)

`go-fullstack add` updates the generated Compose model as components are
installed. [Generated project Quick Start](scaffold/base/README.md#quick-start)

Run `go-fullstack update` inside an existing project to apply upgrades for its
installed components. The first upgrade adds Swagger UI to `rest`. It adds the
Swagger files, wires the existing HTTP server, and inserts the needed settings
and dependency. It preserves the project's handlers, README, and Compose
overrides. If a required edit conflicts, the CLI reports the file before
applying the update. Running it again is safe.

Run `go-fullstack update --dry-run` to preview files that would be created or
modified. It reports conflicts and leaves the project untouched.

### OAuth2 for REST and gRPC

Select `oauth2` alongside `rest` or `grpc` to install JWT bearer-token
authentication and scope checks.

```sh
go-fullstack new my-service --module example.com/my-service --components rest,grpc,oauth2
```

In an existing project with REST or gRPC, run `go-fullstack add oauth2`.
The CLI reports conflicting edits before applying changes to older API
wiring. After installation, set `KRATOS_OAUTH2_ENABLED=true` and configure
the issuer, API audience, and HTTPS JWKS URL.
See the [generated project guide](scaffold/base/README.md#oauth2-for-rest-and-grpc)
for environment variables and token checks. An Order project's README also
lists the Order scopes and a request example.
The [Keycloak demo](demos/examples/keycloak/README.md) is dormant: it still
describes the removed Todo example and has not caught up with the Order API.

### Agent Harness Kit

The Agent Harness Kit guides Claude Code in the generated project, including
the Go backend and TypeScript frontends. It takes a feature through brainstorm,
spec, plan and implementation, asks for your approval between the steps, and
keeps the code in the project's layers. Select `agent-harness` in the `new` or
`add` checklist, or by name:

```bash
go-fullstack new my-service --module example.com/my-service \
  --components rest,agent-harness
```

Start `claude` in the project and describe a feature. `agent-harness` is an
alias of the `agent-harness-claude-code` component. Installation preserves
existing files and reports any collisions. For the workflow, the optional commit
gate and updating an older project, see the
[generated project guide](scaffold/base/README.md#agent-harness-kit).

The [workflow evals](evals/workflow/README.md) run the four steps with a real
Claude Code session. The DDD evals cover the agent roles:
[exploration](evals/project-explorer/README.md),
[implementation](evals/project-implementer/README.md), [review](evals/project-reviewer/README.md).

### Order frontend

The options `frontend`, `frontend-react`, and `frontend-vue` build
client-rendered SPAs with vanilla TypeScript, React, and Vue respectively.
In the default skeleton they show a static intro page and call no API. With
`--example order` they are Order SPAs that use the generated TypeScript SDK for
same-origin REST requests; the rest of this section describes that variant.
In a skeleton project the frontend server reads `FRONTEND_API` instead of
`FRONTEND_ORDER_API`.

In a generated project with `rest` and `frontend-react`, start
`go run ./cmd/server rest` in one terminal.
In another terminal, build and serve the SPA:

```bash
make frontend-react
go run ./cmd/server frontend-react -conf ./configs
```

Build with Node.js 22.18 or later. Go serves `web/frontend-react/dist/` at
`http://127.0.0.1:3000` and proxies `/v1/` to `http://127.0.0.1:8000`.
Use `frontend` or `frontend-vue` in both commands for the other variants.
Run these commands in a generated or materialized Order project (see
[Work on the template](#work-on-the-template)).

Set `FRONTEND_ADDR` to change the frontend listener, `FRONTEND_ORDER_API`
to point to another REST backend, or `FRONTEND_DIST` to point Go to the
deployed directory containing `index.html`. The deployed frontend needs
the Go process and the build directory.
Run `make test-frontend` to run the Vitest tests of each installed SPA.
Run `make lint-frontend` to check API usage across the SPAs. Route Order API
calls through `web/orders.ts`, which uses the generated SDK. SPA builds use the
committed SDK. After changing the REST contract, run `make client-ts` and commit
the generated OpenAPI and SDK changes. The Frontend contract CI job checks that
both outputs match a fresh generation. The CLI includes this workflow when
installing any frontend component. In frontend-only projects, the workflow runs
lint against the bundled SDK. SDK regeneration runs when the REST component is
installed.

#### Build the SPA image

Choose `--target frontend-react` or `--target frontend-vue`. Docker builds the
selected app in a Node.js stage and copies its static bundle into the Go image.
The image starts the selected frontend on port `3000`.

```bash
docker build --target frontend-react -t order-react .
docker run --rm -p 3000:3000 \
  --add-host host.docker.internal:host-gateway \
  -e FRONTEND_ORDER_API=http://host.docker.internal:8000 order-react
```

This example uses the REST API running on the host. For a REST container on
the same Docker network, set `FRONTEND_ORDER_API` to its service URL.
The default Docker build produces the API and worker image.

### Run the boilerplate smoke test

```bash
make smoke-boilerplate
```

Run this from the template repository with Docker Compose v2.20.0 or newer
and Buf on your PATH. The suite builds the CLI and generates five projects.

- The skeleton case generates the default project with `rest`, `grpc`,
  `consumer`, and `worker`, checks that it has no Order files, and runs
  `go build ./...` and `go test ./...` in it. It needs no Docker; run it alone
  with `go test -tags boilerplate_e2e -run '^TestSmokeSkeleton$' ./internal/project`.
- The skeleton React case starts the default `rest` and `frontend-react`
  project with Compose and checks that the bundle is the intro page.
- The delivery case uses `--example order` with `rest` only and checks that an
  order is saved with its `PLACED` event in the outbox. It then adds `consumer`
  and `worker`, places the next order, and follows its event from the MySQL
  outbox through Kafka to the `OrderFulfillment` workflow until the order is
  `FULFILLED`, with the original REST trace ID.
- The React and Vue cases use `--example order` and each run `docker compose up --build` with the
  generated configuration. They check that Compose starts the selected frontend,
  REST and MySQL, and verify the static bundle, a deep link to an order page,
  and the order and inventory calls through the frontend's internal REST proxy.

Each case uses an isolated Compose project with loopback ports. The suite
stops the processes and removes the test containers and MySQL volumes.
A failure prints the process and container logs.

## Work on the template

This repository is the CLI. Its Go code lives in `main.go` and `internal/`,
and nothing it renders; the templates are under `scaffold/` and are
embedded into the binary.

```text
main.go go.mod go.sum         CLI entrypoint; go.mod/go.sum pin every generated project
internal/cli/                 Command-line parsing and prompts
internal/project/             The generator (render, add, update) and its tests
internal/tools/               tools.go: keeps go.mod pinning what the templates import
scaffold/embed.go             Embeds base, examples/order and agent-harness
scaffold/base/                Project skeleton: what `new` renders without --example
scaffold/examples/order/      Example overlay, applied only by --example order
scaffold/agent-harness/       Agent Harness Kit sources
scripts/                      Template tools: harness_examples, example_order
demos/                        Dormant operations demos, still Todo-era (Kubernetes, observability, Keycloak)
evals/                        Agent Harness Kit evals
docs/                         CLI guide (Vietnamese), specs and plans
```

`scaffold/base/` holds each skeleton file at its path in a generated
project. Its Go files end in `.go.tmpl`, tests and `wire_gen.go` included,
so the CLI module never compiles them; they build and test only in a
generated project. The Order example in
[`scaffold/examples/order/`](scaffold/examples/order/README.md) is an overlay
on that tree: a file there replaces or adds the base file at the same
logical path.

The root Makefile has no `api`, `config` or `generate` target. These run in
a generated project.

| Target | What it does |
| --- | --- |
| `make test` | `go vet ./...` and `go test ./...` for the CLI. Without `-short` the tests generate projects and check archtest, drift and the docs. |
| `make test-skeleton` | Generates an example-none project with every component into a temporary directory (or `DIR=<new dir>`) and runs `go vet ./...` and `go test ./...` there, skeleton tests included. |
| `make skeleton-generated` | Regenerates `scaffold/base`'s `internal/conf/conf.pb.go.tmpl` and `cmd/server/components/*/wire_gen.go.tmpl` in a generated project and copies them back. |
| `make example-order` | Materializes the Order project (see below). |
| `make harness-examples` | Regenerates the Order reference examples of the agent harness. |
| `make cli` | Builds `bin/go-fullstack`. |

### Change the skeleton

Edit the file under `scaffold/base/` (Go code as `.go.tmpl`, imports with
the template module `github.com/viktorngo/go-fullstack`), then check it in
a generated project:

```bash
make test-skeleton                     # into a new temporary directory
make test-skeleton DIR=../skeleton     # or keep the project for inspection
```

After changing `internal/conf/conf.proto`, a Wire injector or a provider
set, refresh the generated copies and review the diff:

```bash
make skeleton-generated
git diff scaffold/base
```

Some base files are example-free copies of an overlay file;
`internal/project/skeleton_drift_test.go` fails until both sides agree or its rules list the
difference. CI job `skeleton` runs `make test-skeleton` on every push and
pull request.

### Change the Order example

Materialize the Order project, work in it, and copy the changed files back
into the overlay:

```bash
make example-order                      # into a new temporary directory
make example-order DIR=../order-work    # or into a directory that does not exist yet
```

`make example-order` runs `go run ./scripts example_order materialize <dir>`,
which calls `go-fullstack new --example order` with `rest`, `grpc`,
`consumer`, `worker`, `oauth2`, `cronjob`, `frontend`, `frontend-react` and
`frontend-vue` and the template module, so import paths match the overlay.
Regenerate there with `make api`, `make generate` and `make client-ts`.

Copy back only example files. A changed file that already exists in
`scaffold/examples/order/`, or a new Order-only file, goes to the same logical
path there, adding `.tmpl` to Go files. Files the CLI moves keep their
template path in the overlay: a project's root `openapi.yaml` and
`openapi.go` come from `internal/openapi/`, and its `buf.api.yaml` from the
overlay root. Make a change to a shared file, one that exists only in
`scaffold/base/`, there. Never copy it into the overlay: the generated copy
already has the service-name tokens substituted, and an overlay copy would
shadow the base file in every Order project. After changing a file used by
the harness examples, run `make harness-examples`.

CI job `example-order` materializes the same project and runs `go vet`,
`go test ./...` with MySQL for the migration and outbox tests, Ent and Wire drift checks,
a check that the overlay's copies of the generated protobuf code and
`openapi.yaml` match a fresh generation, the lint, tests and build of all three
SPAs, and the
OpenAPI and TypeScript SDK drift check. Rendered Go is gofmt-formatted by
the CLI itself; `TestOverlayGoIsFormatted` keeps the overlay's `.go.tmpl`
sources gofmt-clean.

### Dormant demo entry points

These demos still describe the removed Todo example and have not caught up
with the Order API. The Todo-era tests they ran were deleted with the Todo
code, so their scripts fail fast with a message.

| Entry point | State |
| --- | --- |
| `make smoke-observability` | Exits with a message. Its Todo-era suite (`observability_e2e`) was removed with the Todo example. |
| `demos/deploy/kubernetes/verify-rollout.sh` | Exits with a message. Its Todo-era gRPC probe (`rollout_probe`) was removed with the Todo example. |
| `demos/examples/keycloak/smoke.sh` | Exits with a message. `TestKeycloakOAuth2` (`keycloak_e2e`) was removed with the Todo example, and `todo-realm.json` still defines the Todo scopes and audience. |
| `demos/deploy/kubernetes/STAGING-CHECKLIST.md` | Still a Todo release checklist; its `SyncTodos` smoke test no longer exists. |
| `demos/deploy/kubernetes/`, `demos/deploy/observability/` manifests, alerts, dashboard | Unchanged and Todo-specific (`todo-api`, `todo-worker`, `todo.events`, `todo_*` metrics). The Order example uses `order.events` and `order.*` metric names. |
| [Todo stack](#todo-stack) and [Observability playground](#observability-playground) | Describe the Todo-era Compose model of `scaffold/base/compose.yaml`, the CLI's template. The repository has no runnable stack; a generated project gets the services of its components, without the observability service, and its README lists them. |

## Order example reference

The sections below describe the Order example. Run their commands in a
materialized Order project (`make example-order`) or in a project created
with `--example order`, not in this repository. The generated project's
README lists the components, ports, scopes and settings.

## What Is Included

- Kratos HTTP and gRPC server setup.
- Protobuf APIs for orders and inventory, with generated Go code.
- OpenAPI generation.
- Wire-based dependency injection.
- Layered `service`, `biz`, and `data` packages.
- An order lifecycle (`PENDING`, `RESERVED`, `PAID`, `FULFILLED`,
  `CANCELLED`) with stock reservations and optimistic locking.
- An Ent repository backed by MySQL, with a transactional outbox for order
  events.
- A Kafka consumer that starts the `OrderFulfillment` Temporal workflow, and a
  cronjob that expires stale `PENDING` orders.
- Unit tests for the `biz`, `service`, and `data` layers.
- A gRPC server-streaming RPC (`WatchOrder`).

## Project Layout

Layout of a generated Order project:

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

## API Template Practices

The Order API demonstrates common conventions for Kratos projects:

- Resource-oriented methods: create, get, and list, plus the custom methods
  cancel and pay. Inventory items have list, get, and adjust.
- HTTP annotations with `google.api.http`.
- Required fields with `google.api.field_behavior`.
- List requests with `page_size`, `page_token`, `filter`, and `order_by`.
- Pagination with `go.einride.tech/aip/pagination`.
- Typed error reasons in `error_reason.proto`.
- A gRPC server-streaming RPC; it has no HTTP binding, so HTTP clients poll
  `GetOrder`.

Orders are never updated or deleted, so the example has no field-mask update,
no delete, and no bidirectional stream. The agent harness pattern map lists
these gaps. The Ent repository translates parsed filters and ordering into
SQL. Lists default to 20 items per page and cap requests at 100.

## Development Commands

Install generators:

```bash
make init
```

Regenerate Go protobuf bindings, the gRPC client, HTTP handlers, and OpenAPI:

```bash
make api
```

Use `v1.NewOrderServiceClient(conn)` with a gRPC connection in Go.
To regenerate the TypeScript REST SDK as well, run `make client-ts` with
Node.js 22.18 or later. It uses `openapi.yaml` and writes to
`clients/typescript/generated/`. The SDK covers the five order operations
with an HTTP binding and the three inventory operations.

```ts
import { orderServiceListOrders } from './clients/typescript/generated/index.js';

const { data } = await orderServiceListOrders({
  baseUrl: 'http://127.0.0.1:8000',
  query: { pageSize: 20 },
  throwOnError: true,
});
```

Regenerate config protobufs:

```bash
make config
```

Run all generation steps, Wire, and module cleanup:

```bash
make all
```

Build:

```bash
make build
```

Test:

```bash
go test ./...
```

## Run Locally

Every mode that uses MySQL needs a running MySQL 8.4 server and an existing
database. Set `KRATOS_DATABASE_SOURCE` to your MySQL DSN with
`parseTime=true`. The sample config points to the `test` database on
`127.0.0.1:3306`. Install the Atlas CLI, then run the migration command from
the project root with a MySQL URL for the migration account. The account needs
permission to create and modify the application tables and maintain
`atlas_schema_revisions`.

```bash
export ATLAS_DATABASE_URL='mysql://root:root@127.0.0.1:3306/test'
go run ./cmd/server migrate
```

Docker Compose builds Atlas into the backend image and runs `./server migrate`
in a one-shot service. The other modes wait for it to succeed.

### Change the Order schema

Edit `internal/data/ent/schema/` and regenerate the Ent Go code. Use the standard
Atlas CLI for its `ent://` schema loader. It computes the SQL diff against the
committed history using a disposable MySQL 8.4 database. Review and commit the
new SQL file and `atlas.sum` together. The runtime image uses Atlas Community
1.4.0 to apply the checked-in SQL.

```bash
go generate ./internal/data/ent
atlas migrate diff add_order_field --env ent
```

The history starts with one migration that creates `inventory_items`,
`orders`, `order_lines`, `stock_reservations`, and `outbox`. For a database
that already has a matching schema, `go run ./cmd/server migrate -baseline <version>`
marks it at that version before applying the pending migrations.

### Start the modes

Each runtime component is a mode of `cmd/server`. The consumer also needs
Kafka with the `order.events` and `order.events.dlq` topics, and the worker
needs Temporal (`temporal server start-dev`).

```bash
go run ./cmd/server rest -conf ./configs
go run ./cmd/server consumer -conf ./configs
go run ./cmd/server worker -conf ./configs
```

Each mode has its own health port; the generated README lists them.

### Readiness, shutdown, and outbox deployment

Use the health port for Kubernetes HTTP probes. `/livez` checks that the
process responds. `/readyz` checks the order and outbox schemas in MySQL. The
consumer also checks Kafka, and the worker checks Temporal.

On SIGTERM, readiness changes to unavailable and the transports drain within
`server.stop_timeout` (15 seconds by default). HTTP WebSockets are closed
and their handler contexts canceled. Allow at least 25 seconds for pod
termination with the default configuration, including teardown and telemetry
flush. Compose uses the same grace period.

Apply the Atlas migration history in `deploy/migrations/`
([template source](scaffold/examples/order/deploy/migrations)) before deploying a new
release. Keep `data.database.auto_migrate` disabled so app startup uses
the migrated schema, and keep `data.database.debug` disabled in production.
Every order change commits the order and its event in one transaction. The
consumer publishes the pending event to Kafka and deletes the row after
acknowledgement. When Kafka is unavailable, writes still queue events durably
if MySQL is ready. Delivery is at-least-once. The `event-id` record header
stays the same on retries, the key is the order ID, and the `event-sequence`
header records the outbox order. Pending records for an order are claimed in
order. Consumers must tolerate duplicates; the workflow ID is the order ID,
so a redelivered `PLACED` event does not start a second workflow.

## OpenTelemetry for production

- **Traces** use W3C Trace Context and Baggage. With REST or gRPC, Kafka, and
  Temporal enabled, a single trace follows an order from the API through the
  MySQL outbox, Kafka, and the Temporal workflow and activity. gRPC streaming
  calls are traced for the lifetime of the stream.
- **Metrics** track operation duration and outcomes, Kafka consumer lag and
  dead-letter writes, and the age of pending outbox events.
- **Logs** are structured and carry trace and span IDs for instrumented
  operations, so you can find the logs for a specific request or event.

Set `OTEL_EXPORTER_OTLP_ENDPOINT` to your OpenTelemetry Collector's OTLP/gRPC
endpoint to export all three signals. Set `OTEL_SERVICE_NAME` and
`OTEL_RESOURCE_ATTRIBUTES` to identify the service and deployment environment.
The SDK batches traces and logs, exports metrics periodically, and flushes
telemetry on graceful shutdown.

The Compose playground includes Grafana with Tempo, Loki, and Prometheus.
The Kubernetes guide covers configuration of the Collector endpoint and
backlog alerts for your deployment. [Local observability playground](#observability-playground)
· [Kubernetes deployment guide](demos/deploy/kubernetes/README.md)

## Kubernetes

The [Kubernetes deployment guide](demos/deploy/kubernetes/README.md) covers
the migration Job, API and worker Deployments, and the rolling-update test.

Use the [staging handoff checklist](demos/deploy/kubernetes/STAGING-CHECKLIST.md)
to verify gRPC Ingress, rollback, and alert delivery before the production canary.

## Docker

The Todo stack and observability playground below describe the CLI's
Compose template (`scaffold/base/compose.yaml`) and `make smoke-observability`
as they were for the removed Todo example. Both are dormant and have not
caught up with the Order API; see
[Dormant demo entry points](#dormant-demo-entry-points).
In a generated project, `docker compose up --build` starts the services of
its components; the project README lists them.

### Todo stack

Start the stack with the React frontend by default.

```bash
docker compose up --build
```

Set `TODO_FRONTEND=vue` to build and run the Vue frontend.

```bash
TODO_FRONTEND=vue docker compose up --build
```

Open the [Todo frontend](http://localhost:3001). Go serves the SPA and proxies
its REST requests to `http://api:8000` on the Compose network. Set
`TODO_FRONTEND_PORT` to change the published frontend port.

### Observability playground

The stack also runs the worker, MySQL, Kafka Native, Temporal, and Grafana
OpenTelemetry. Use Docker Compose v2 or later. The `kafka-topics` job
uses `kafkactl` to initialize `todo.events` and `todo.events.dlq`.

Run all six smoke cases with one command.

```bash
make smoke-observability
```

The target starts any missing services, waits for readiness, and uses the
ports published by Compose. It leaves the stack running and prints the
Grafana URL even when a test fails. On macOS or a Linux desktop with `xdg-open`,
it also opens the dashboard in your browser.

The test sends a W3C `traceparent` with each HTTP or gRPC request. A valid
`CreateTodo` is relayed from the outbox to Kafka and triggers a Temporal reminder after two
seconds. The test checks the parent chain in Tempo and matches each API, Kafka,
and Temporal activity span to its Loki log and Prometheus exemplar. It also
checks that an HTTP request with an empty title produces an error log and
exemplar.

The `SyncTodos` case opens a bidirectional gRPC stream and creates a Todo
while the worker is stopped. It verifies that MySQL stores `todo.created`
with the stream's `traceparent`. After restarting the worker, it checks the
trace through Kafka and Temporal and matches the stream, Kafka handler, and
activity spans with their Loki logs and Prometheus exemplars. It also confirms
that the workflow and activity completed, the outbox row was removed, and its
oldest pending age returned to zero.

The suite starts a reminder with an invalid Todo ID to verify the non-retryable
Temporal activity failure. It also temporarily overrides the worker's scheduler
queue to trigger three Kafka retries and a write to `todo.events.dlq`. Both
cases match the failed span to its Loki log and Prometheus error exemplar. The
Kafka case reads the DLQ record and matches its `traceparent` to the publish
span. It verifies lag during retries, the DLQ counter, the lag returning to
zero after commit, and the firing DLQ alert. Test cleanup restores the worker
with the base Compose configuration even after assertion failures. The HTTP
and gRPC checks run afterward.
Run one smoke suite at a time on the dedicated playground, with other producers
idle throughout. A full run adds four Todo records, a DLQ record,
and workflow history for the test executions.

Open the [Todo observability dashboard](http://localhost:3000/d/todo-observability/todo-observability).
The operations panel shows counts by stage and outcome, and the latency panel
shows p95 over one minute. Paste a trace ID printed by the test into **Trace ID**
to filter the logs and show its waterfall. Open a log's details or click a
Prometheus exemplar to jump to Tempo. Re-run the test to generate more samples.
Use the [Temporal UI](http://localhost:8233) to inspect the reminder workflow.

Server middleware measures HTTP and unary gRPC requests. Shared interceptors
measure the lifetime of each gRPC stream (`grpc_stream`) and each Temporal
activity attempt (`temporal`). Kafka measures record processing across retries.
The dashboard aggregates the histogram series by stage and outcome, with
sampled exemplars linking measurements to individual traces.

Compose binds HTTP, gRPC, Grafana, and the Temporal UI to loopback. Override their
ports using `TODO_HTTP_PORT`, `TODO_GRPC_PORT`, `TODO_GRAFANA_PORT`, and
`TODO_TEMPORAL_UI_PORT`. Export the same values if running `go test` directly.
`docker compose down` stops the playground and retains the MySQL volume.

### Backlog alerts

The Compose Prometheus loads [the Todo alert rules](demos/deploy/observability/alerts.yaml).
They have not caught up with the Order API: the Order example exports the
same instruments as `order.kafka.consumer.lag`, `order.kafka.dlq.messages`,
`order.kafka.dlq.last.published.timestamp`, and
`order.outbox.oldest.pending.age`.

| Prometheus metric | Alert condition |
| --- | --- |
| `todo_kafka_consumer_lag` | More than 1,000 offsets behind per group and topic for 5 minutes |
| `todo_kafka_dlq_messages_total`, `todo_kafka_dlq_last_published_timestamp_seconds` | Any broker-acknowledged DLQ write in the last 10 minutes |
| `todo_outbox_oldest_pending_age_seconds` | Oldest pending event older than 5 minutes for 5 minutes |

Kafka lag uses broker offsets, including retained records on partitions with
no commit. Workers publish the group-wide gauge, so the alert takes the maximum
across replicas. Without a running worker, there are no fresh lag samples.
Both modes report the outbox age from the event's immutable UUIDv7 timestamp,
including events waiting for retry. An empty outbox reports zero.

Query `ALERTS` in Grafana Explore to see pending and firing alerts. Compose
evaluates the rules locally. To deliver notifications, load the rules into the
deployment's Prometheus and configure the receiving route in Alertmanager.
For an existing playground, apply the new mounts and rebuild the application
with `docker compose up -d --build --wait` before rerunning the smoke suite.

### Standalone image

```bash
docker build -t <your-image-name> .
docker run --rm -p 8000:8000 -p 9000:9000 \
  -v </path/to/your/configs>:/data/conf \
  <your-image-name>

# same image, worker process
docker run --rm -v </path/to/your/configs>:/data/conf \
  <your-image-name> ./server worker -conf /data/conf
```
