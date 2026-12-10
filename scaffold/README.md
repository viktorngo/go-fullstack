# {{MODULE}}

This Kratos starter keeps protobuf DTOs in `api/`, domain logic in `internal/biz/`, transport adapters in `internal/service/`, and persistence in `internal/data/`. Each installed component has its own Wire injector under `cmd/server/components/`.

```sh
boilerplate list
boilerplate add                    # select with the interactive checklist
boilerplate add grpc consumer      # select by name
go run ./cmd/server -h              # show installed runtime modes
go test ./...
```

Run an installed component using `go run ./cmd/server <mode>`. If you omit the mode, the project uses the first component selected when the project was created, in checklist order. Run modes in separate processes if you need several at once.

| Mode | Entry point | Local dependencies |
| --- | --- | --- |
| `rest` | HTTP on port 8000, OpenAPI in `openapi.yaml` | MySQL |
| `grpc` | gRPC on port 9000, contracts in `api/todo/v1/` | MySQL |
| `consumer` | Kafka Todo events and outbox relay | MySQL, Kafka and topics `todo.events` and `todo.events.dlq` |
| `worker` | Temporal Todo reminder workflow and activity | MySQL, Temporal |
| `cronjob` | Runs the sample maintenance usecase once and exits | Schedule externally when needed |
| `frontend` | Todo UI at http://127.0.0.1:3000 | REST mode for Todo data |

Configure the database using `DATABASE_SOURCE` with a MySQL DSN that includes `parseTime=true`. The development config expects a local `test` database and migrates the schema at startup. For example, run `docker run --rm -p 127.0.0.1:3306:3306 -e MYSQL_ROOT_PASSWORD=root -e MYSQL_DATABASE=test mysql:8.4`. Use reviewed migrations and disable auto-migration for production. The starter credentials are for local development.

`configs/` is the default config directory. The per-component YAML files are merged at startup and `-conf` can point to a different file or directory. The readiness and liveness ports for REST, gRPC, consumer, worker, and frontend are 8081, 8082, 8083, 8084, and 8086 respectively. Query `/readyz` or `/livez` on the relevant port. Set `server.health_addr` in a process-specific config when you need to override that port.

When the consumer is configured, Todo writes enqueue events in MySQL. The consumer relays them to Kafka and invokes the event handler. When Temporal is also configured, the handler starts the `TodoReminder` workflow. Start Temporal locally with `temporal server start-dev` and run the worker mode to process workflows on the configured task queue. Restart processes after adding a component so that they load the new wiring and config.

The frontend serves HTML, CSS, and JavaScript with no Node build step. `FRONTEND_ADDR` changes its listener and `FRONTEND_TODO_API` changes the REST origin (default `http://127.0.0.1:8000`). Set `FRONTEND_ADDR=0.0.0.0:3000` to listen on a Docker container's published port.

Run `make all` after protobuf, Ent, or Wire changes. Commit `.boilerplate.json` with the generated project so team members can add components. An add operation can restore pinned dependencies removed by `go mod tidy`.
