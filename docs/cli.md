# CLI user guide

`go-fullstack` generates full-stack Go services from the components you choose:
REST and gRPC APIs, Kafka consumers, Temporal workers, cronjobs and a web frontend.
Start with one and add the others when you need them.

- [Install the CLI](#install-the-cli)
- [Create and run a project](#create-and-run-a-project)
- [Choose components](#choose-components)
- [List, add and update components](#list-add-and-update-components)
- [Run without Docker](#run-without-docker)
- [Build the images](#build-the-images)
- [Work with Claude Code](#work-with-claude-code)
- [Troubleshooting](#troubleshooting)

## Install the CLI

Install it from GitHub with Go **1.27 or later**. The binary contains the
templates, so you do not need to clone this repository.

```sh
go install github.com/viktorngo/go-fullstack@latest
go-fullstack --help
```

If your shell cannot find `go-fullstack`, add the directory that `go env GOBIN`
prints to `PATH`. If `GOBIN` is empty, add `$(go env GOPATH)/bin`.

What else you need depends on what you do:

| Task | Requirement |
| --- | --- |
| Create a project | Make and Buf on `PATH`. To install the Buf version that CI uses, run `go install github.com/bufbuild/buf/cmd/buf@v1.76.0`. |
| Run the project in containers | Docker with Docker Compose **v2.20.0 or later** |
| Build the frontend on your machine | Node.js **22.18 or later** and npm. A Docker build brings its own Node.js. |

The first code generation also downloads the pinned protobuf plugins.

To build the CLI from a clone of this repository, run `make cli` and use
`./bin/go-fullstack`. To change the templates, see
[Template development](template-development.md).

## Create and run a project

Run this from the directory that will contain the project. Replace
`example.com/my-service` with your Go module path. The CLI creates the
`my-service` directory, which must not exist yet.

```sh
go-fullstack new my-service --module example.com/my-service
```

A menu asks up to three questions:

1. **Components.** Press ↑/↓ to move, Space to select and Enter to confirm.
2. **Frontend.** Press ↑/↓ to move and Enter to pick `frontend-react`,
   `frontend-vue`, `frontend-vanilla` or `none`. `none` appears only when you
   selected a component in the first step.
3. **Database.** Press ↑/↓ to move and Enter to pick MySQL, PostgreSQL or no
   database. The menu asks only when you selected `rest`, `grpc`, `consumer` or
   `worker`. [Choose a database](#choose-a-database)

Select at least one component that runs. A project has at most one frontend; to
change the framework, create a new project.

Then start the project:

```sh
cd my-service
go-fullstack list
docker compose up --build -d
docker compose ps
```

The project's `README.md` lists the URLs and settings of the components. To
follow the logs or stop the stack:

```sh
docker compose logs -f     # press Ctrl+C to stop following
docker compose down
```

### Create a project from a script

Pass `--module` and `--components` after the directory name to skip the
questions:

```sh
go-fullstack new my-service --module example.com/my-service --components rest,grpc
```

Without `--module`, the CLI suggests `example.com/my-service`. It never asks about
`--example`; without that flag you get the empty skeleton. With `--components` it
does not ask about the database either: without `--database` you get MySQL.

### Choose a database

`rest`, `grpc`, `consumer` and `worker` share one database. Choose it with
`--database` when you create the project:

```sh
go-fullstack new my-service --module example.com/my-service --components rest --database postgres
```

| Value | What the project gets |
| --- | --- |
| `mysql` (default) | MySQL 8.4 in Compose, the MySQL driver, `configs/database.yaml`, Atlas migrations and storage tests |
| `postgres` | The same for PostgreSQL 17, with the `pgx` driver |
| `none` | No database service, driver, migrations or `migrate` job. The layers and the readiness check stay, so you can add another store in `internal/data` |

- The Order example supports only `mysql`.
- A project with only a frontend or `cronjob` has no database, and the CLI refuses
  `--database` for it. You choose one when you add the first component that needs
  it; see [Add](#add).
- The CLI records the choice in `.boilerplate.json` and cannot change it later. A
  project keeps one database.

### Empty skeleton or Order example

**Empty skeleton (default).** The project builds and runs but has no business
code:

- `api/` has no proto files, and the provider sets of `biz`, `data` and `service`
  are empty.
- REST serves only health probes and an empty OpenAPI document.
- `consumer` and `worker` register no handlers or workflows.
- The frontend shows a static intro page.

The project's README explains the layers and the steps to add your first
resource. `make lint-arch` and `internal/archtest` check the import rules between
layers.

**Order example.** Add `--example order` for a complete application: protos for
orders and inventory, an Ent schema with migrations, an outbox, a Kafka
consumer, the `OrderFulfillment` Temporal workflow, a cronjob that recovers or
cancels stuck `PENDING` orders, and an Order UI in the frontend you chose.
[What the example shows](order-example.md)

```sh
go-fullstack new order-demo --module example.com/order-demo --components rest,frontend-react --example order
```

The flag accepts only `order` and needs at least one of `rest`, `grpc`,
`consumer`, `worker` or a frontend.

The Agent Harness Kit in every project also has the Order code, as reference
files that are not compiled: `.claude/agent-harness/references/examples/order/`.
`.claude/agent-harness/references/pattern-map.md` says which file to copy for each
kind of request.

### The project manifest

The CLI records your choices in `.boilerplate.json`. Commit this file, so that
everyone on the team works with the same list of components.

- `example` is `none` or `order`, and `go-fullstack add` follows it. The CLI
  rejects a manifest without this key or with a removed value such as `todo`, and
  lists the valid values.
- `database` is `mysql`, `postgres` or `none`. It is absent while no component
  needs a database, and in projects made before `--database` existed, which use
  MySQL.
- `version` is `3`. Projects made by an older CLI (version 1 or 2) are not
  supported: `list`, `add` and `update` refuse them and tell you to use
  go-fullstack v0.2.0.

### Settings

Files in `configs/` declare the values that change between environments as
`${NAME:default}`. The environment variable `KRATOS_NAME` overrides the default.
[All environment variables](../scaffold/base/README.md#environment-variables)

Compose variables start with a prefix, written `<PREFIX>` in this guide:

| Project | Prefix | Example |
| --- | --- | --- |
| Empty skeleton | The last part of the module path in upper case, with invalid characters changed to `_` | `MY_SERVICE` for `example.com/my-service` |
| `--example order` | `ORDER` | `ORDER_HTTP_PORT` |

### Swagger UI

Swagger UI is off by default. With `rest` installed, turn it on for local
development:

```sh
<PREFIX>_SWAGGER_ENABLED=true docker compose up --build -d
```

Open [Swagger UI](http://127.0.0.1:8000/api/docs). In an Order project, use
**Try it out** and **Execute** to call `GET /v1/orders/list`. In an empty skeleton
the document stays empty until you add your first proto.

In production, leave `KRATOS_SWAGGER_ENABLED` unset or set it to `false`.

### GitLab CI

Every project, including the Order example, uses the same `.gitlab-ci.yml`.
Commit it and push to GitLab with a container runner tagged `docker`. The
pipeline checks and builds the Go code. If you install a frontend, even later
with `go-fullstack add`, it also lints, tests and builds the SPA.

With the GitLab container registry enabled, `publish-images` pushes images on
the default branch and on Git tags. See [GitLab CI jobs](../scaffold/base/README.md#gitlab-ci)
for the Docker-in-Docker runner settings.

The pipeline skips tests that need a live database. For MySQL or PostgreSQL,
run `make test-db` locally to test migrations. In an Order project this also
checks the Ent schema and runs the outbox tests.

## Choose components

A project can have several components, but only one of the three frontends.

| Component | Purpose | Needs at run time |
| --- | --- | --- |
| `rest` | HTTP API with an OpenAPI contract | The database |
| `grpc` | gRPC API with a protobuf contract | The database |
| `oauth2` | Checks JWTs against a JWKS, and the scopes of each API call | `rest` or `grpc`, and an identity provider once authentication is on |
| `consumer` | Reads Kafka and relays events from the outbox | The database and Kafka |
| `worker` | Runs Temporal workflows and activities | The database and Temporal |
| `cronjob` | Runs a task once and exits | An external scheduler if it must run regularly |
| `frontend-react` | SPA with React | A REST backend |
| `frontend-vue` | SPA with Vue | A REST backend |
| `frontend-vanilla` | SPA with plain TypeScript | A REST backend |

"The database" is the one you [chose](#choose-a-database); with `none`, these
components need no database. Compose starts it, applies `deploy/migrations/` with
the `migrate` job and passes its driver and DSN to the application, which then
checks it in `/readyz`. In an empty skeleton, a process that you start without
Compose opens no database until you set `KRATOS_DATABASE_DRIVER` and
`KRATOS_DATABASE_SOURCE`.

Whichever framework you choose, the frontend's source is in `web/`, and its
server mode, Compose service and Dockerfile target are all called `frontend`.

The Agent Harness Kit is always installed, so it is not in the menu.

### Ports on your machine

| Component | Default port | Variable |
| --- | --- | --- |
| `rest` | `8000` | `<PREFIX>_HTTP_PORT` |
| `grpc` | `9000` | `<PREFIX>_GRPC_PORT` |
| `frontend-react`, `frontend-vue` or `frontend-vanilla` | `3000` | `<PREFIX>_FRONTEND_PORT` |
| MySQL, when the project uses it | `13306` | `<PREFIX>_MYSQL_PORT` |
| PostgreSQL, when the project uses it | `15432` | `<PREFIX>_POSTGRES_PORT` |

If a port is taken, set its variable in the environment or in Compose's `.env`
file. For example, with `ORDER_FRONTEND_PORT=3100` in an Order project, the
frontend is at `http://127.0.0.1:3100`.

### Compose services

Compose starts what the installed components depend on. The Compose files are for
local development, not for production.

- **MySQL or PostgreSQL.** This is the project's development database; you do not
  need another one. `make test-db` starts only this service and runs the tests
  that need a database. The PostgreSQL service accepts connections without a
  password and listens only on `127.0.0.1` of your machine.
- **Frontend without `rest`.** Point `FRONTEND_API` to a REST backend that the
  container can reach. The default in Compose is
  `http://host.docker.internal:8000`.
- **Your own changes.** Put them in `compose.override.yaml`. If the project has its
  own Compose file, add `./compose.boilerplate.yaml` to its `include` list to use
  the generated services.

## List, add and update components

Run these commands in the project or in one of its subdirectories:

```sh
go-fullstack list                      # [x] is installed, [ ] is not
go-fullstack add grpc worker           # add by name
go-fullstack add                       # choose from the remaining components
go-fullstack add rest --database postgres  # first component that needs a database
go-fullstack update                    # upgrade the installed components
go-fullstack update --dry-run          # preview the files it would create or change
go run ./cmd/server -h                 # show the installed modes
```

### Add

Separate names with spaces or commas. `add` writes the code and configuration of
the new components and updates `.boilerplate.json`. When it adds a runtime, it may
also update `go.mod`, `go.sum` and `compose.boilerplate.yaml`.

- It keeps your existing application files, and reports an error if a new file has
  the same name as one of yours.
- Adding an installed component again is safe.
- Once the project has a frontend, the menu skips that step and `add` refuses a
  second one.
- The first component that needs a database settles the database of the project.
  Choose it with `--database` or in the menu; when the CLI cannot ask, it uses
  MySQL. Afterwards `add` refuses another value.

Afterwards, run `docker compose up --build -d` again, or restart the processes
that you run directly.

#### The first component that needs a database

A project with only a frontend or `cronjob` was created without the database parts
of shared files such as `README.md`, `Makefile` and `deploy/kubernetes/config.yaml`. When you add
`rest`, `grpc`, `consumer` or `worker`, `add` writes those parts into the files
that are still as generated. It leaves a file that you changed as it is, and names
it:

```text
Kept your changes in Makefile. Add the database parts by hand; see docs/cli.md in go-fullstack.
```

To add them by hand, create a second project with the same directory name, module
and components and the same `--database`, in another directory, and copy the
missing parts from its files. In `Makefile` that is the `test-db` target.
Adding a database leaves `.gitlab-ci.yml` unchanged.

**Projects made with v0.5.x.** Their shared files already have MySQL parts, which
use older names. If such a project has only a frontend or `cronjob` and you add its
first component that needs a database, `add` keeps these files as they are:
`.gitlab-ci.yml`, `Makefile`, `README.md` and the ones in `deploy/kubernetes/`.

When you choose MySQL, rename the `test-mysql` target to `test-db` and
`MYSQL_TEST_DSN` to `DATABASE_TEST_DSN` in `Makefile`. If you keep the old
MySQL job in GitLab, rename its variable too.

When you choose PostgreSQL or no database, remove the old MySQL job from
`.gitlab-ci.yml` and replace the MySQL parts of every file that `add` names
as described above. `deploy/kubernetes/config.yaml` sets the database driver
of the deployed application.

### Update

`update` reads `.boilerplate.json` to find the installed components. Today it adds
Swagger UI, off by default, to a `rest` project that lacks it. It keeps your
handlers, README and Compose overrides, and reports a conflict before it changes
anything. You can run it again safely.

`update --dry-run` lists the files it would create or change and reports
conflicts. It only reads the project. If an earlier update was interrupted, the
preview says that it must be recovered first.

### Turn on OAuth2

Choose `oauth2` together with `rest` or `grpc` when you create the project:

```sh
go-fullstack new my-service --module example.com/my-service --components rest,oauth2
```

In a project that already has an API, run `go-fullstack add oauth2`.

Authentication stays off until you set `KRATOS_OAUTH2_ENABLED=true` and configure
the issuer, audience and JWKS URL, which are declared in `configs/oauth2.yaml`.
Handlers read the token's `sub` and scopes with `service.CallerFromContext`.
[OAuth2 settings](../scaffold/base/README.md#oauth2-for-rest-and-grpc)

## Run without Docker

Run each mode in its own process. If you leave out the mode, the project starts
the first runtime that was selected when it was created, in menu order. Always
name the mode in scripts.

This example has `rest` and `frontend-react` installed. An Order project needs a
database first: start the MySQL of Compose and set `KRATOS_DATABASE_SOURCE` with
the commands under "Run components directly" in the project's README. An empty
skeleton starts without a database; to use its MySQL or PostgreSQL, set
`KRATOS_DATABASE_DRIVER` as well, with the commands in the same section. A MySQL
DSN needs `parseTime=true&loc=UTC`.

```sh
# Terminal 1
go run ./cmd/server rest -conf ./configs

# Terminal 2
make frontend
go run ./cmd/server frontend -conf ./configs
```

The SPA is at `http://127.0.0.1:3000` and calls REST at `127.0.0.1:8000`. Set
`FRONTEND_ADDR` to change the SPA's address, or `FRONTEND_API` to use another REST
backend. To check that REST is ready:

```sh
curl -fsS http://127.0.0.1:8081/readyz
```

### Develop the frontend

Use the Vite dev server instead of a build:

```sh
cd web
npm ci
npm run dev
```

It runs at `http://localhost:5173`, reloads when the code changes, and sends `/v1`
requests to `FRONTEND_API`, by default `http://127.0.0.1:8000`.

### Test and regenerate

| Command | Use it to |
| --- | --- |
| `go test ./...` | Test the project |
| `make all` | Regenerate code after a protobuf, Ent or Wire change |
| `make test-frontend` | Run the frontend tests |
| `make lint-frontend` | Lint the frontend (`web/eslint.config.mjs`) |
| `make client-ts` | Update the TypeScript SDK in `web/src/api/generated/` after a contract change. Needs `rest` and a frontend. |

## Build the images

Run these commands from the project root. They use `my-service` as the image
name.

The default build produces one image for the backend modes. It starts the
project's default mode; name another mode to run it:

```sh
docker build -t my-service .
docker run --rm -p 8000:8000 my-service rest
docker run --rm my-service worker
```

The image reads its settings from `/app/configs`, a copy of the project's
`configs/`. Pass the `KRATOS_*` variables of your environment with `-e` or
`--env-file`, and keep secrets out of the image. To use other files, mount them
over that directory:

```sh
docker run --rm -p 8000:8000 -v "$PWD/my-configs:/app/configs:ro" my-service rest
```

With a frontend installed, build the `frontend` target. A Node.js stage builds the
SPA, and the Go server serves it on port `3000`:

```sh
docker build --target frontend -t my-service-frontend .
docker run --rm -p 3000:3000 \
  --add-host host.docker.internal:host-gateway \
  -e FRONTEND_API=http://host.docker.internal:8000 my-service-frontend
```

This example calls a REST API that runs on your machine. If REST runs in a
container on the same Docker network, set `FRONTEND_API` to its service URL.

To deploy to a cluster, follow the
[Kubernetes guide](../scaffold/base/deploy/kubernetes/README.md).

## Work with Claude Code

Every new project includes the Agent Harness Kit, which teaches Claude Code the
structure of the Go backend and the TypeScript frontend. Run `claude` from the
project root; it loads `.claude/` and `CLAUDE.md` by itself.

Describe the feature you need. Claude goes through four steps and waits for your
answer after each of the first three:

| Step | Skill | Result | You answer |
| --- | --- | --- | --- |
| 1 | `/brainstorm` | Questions, then approaches with a recommendation. No file changes. | Pick an approach |
| 2 | `/write-spec` | A spec in `docs/specs/` that maps the change to the layers | Approve the spec |
| 3 | `/write-plan` | A plan in `docs/plans/`; each task names its files, an example to follow and a check | Approve the plan |
| 4 | `/implement-plan` | Code and tests, committed task by task on a separate branch | |

- **Small changes.** Claude makes a small, clear change right away, without a spec
  or plan.
- **Skipping approvals.** Say "just do it". Tests still run, and Claude commits
  nothing unless you ask.
- **UI library.** New UI in `frontend-react` and `frontend-vue` uses shadcn. To use
  another library, name it in your request, or under "Project rules" in
  `CLAUDE.md` for every request. An app that already has a component library keeps
  it. `frontend-vanilla` cannot use shadcn.

`add` and `update` never change the kit's files. The generated project guide
explains the optional commit gate and how to get a newer kit.
[Agent Harness Kit](../scaffold/base/README.md#agent-harness-kit)

## Troubleshooting

| Problem | What to do |
| --- | --- |
| The shell cannot find `go-fullstack` | Add the directory that `go env GOBIN` prints to `PATH`. If `GOBIN` is empty, use `$(go env GOPATH)/bin`. |
| `new` reports `already exists` | Choose a target directory that does not exist. |
| `new` reports `unknown example` or `example order requires` | `--example` accepts only `order` and needs at least one of `rest`, `grpc`, `consumer`, `worker` or a frontend. Leave the flag out to get the empty skeleton. |
| `new` or `add` reports `a project has one frontend` | Pick only one of `frontend-react`, `frontend-vue` and `frontend-vanilla`. To change the framework, create a new project. |
| `generate protobufs` fails | Check that Make, Buf and Go are on `PATH`, then look in the output for plugin or download errors. |
| `list` or `add` reports `no generated project found` | Change to a project that the CLI created, and check that `.boilerplate.json` is still at its root. |
| `.boilerplate.json was created by an older go-fullstack version` | Projects from an older CLI are not supported. Use go-fullstack v0.2.0 for that project. |
| `add` reports `already exists` | Look at the file that the CLI names. Compare it with yours and merge the two by hand before you try again. |
| `project is locked`, or an earlier `add` was interrupted | Wait for the running command to finish. If its process has stopped, run `go-fullstack add` again; the CLI recovers from the journal in `.boilerplate.lock/`. |
| The CLI reports backups from an older version | Check and restore the backups before you remove the old lock. If the CLI says that a file changed after it was generated, keep your edits and resolve that file before you try again. |
| The SPA loads but its API calls fail | Check the REST log and that the API is ready. `FRONTEND_API` must be reachable from where the Go frontend server runs. |

The README of a generated project has the settings and commands of each runtime.
You can [read it here](../scaffold/base/README.md) before you create a project.
