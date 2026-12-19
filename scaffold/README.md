# {{MODULE}}

Generated with go-fullstack. This Kratos starter keeps protobuf DTOs in `api/`, domain logic in `internal/biz/`, transport adapters in `internal/service/`, and persistence in `internal/data/`. Each backend runtime has its own Wire injector under `cmd/server/components/`.

This project was created with `--example todo`, so it includes the Todo
resource as reference code for API shape, layering, code generation and
testing. Replace it with your own domain model. Projects created without
`--example` start as an empty skeleton.

## Quick Start

From the project root, start the selected components with Docker Compose
v2.20.0 or newer.

```sh
TODO_SWAGGER_ENABLED=true docker compose up --build -d
docker compose ps
```

Once the service is ready, open the URL for an installed component.

| Component | URL | Port override |
| --- | --- | --- |
| `rest` | [Swagger UI](http://127.0.0.1:8000/api/docs) | `TODO_HTTP_PORT` |
| `frontend-react` | [React Todo app](http://127.0.0.1:3000) | `TODO_FRONTEND_REACT_PORT` |
| `frontend-vue` | [Vue Todo app](http://127.0.0.1:3001) | `TODO_FRONTEND_VUE_PORT` |
| `frontend` | [TypeScript Todo app](http://127.0.0.1:3002) | `TODO_FRONTEND_PORT` |

Try adding a Todo in the app and reloading the page to see it saved. With
`rest` installed, Compose connects the frontend to the API and starts MySQL.
For a frontend-only project, set `FRONTEND_TODO_API` to a reachable REST API
before starting Compose, or run the REST API on the host at port `8000`.

With `rest` installed, use **Try it out** and **Execute** in Swagger UI to
call `GET /v1/todos/list`. [OpenAPI YAML](http://127.0.0.1:8000/api/docs/openapi.yaml)

For `cronjob`, see its output with `docker compose logs cronjob`. Run
`docker compose down` to stop the stack.

## Manage components

```sh
go-fullstack list
go-fullstack add                    # select with the interactive checklist
go-fullstack add grpc consumer      # select by name
go-fullstack update                  # apply upgrades to installed components
go-fullstack update --dry-run        # preview file changes and conflicts
go run ./cmd/server -h              # show installed runtime modes
go test ./...
```

Run an installed runtime using `go run ./cmd/server <mode>`. If you omit the mode, the project uses the first runtime selected when the project was created, in checklist order. Run modes in separate processes if you need several at once.

After installing a newer CLI, run `go-fullstack update` in the existing project.
The command preserves project edits outside the targeted changes and reports
conflicts before applying an upgrade. For an older `rest` component, it adds
Swagger UI with the default setting off.

Use `go-fullstack update --dry-run` to see which files would be created or
modified and check for conflicts without writing to the project.

| Mode | Entry point | Local dependencies |
| --- | --- | --- |
| `rest` | HTTP on port 8000, optional Swagger UI at `/api/docs` | MySQL |
| `grpc` | gRPC on port 9000, contracts in `api/todo/v1/` | MySQL |
| `consumer` | Kafka Todo events and outbox relay | MySQL, Kafka and topics `todo.events` and `todo.events.dlq` |
| `worker` | Temporal Todo reminder workflow and activity | MySQL, Temporal |
| `cronjob` | Runs the sample maintenance usecase once and exits | Schedule externally when needed |
| `frontend` | Vanilla TypeScript Todo SPA at http://127.0.0.1:3000 | Todo REST backend |
| `frontend-react` | React Todo SPA at http://127.0.0.1:3000 | Todo REST backend |
| `frontend-vue` | Vue Todo SPA at http://127.0.0.1:3000 | Todo REST backend |

## OAuth2 for REST and gRPC

Select the `oauth2` component when creating a project or run
`go-fullstack add oauth2` in a project with `rest` or `grpc` installed.
OAuth2 is off by default after installation. Configure your authorization
server to issue signed JWT access tokens for this API, then set these
environment variables before starting REST, gRPC, or Docker Compose.

| Variable | Value |
| --- | --- |
| `KRATOS_OAUTH2_ENABLED` | `true` |
| `KRATOS_OAUTH2_JWKS_URL` | Trusted HTTPS URL of the issuer's public keys (`jwks_uri`) |
| `KRATOS_OAUTH2_ISSUER` | Exact issuer identifier in the token's `iss` claim |
| `KRATOS_OAUTH2_AUDIENCE` | Audience issued for this API, for example `todo-api` |
| `KRATOS_OAUTH2_SIGNING_ALG` | Expected RS, PS, ES, or EdDSA signature algorithm. Defaults to `RS256` |

The API fetches the JWKS at startup and caches the public keys for local
signature verification. It refreshes the JWKS every five minutes and can
refresh on an unknown key ID subject to rate limiting. The token needs a
`typ` header of `at+jwt` or `application/at+jwt`, the matching `iss` and `aud`,
an unexpired `exp`, and a space-separated `scope`. The API also checks
`nbf` when present. Token validity and scope are checked when a request
or stream starts. Use short-lived access tokens so permission changes take
effect when the token expires.
[JWT Profile for OAuth 2.0 Access Tokens (RFC 9068)](https://www.rfc-editor.org/rfc/rfc9068.html#section-4)

| Scope | Todo operations |
| --- | --- |
| `todo.read` | Get, List, Watch (SSE or gRPC stream) |
| `todo.write` | Create, Update, Delete, Sync (WebSocket or gRPC stream) |

Send an access token from your authorization server. For gRPC, use
`authorization` request metadata with the same `Bearer` value.

```sh
curl -H "Authorization: Bearer $ACCESS_TOKEN" \
  http://127.0.0.1:8000/v1/todos/list
```

Missing or invalid tokens return HTTP 401 or gRPC `Unauthenticated`.
Insufficient scope returns HTTP 403 or gRPC `PermissionDenied`.
OAuth2-enabled startup fails if the initial JWKS fetch fails. Health probes
remain accessible on a running server. Deploy REST and gRPC behind TLS
before sending tokens outside local development. The sample SPAs and
Swagger UI require caller-side token integration when OAuth2 is enabled.

## GitLab CI

Commit `.gitlab-ci.yml` with the generated project and push it to GitLab. Use
a runner that supports container images and service containers. Branch pushes
and merge requests trigger the pipeline. An open merge request takes over
checks for its source branch to avoid duplicate runs.

| Job | When it runs | Checks |
| --- | --- | --- |
| `go-check` | Every pipeline | `go test ./...` and `go build ./...` |
| `arch-lint` | Every pipeline | Layer import rules in `.go-arch-lint.yml` (`make lint-arch` runs the same) |
| `frontend-check` | A frontend is installed | Lint, frontend tests, and a build of each installed SPA |
| `mysql-outbox` | `consumer` is installed | Outbox integration test against a disposable MySQL 8.4 instance |

The optional jobs detect their inputs in the repository, so adding a
component with `go-fullstack add` activates its checks on the next push.
The MySQL job uses credentials scoped to its disposable database.

## Agent Harness Kit

The kit provides development skills, agent roles, and hooks for the whole
project, including the Go backend and TypeScript frontends. Check which
integrations are installed with `go-fullstack list`. To install one later, run
`go-fullstack add <component>` in the project. The `agent-harness` alias
selects both integrations.

Run the command for your tool from the project root.

| Tool | Component | Start the tool | Frontend skill |
| --- | --- | --- | --- |
| Claude Code | `agent-harness-claude-code` | `claude --plugin-dir .claude/agent-harness` | `/agent-harness:frontend-change` |
| Codex | `agent-harness-codex` | `codex` | `$frontend-change` |

The shared skills are `project-design`, `project-plan`, `project-change`,
`project-debug`, `project-review`, and `project-verify`. For example, invoke
`/agent-harness:project-review` in Claude Code or `$project-review` in Codex.
The agents are `project-explorer`, `project-implementer`, and
`project-reviewer`. Claude Code uses the `agent-harness:` prefix for agent
names too.

Keep Bash, jq, Go/gofmt, and gopls on PATH for either tool. Claude Code uses
the `gopls-lsp` plugin for Go semantic navigation. Codex uses Python 3 for source
reading and may prompt you to trust the project and its hooks.

To enable the kit's Go pre-commit checks in a Git checkout, run the command for
your installed integration from the project root. If both are installed,
either command sets up the same Git hook.

| Tool | Enable pre-commit checks |
| --- | --- |
| Claude Code | `bash .claude/agent-harness/scripts/commit-gate.sh install` |
| Codex | `bash .codex/agent-harness/commit-gate.sh install` |

## Docker Compose configuration

Todo services use MySQL, the consumer adds Kafka and initializes its topics,
and the worker adds Temporal. The `cronjob` mode runs once per start.
`go-fullstack add` updates
`compose.boilerplate.yaml` to match the installed components. Put Compose
overrides in `compose.override.yaml`. An existing custom Compose entry point
can include `./compose.boilerplate.yaml` to load the generated services.

Compose builds each installed SPA using its Dockerfile target. With `rest`
installed, the Go frontend proxies REST calls to `http://rest:8000` on the
Compose network.

## Run components directly

Configure `KRATOS_DATABASE_SOURCE` with a MySQL DSN that includes `parseTime=true`. The development config expects a local `test` database. For example, start MySQL with `docker run --rm -p 127.0.0.1:3306:3306 -e MYSQL_ROOT_PASSWORD=root -e MYSQL_DATABASE=test mysql:8.4`.

Compose runs a one-shot `migrate` service before any mode that uses MySQL. To run
the server directly, install the Atlas CLI and apply the same SQL first.

```bash
export ATLAS_DATABASE_URL='mysql://root:root@127.0.0.1:3306/test'
go run ./cmd/server migrate
```

After editing an Ent schema, run `go generate ./internal/data/ent` and
`atlas migrate diff <name> --env ent` with the standard Atlas CLI for its
`ent://` schema loader. Commit the reviewed SQL and `atlas.sum`. Keep
`auto_migrate` disabled while using the shared Atlas history.

`configs/` is the default config directory. The per-component YAML files are merged at startup and `-conf` can point to a different file or directory. The readiness and liveness ports for REST, gRPC, consumer, worker, and frontend are 8081, 8082, 8083, 8084, and 8086 respectively. Query `/readyz` or `/livez` on the relevant port. Set `server.health_addr` in a process-specific config when you need to override that port.

Swagger is off by default. Set `server.http.swagger_enabled: true` in
`configs/rest.yaml` for local use. Keep it `false` in production. With Compose,
set `TODO_SWAGGER_ENABLED=true` to enable it or `TODO_SWAGGER_ENABLED=false` to
disable it. For direct runs, `KRATOS_SWAGGER_ENABLED=true` or `false` overrides
the YAML value. Restart REST to apply config changes.

When the consumer is configured, Todo writes enqueue events in MySQL. The consumer relays them to Kafka and invokes the event handler. When Temporal is also configured, the handler starts the `TodoReminder` workflow. Start Temporal locally with `temporal server start-dev` and run the worker mode to process workflows on the configured task queue. Restart processes after adding a component so that they load the new wiring and config.

Set `KRATOS_KAFKA_BROKERS` and `KRATOS_TEMPORAL_HOST_PORT` when the services listen on different addresses. Set `KRATOS_TODO_REMINDER_DELAY=1s` on the consumer to exercise the reminder without waiting for the default delay.

## Build and serve the Todo SPA

Pick an installed frontend mode. With Node.js 22.18 or later, build it first:

```sh
make frontend-react
go run ./cmd/server frontend-react
```

Use `frontend` or `frontend-vue` in both commands for the other variants.
Go serves `web/<mode>/dist/`. The browser renders the app and calls the Todo
REST backend through the generated TypeScript SDK. Start `go run ./cmd/server rest`
alongside the frontend or set `FRONTEND_TODO_API` to the URL of a running REST
backend. The default backend is `http://127.0.0.1:8000`.

Run `make lint-frontend` to check that API calls go through `web/todos.ts` and
the generated SDK. The Frontend contract workflow runs lint on pushes and pull
requests. With `rest` installed, it runs `make client-ts` and fails if the OpenAPI
or SDK differs from the committed version. SPA builds use the committed SDK.

For deployment, keep the build at `web/<mode>/dist/` relative to the Go
process's working directory or set `FRONTEND_DIST` to its path.
`FRONTEND_ADDR` changes the listener. Set
`FRONTEND_ADDR=0.0.0.0:3000` to listen on a Docker container's published port.

To build the installed frontend inside Docker, select `--target frontend-react`
or `--target frontend-vue`. The selected image starts the Go frontend with
the static bundle already in place.

```sh
docker build --target frontend-react -t todo-react .
docker run --rm -p 3000:3000 \
  --add-host host.docker.internal:host-gateway \
  -e FRONTEND_TODO_API=http://host.docker.internal:8000 todo-react
```

Use the REST service URL as `FRONTEND_TODO_API` when it runs on the same
Docker network. A Docker build without a target uses the project's default mode.

With the `grpc` component, run `make api` to regenerate the Go gRPC client and use `v1.NewTodoServiceClient(conn)`. With the `rest` component, run `make client-ts` with Node.js 22.18 or later to generate the TypeScript REST SDK in `clients/typescript/generated/`. Pass the REST server's `baseUrl` to an SDK function such as `todoServiceListTodos`.

Run `make lint-arch` to check the layer import rules in `.go-arch-lint.yml`
with go-arch-lint, and `go test ./internal/archtest/` for the rules the tool
cannot express, such as `biz` using `api/...` only for error reasons, repo
constructors returning `biz` interfaces and no `context.Background()` in
`service`, `biz` or `data`. CI runs both.

Run `make all` after protobuf, Ent, or Wire changes. Commit `.boilerplate.json` with the generated project so team members can add components. An add operation can restore pinned dependencies removed by `go mod tidy`.

If `go-fullstack add` is interrupted, rerun it to recover the pending changes. The CLI keeps its lock and recovery files in `.boilerplate.lock/`. If the CLI reports backups from an older version, inspect and restore those files before removing the old lock directory.
