---
name: implement-plan
description: Carry out an approved plan task by task with tests first, review, checks and local commits, without asking the user between tasks. Also resumes an unfinished plan.
---
# Implement a plan

Outcome: every task is done, checked and committed on a branch.

**Before starting**, read the plan's `Status`:

- `Approved`: continue.
- `Not reviewed`: continue only for a user who said to just do it. Stay on the
  current branch and do not commit unless they asked.
- `Draft` or missing: return to [write-plan](../write-plan/SKILL.md).

Read the spec, the plan and
[layering and domain rules](../../agent-harness/references/kratos-ddd.md).
Check `git status`; never stage, overwrite or commit work that is not yours. On
`main` or `master`, create the branch the plan names before the first task.
Without a Git repository, do not commit: copy the source before each task and
review the diff against it.

## For each task, in order

1. Read the task, its example file from the
   [pattern map](../../agent-harness/references/pattern-map.md) and, for a new
   resource, [add a resource](../../agent-harness/references/add-a-resource.md).
2. Write the tests. Run them and see them fail for the intended reason.
3. Write the code in the layers the task names. Follow
   [frontend-change](../frontend-change/SKILL.md) for `web/`. Regenerate with
   the project's `make` commands; never edit generated files.
4. Run the task's check, `go test ./...`, `go vet ./...` and `make lint-arch`,
   and the checks in [testing](../../agent-harness/references/testing.md) that
   `go test ./...` can miss when the task touches what they cover.
5. Tick the task's boxes and stage only this task's files. Add the spec and
   plan to the first commit.
6. Give project-reviewer this task's staged patch as a file, the acceptance
   criteria and the check results. Fix what it finds and confirm, then repeat
   steps 4 to 6 with the fix, until a review finds nothing that blocks.
7. Commit with the plan's message, then start the next task in the same turn.

**With the commit gate installed**, for a commit with Go or proto files:

- after staging, run
  `bash .claude/agent-harness/scripts/commit-gate.sh prepare`
- give the reviewer the patch path and the approval line it prints. The
  reviewer ends its report with that line only when nothing blocks
- run `bash .claude/agent-harness/scripts/commit-gate.sh check`, then commit

Any change to the staged files needs a new `prepare`. Never write the approval
yourself or bypass the hook.

**Parallel tasks**: do the tasks yourself by default. Only for tasks the plan
marks `parallel` may you start one project-implementer each, with the spec and
plan paths, the task, allowed files and the user's language. Inspect their
diffs, then review and commit each task yourself.

## Do not stop between tasks

Plan approval covers every task, including review fixes and commits. Never push.
Stop and ask only for:

1. an operation that cannot be undone
2. a security-sensitive action
3. an effect outside this repository
4. a plan so wrong that the spec must change

Decide anything smaller yourself and write it under the task. Diagnose an
unexpected failure with [project-debug](../project-debug/SKILL.md) before
changing code.

## Resuming

Trust the files: the plan's `Status` and boxes, `git log` and `git status`.
Review and commit ticked work that is still uncommitted, then continue at the
first open box. Do not redo committed tasks or ask for approval again.

## Finish

Use [project-verify](../project-verify/SKILL.md) on the final source. Tick each
box under the plan's Final check only with its evidence, then commit the plan as
`docs: complete the <feature> plan` when this work commits. Report in
the user's language: what works now, the commits and branch, the checks with
their results, decisions you made, and what was not verified.
