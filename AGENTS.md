# Repository Guidelines

This repository is the `go-fullstack` CLI and the full-stack service template it
renders. This file owns the repository layout and the layering contract
agents must follow when changing the template.

## Repository layout

```
main.go                  The CLI entrypoint: embeds go.mod/go.sum (which
                         pin every generated project) and calls cli.Run.
internal/cli/            Command-line parsing and interactive prompts.
internal/project/        The generator: render, add, update, lock and
                         transaction, compose, Swagger; its tests (skeleton,
                         overlay, drift, docs, smoke) run from the repo root
                         found by walking up to go.mod.
internal/tools/          tools.go (build tag `tools`) blank-imports what the
                         templates use so `go mod tidy` keeps those pins.
scaffold/embed.go        Package scaffold: embeds base, database, frontend,
                         examples/order and agent-harness for internal/project.
scaffold/base/           The project skeleton: the files `go-fullstack new`
                         renders without `--example`, at their path in a
                         generated project. Go files end in `.go.tmpl`.
scaffold/database/       The files that differ between databases (mysql,
                         postgres, none), laid over scaffold/base.
scaffold/frontend/       The SPA of each framework (react, vue, vanilla), laid
                         out like `web/` in a generated project.
scaffold/examples/order/ Example overlay for `--example order`: the Order
                         example (orders, inventory, outbox, consumer,
                         workflow, cronjob, SPA).
scaffold/agent-harness/  Agent Harness Kit sources (Claude Code).
scripts/                 Template tools: harness_examples, example_order.
                         Never rendered into a project.
evals/                   Agent Harness Kit evals.
docs/                    User and maintainer guides.
```

The root is not a generated project: it has no `api/` or `cmd/`, its
`internal/` holds only the CLI, and `make api`, `make config` and
`make generate` do not exist here. The
skeleton's Go code ends in `.go.tmpl` so the CLI module never compiles it;
it builds and tests only inside a generated project.

### Change the skeleton (`scaffold/base`)

1. Edit the `.go.tmpl` (or other) file under `scaffold/base/` at the path it
   has in a generated project. Write imports with the template module
   `github.com/viktorngo/go-fullstack`; the CLI rewrites it.
2. Run `make test-skeleton` (or `make test-skeleton DIR=<new dir>` to keep
   the project). It generates an example-none project with every component
   and runs `go vet ./...` and `go test ./...` in it, skeleton tests
   included. Its database is MySQL; choose another with `DATABASE=postgres`
   or `DATABASE=none`. `go test ./...` at the root (without `-short`) also generates
   projects and checks archtest, drift and docs.
3. If the change affects generated code (`internal/conf/conf.proto`, a Wire
   injector or provider set), run `make skeleton-generated`. It generates a
   project with the template module, runs `make config generate` there and
   copies `internal/conf/conf.pb.go` and
   `cmd/server/components/*/wire_gen.go` back as `.go.tmpl`. Never edit
   those files by hand.
4. Some base files are example-free copies of an overlay file (for example
   `cmd/server/components/rest/wire.go`).
   `internal/project/skeleton_drift_test.go` fails
   while the two differ outside the differences its rules list, so change
   both sides together or update the rule.

### Change the database files (`scaffold/database`)

A skeleton uses MySQL, PostgreSQL or no database (`new --database`, `database`
in `.boilerplate.json`). A file is read from these layers, a later one winning
over an earlier one:

1. `scaffold/base`.
2. `scaffold/database/<mysql|postgres|none>`: whole files that differ, such as
   `atlas.hcl` and `configs/database.yaml`. A project that needs no database
   reads `none`.
3. `scaffold/examples/order`, with `--example order` only. Order supports only
   MySQL.

A shared file that differs in a few lines (`README.md`, `Makefile`,
`.gitlab-ci.yml`, `deploy/kubernetes/`) stays in `scaffold/base` and marks them:

```
# @database mysql postgres
lines for these databases
# @end
```

In Markdown the markers are `<!-- @database mysql -->` and `<!-- @end -->`.
Blocks do not nest, and the CLI drops the marker lines. After a change here, run
`make test-skeleton` with each `DATABASE`.

