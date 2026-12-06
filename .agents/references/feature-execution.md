# Execute a multi-step feature

Use this workflow for features that need multiple meaningful, verifiable tasks.
A mechanically simple change can use the short workflow. Honor design-only,
plan-only, no-commit and other explicit project or user instructions.

## Before editing code or tests

1. Use go-design to save an actionable spec. Use `docs/specs/YYYY-MM-DD-<feature>.md`
   from the project root unless a requested destination or project convention
   applies. Reuse an adequate written spec and resolve material open decisions.
2. Use go-plan to save an ordered Markdown checklist at
   `docs/plans/YYYY-MM-DD-<feature>.md`, using the same feature slug and the
   requested or project-specific destination where applicable. Link the spec.
   Each task lists its dependency, intended behavior, actual paths, ordered
   steps, checks and expected results, and a focused commit. Write both files
   before editing product code or tests. Reuse existing sufficient artifacts.
3. Inspect the Git root, `HEAD`, worktree and index. Account for existing changes
   before writing or staging. If Git history writes are unavailable, report the
   blocker. If committing is explicitly waived, use checks and the plan as the
   task checkpoints. Never stage or overwrite unrelated work to make a commit.

## Execute each task in order

1. Read the task, spec criteria and current source against the verified base.
   Honor the requested execution mode. **Native** is the default. The main agent
   implements the task. In **sub-agent** mode, start one fresh go-implementer for
   this task and wait for its completed report before taking over. Give it the
   project/module root, spec and plan paths, current task and base commit, allowed
   paths, relevant project instructions, confirmed symbol context, acceptance
   criteria and response language. Require observed facts and explicit gaps.
   Keep the existing exploration and review rules and honor any no-delegation
   constraint. If the worker cannot edit or complete the handoff, inspect any
   partial changes and report the failure. Use native execution if the user's
   constraints permit it, and record the actual mode used.
2. Inspect the actual task diff and changed paths, including worker edits. Compare
   behavior with the spec and confirm referenced code and findings in source.
   Run the planned checks from the proper root and inspect their real exit status
   and output. Use test-first or regression evidence where applicable. A failed
   or missing required check leaves the task open. Fix it within the task and
   rerun affected checks before proceeding. If source changes after a successful
   check, rerun the affected checks against the updated source.
3. Mark the task complete in the plan and record the checks and results. Stage
   only the verified task paths and relevant plan update, with the new spec and
   plan in the first task commit unless the project requires a separate docs
   commit. Inspect what will be committed so existing staged work stays out of
   the commit. Commit the task locally and verify its actual SHA and diff before
   starting the next task. If the commit fails, keep the task open and correct any
   completion mark. Report a Git blocker when it cannot be resolved safely.

Use go-review for substantial changes. Address findings within the relevant task
before committing when possible. Give any later fixes their own tracked task and
verified commit. Run go-verify on the final source and inspect the actual commit
range. Report the spec and plan paths, execution mode, task commit IDs, real
checks and any unresolved work. A worker's report alone proves neither an edit
nor a passing check.
