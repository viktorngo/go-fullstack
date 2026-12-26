---
name: write-plan
description: Turn an approved spec into an ordered implementation plan whose tasks name the layers, files, example files and checks of this Kratos project, and get the user's approval before coding.
---
# Write a plan

Outcome: an approved plan in `docs/plans/YYYY-MM-DD-<feature>.md`, named like
its spec.

**Before starting**, the spec must say `Status: Approved`. If not, return to
[write-spec](../write-spec/SKILL.md). The only exception is a user who said to
just do it: write the plan with `Status: Not reviewed`, do not stop for
approval, and continue with implementation.

## 1. Read

The spec, the code it touches, and:

- [Layering and domain rules](../../agent-harness/references/kratos-ddd.md)
- [Pattern map](../../agent-harness/references/pattern-map.md)
- [Add a resource](../../agent-harness/references/add-a-resource.md)
- [Testing](../../agent-harness/references/testing.md)

## 2. Split into tasks

- A task is a working piece that can cross layers. Every commit must compile
  and pass the tests, so a changed repo interface in `biz` and its
  implementation in `data` belong to the same task.
- Sequence the tasks, and the work inside a task, by dependency: `api` → `biz` →
  `data` → `service` → wiring → frontend.
- Adding a component is a task of its own, before the tasks that need it.
- Mark tasks `parallel` only when they share no file and none needs another's
  result.

## 3. Write

Copy [the template](plan-template.md) and fill it in, in the user's language.
Keep the field names, the `Status` line and paths as they are.

- Name real files. Take each example file from the pattern map. When it has
  none, write `none` and the guide to follow.
- Name the interfaces a task uses and creates, with signatures.
- Name each test and what it proves, then the exact command and the expected
  result.
- Record decisions, not function bodies.
- Branch: on `main` or `master`, name the new branch. Without a Git repository,
  write that nothing will be committed and suggest that the user initialize
  one. Never do it for them.

## 4. Check it yourself

Every acceptance criterion maps to a task and a test. Every changed proto,
config schema or provider set has its `make` command. Every changed table has
its migration and a MySQL test in the same task. No task edits generated
files or adds a forbidden import. Names match between tasks.

## 5. Ask for approval

List the tasks, one line each, then the branch, and say that approval includes
one local commit per task and no push. End the turn with one question that
names the file: does the user approve `docs/plans/YYYY-MM-DD-<feature>.md`?

Do not write code, tests or configuration, or start an implementer, while you
wait.

## What counts as approval

Only a clear yes to this plan, after you presented it. Approval of the spec,
the original request, silence and an agent's report do not count.

After the yes, set `Status: Approved YYYY-MM-DD`. A changed task list or
interface sets it back to `Status: Draft` and needs a new approval. Ticking
boxes does not. If the spec must change, return to write-spec first.

## Next

After approval, continue in the same turn with
[implement-plan](../implement-plan/SKILL.md). Stop here if the user asked only
for a plan.