`TestRootTreeHasNoOrder` and `TestRootTreeHasNoTodo` scan the tracked files
of `scaffold/base`, `scaffold/database` and `scaffold/frontend`
(`rootTreeDirs`): no file there may
mention the Order domain, and only the files in `rootTodoExempt`
(`scaffold/base/compose.yaml`, the Compose template `renderComposeFor`
rewrites) may mention todo.

### Change the frontend (`web/`)

A project has one frontend, and its `web/` is read from four directories, a
later one winning over an earlier one (`frontendLayers` in
`internal/project/scaffold.go`):

1. `scaffold/base/web`: shared by every framework.
2. `scaffold/frontend/<react|vue|vanilla>`: the framework's app, with its
   `package.json` and lock.
3. `scaffold/examples/order/web`: the Order code shared by every framework.
4. `scaffold/examples/order/frontend/<react|vue|vanilla>`: the Order pages of
   the framework.

Edit and test it in a generated project (`make test-skeleton FRONTEND=vue
DIR=<new dir>` or `make example-order FRONTEND=vue DIR=<new dir>`, then `make
lint-frontend test-frontend frontend` there) and copy each file back to the
directory it came from. The first two directories may not mention Order or todo.

### Change the Order example (`scaffold/examples/order`)

The Order example is an overlay: a file there replaces or adds the
`scaffold/base` file at the same logical path when the CLI runs with
`--example order`. Go files carry a `.tmpl` suffix (`x.go.tmpl`) like the
base. Conventions are in `scaffold/examples/order/README.md`.

1. `make example-order` (or `make example-order DIR=<new dir>`) materializes
   the full Order project with every backend component (`rest`, `grpc`,
   `consumer`, `worker`, `oauth2`, `cronjob`), one frontend and the template
   module. The frontend is React; choose another with `FRONTEND=vue` or
   `FRONTEND=vanilla`.
2. Edit, regenerate (`make api`, `make generate`, `make client-ts`) and test
   in that generated project.
3. Copy back only example files: a changed file that already exists in the
   overlay, or a new Order-only file, goes to its logical path in the overlay,
   adding `.tmpl` to Go files. A change to a shared file (one that exists
   only in `scaffold/base`) is made in `scaffold/base` itself, never copied
   into the overlay: an overlay copy would shadow the base file for every
   Order project. If a file listed in `scripts/harness_examples.go` changed,
   run `make harness-examples`.

CI job `example-order` materializes the same project with React and runs vet,
tests (MySQL outbox included), Ent/Wire drift and that the overlay's copies of
the generated protobuf code and `openapi.yaml` match a fresh generation. CI job
`frontend` materializes it for each framework and runs the lint, tests and build
of the SPA and the TypeScript SDK drift check. CI job `skeleton` runs `make
test-skeleton` once per database and applies the migrations to a real MySQL or
PostgreSQL. The CLI gofmt-formats rendered Go; `TestOverlayGoIsFormatted`
keeps the overlay's `.go.tmpl` sources gofmt-clean.

## Generated project structure

