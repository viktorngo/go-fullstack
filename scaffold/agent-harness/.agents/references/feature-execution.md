# Execute a multi-step feature

Use this workflow for features that need multiple meaningful, verifiable tasks.
A mechanically simple change can use the short workflow. Honor design-only,
plan-only, no-commit and other explicit project or user instructions.

Treat a Go-file count or an allowlist of Go files as the scope for implementation
and tests. Save the required spec and plan inside the project repository even
when the request says to edit only those Go files. Track the documentation paths
separately in the plan and include them in task commits as described below. If
the user explicitly caps all changed files or prohibits repository docs, honor
that instruction. Surface a conflict with required deliverables before editing
Go code. Keep the documented paths inside the repository when the only limit is
on Go files.

## Before planning or implementing

1. Use project-design to save an actionable spec. Use `docs/specs/YYYY-MM-DD-<feature>.md`
   from the project root unless a requested destination or project convention
   applies. Resolve material open decisions, present the spec and summarize its
   behavior, scope and acceptance criteria. Ask the user to approve the current
   spec and end the turn. While approval is pending, do read-only exploration and
   draft or revise only the spec. Do not draft a task plan in a file, in chat,
   or through a worker. If the user already approved the current spec, reuse it.
2. After spec approval, use project-plan to save an ordered Markdown checklist at
   `docs/plans/YYYY-MM-DD-<feature>.md`, using the same feature slug and the
   requested or project-specific destination where applicable. Link the spec.
   Each task lists its dependency, intended behavior, actual paths, ordered
   steps, checks and expected results, and a focused commit. Write both files
   before editing product code or tests. Reuse existing sufficient artifacts.
   Record `sub-agent` (project-implementer) or `native` for each implementation task.
   Assess readiness and independence separately. A task is ready when its
   prerequisites have passed their checkpoints. Tasks whose code and test paths
   are disjoint and that do not consume each other's results are independent,
   even when they share a prerequisite. Automatically delegate these tasks once
   ready. Keep shared wiring in a separate dependent task where the code permits
   it. Default remaining tasks to native. Honor explicit user or project choices
   and modes already specified by a supplied plan.
3. Present the plan with its path, task order and checks. Ask the user to
   approve the current plan and end the turn unless they already approved it.
   While approval is pending, do read-only exploration and revise the plan.
   Wait before writing product code, tests, configuration or deployment files,
   or starting an implementation worker.
   A clear affirmative reply to a request to approve the current artifact
   counts as approval of that artifact. An initial feature request, answers
   to individual design questions, silence, and worker reports do not count.
   Record the user approvals for the current spec and plan in the plan.
   User approval of the plan authorizes all its tasks, including in-scope
   fixes from review and the planned checks and commits.
   If a material change requires revising the spec, get its updated
   version approved before revising the plan. Get approval for material
   changes to the plan before implementing them.
4. Inspect the Git root, `HEAD`, worktree and index. Account for existing changes
   before writing or staging. If Git history writes are unavailable, report the
   blocker. If committing is explicitly waived, use checks and the plan as the
   task checkpoints. Never stage or overwrite unrelated work to make a commit.
5. Inspect package scope across the complete plan before the first Go edit or
   implementer handoff. For two or more packages, start project-explorer and wait for
   the final report as required by the [workflow](../instructions/workflow.md).

## Execute each task in order

At the start of execution and after resuming or context compaction, reopen the
saved spec and plan and verify approval against the user's instructions.
Treat a saved draft, prior edits, or an outstanding worker hand-back as
insufficient evidence of approval. If approval is missing or uncertain, return
to the first pending approval step. Reconcile approved work with Git
HEAD, the index, and the worktree. Resume any outstanding worker hand-back before
starting another worker. Select the first ready unfinished task and read its
recorded mode before editing.

The main agent owns the entire approved plan. Keep the turn active across
implementer and reviewer hand-backs, checks, and task commits. Use the
runtime's foreground or wait mechanism where available. After each task
checkpoint, start the next ready task without asking the user to review the
task, approve the worker output, or say "continue." Routine plan updates such
as checking boxes and recording results do not reopen plan approval.
Continue until final verification, an explicit stop, or a blocker that cannot
be resolved within the approved scope and leaves no other ready task.

