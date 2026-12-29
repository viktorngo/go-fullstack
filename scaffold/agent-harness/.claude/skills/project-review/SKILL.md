---
name: project-review
description: Review a diff, branch, PR, release or the whole project for correctness, architecture, production load, tests, and unnecessary complexity. Use it also when the user asks whether the project is well built, can scale or is ready for production. Review-only requests do not authorize source edits.
---
# Review a project change

Read [principles](../../agent-harness/instructions/principles.md). Establish the requested diff
or snapshot and acceptance criteria; do not silently switch from a branch review
to unrelated files. Read changed code and connected callers/tests using
[semantic navigation](../../agent-harness/references/code-navigation.md).

For Kratos domain or layer changes, use [layering and domain rules](../../agent-harness/references/kratos-ddd.md)
in direct and delegated review, and compare new code with its example in the
[pattern map](../../agent-harness/references/pattern-map.md). Check invariant ownership, DTO/DO/PO boundaries,
and any consistency guarantees the diff changes.

For a release or PR review, resolve the requested base and head, then start
project-reviewer before delivering findings or a readiness verdict. Send the actual
patch, inline or at a readable path, with file scope and acceptance criteria.
For a large diff, give each reviewer the patch for a coherent slice and report
any review gaps. A file list or summary is insufficient. Read an existing
runbook or release checklist when the request concerns release readiness.

For other requested independent reviews or substantive logic, API, bug, concurrency,
resource, or transaction change, delegate to project-reviewer with the explicit diff,
project/module root, acceptance criteria, relevant files, existing check output,
known limits, and requested response language. For a trivial understood change,
self-review is sufficient. When callers/types are in scope, also pass the exact
symbol question and require semantic query evidence or an explicit tooling limit.
If this session has no LSP tool, run the `gopls` queries yourself and put each
command and its output in the handoff: the reviewer has no shell.
Wait for the independent reviewer to finish and return the final report.
If delegation is unavailable, apply its checklist and
disclose that the review is not independent.

Validate each finding against the source: provide a concrete input or situation,
location, consequence, severity, and smallest suitable fix. Include missing
requirements and behavioral tests; do not invent findings from style preferences.
Do not claim supplied test evidence was run by the reviewer.

## Whole project

A request without a diff, such as "review this project" or "is it ready for
production?", covers the current source:

1. Read the README, `configs/`, the `Dockerfile`, the Compose files and `deploy/`
   for the workload, replica counts, limits and timeouts.
2. Split the source into slices: each domain through `api`, `biz`, `data` and
   `service`; the runtime (`cmd`, `internal/server`, `internal/transport`,
   `configs/`, `Dockerfile`, Compose files, `deploy/`); and `web/`.
3. Start one project-reviewer per slice, at the same time. Give it the list of
   files to read in place of the patch, the workload from step 1, and the specs
   or README as the acceptance criteria.
4. Answer the user's question first: ready, ready after the listed fixes, or
   not ready. Then the findings, the load each one appears at, and the checks
   nobody ran.

## Criteria and report

Apply [review criteria](../../agent-harness/references/review-criteria.md) to every change,
in direct and delegated review. In the handoff, say whether the database and
frontend tests ran, were skipped or are not affected. Before delegating a change
that adds or removes work per item, request, or retry, check the project README
and any relevant deployment or limit files. Include the documented workload,
limits, and source locations in the reviewer handoff when available. Tie the
verdict to workload evidence and distinguish static findings from unrun
release checks.

Report findings (or none), reviewed scope, and limitations in the user's language.
Change code only within the user's authorized implementation work. During
[implement-plan](../implement-plan/SKILL.md), identify the plan
task that owns each finding. Apply fixes to the open task within its scope.
Track fixes for earlier commits as separate follow-up tasks and verify each
before committing it. A fix is new code that nobody has reviewed: send it back
to project-reviewer with the finding it answers, until the reviewer reports
nothing that blocks. Then use project-verify on the final source. Use
[testing guidance](../../agent-harness/references/testing.md) when assessing tests.
