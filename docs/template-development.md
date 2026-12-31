# Template development

This page is for people who change this repository: the CLI, the project skeleton,
the frontends or the Order example. To use the CLI, read the
[CLI user guide](cli.md).

- [How the repository works](#how-the-repository-works)
- [Make targets](#make-targets)
- [Change the skeleton](#change-the-skeleton)
- [Change a frontend](#change-a-frontend)
- [Change the Order example](#change-the-order-example)
- [Test the change](#test-the-change)
- [CI jobs](#ci-jobs)

[AGENTS.md](../AGENTS.md) holds the rules that a change must follow: layering,
naming, generated files and commits.

## How the repository works

The Go code of the CLI is in `main.go` and `internal/`. The templates it renders are
in `scaffold/` and are embedded into the binary.

```text
main.go go.mod go.sum         CLI entrypoint; go.mod/go.sum pin every generated project
internal/cli/                 Command-line parsing and prompts
internal/project/             The generator (render, add, update) and its tests
internal/tools/               tools.go: keeps go.mod pinning what the templates import
scaffold/embed.go             Embeds base, frontend, examples/order and agent-harness
scaffold/base/                Project skeleton: what `new` renders without --example
scaffold/frontend/            The SPA of each framework: react, vue, vanilla
scaffold/examples/order/      Example overlay, applied only by --example order
scaffold/agent-harness/       Agent Harness Kit sources
scripts/                      Template tools: harness_examples, example_order
evals/                        Agent Harness Kit evals
docs/                         User and maintainer guides
```

Three things to know before you edit a template:

- **Templates do not compile here.** `scaffold/base/` holds each file at its path in
  a generated project, but its Go files end in `.go.tmpl`. They build and run tests
  only in a generated project.
- **Each database has a layer.** `scaffold/database/<mysql|postgres|none>/` holds the
  files that differ between databases. A file there replaces or adds the base file
  at the same path. Small differences in a shared file are blocks between
  `# @database <names>` and `# @end`.
- **The Order example is an overlay.** A file in
  [`scaffold/examples/order/`](../scaffold/examples/order/README.md) replaces or adds
  the base file at the same path.
- **The root is not a generated project.** It has no `make api`, `make config` or
  `make generate`; run those in a generated project.

## Make targets

| Target | What it does |
| --- | --- |
| `make cli` | Builds `bin/go-fullstack`. |
| `make test` | Runs `go vet ./...` and `go test ./...` for the CLI. Without `-short` the tests generate projects and check archtest, drift and the docs. |
| `make test-skeleton` | Generates a project without an example and with every component in a temporary directory (or `DIR=<new dir>`), and runs `go vet ./...` and `go test ./...` there. `DATABASE=mysql\|postgres\|none` picks its database; the default is `mysql`. |
| `make skeleton-generated` | Regenerates `internal/conf/conf.pb.go.tmpl` and `cmd/server/components/*/wire_gen.go.tmpl` of `scaffold/base` in a generated project and copies them back. |
| `make example-order` | Creates the full Order project. `FRONTEND=react\|vue\|vanilla` picks its frontend; the default is `react`. |
| `make harness-examples` | Regenerates the Order reference examples of the Agent Harness Kit. |
| `make smoke-boilerplate` | Runs generated projects end to end; see [Smoke tests](#smoke-tests). |
| `make smoke-msk-staging` | Checks Kafka reconnect and IAM credential refresh against [MSK staging](#msk-staging-smoke-test). |

## Change the skeleton

1. Edit the file under `scaffold/base/`. In Go code, import packages with the
   template module `github.com/viktorngo/go-fullstack`; the CLI rewrites it.
2. Check it in a generated project:

   ```bash
   make test-skeleton                     # in a new temporary directory
   make test-skeleton DIR=../skeleton     # or keep the project to look at it
   ```

3. If you changed `internal/conf/conf.proto`, a Wire injector or a provider set,
   refresh the generated copies and review the diff:

   ```bash
   make skeleton-generated
   git diff scaffold/base
   ```

Some base files are copies of an overlay file without the Order code.
`internal/project/skeleton_drift_test.go` fails until you change both sides or add
the difference to its rules.

## Change a frontend

The `web/` directory of a project is built from four directories. When two of them
have the same file, the later one wins:

1. `scaffold/base/web`: shared by every framework.
2. `scaffold/frontend/<react|vue|vanilla>`: the framework's app, with its
   `package.json` and lock file.
3. `scaffold/examples/order/web`: Order code shared by every framework.
4. `scaffold/examples/order/frontend/<react|vue|vanilla>`: the Order pages of the
   framework.

Edit and test the app in a generated project, then copy each file back to the
directory it came from:

```bash
make test-skeleton FRONTEND=vue DIR=../skeleton-vue
make example-order FRONTEND=vue DIR=../order-vue

# In the generated project
make lint-frontend test-frontend frontend
```

The first two directories must not mention Order or todo.

## Change the Order example

1. Create the full Order project. It has every backend component, one frontend and
   the template module, so its import paths match the overlay.

   ```bash
   make example-order                      # in a new temporary directory
   make example-order DIR=../order-work    # or in a directory that does not exist yet
   make example-order FRONTEND=vue         # with Vue instead of React
   ```

2. Edit and test there. Regenerate code with `make api`, `make generate` and
   `make client-ts`.
3. Copy the changed files back, following the table below.
4. If you changed a file that the Agent Harness Kit uses as a reference
   (`scripts/harness_examples.go` lists them), run `make harness-examples`.

| Changed file | Where it goes |
| --- | --- |
| Already in `scaffold/examples/order/`, or new and only for Order | The same path in the overlay; add `.tmpl` to Go files |
| Only in `scaffold/base/` | Make the change in `scaffold/base/` by hand. Never copy it into the overlay: the generated copy has the service name filled in, and it would hide the base file in every Order project. |
| `openapi.yaml` or `openapi.go` at the project root | `internal/openapi/` in the overlay |
| `buf.api.yaml` | The overlay root |
| Under `web/` | One of the [four directories](#change-a-frontend) |

## Test the change

Run `make test` for every change, and `make test-skeleton` when you touched
`scaffold/base/`. When you touched `scaffold/database/` or a `@database` block, run
it with each `DATABASE`.

### Smoke tests

```bash
make smoke-boilerplate
```

The suite needs Buf on `PATH` and Docker Compose v2.20.0 or later. It builds the CLI
and generates seven projects:

| Case | Project | What it checks |
| --- | --- | --- |
| Skeleton | One project each for MySQL and PostgreSQL, with `rest`, `grpc`, `consumer` and `worker` | It has no Order files, builds and passes its tests. Needs no Docker. |
| Skeleton stack | One project each for MySQL and PostgreSQL, with every runtime and `frontend-react`, plus a first API | The migrations apply, every mode runs with Compose and is ready, and the frontend serves its intro page and reaches the API through its proxy. |
| Delivery | Order project with `rest`; `consumer` and `worker` are added later | An order is saved with its `PLACED` event. After the add, the next order goes through the outbox, Kafka and Temporal until it is `FULFILLED`, with the original REST trace ID. |
| React and Vue | One Order project for each | Compose starts the frontend, REST and MySQL. The static bundle, a deep link to an order, and the order and inventory calls through the proxy work. |

To run only the case that needs no Docker:

```bash
go test -tags boilerplate_e2e -run '^TestSmokeSkeleton$' ./internal/project
```

Each case has its own Compose project with ports on the loopback address. The suite
stops the processes and removes its containers and database volumes. When a case fails,
it prints the process and container logs.

#### MSK staging smoke test

Run this opt-in test from a machine with network access to the staging cluster's
IAM listener and AWS STS. Use a pre-created, dedicated smoke topic with short
retention. The AWS SDK's source identity must be allowed to assume the test role.
Give that role the MSK IAM permissions to connect, describe and read/write the
topic, produce idempotently, and join and commit offsets for groups with the
prefix `go-fullstack-msk-smoke-`.
[IAM bootstrap brokers](https://docs.aws.amazon.com/msk/latest/developerguide/get-bootstrap-cli.html) ·
[MSK IAM permissions](https://docs.aws.amazon.com/msk/latest/developerguide/kafka-actions.html)

```bash
AWS_PROFILE=staging AWS_REGION=us-west-2 \
  MSK_STAGING_BROKERS='<staging IAM bootstrap broker string>' \
  MSK_STAGING_TOPIC='msk-iam-smoke' \
  MSK_STAGING_ROLE_ARN='<staging test role ARN>' \
  make smoke-msk-staging
```

The test uses the generated project's TLS and MSK signer code. It produces,
consumes, and commits a probe record, invalidates the AWS SDK credential cache
to obtain a fresh STS session, then closes the broker sockets. The same producer
and consumer must reconnect, use the fresh credentials, and deliver and commit a
second probe record. Each run uses its own record key and consumer group.

### Agent Harness Kit evals

These run real Claude Code sessions against the kit:

- [Workflow](../evals/workflow/README.md): the steps from brainstorm to implementation.
- [Exploration](../evals/project-explorer/README.md),
  [implementation](../evals/project-implementer/README.md) and
  [review](../evals/project-reviewer/README.md): one for each agent role.

## CI jobs

| Job | What it checks |
| --- | --- |
| `build` | Build, `go vet` and `go test ./...` of the CLI, and the graders of the evals |
| `skeleton` | Once per database (`mysql`, `postgres`, `none`): `make test-skeleton`, that the migrations apply to a real database (not for `none`), and that `make generate` changes no file |
| `example-order` | The Order project with React: `go vet`, `go test ./...` with MySQL for the migration and outbox tests, Ent and Wire drift, and that the overlay's protobuf code and `openapi.yaml` match a fresh generation |
| `frontend` | The Order project once per framework: `make lint-frontend test-frontend frontend`, plus OpenAPI and TypeScript SDK drift |
| `harness-examples-check` | The reference examples of the Agent Harness Kit are up to date |

The CLI formats the Go code it renders. `TestOverlayGoIsFormatted` keeps the overlay's
`.go.tmpl` sources formatted.
