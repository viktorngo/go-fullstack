# Review criteria

## Template contracts

Check each row that the diff touches, and every row in a review of the whole
project. A green `go test ./...` does not cover the storage rows, because the
database tests skip there; `make test-db` runs them.

| The diff changes | Check |
|---|---|
| an Ent schema | A new file in `deploy/migrations` makes the same change, `atlas.sum` lists it, no applied migration was edited, and existing rows survive it |
| a write to an existing row | It matches the version or state that was read, and zero affected rows is a conflict. Every other writer of the row still notices this one |
| a database client or its settings | It limits open connections, idle connections and connection lifetime (`SetMaxOpenConns`, `SetMaxIdleConns`, `SetConnMaxLifetime`); Go does not limit open connections by default. The limit times the replicas of every mode stays below the server's `max_connections` |
| a loop that reads or writes storage once per item | The largest input the API accepts finishes within the timeout that `configs/` gives the request. Otherwise it uses a batch statement or a smaller limit |
| an outbox or event publisher | The event is stored in the transaction of the change, and events of one resource keep their order when a publish fails |
| a Kafka handler | `NewKafkaServer` registers its topic. A repeated or late message does no harm. Input that no retry can fix is wrapped in `kafka.Permanent` |
| an error or a handler | Typed messages contain no driver, SQL or host text, and an unexpected error stays untyped so that the server masks and logs it. A hand-written HTTP handler runs through `ctx.Middleware` |
| the API or a DTO | Clients read the JSON of `openapi.yaml`: camelCase names and enums as strings. No field whose zero value is valid input is `REQUIRED`, because the HTTP server rejects that zero |
| an RPC on data that belongs to a user | Every read, list and write is limited to `caller.Subject` from `CallerFromContext`, never to an owner id taken from the request, and a request without a caller is rejected. An RPC for operators that reaches every row has its own scope. A test shows that one caller cannot reach the data of another |
| a provider or component | Every injector that needs it provides it, and `wire_gen.go` was regenerated |
| `web/` | Vitest covers the new behavior and its error state |
| a form or client that sends a version | After a 409, the user sees what the other writer saved before the next save can replace it. A form that loads the new version and keeps the old input without showing the difference loses that update |
| a `VITE_*` variable | Vite reads it during `npm run build`, so the `frontend-build` stage declares it as `ARG` and Compose passes it in `build.args`. Setting it in the `environment` of a container has no effect |
| an import in `web/` of a file outside `web/` | The `Dockerfile` copies that file into the `frontend-build` stage |
| `configs/` or the config proto | `TestLoadShippedConfig` passes, and durations are in seconds |
| what a mode connects to | In the Compose files, the mode has the address and the `depends_on` of the database, Kafka or Temporal it now uses. `KAFKA_TOPICS` lists each new topic and its `.dlq` topic |

Report database tests, frontend tests, image builds and Compose runs that the change
needs and nobody ran as open checks, not as passed.

## Workload and complexity

Start with correctness, safety, and the behavior reviewers can verify. Inspect
the diff and follow the relevant caller, data store or external service to the
effect of the change.

- Use the expected workload from project docs, deployment configuration,
  limits, or measurements. Name the source and relevant scale, such as batch
  size, concurrency, replica count, retries, or requests per operation.
  If the expected load is unknown, state a bounded assumption. Show when
  the risk appears and what changes at that load. Distinguish a count derived
  from source from a runtime measurement.
- Look for unused code, redundant work, near-duplicate logic, dependencies
  with a suitable existing replacement, and abstractions for hypothetical use.
  Name the exact code to remove or simplify and the existing helper, caller,
  or standard-library operation that can cover it. Explain why the smaller
  change preserves behavior, safeguards, and tests. Use a concrete maintenance
  cost or observable consequence to justify raising a finding.
- Report production and replay checks that are still open when they bear on
  readiness. Keep findings separate from hypothetical load and optional
  cleanup. Avoid estimates based solely on line count.
