---
name: go-change
description: Implement an understood Go feature, refactor, or diagnosed bug fix, including affected callers and tests. Investigate unexplained failures with go-debug before guessing a fix.
---
# Implement a Go change

Read [principles](../../instructions/principles.md), the request/plan, and project
instructions. Trace the existing implementation and affected callers using
[semantic navigation](../../references/code-navigation.md). For changes that
modify Go code in multiple packages, follow the [workflow's pre-edit exploration
step](../../instructions/workflow.md) before editing code or tests.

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

Done when behavior and affected code are updated and the relevant checks have
evidence. Use go-review for substantial changes, then go-verify on final source.
Describe changes and remaining limits in the user's language.