The rest of this file is the contract for code in a generated project, so
its paths are project paths: `api/...` is `scaffold/base/api/...` (or the
overlay's `api/...`) in this repository, `internal/...` is
`scaffold/base/internal/...`, and so on.

```
api/<domain>/<version>/   Proto sources and generated stubs. Public contract.
cmd/<app>/                Entrypoint, Wire injectors, main.go. `cmd/server`
                          runs one process per mode (`rest`, `grpc`,
                          `consumer`, `worker`, `cronjob`, a frontend), each
                          with its own Wire injector under
                          `cmd/server/components/<mode>`.
configs/                  Runtime config (config.yaml). No secrets.
internal/conf/            Config proto; generated by `make config`.
internal/server/          HTTP/gRPC/Kafka/Temporal server wiring.
internal/transport/       Kratos transport.Server adapters for Kafka
                          (franz-go) and Temporal. No business logic.
internal/service/         Transport adapters; one file per resource.
internal/biz/             Domain models, usecases, repo interfaces, errors.
internal/data/            Repo implementations and storage clients.
```

## Layering & dependency rules

Three model shapes flow through three layers. `biz` owns the DO, `data`
owns the PO; `service` is a pass-through that converts at its boundary.

```
   client ──► DTO ──► service ──► DO ──► biz ──► DO ──► data ──► PO ──► storage
                                  ▲                ▲
                                  │ declares       │ implements
                                  └─── repo IF ────┘

   DTO  Data Transfer Object — proto request / response.
   DO   Domain Object        — pure biz model, no proto, no storage tags.
   PO   Persistent Object    — storage shape, owned by `data`.
```

| Layer   | Owns | Speaks at boundary | Never speaks            |
|---------|------|--------------------|-------------------------|
| service | —    | DTO ↔ DO          | PO, storage client      |
| biz     | DO   | DO                 | DTO, PO, storage client |
| data    | PO   | DO ↔ PO           | DTO                     |

- `service` imports `api/...` (DTO) and `biz` (DO). Never `data`.
- `biz` imports `api/...` only for error reason enums. Never `service`,
  never `data`. The repo interface declared here is the inversion seam.
- `data` imports `biz` to implement the repo interface. Never `service`,
  never DTOs.
- `cmd` is the only place that wires all layers via Wire. A new process is
  a new mode in `cmd/server/components/<mode>` with its own injector and
  root provider (`new<Mode>App`), not a new `cmd/` directory.

A change crossing these arrows the wrong way is a layering bug; fix the
design rather than add the import.

### Layer responsibilities

**service (DTO ↔ DO)**

- `convert<Resource>` parses an incoming proto into a DO. The reverse
  direction is built inline at the return site; the reply type is
  whatever the proto declares — usually the resource itself
  (`return &v1.<Resource>{...}, nil`), sometimes a list wrapper
  (`*v1.<Resources>Set`), or `&emptypb.Empty{}` for deletes. Inlining
  keeps each handler self-contained.
- Embed `Unimplemented<Resource>ServiceServer`.
- Parse AIP list requests via `filtering` / `ordering` / `pagination`;
  apply `fieldmask.Update` for partial updates.
- Validate request inputs at the service boundary before delegating to the
  usecase.
- Return `biz` errors. No business rules, no storage access, no PO.

**biz (DO only)**

- Owns the DO (`type <Resource> struct` — no proto, no storage tags),
  the usecase, and the repo interface (`type <Resource>Repo interface`).
- Owns typed errors built with `errors.NotFound` / `errors.BadRequest`
  plus the API error reason enum.
- Owns `ListOption` helpers — `ListFilter`, `ListOrderBy`, `ListOffset`,
  `ListLimit` — so callers compose queries without leaking storage
  primitives.

**data (DO ↔ PO)**

- _Repo shape_: implement `biz.<Resource>Repo`. The constructor returns
  the interface, never the concrete type:
  `func New<Resource>Repo(d *Data) biz.<Resource>Repo`.
- _PO and conversion_: define a PO when the storage shape diverges from
  the DO. PO types stay inside `data`. Use free functions
  `new<Resource>` (DO → PO, write) and `toBiz` (PO → DO, read).
  Driver-specific builder types never leave `data`.
- _Shared clients_: `*Data` (declared in `internal/data/data.go`) holds
  long-lived storage clients. Repos receive `*Data` and never construct
  their own clients.
- _Querying_: translate `ListOptions.Filter` and `ListOptions.OrderBy`
  into the storage driver's query language inside the repo.
- _Errors_: map driver errors to `biz` typed errors so callers above
  never branch on the driver.

**server**

- Construct HTTP/gRPC/Kafka/Temporal servers, apply middleware, register
  services, topic handlers, workflows and activities. No translation, no
  business logic.

### Messaging & workflows

- _Events_: the schema of a topic is a proto message under `api/` (order
  events in the overlay use `order.v1.OrderEvent`), encoded as binary proto and keyed by
  resource id so one resource's events stay ordered. For a topic, that message
  is the persistent shape: the `data` publisher is the one place in `data`
  allowed to import it, and only to build the record.
- _Producing_: `biz` declares a `<Resource>EventPublisher` interface; `data`
  implements it on the shared producer in `*Data`. Publishing after the DB
  commit is a dual write; use an outbox where losing an event is unacceptable.
- _Consuming_: a consumer handler lives in `service`
  (`<Resource>EventHandler`) and plays the role a gRPC handler plays: decode
  DTO → DO, call a usecase. Wrap undecodable or invalid input with
  `kafka.Permanent` so it is dead-lettered without retries. Handlers must be
  idempotent; delivery is at-least-once.
- _Tracing_: one W3C trace spans HTTP/gRPC → Kafka → consumer → Temporal.
  `cmd/server` installs the global propagator and tracer provider before
  Wire runs; the Kratos `tracing.Server` middleware, the kotel hooks and the
  Temporal OpenTelemetry interceptor continue it. Always pass the incoming
  `ctx` down (usecase → publisher / workflow starter); a fresh
  `context.Background()` breaks the trace. Each library keeps its own
  logging and metrics.
- _Workflows_: workflow functions and activity structs live in `service`;
  activities only adapt arguments and call usecases. Workflow code stays
  deterministic. `biz` declares the starter interface and owns the workflow
  name; `data` starts workflows with the shared Temporal client, using an id
  derived from the business key so re-delivered events do not start
  duplicates.

### Add-a-resource checklist

1. **DTO**: define `Create<Resource>` / `Get<Resource>` /
   `List<Resources>` / `Update<Resource>` / `Delete<Resource>` in
   `api/<domain>/<version>/`, then `make api`.
2. **DO + repo interface**: declare both in `biz`; build the usecase on
   top of the interface.
3. **Repo impl**: implement in `data` returning `biz.<Resource>Repo`;
   add a PO and the matching conversion helpers when storage shape
   diverges from DO.
4. **Wiring**: register the repo constructor in `data.ProviderSet`, the
   usecase in `biz.ProviderSet`, the service in `service.ProviderSet`;
   register HTTP/gRPC services in `internal/server`.
5. **Regenerate**: `make all` to refresh Wire and `go.mod`.

### Testing seam

Tests live beside the code they cover (`*_test.go`). Test layers in
isolation: service tests fake the usecase, biz tests fake the repo, data
tests exercise repo implementations at the storage boundary.

## Generation & generated files

In a generated project, regenerate via `make api`, `make config`, or
`make all`; never hand-edit `*.pb.go`, `*_grpc.pb.go`, `*_http.pb.go`, or
`wire_gen.go`.

In this repository the generated files are `.tmpl` copies and are never
edited in place either:

- `scaffold/base`: `internal/conf/conf.pb.go.tmpl` and
  `cmd/server/components/*/wire_gen.go.tmpl`. Run `make skeleton-generated`.
- `scaffold/examples/order`: `*.pb.go.tmpl`, Ent code, `wire_gen.go.tmpl`,
  `openapi.yaml`, the TypeScript SDK. Regenerate them in a materialized
  project (`make example-order`) and copy them back into the overlay.

Wire writes `wire_gen.go` gofmt-formatted, imports sorted by path. The
`.tmpl` copies are committed as wire writes them for the template module,
so `make generate` in a project with that module leaves them unchanged. The
CLI rewrites the module path as text and then gofmt-formats every rendered
`.go` file (`formatGo` in `internal/project/scaffold.go`), so a generated project with any
module (for example `example.com/...`) also gets wire's import order and
`make generate` rewrites no `wire_gen.go`. The CI Wire drift check on the
materialized Order project compares bytes.

## Naming & error reasons

- Resource: `<Resource>` (e.g., `Order`); collection RPC:
  `List<Resources>`.
- Types: repo `<Resource>Repo`, usecase `<Resource>Usecase`, service
  `<Resource>Service`. PO types live inside `internal/data/`; pick a
  name that fits the storage driver and convert with
  `new<Resource>(do)` / `toBiz(po)` free functions.
- Error reasons: declared in `api/<domain>/<version>/error_reason.proto`,
  surfaced as `Err<Resource><Cause>` in `biz`.

## Commits & security

- Conventional Commits: `feat:`, `fix:`, `refactor:`, `chore(deps):`,
  `docs:`, `test:`. Regenerated files belong in the same commit as
  their source.
- Never commit real credentials in `scaffold/base/configs/` or the
  overlay's `configs/`.
