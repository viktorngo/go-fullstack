# Domain-driven design in the Kratos scaffold

Read the target project's applicable instructions, including `AGENTS.md` when
present. This guide describes the scaffold defaults. Inspect the packages and
runtime components that the target project actually has.

## Model the business behavior

- Use the domain's vocabulary in the spec, Go names, and tests. Find the
  bounded context and the existing model that owns the rule. When crossing
  contexts, translate at the boundary and keep each context's terms. Keep plain
  reads and CRUD simple. Introduce an entity, value object, aggregate, or
  domain service when identity, validity, a consistency boundary, or a shared
  business operation calls for it.
- Put invariants and meaningful state transitions in `internal/biz`. A domain
  method can enforce a rule over its own state. A usecase coordinates operations
  through domain-facing interfaces and enforces rules that need external state.
  Request validation in an adapter covers the input shape. An invariant must
  also hold for callers that bypass that adapter.
- Determine what has to change atomically before choosing the write path.
  Where an aggregate exists, change its state through its root.
  Express that requirement through the `biz` port. Let `data` implement it
  with the appropriate transaction, guarded write, or storage constraint.
  Preserve existing concurrency guarantees, including for partial updates
  that could overwrite a concurrent change.

## Keep the Kratos boundaries

| Layer | Responsibility |
| --- | --- |
| `api/<domain>/<version>` | Own protobuf DTOs and public error reasons. |
| `internal/service` | Adapt DTOs to and from domain objects (DOs), validate request shape, and call usecases. Parse AIP list options and apply field masks at this boundary. |
| `internal/biz` | Own DOs, business rules, usecases, typed errors, list options, and repository, event publisher, or workflow starter ports. Keep DOs free of protobuf types and storage tags. Imports from `api` are limited to error reason enums. |
| `internal/data` | Implement `biz` ports on shared `*Data` clients. Return the `biz` interface from repo constructors. Keep persistence objects (POs), DO-to-PO mapping, driver queries and transaction details here. Map driver errors to the domain contract. The event publisher may use the API event proto solely to build the record. |
| `internal/server`, `internal/transport`, `cmd` | Register and wire adapters for the installed modes. Keep Wire composition under `cmd`. |

Keep dependencies pointing to `biz` from `service` and `data`, with usecases
depending on their ports. Keep `service` and `data` independent of each other.

## Check the affected paths

- Test a changed rule or state transition in `biz` through the domain model or
  usecase, faking the port as needed. Use a fake usecase for transport mapping
  and validation tests. Verify persistence mapping and atomicity at the
  repository boundary when the change affects them.
- When changing messaging or workflows, preserve incoming context, resource
  keys, consumer idempotency, and deterministic workflows. Use the existing
  outbox path when the mutation and event must be recorded together.
- For an API or wiring change, include the affected provider sets, mode
  registrations, and the project's regeneration commands in the task. Keep
  generated proto and Wire files on the project's generation path.
