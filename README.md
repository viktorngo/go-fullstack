# go-fullstack

`go-fullstack` is a CLI that generates Go services built on
[Kratos](https://go-kratos.dev/). You pick the parts you need, and it writes a
project that builds, runs with Docker Compose and has CI.

A generated project can have:

- REST and gRPC APIs defined in protobuf, with OpenAPI and Swagger UI.
- A Kafka consumer, a Temporal worker and a one-shot cronjob.
- One frontend: React, Vue or plain TypeScript.
- JWT authentication and scope checks (OAuth2).
- OpenTelemetry traces, metrics and logs, with alert rules and a dashboard.
- Atlas database migrations, Kubernetes manifests and a GitLab CI pipeline.
- The Agent Harness Kit, which guides Claude Code through the project.

## Quick start

You need:

- Go 1.27 or later
- Make
- [Buf](https://buf.build/docs/installation/)
- Docker with Docker Compose v2.20.0 or later

Install the CLI and create a project with the Order example, a small working
application:

```sh
go install github.com/viktorngo/go-fullstack@latest
go-fullstack new order-demo --module example.com/order-demo --components rest,frontend-react --example order
```

Start it:

```sh
cd order-demo
docker compose up --build -d
docker compose ps
```

Open the [Order app](http://127.0.0.1:3000). The database starts without stock;
`order-demo/README.md` shows how to add some and place an order. Run
`docker compose down` to stop the stack.

If your shell cannot find `go-fullstack`, add the directory that `go env GOBIN`
prints to `PATH`. If it prints nothing, add `$(go env GOPATH)/bin`.

## Create your own service

Leave out `--example` to start from an empty skeleton, and leave out
`--components` to choose from a menu:

```sh
go-fullstack new my-service --module github.com/your-org/my-service
```

| Starting point | What you get |
| --- | --- |
| Empty skeleton (default) | The layers, dependency injection, configuration, CI and architecture checks, without any business code. The project's README explains how to add your first resource. |
| Order example (`--example order`) | The same project with orders, inventory, a transactional outbox, a Kafka consumer, a Temporal workflow and a web UI. Use it to learn the patterns. |

| Component | What it adds |
| --- | --- |
| `rest` | HTTP API with an OpenAPI contract |
| `grpc` | gRPC API |
| `oauth2` | JWT authentication for `rest` and `grpc` |
| `consumer` | Kafka consumer |
| `worker` | Temporal workflows and activities |
| `cronjob` | A task that runs once and exits |
| `frontend-react`, `frontend-vue`, `frontend-vanilla` | A single-page app; a project has at most one |

You can add components later. Run these commands inside the project:

```sh
go-fullstack list                # show what is installed
go-fullstack add grpc worker     # add components
go-fullstack update --dry-run    # preview upgrades
```

To work on the frontend with live reload, run `npm ci` and then `npm run dev` in
the project's `web/` directory.

## Documentation

Use a generated project:

| Guide | Read it to |
| --- | --- |
| [CLI user guide](docs/cli.md) | Install the CLI, choose components, run a project and fix common errors |
| [Generated project guide](scaffold/base/README.md) | See the README that every new project gets: adding a resource, OAuth2, CI, observability and every environment variable |
| [Order example](docs/order-example.md) | Learn what the example shows and how orders flow through it |
| [Kubernetes guide](scaffold/base/deploy/kubernetes/README.md) | Prepare a cluster and release a version |

Work on this repository:

| Guide | Read it to |
| --- | --- |
| [Template development](docs/template-development.md) | Change the CLI, the skeleton, the frontends or the Order example, and test the change |
| [Repository guidelines](AGENTS.md) | Look up the layering rules, naming and commit conventions |
| [Order overlay conventions](scaffold/examples/order/README.md) | Edit the files of the Order example |
| [Specs and plans](docs/superpowers) | Find out why the template looks the way it does |
| [Dormant demos](demos/README.md) | See the old Kubernetes, observability and Keycloak demos, which no longer run |

## License

[MIT](LICENSE)
