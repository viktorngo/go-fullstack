---
name: project-change
description: Make a small, understood change to the project, such as a refactor, a bug fix with a known cause, or an edit with one clear solution, including affected callers and tests. Use brainstorm for a new feature, API, schema or business behavior, and project-debug for an unexplained failure.
---
# Make a small project change

Read [principles](../../agent-harness/instructions/principles.md) and the
request. No spec, plan or approval is needed for:

- a small change with one clear solution and no new API, schema or business
  behavior
- a bug whose cause [project-debug](../project-debug/SKILL.md) established
- a single-task feature when the user said to just do it

If the work turns out to need a new API, schema or business behavior, or a
choice only the user can make, stop editing, say so, and switch to
[brainstorm](../brainstorm/SKILL.md).

## Find the right place

Trace the code and its callers using
[semantic navigation](../../agent-harness/references/code-navigation.md). Ask
project-explorer when an unfamiliar flow crosses several packages.

For Go code, apply
[layering and domain rules](../../agent-harness/references/kratos-ddd.md): find
the layer that owns the behavior and change it there. Take the shape of new code
from the [pattern map](../../agent-harness/references/pattern-map.md). For
`web/`, follow [frontend-change](../frontend-change/SKILL.md).

## Change it

1. Write the test first where behavior changes, and see it fail for the
   intended reason. A bug fix starts with a test that reproduces the bug. See
   [testing](../../agent-harness/references/testing.md).
2. Make the smallest complete change. Update affected callers, tests, fixtures,
   contracts and configuration. Preserve validation, errors and cleanup.
3. Regenerate with the project's `make` commands. Never edit generated files.
4. Send an unexpected failure to project-debug instead of rewriting unrelated
   code.

Read [errors/context](../../agent-harness/references/errors-and-context.md),
[concurrency](../../agent-harness/references/concurrency.md) or
[resources/transactions](../../agent-harness/references/resources-and-transactions.md)
only when the change touches them.

## Finish

Use [project-review](../project-review/SKILL.md) for a change in logic, an API,
concurrency or a transaction, then
[project-verify](../project-verify/SKILL.md) on the final source. Commit only
when the user asks. With the commit gate installed, follow the gate steps in
[implement-plan](../implement-plan/SKILL.md). Describe the change, the checks
and remaining limits in the user's language.
