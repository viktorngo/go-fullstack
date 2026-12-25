# Review criteria

## Template contracts

Check each row that the diff touches. A green `go test ./...` does not cover
the storage rows, because the MySQL tests skip without `MYSQL_TEST_DSN`.

| The diff changes | Check |
|---|---|
| an Ent schema | A new file in `deploy/migrations` makes the same change, `atlas.sum` lists it, no applied migration was edited, and existing rows survive it |
| a write to an existing row | It matches the version or state that was read, and zero affected rows is a conflict. Every other writer of the row still notices this one |
| an outbox or event publisher | The event is stored in the transaction of the change, and events of one resource keep their order when a publish fails |
| a Kafka handler | `NewKafkaServer` registers its topic. A repeated or late message does no harm. Input that no retry can fix is wrapped in `kafka.Permanent` |
| an error or a handler | Typed messages contain no driver, SQL or host text, and an unexpected error stays untyped so that the server masks and logs it. A hand-written HTTP handler runs through `ctx.Middleware` |
| the API or a DTO | Clients read the JSON of `openapi.yaml`: camelCase names and enums as strings. No field whose zero value is valid input is `REQUIRED`, because the HTTP server rejects that zero |
| a provider or component | Every injector that needs it provides it, and `wire_gen.go` was regenerated |
| `web/` | Vitest covers the new behavior and its error state |

Report MySQL or frontend tests that the change needs and nobody ran as open
checks, not as passed.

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
