# {{MODULE}}

Generated with go-fullstack. This full-stack Go project combines APIs (Kratos), Kafka (franz-go), workflows (Temporal) and a web frontend, depending on the components you install. It keeps protobuf DTOs in `api/`, domain logic in `internal/biz/`, transport adapters in `internal/service/`, and persistence in `internal/data/`. Each backend runtime has its own Wire injector under `cmd/server/components/`.

The project starts without any business resource: `api/` is empty, the usecase,
service and repo sets are empty, and REST serves only health probes and an empty
OpenAPI document. [Quick Start](#quick-start) runs it, and
[Add your first resource](#add-your-first-resource) builds the first API.

- [Quick Start](#quick-start)
- [Manage components](#manage-components)
- [Layering contract](#layering-contract)
- [Before you start](#before-you-start)
- [Add your first resource](#add-your-first-resource)
- [OAuth2 for REST and gRPC](#oauth2-for-rest-and-grpc)
- [GitLab CI](#gitlab-ci)
- [Agent Harness Kit](#agent-harness-kit)
- [Docker Compose configuration](#docker-compose-configuration)
- [Observability](#observability)
- [Kubernetes](#kubernetes)
- [Run components directly](#run-components-directly)
- [License](#license)

## Quick Start

From the project root, start the selected components with Docker Compose
v2.20.0 or newer.

```sh
{{ENV_PREFIX}}_SWAGGER_ENABLED=true docker compose up --build -d
docker compose ps
```

| Component | URL | Port override |
| --- | --- | --- |
| `rest` | [Swagger UI](http://127.0.0.1:8000/api/docs) | `{{ENV_PREFIX}}_HTTP_PORT` |
| `grpc` | `127.0.0.1:9000` | `{{ENV_PREFIX}}_GRPC_PORT` |
| `frontend-react`, `frontend-vue` or `frontend-vanilla` | [Frontend](http://127.0.0.1:3000) | `{{ENV_PREFIX}}_FRONTEND_PORT` |
<!-- @database mysql -->
| MySQL, for `rest`, `grpc`, `consumer` or `worker` | `127.0.0.1:13306` | `{{ENV_PREFIX}}_MYSQL_PORT` |
<!-- @end -->
<!-- @database postgres -->
| PostgreSQL, for `rest`, `grpc`, `consumer` or `worker` | `127.0.0.1:15432` | `{{ENV_PREFIX}}_POSTGRES_PORT` |
<!-- @end -->

The table lists every component this template offers. Only the rows for the
components installed in this project apply; `go-fullstack list` shows them.
A project has one frontend. Whichever it is, the process is called `frontend`:
the server mode (`go run ./cmd/server frontend`), the Compose service and the
port and API variables. To start it without Compose, build the SPA first; see
[Run the frontend](#run-the-frontend).

For `cronjob`, see its output with `docker compose logs cronjob`. Run
`docker compose down` to stop the stack.

## Manage components

```sh
go-fullstack list
go-fullstack add                    # menu: components, then the frontend
go-fullstack add grpc consumer      # select by name
go-fullstack update                  # apply upgrades to installed components
go-fullstack update --dry-run        # preview file changes and conflicts
go run ./cmd/server -h              # show installed runtime modes
go test ./...
```

Run an installed runtime using `go run ./cmd/server <mode>`. If you omit the mode, the project uses the first runtime selected when the project was created, in checklist order. Run modes in separate processes if you need several at once.

After installing a newer CLI, run `go-fullstack update` in the existing project.
The command preserves project edits outside the targeted changes and reports
conflicts before applying an upgrade.

Use `go-fullstack update --dry-run` to see which files would be created or
modified and check for conflicts without writing to the project.

| Mode | Entry point | Local dependencies |
| --- | --- | --- |
<!-- @database mysql postgres -->
| `rest` | HTTP on port 8000, optional Swagger UI at `/api/docs` | The database (Compose) once one is configured |
| `grpc` | gRPC on port 9000 | The database (Compose) once one is configured |
<!-- @end -->
<!-- @database none -->
| `rest` | HTTP on port 8000, optional Swagger UI at `/api/docs` | None |
| `grpc` | gRPC on port 9000 | None |
<!-- @end -->
| `consumer` | Kafka consumer transport; idles until a handler is registered | Kafka |
| `worker` | Temporal worker | Temporal |
| `cronjob` | Runs the sample maintenance usecase once and exits | Schedule externally when needed |
| `frontend` | SPA from `web/` on port 3000; proxies `/v1` to the API | REST backend for API calls |

REST accepts and returns `application/json` in the
[proto3 JSON format](https://protobuf.dev/programming-guides/json/) that
`openapi.yaml` describes: camelCase names, enum names, RFC 3339 timestamps and
64-bit integers as strings. `application/protojson` gives the same format.

## Layering contract

Three model shapes flow through three layers. `biz` owns the domain object
(DO), `data` owns the persistent object (PO), and `service` converts at its
boundary.

```
client -> DTO -> service -> DO -> biz -> DO -> data -> PO -> storage
```

| Layer | Owns | Speaks at its boundary | Never imports |
| --- | --- | --- | --- |
| `internal/service` | nothing | DTO (proto in `api/`) to DO | `internal/data`, storage clients |
| `internal/biz` | DO, usecase, repo interface, typed errors | DO | `internal/service`, `internal/data`, storage clients, DTOs (except error reason enums) |
| `internal/data` | PO, repo implementation, shared clients in `*Data` | DO to PO | `internal/service`, DTOs |

- `biz` declares the `<Resource>Repo` interface; `data` implements it, and its
  constructor returns the interface: `func New<Resource>Repo(d *Data) biz.<Resource>Repo`.
- `service` validates requests, converts DTO to DO, calls the usecase and
  returns `biz` errors. It holds no business rules and no storage access.
- Clients see the reason and message of a typed error. `observability.Server`
  replaces every other error and every 500 with `internal error` (gRPC
  `Internal`) and logs the original, so a message in a typed error must be
  safe to show. A handler that is not generated from a proto gets this only
  when it runs through `ctx.Middleware`.
- `data` maps driver errors to `biz` typed errors and keeps driver types inside
  `internal/data`.
- Pass the incoming `ctx` down every call. Do not create `context.Background()`
  in `service`, `biz` or `data`.
- `cmd/server/components/` is the only place that wires all layers, through Wire.

## Before you start

<!-- @database mysql postgres -->
- **Database in Compose.** When `rest`, `grpc`, `consumer` or `worker` is
  installed, Compose starts the database and passes `KRATOS_DATABASE_DRIVER`
  and `KRATOS_DATABASE_SOURCE` to these modes and to `cronjob`. A process started
  directly opens no database until you set both (see
  [Run components directly](#run-components-directly)).
<!-- @end -->
- **Kafka topics in Compose.** Kafka does not create topics on first use. List
  yours in `KAFKA_TOPICS` (see
  [Docker Compose configuration](#docker-compose-configuration)).
- **Network calls from the SPA.** When a frontend is installed,
  `make lint-frontend` rejects direct `fetch`, `XMLHttpRequest`, `EventSource`,
  `WebSocket` and HTTP client imports in `web/src/`, and inline ESLint comments
  are ignored. Only modules in `web/src/api/` may call the network and import
  the generated SDK; the rest of the SPA calls those modules.
- **Frontend tests.** The SPA has Vitest with jsdom and a first test in
  `web/src/main.test.ts`. Put tests next to the code as `src/**/*.test.ts` (or
  `.tsx`) and run them with `make test-frontend`, or `npm test` in `web/`.
- **API proxy.** The Go frontend server proxies `/v1` and `/v1/` to the URL in
  `FRONTEND_API` (Compose sets it to the `rest` service). Put your REST routes
  under `/v1/` or change `internal/server/spa.go`.
- **TypeScript SDK.** With `rest` and a frontend installed,
  `web/src/api/config.ts` configures an SDK in `web/src/api/generated/`, which
  does not exist yet. Run `make client-ts` after your first proto to generate it.
  The frontend image builds from `web/` alone, so keep every file the SPA
  imports there.

## Add your first resource

Follow the layering contract above. The Agent Harness Kit gives coding agents
the same contract in
`.claude/agent-harness/references/kratos-ddd.md`, and a worked example in
`.claude/agent-harness/references/add-a-resource.md`.

1. **DTO**: create `api/<domain>/<version>/<resource>.proto` and
   `error_reason.proto`, with
   `option go_package = "{{MODULE}}/api/<domain>/<version>;<version>";`.
   Until a proto and the Buf files below exist, `make api` does nothing.
   Add these three files at the project root (the plugin versions match the
   ones `make config` uses), then run `make api`:

   `buf.api.yaml`

   ```yaml
   version: v2
   modules:
     - path: api
   deps:
     - buf.build/googleapis/googleapis
   ```

   `buf.gen.yaml`

   ```yaml
   version: v2
   inputs:
     - directory: api
   plugins:
     - local: ["go", "run", "google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11"]
       out: api
       opt: paths=source_relative
     - local: ["go", "run", "google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2"]
       out: api
       opt: paths=source_relative
     - local: ["go", "run", "github.com/go-kratos/kratos/cmd/protoc-gen-go-http/v3@v3.0.0-20260526000039-30da04b769dc"]
       out: api
       opt: paths=source_relative
     - local: ["go", "run", "github.com/google/gnostic/cmd/protoc-gen-openapi@v0.7.1"]
       out: .
       strategy: all
       opt:
         - fq_schema_naming=true
         - enum_type=string
         - default_response=false
   ```

   `buf.lock` pins the `googleapis` dependency that provides
   `google/api/annotations.proto`. `buf dep update` cannot target
   `buf.api.yaml`, so copy it as is.

   `buf.lock`

   ```yaml
   # Generated by buf. DO NOT EDIT.
   version: v2
   deps:
     - name: buf.build/googleapis/googleapis
       commit: c17df5b2beca46928cc87d5656bd5343
       digest: b5:648a01e0170d4512dea7d564016165decd1ed6e34bef79fe54753e51ad7e27545709ad9157d7551270147d551155c595a2fb0bf5bb33b1c83040ddbce915c604
   ```

   `make api` now writes the Go stubs under `api/` and `openapi.yaml` at the
   project root. **Serve it from Swagger UI**: `openapi.go` at the root holds a
   fixed empty document (`const OpenAPI = "...paths: {}\n"`), so replace the
   whole file with the embed below.

   `openapi.go`

   ```go
   package boilerplate

   import _ "embed"

   // OpenAPI is the generated specification for the REST server.
   //
   //go:embed openapi.yaml
   var OpenAPI string
   ```

   Commit `openapi.yaml` with the stubs; the build embeds it.
2. **DO and repo interface**: declare the domain object, usecase and repo
   interface in `internal/biz/` and register the usecase in `biz.ProviderSet`.
<!-- @database mysql postgres -->
3. **Storage**: `*Data` in `internal/data/data.go` already holds the shared
   database driver, Kafka producer and Temporal client. The project ships
   without Ent so that `make all` works on an empty schema. To add it with
   your first table:
   - create `internal/data/ent/schema/<resource>.go`;
   - create `internal/data/ent/generate.go` with
     `//go:generate go run -mod=mod entgo.io/ent/cmd/ent generate --feature sql/lock ./schema`;
   - run `make generate`, build the `*ent.Client` on top of the driver in
     `NewData`, and implement `biz.<Resource>Repo` in `internal/data/`;
   - create the first migration with `atlas migrate diff <name> --env ent` and
     commit the reviewed SQL and `atlas.sum`; `atlas.hcl`, the Dockerfile stage
     and the Compose service are already there (see
     [Database migrations](#database-migrations));
   - test the repo on the database that `newMigratedDB` in
     `internal/data/migrations_test.go` returns, so it runs on the migrated schema.
   Take the connection of each call from `d.conn(ctx)`, for example
   `ent.NewClient(ent.Driver(d.conn(ctx)))`, so that the repo joins the
   transaction of the caller. Register the repo constructor in
   `data.ProviderSet`. Packages under `internal/data/<sub>/` belong to the `data`
   layer too.
<!-- @end -->
<!-- @database none -->
3. **Storage**: this project has no database. `*Data` in `internal/data/data.go`
   already holds the shared Kafka producer, and `temporal.go` next to it builds
   the Temporal client. Add the client of your store or of another service to
   `*Data`, open and close it in `NewData`, and implement `biz.<Resource>Repo` in
   `internal/data/`. Register the repo constructor in `data.ProviderSet`.
   Packages under `internal/data/<sub>/` belong to the `data` layer too.
<!-- @end -->
4. **Service**: add `internal/service/<resource>.go`, register it in
   `service.ProviderSet`, and register the HTTP and gRPC services in
   `internal/server/`.
5. Run `make all`.

The `rest`, `grpc`, `consumer` and `worker` injectors in
`cmd/server/components/` already pull in the three `ProviderSet`s. The
`cronjob` injector lists its usecase directly and the frontend injector in
`cmd/server/components/spa/` wires only the SPA server, so add constructors to
those two by hand if they need them. Run `make lint-arch` (go-arch-lint, `.go-arch-lint.yml`) to
check layer imports; `go test ./internal/archtest/` checks repo constructors,
context flow and provider sets, and CI runs both.

`biz` and `service` may use only the third-party libraries listed under their
`canUse` in `.go-arch-lint.yml`. To allow a new library, declare it under
`vendors` and add its name to `canUse`. Do not add storage drivers, Kafka or
Temporal clients there; those belong in `internal/data`.

<!-- @database mysql postgres -->
### Aggregates and transactions
<!-- @end -->
<!-- @database none -->
### Aggregates
<!-- @end -->

An aggregate is a group of objects that must be valid together, such as a
document and its lines. Plain reads and CRUD do not need one. When a rule covers
several objects:

- Make one of them the root, and change the others only through its methods in
  `internal/biz`. A method checks the rule, then changes the state; it returns a
  typed error when the change is not allowed. Do not let a usecase or the service
  set the fields.
- Declare one repo per root. It loads and saves the whole aggregate.
- Refer to another aggregate by its ID.
<!-- @database mysql postgres -->
- Guard a save with the version that was read: put it in the `WHERE` clause and
  return a conflict error when no row matches.
<!-- @end -->
<!-- @database none -->
- Guard a save with the version that was read, and return a conflict error when
  the stored version is another one.
<!-- @end -->

<!-- @database mysql postgres -->
When one operation writes through several repos, inject `biz.Transaction` into
the usecase:

```go
err := uc.tx.InTx(ctx, func(ctx context.Context) error {
	if err := uc.accounts.Save(ctx, account); err != nil {
		return err
	}
	return uc.entries.Append(ctx, entry)
})
```

Pass the `ctx` of the function to every call in it: that `ctx` carries the
transaction. Do not call another service or publish to Kafka in the function,
because a rollback cannot undo that; store an event in an outbox table in the
same transaction and publish it from there.

<!-- @end -->
## OAuth2 for REST and gRPC

Select the `oauth2` component when creating a project or run
`go-fullstack add oauth2` in a project with `rest` or `grpc` installed.
OAuth2 is off by default after installation. Configure your authorization
server to issue signed JWT access tokens for this API, then set these
environment variables before starting REST, gRPC, or Docker Compose.
While it is off, each API logs a warning at startup.
The Kubernetes manifests turn it on: an API deployed there does not start until
`deploy/kubernetes/oauth2.yaml` names your authorization server.

| Variable | Value |
| --- | --- |
| `KRATOS_OAUTH2_ENABLED` | `true` |
| `KRATOS_OAUTH2_JWKS_URL` | Trusted HTTPS URL of the issuer's public keys (`jwks_uri`) |
| `KRATOS_OAUTH2_ISSUER` | Exact issuer identifier in the token's `iss` claim |
| `KRATOS_OAUTH2_AUDIENCE` | Audience issued for this API, for example `{{SERVICE_NAME}}-api` |
| `KRATOS_OAUTH2_SIGNING_ALG` | Expected RS, PS, ES, or EdDSA signature algorithm. Defaults to `RS256` |

The API fetches the JWKS at startup and caches the public keys for local
signature verification. It refreshes the JWKS every five minutes and can
refresh on an unknown key ID subject to rate limiting. The token needs a
`typ` header of `at+jwt`, `application/at+jwt` or `JWT`, the matching `iss` and
`aud`, an unexpired `exp`, a `sub`, and a space-separated `scope`. The API also
checks `nbf` when present. ID tokens are of type `JWT` too and are told apart by
their `aud`, which is a client ID, so give the API an audience of its own and
never reuse a client ID. Token validity and scope are checked when a request
or stream starts. Use short-lived access tokens so permission changes take
effect when the token expires.
[JWT Profile for OAuth 2.0 Access Tokens (RFC 9068)](https://www.rfc-editor.org/rfc/rfc9068.html#section-4)

Missing or invalid tokens return HTTP 401 or gRPC `Unauthenticated`.
Insufficient scope returns HTTP 403 or gRPC `PermissionDenied`.
OAuth2-enabled startup fails if the initial JWKS fetch fails. Health probes
remain accessible on a running server. Deploy REST and gRPC behind TLS
before sending tokens outside local development.

### Read the caller in a handler

Map each operation to its scope in `requiredOAuth2Scope`
(`internal/server/oauth2.go`); an operation without a scope is rejected for
every token. After the checks above, the middleware puts the token's `sub` and
scopes in the context of HTTP, gRPC and stream handlers. Read them in
`internal/service`:

```go
caller, ok := CallerFromContext(ctx)
if !ok {
	return nil, errors.Unauthorized("CALLER_REQUIRED", "the request has no authenticated caller")
}
// caller.Subject is the token's sub; caller.HasScope("items.admin") checks a scope.
```

There is no caller while OAuth2 is off, so a handler that needs one must
reject the request as above or choose a development caller itself. Pass
`caller.Subject` to the usecase as an argument: `biz` does not import
`service`. For another claim, add a field to `accessTokenClaims` and to
`Caller` (`internal/service/caller.go`), and set it where the middleware calls
`NewCallerContext`.

## GitLab CI

Commit `.gitlab-ci.yml` and push it to GitLab. All jobs require a runner with
the `docker` tag and support for container images. When a branch has an open
merge request, GitLab runs the checks in the merge request pipeline to avoid
duplicate runs.

| Job | When it runs | Checks |
| --- | --- | --- |
| `go-check` | Every pipeline | `go vet`, tests with the race detector, and a build |
| `arch-lint` | Every pipeline | Layer import rules in `.go-arch-lint.yml` (`make lint-arch` runs the same) |
| `vuln-check` | Every pipeline | Known vulnerabilities that the code calls (`govulncheck`). Only a warning on a merge request |
| `frontend-check` | A frontend is installed | Lint, frontend tests, and a build of the SPA |
| `publish-images` | Default branch and tags, with the GitLab container registry enabled | Builds and pushes images tagged with the Git tag or short commit SHA |

For `publish-images`, configure the Docker executor for Docker-in-Docker with
TLS. Enable privileged mode and share `/certs/client` between the job and the
Docker service.
<!-- @database mysql postgres -->

The pipeline skips tests that need a live database. Run `make test-db` locally
to apply the migrations to a test database.
<!-- @end -->

## Agent Harness Kit

The kit guides Claude Code through this project's structure: development
skills, agent roles and hooks for the Go backend and the TypeScript frontend.
Every new project has it. Start `claude` from the project root. Claude Code
loads the kit from `.claude/` and `CLAUDE.md`; no plugin or flag is needed. Trust
the folder when Claude Code asks, because hooks do not run before that.

`CLAUDE.md` imports the layering contract in
`.claude/agent-harness/instructions/project.md`. Add your own rules under
"Project rules" in `CLAUDE.md`; they take precedence.

### From an idea to code

Describe the feature. A change that adds behavior goes through four steps, and
Claude waits for your answer after each of the first three:

| Step | Skill | Result | You answer |
| --- | --- | --- | --- |
| 1 | `/brainstorm` | Questions, then approaches with a recommendation. No file changes. | Pick an approach |
| 2 | `/write-spec` | `docs/specs/YYYY-MM-DD-<feature>.md`, which maps the change to the layers | Approve the spec |
| 3 | `/write-plan` | `docs/plans/YYYY-MM-DD-<feature>.md`, with files, an example to follow and a check per task | Approve the plan |
| 4 | `/implement-plan` | Code and tests, committed task by task on a feature branch | |

You are asked in the conversation; no hook blocks an edit. A small, clear change
skips the spec and the plan. Say "just do it" to skip the approvals: the
documents are then marked `Not reviewed`, tests still run, and nothing is
committed unless you ask.

Other skills are `/project-change`, `/frontend-change`, `/project-debug`,
`/project-review` and `/project-verify`. The agents are `project-explorer`,
`project-implementer` and `project-reviewer`.

Claude builds new UI in `frontend-react` and `frontend-vue` with shadcn. To use
another library, name it in your request, or under "Project rules" in
`CLAUDE.md` for every request. An app that already has a component library keeps
it, and the plain TypeScript `frontend-vanilla` cannot use shadcn.

Keep Bash, jq, Go/gofmt and gopls on PATH. The `gopls-lsp` plugin gives Claude
Code semantic navigation of Go code.

### Commit gate

The commit gate is optional. It is a Git pre-commit hook that accepts a commit
with Go, `go.mod`, `go.sum` or proto changes only after `project-reviewer`
approved the staged diff and `go test`, `go vet` and `make lint-arch` passed. It
applies to your own commits in this checkout too. Install it, and run the same
command again after updating the kit:

```bash
bash .claude/agent-harness/scripts/commit-gate.sh install
```

### Get a newer kit

`go-fullstack add` and `update` do not change the kit. To get a newer one,
create a temporary project with the newer CLI and copy its `.claude/` into this
project. If you use the commit gate, run its `install` command again.

## Docker Compose configuration

The Compose files are for local development only: any password in them is a
sample, and they publish ports on `127.0.0.1` only.

<!-- @database mysql -->
Their `mysql` service is the project's local database, for the app and for
`make test-db`. Do not start another MySQL.
<!-- @end -->
<!-- @database postgres -->
Their `postgres` service is the project's local database, for the app and for
`make test-db`. Do not start another PostgreSQL. It accepts every connection
without a password, so never copy its settings to a server that others reach.
<!-- @end -->
<!-- @database mysql postgres -->

The database is available for modes that use one, the consumer adds Kafka, and
the worker adds Temporal. `rest`, `grpc`, `consumer`, `worker` and `cronjob` get
the addresses of all three that are installed; a project with only `cronjob` has
none of them. The `cronjob` mode runs once per start, so
<!-- @end -->
<!-- @database none -->
The consumer adds Kafka and the worker adds Temporal. `rest`, `grpc`,
`consumer`, `worker` and `cronjob` get the addresses of both that are installed;
a project with only `cronjob` has none of them. The `cronjob` mode runs once per
start, so
<!-- @end -->
`docker compose up --wait` exits 1 when the job ends, even if it succeeded.
`docker compose ps --all` shows its exit code.
`go-fullstack add` updates `compose.boilerplate.yaml` to match the installed
components. Put Compose overrides in `compose.override.yaml`. An existing
custom Compose entry point can include `./compose.boilerplate.yaml` to load the
generated services.

The one-shot `kafka-topics` service creates the topics listed in `KAFKA_TOPICS`,
which is empty in a new project. Add each topic and its dead-letter topic in
`compose.override.yaml`, separated by spaces:

```yaml
services:
  kafka-topics:
    environment:
      KAFKA_TOPICS: <resource>.events <resource>.events.dlq
```

## Observability

Set `OTEL_EXPORTER_OTLP_ENDPOINT` to the OTLP/gRPC address of an OpenTelemetry
Collector (`http://collector:4317`) to export traces, metrics and logs. Without
it a process exports nothing and logs to standard output only.
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `..._METRICS_ENDPOINT` and
`..._LOGS_ENDPOINT` turn on one signal each. `OTEL_SERVICE_NAME` and
`OTEL_RESOURCE_ATTRIBUTES` (`deployment.environment.name=production`) say which
deployment the data comes from.

| Metric | What it tells |
|---|---|
| `operation.duration` | Time, rate and outcome of every request, Kafka record, Temporal activity and job run. Labels: `stage`, `operation`, `outcome`, `code` |
| `kafka.consumer.lag`, `kafka.dlq.messages` | Records that wait, and records that were given up on |
<!-- @database mysql postgres -->
| `db.sql.connection.*` | Open connections of the pool, and the time spent waiting for one |
<!-- @end -->
| `go.*` | Goroutines, heap and garbage collection |

The outcome `client_error` is a request that the service refused; alert on
`error` only.

<!-- @database mysql postgres -->
A SQL statement is a span of the request that runs it. The span holds the text of
the statement but not its arguments, so pass values as arguments and never
write them into the SQL.

<!-- @end -->
Logs are JSON lines with the trace and span IDs. `LOG_LEVEL` is `debug`, `info`
(the default), `warn` or `error`; `LOG_FORMAT=text` is easier to read in a
terminal. When `/readyz` fails, the log says which dependency caused it.

`make build` and `docker build --build-arg VERSION=v1.2.3 .` put the version in
every span, metric and log line as `service.version`.

`deploy/observability/alerts.yaml` holds Prometheus alerting rules and
`deploy/observability/dashboard.json` a Grafana dashboard. Both use the names that
the metrics get in Prometheus (`operation_duration_seconds_count`, for example).
Load the rules into Prometheus or Mimir, import the dashboard, and set the
thresholds from what the service does on a normal day.

## Kubernetes

<!-- @database mysql postgres -->
`deploy/kubernetes` has a manifest for each component and a Job that applies the
migrations. [Its guide](deploy/kubernetes/README.md) says which settings and
Secrets they need and how to release a version.
<!-- @end -->
<!-- @database none -->
`deploy/kubernetes` has a manifest for each component.
[Its guide](deploy/kubernetes/README.md) says which settings and Secrets they
need and how to release a version.
<!-- @end -->

## Run components directly

<!-- @database mysql -->
`configs/database.yaml` leaves the database driver empty, so a process started
directly opens no database. To use one, set `KRATOS_DATABASE_DRIVER=mysql` and
`KRATOS_DATABASE_SOURCE`, a DSN that includes `parseTime=true&loc=UTC`. Compose
sets both. With another `loc`, hosts in different time zones store different
times for the same instant.

To use the MySQL of Compose, apply the migrations and take the settings from the
container, which also starts it. Never write a DSN with a password in a file of
the project.

```bash
docker compose run --rm --build migrate
export KRATOS_DATABASE_DRIVER=mysql
export KRATOS_DATABASE_SOURCE="$(docker compose exec -T mysql printenv MYSQL_USER):$(docker compose exec -T mysql printenv MYSQL_PASSWORD)@tcp($(docker compose port mysql 3306))/$(docker compose exec -T mysql printenv MYSQL_DATABASE)?timeout=5s&parseTime=true&loc=UTC&charset=utf8mb4"
```
<!-- @end -->
<!-- @database postgres -->
`configs/database.yaml` leaves the database driver empty, so a process started
directly opens no database. To use one, set `KRATOS_DATABASE_DRIVER=postgres`
and `KRATOS_DATABASE_SOURCE`, a `postgres://` URL. Compose sets both. Store
instants in `timestamptz` columns, which do not depend on the time zone of a
host.

To use the PostgreSQL of Compose, apply the migrations and take the settings
from the container, which also starts it. Never write a DSN with a password in a
file of the project.

```bash
docker compose run --rm --build migrate
export KRATOS_DATABASE_DRIVER=postgres
export KRATOS_DATABASE_SOURCE="postgres://$(docker compose exec -T postgres printenv POSTGRES_USER)@$(docker compose port postgres 5432)/$(docker compose exec -T postgres printenv POSTGRES_DB)?sslmode=disable"
```
<!-- @end -->
<!-- @database mysql postgres -->

Each process opens at most 25 connections and replaces them after 3 minutes.
Change this with `KRATOS_DATABASE_MAX_OPEN_CONNS` and
`KRATOS_DATABASE_CONN_MAX_LIFETIME`; keep the total of all replicas below
the limit of the database server.
<!-- @end -->
<!-- @database none -->
`go run ./cmd/server <mode>` starts one mode. [Configuration](#configuration)
lists its settings.
<!-- @end -->

### Run the frontend

With a frontend installed and Node.js 22.18 or later, build the SPA and then
start the `frontend` mode. The mode stops at startup when there is no build.

```sh
make frontend
go run ./cmd/server frontend
```

It serves the build at `http://127.0.0.1:3000` and proxies `/v1` to
`FRONTEND_API`, by default `http://127.0.0.1:8000`.

For development, use the Vite dev server, which reloads on changes:

```sh
cd web
npm ci
npm run dev
```

Open `http://localhost:5173`. It proxies `/v1` to `FRONTEND_API` too, with the
same default, so start `go run ./cmd/server rest` for API calls.

<!-- @database mysql postgres -->
### Database migrations

`deploy/migrations` holds the SQL that Atlas applies, listed in `atlas.sum`.
Compose runs a one-shot `migrate` service before any mode that uses the
database; it does nothing while the directory is empty. To run a mode directly,
install the Atlas CLI, set `ATLAS_DATABASE_URL` to the URL of the migration
account and run `go run ./cmd/server migrate`.

<!-- @end -->
<!-- @database mysql -->
That URL starts with `mysql://`; it is not the DSN of the app.
<!-- @end -->
<!-- @database postgres -->
That URL starts with `postgres://`, like the one of the app, but names the
migration account.
<!-- @end -->
<!-- @database mysql postgres -->

After you change an Ent schema, run `go generate ./internal/data/ent`, then
`atlas migrate diff <name> --env ent` with the standard Atlas CLI (its
`ent://` loader is not in the Community build; it needs Docker). Review the SQL
and commit it with `atlas.sum`. Never edit a migration that has been applied.

`go test ./internal/data` checks `atlas.sum`. The tests that apply the
migrations run on the database of Compose:

```bash
make test-db
```

It starts only the database service, when it is not running yet. The tests
create and drop databases of their own, so the data of the app stays. In
`go test ./...` these tests skip, because `DATABASE_TEST_DSN` is not set.

<!-- @end -->
### Configuration

`configs/` is the default config directory. The per-component YAML files are merged at startup and `-conf` can point to a different file or directory. `go test ./cmd/server` loads the files in `configs/`. Write durations in seconds (`86400s`); a value such as `24h` stops every process at startup. The readiness and liveness ports for REST, gRPC, consumer, worker and frontend are 8081, 8082, 8083, 8084 and 8086 respectively. Query `/readyz` or `/livez` on the relevant port. Set `server.health_addr` in a process-specific config when you need to override that port.

A REST request and a gRPC call may take 1 second. Set `KRATOS_HTTP_TIMEOUT` or
`KRATOS_GRPC_TIMEOUT` (`5s`) when your API needs more.

Swagger is off by default. Set `KRATOS_SWAGGER_ENABLED=true` to turn it on for a
direct run, or `{{ENV_PREFIX}}_SWAGGER_ENABLED=true` with Compose. Keep it off in
production. Restart REST to apply config changes.

Set `KRATOS_KAFKA_BROKERS` and `KRATOS_TEMPORAL_HOST_PORT` when the services listen on different addresses. [Every variable](#environment-variables) is listed below.

Restart processes after adding a component so that they load the new wiring and config.

Run `make all` after protobuf, Ent, or Wire changes. Commit `.boilerplate.json` with the generated project so team members can add components. An add operation can restore pinned dependencies removed by `go mod tidy`.

If `go-fullstack add` is interrupted, rerun it to recover the pending changes. The CLI keeps its lock and recovery files in `.boilerplate.lock/`. If the CLI reports backups from an older version, inspect and restore those files before removing the old lock directory.

### Environment variables

A file in `configs/` reads a variable as `${NAME:default}`, and the environment
sets it as `KRATOS_NAME`. To change a default for everyone, edit the YAML; quote
`true` and `false` there. To change it for one deployment, set the variable. An
API project always has `configs/oauth2.yaml`, but tokens are verified only with
the `oauth2` component; without it an API that is told to verify them refuses to
start. Variables without the `KRATOS_` prefix are read by the code itself, not
through `configs/`.

A project uses the rows of the components it has. Production brokers and servers
usually need encryption and a login. Put every value marked **Secret** and all
private keys in the secret store of your platform, never in a file of the
project. A process with an invalid combination stops at startup.

APIs:

| Variable | Default | Meaning |
|---|---|---|
| `KRATOS_HTTP_ADDR` | `0.0.0.0:8000` | Listener of `rest` |
| `KRATOS_HTTP_TIMEOUT` | `1s` | Time a REST request may take |
| `KRATOS_GRPC_ADDR` | `0.0.0.0:9000` | Listener of `grpc` |
| `KRATOS_GRPC_TIMEOUT` | `1s` | Time a gRPC call may take |
| `KRATOS_SWAGGER_ENABLED` | `false` | `true` serves Swagger UI at `/api/docs`. Keep it off in production |
| `KRATOS_DRAIN_DELAY` | `5s` | How long an API or the frontend keeps serving after a stop signal while `/readyz` already fails |
| `KRATOS_OAUTH2_ENABLED` | `false` | `true` verifies access tokens; see [OAuth2](#oauth2-for-rest-and-grpc) |
| `KRATOS_OAUTH2_JWKS_URL` | none | HTTPS URL of the issuer's public keys |
| `KRATOS_OAUTH2_ISSUER` | none | Exact `iss` claim |
| `KRATOS_OAUTH2_AUDIENCE` | none | Audience issued for this API |
| `KRATOS_OAUTH2_SIGNING_ALG` | `RS256` | Expected RS, PS, ES or EdDSA signature algorithm |

<!-- @database mysql postgres -->
Database:

| Variable | Default | Meaning |
|---|---|---|
<!-- @end -->
<!-- @database mysql -->
| `KRATOS_DATABASE_DRIVER` | none | `mysql` opens the database; empty opens none |
| `KRATOS_DATABASE_SOURCE` | none | **Secret.** DSN with `parseTime=true&loc=UTC` |
<!-- @end -->
<!-- @database postgres -->
| `KRATOS_DATABASE_DRIVER` | none | `postgres` opens the database; empty opens none |
| `KRATOS_DATABASE_SOURCE` | none | **Secret.** `postgres://...` URL of the app account |
<!-- @end -->
<!-- @database mysql postgres -->
| `KRATOS_DATABASE_MAX_OPEN_CONNS` | `25` | Connections one process may open |
| `KRATOS_DATABASE_CONN_MAX_LIFETIME` | `180s` | Age at which a connection is replaced |
<!-- @end -->
<!-- @database mysql -->
| `ATLAS_DATABASE_URL` | none | **Secret.** `mysql://...` URL of the migration account, read only by the `migrate` command |

<!-- @end -->
<!-- @database postgres -->
| `ATLAS_DATABASE_URL` | none | **Secret.** `postgres://...` URL of the migration account, read only by the `migrate` command |

<!-- @end -->
Kafka:

| Variable | Default | Meaning |
|---|---|---|
| `KRATOS_KAFKA_BROKERS` | `127.0.0.1:9092` | Address of one broker, which names the others. To give several, list them in the YAML file |
| `KRATOS_KAFKA_GROUP` | `{{SERVICE_NAME}}-consumer` | Consumer group, the same on every replica |
| `KRATOS_KAFKA_TLS_ENABLED` | `false` | `true` connects with TLS. The server certificate is always verified |
| `KRATOS_KAFKA_TLS_CA_FILE` | none | PEM file of a private CA. Empty uses the CAs of the system |
| `KRATOS_KAFKA_TLS_CERT_FILE` | none | PEM file of the client certificate, for mutual TLS |
| `KRATOS_KAFKA_TLS_KEY_FILE` | none | PEM file of its key |
| `KRATOS_KAFKA_SASL_MECHANISM` | none | `SCRAM-SHA-512`, `SCRAM-SHA-256`, `PLAIN`, or `MSK-IAM`. `PLAIN` and `MSK-IAM` require TLS |
| `KRATOS_KAFKA_SASL_USERNAME` | none | Kafka login |
| `KRATOS_KAFKA_SASL_PASSWORD` | none | **Secret.** Kafka password |

For Amazon MSK with IAM access control, use the cluster's IAM bootstrap broker
string and AWS Region. These settings apply to both the producer and consumer.

```sh
export KRATOS_KAFKA_BROKERS='<IAM bootstrap broker string>'
export KRATOS_KAFKA_TLS_ENABLED=true
export KRATOS_KAFKA_SASL_MECHANISM=MSK-IAM
export AWS_REGION=us-west-2
```

Leave the Kafka SASL username and password unset. Use a workload IAM role in
AWS or set `AWS_PROFILE` to a configured profile for local development. The
AWS SDK refreshes temporary role credentials and the AWS signer supplies an
OAUTHBEARER token when Kafka authenticates. Grant the IAM identity access to
the cluster, the topics it reads or writes, and the consumer group. Include
the dead-letter topic if the consumer writes to it.
[IAM bootstrap brokers](https://docs.aws.amazon.com/msk/latest/developerguide/get-bootstrap-cli.html) ·
[MSK IAM permissions](https://docs.aws.amazon.com/msk/latest/developerguide/kafka-actions.html)

Temporal:

| Variable | Default | Meaning |
|---|---|---|
| `KRATOS_TEMPORAL_HOST_PORT` | `127.0.0.1:7233` | Address of the Temporal server |
| `KRATOS_TEMPORAL_NAMESPACE` | `default` | Temporal namespace |
| `KRATOS_TEMPORAL_TASK_QUEUE` | `{{SERVICE_NAME}}` | Task queue, the same for the worker and the processes that start workflows |
| `KRATOS_TEMPORAL_TLS_ENABLED` | `false` | `true` connects with TLS. The server certificate is always verified |
| `KRATOS_TEMPORAL_TLS_CA_FILE` | none | PEM file of a private CA. Empty uses the CAs of the system |
| `KRATOS_TEMPORAL_TLS_CERT_FILE` | none | PEM file of the client certificate, for mutual TLS |
| `KRATOS_TEMPORAL_TLS_KEY_FILE` | none | PEM file of its key |
| `KRATOS_TEMPORAL_API_KEY` | none | **Secret.** API key of Temporal Cloud. It turns TLS on |

Frontend:

| Variable | Default | Meaning |
|---|---|---|
| `FRONTEND_ADDR` | `127.0.0.1:3000` | Listener of `frontend` |
| `FRONTEND_API` | `http://127.0.0.1:8000` | REST API that `/v1` is proxied to |
| `FRONTEND_DIST` | `web/dist` | Directory of the SPA build |

Logs and telemetry:

| Variable | Default | Meaning |
|---|---|---|
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `LOG_FORMAT` | `json` | `json` or `text` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | none | OpenTelemetry Collector to export to; see [Observability](#observability) |
| `OTEL_SERVICE_NAME` | `{{SERVICE_NAME}}` | Service name in the exported data |

## License

This project has no license yet. Its owner chooses one and adds it as `LICENSE`.
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) holds the MIT notice of the template
code; keep it with the source.
