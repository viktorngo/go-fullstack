# Add a resource

Follow the layering contract in `CLAUDE.md` or `AGENTS.md` of the target
project. This guide walks through the add-a-resource checklist using a worked
example, `Todo`. The example files are plain text (`.go.txt`) so they are never
compiled or linted; the module path is `example.com/your-module`. Copy the
shape, rename `Todo` to your resource, and set your own module path. The
examples mirror the real Todo source of the scaffold and are kept in sync by a
drift check, so treat them as current.

Layer arrows: `service` (DTO to DO) calls `biz` (DO only), which declares the
repo interface that `data` (DO to PO) implements. `service` never imports
`data`; `biz` never imports `service` or `data`; `data` never imports DTOs.

## 1. DTO

Define `Create<Resource>`, `Get<Resource>`, `List<Resources>`,
`Update<Resource>` and `Delete<Resource>` in `api/<domain>/<version>/`, plus
the error reasons in `error_reason.proto`, then run `make api`. Never edit
generated `*.pb.go`, `*_grpc.pb.go` or `*_http.pb.go`.

- `examples/todo/api/todo/v1/todo.proto`
- `examples/todo/api/todo/v1/error_reason.proto`

## 2. DO and repo interface in `biz`

Declare the domain object (no proto, no storage tags), the
`<Resource>Repo` interface, the `ListOption` helpers, typed errors
(`Err<Resource><Cause>`) and the usecase. Fake the repo in the biz tests.

- `examples/todo/internal/biz/todo.go.txt`
- `examples/todo/internal/biz/todo_event.go.txt`
- `examples/todo/internal/biz/todo_event_test.go.txt`

## 3. Repo implementation in `data`

Implement `biz.<Resource>Repo`; the constructor returns the interface. Add a
PO plus `new<Resource>` (DO to PO) and `toBiz` (PO to DO) when the storage shape
differs. Map driver errors to `biz` typed errors. Repos receive the shared
`*Data` and never build their own clients. Event publishers and workflow
starters are implemented here too, on the shared producer and Temporal client.

- `examples/todo/internal/data/todo.go.txt`
- `examples/todo/internal/data/todo_event.go.txt`
- `examples/todo/internal/data/todo_reminder.go.txt`
- `examples/todo/internal/data/todo_test.go.txt`

## 4. Service and wiring

The service converts DTO to DO (`convert<Resource>`), validates input at the
boundary, applies `fieldmask.Update` for partial updates and returns `biz`
errors. It embeds `Unimplemented<Resource>ServiceServer`. A Kafka consumer
handler and Temporal workflow or activity live here too and only adapt
arguments to usecases. Register the repo constructor in `data.ProviderSet`, the
usecase in `biz.ProviderSet`, the service in `service.ProviderSet`, and the
HTTP and gRPC registration in `internal/server`. In a project generated with
`--example todo`, the injectors in `cmd/server/components/<mode>/wire.go`,
including `consumer` and `worker`, list the constructors directly instead of
using the `ProviderSet`s, so add new constructors there as well.

- `examples/todo/internal/service/todo.go.txt`
- `examples/todo/internal/service/todo_event.go.txt`
- `examples/todo/internal/service/todo_workflow.go.txt`
- `examples/todo/internal/service/todo_test.go.txt`

## 5. Regenerate and verify

Run `make all` to refresh Wire and `go.mod`, then the project's verify gate.
Service tests fake the usecase, biz tests fake the repo, and data tests
exercise the repo at the storage boundary.
