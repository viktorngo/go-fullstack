---
name: go-change
description: Implement an understood Go feature, refactor, or diagnosed bug fix, including affected callers and tests. Investigate unexplained failures with go-debug before guessing a fix.
---
# Implement a Go change

Read [principles](../../instructions/principles.md), the request/plan, and project
instructions. For a multi-step feature, follow
[feature execution](../../references/feature-execution.md) to verify user
approval of the current spec and plan before any implementation edit or worker
handoff. Return to go-design if spec approval is pending, or go-plan if only
plan approval is pending. Wait for the user at that step. Once approved, run
the full plan in the same turn. Review, check and commit each task, then start
the next ready task without requesting user approval or continuation.
Trace the implementation and affected callers using
[semantic navigation](../../references/code-navigation.md). For changes that
modify Go code in multiple packages, follow the [workflow's pre-edit exploration
step](../../instructions/workflow.md) before editing code or tests.

For Kratos changes, apply [the DDD guide](../../references/kratos-ddd.md) for
direct edits and go-implementer handoffs. Identify the `biz` owner of any
changed invariant, follow it through the affected adapters, and check the
changed boundaries before integration.

Reuse existing patterns and dependencies. Make the smallest complete change and
update all affected callers, tests, fixtures, contracts, and configuration. Preserve
validation and error/cleanup behavior. Read the relevant references for
[errors/context](../../references/errors-and-context.md),
[concurrency](../../references/concurrency.md), or
[resources/transactions](../../references/resources-and-transactions.md) only when
the change touches them.

Apply [testing guidance](../../references/testing.md): reproduce a diagnosed bug
with a failing regression test where possible; prefer test-first for new logic.
Run relevant checks as you work. Unexpected failures return to go-debug rather
than prompting unrelated rewrites. Do not add test-only abstractions without need.

Done when behavior and affected code are updated and the checks have evidence.
Use go-review for substantial changes and go-verify on final source. For planned
features, also verify the completed task list and actual commits. Describe changes
and remaining limits in the user's language.