1. Read the task, spec criteria and current source against the verified base.
   The main agent implements native tasks. For a delegated task, start a fresh
   project-implementer if one is not already assigned, and wait for its completed
   report before integration. Give the worker the
   project/module root, approved spec and plan paths, current task and base
   commit, allowed paths, relevant project instructions, confirmed symbol
   context, acceptance criteria and response language. Tell the worker that
   the user's plan approval covers this task. Require observed facts and
   explicit gaps.
   Keep the existing exploration and review rules and honor any no-delegation
   constraint. Finish checks and the commit before handing off the next task,
   so checks run against the intended checkpoint. A task's size, a completed
   prerequisite, and an interrupted session do not change its assigned mode.
   If the worker fails to start or complete, inspect partial changes and retry
   when recoverable. Before using a permitted native fallback, record the
   observed failure and changed mode in the plan.
2. Inspect the actual task diff and changed paths, including worker edits.
   Compare behavior with the spec. Stage only the task changes and relevant
   plan update, with the new spec and plan in the first task commit unless the
   project requires a separate docs commit. Check off implemented plan items
   in the candidate without claiming that final checks have passed.
   Apply current-task findings within
   that task. Handle findings for earlier commits using the follow-up rules below.
   Follow the staged review and check sequence below for Go commits.
3. Record the completed checks and results in the task hand-back. Keep the plan
   in the staged snapshot unchanged after the reviewer approves that snapshot.
   If a further plan edit belongs in this commit, stage it and repeat review
   and checks.
   Match each path and hunk to a deliverable of the current task, especially
   in shared files. Keep pre-existing staged work out of the commit. Commit the
   task locally and verify its actual SHA and diff. Then continue directly to the
   next ready task in the same turn. Progress updates do not end execution.
   If the commit fails, keep the task open and diagnose the failure. Use the
   project's required checks or an allowed scoped check through the commit gate.
   Report a Git or check blocker when it cannot be resolved safely.

## Staged review and checks before a Go commit

1. From the project, run the adapter's `commit-gate.sh prepare` after staging
   the entire proposed commit. Declare the project's required checks as
   `prepare -- <command> [arguments...]`. Use a project script for multiple
   custom commands. This captures the base and index, saves a real patch, and
   prints the unique reviewer approval line.
2. Use project-review and start a fresh project-reviewer. Give it the acceptance criteria,
   actual patch (at the printed path or inline), and approval line. Ask it to
   read the full task patch and put the exact line at the end of its final report
   only if it completed the review with no blocking findings. Wait for the final
   hand-back. Never supply approval on the reviewer's behalf.
3. Run `commit-gate.sh check` and inspect its actual exit status. It requires
   reviewer approval before running the declared project check from the staged
   tree. With no project command, it runs `go test -count=1 ./...` and
   `go vet ./...` in each affected module. Earlier
   verification during implementation is welcome. A failure leaves the task
   open. If any staged content or the base changes, prepare again and obtain a
   new report before checking the new snapshot.
4. Commit through the project's installed Git hook. It rejects missing or stale
   evidence. If the hook cannot be installed, or runtime review evidence is
   unavailable, report the blocker and leave the Go changes uncommitted.

## Review findings after a task is committed

Record a confirmed finding about an earlier commit as a follow-up task before
applying the fix. Name the owning task, the finding, the affected paths and
the checks. Finish the current task first if the finding does not block it.
For a blocking finding, keep current-task edits separate while checking and
committing the follow-up, then verify the current task on the new base. Give the
follow-up its own commit and plan update. Keep the earlier task's history intact.
Use the same scope rules when reviewing the completed feature.

Run project-verify on the final source and inspect the actual commit range. Report the
spec and plan paths, execution mode, task commit IDs, real checks and unresolved
work. A worker's report alone proves neither an edit nor a passing check.
