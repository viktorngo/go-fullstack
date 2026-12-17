# Workflow selection

Use frontend-change for frontend implementation and fixes. For changes that
also touch Go or the API contract, apply the Go workflow to the backend work.

For a Go release check, release branch comparison, or PR review, use go-review.
Automatically start go-reviewer with the actual patch and wait for its final
report before giving a verdict.

When brainstorming a Go change, use go-design. If the design depends on code
across Go packages, automatically start go-explorer and wait for its final
report before proposing approaches, even for design-only requests.

For a multi-step Go feature or multiple distinct Go changes:

1. Draft and present the spec. Wait for user approval of the current spec
   before drafting a plan. Present the plan and wait for its approval before
   implementation. End the turn for pending spec or plan approval. One plan
   approval covers every task in scope. Run them in the same turn without
   asking the user to approve individual tasks or continue after a handoff.
   Reuse approved artifacts. Individual design replies and worker reports
   do not approve an artifact.
2. If the complete scope spans multiple Go packages, run go-explorer and wait
   for the final report before any Go edit or implementer handoff. Count tests
   and separate single-package tasks. Get an updated report before editing in
   a newly scoped package.
3. Read each task's recorded execution mode before editing.
   Automatically start a fresh go-implementer for delegated tasks. Disjoint
   siblings can be independent even when they share a prerequisite.
4. For every planned task that changes Go code or tests, wait for go-reviewer
   to approve the staged task diff before running the commit gate's checks,
   even in native mode. Commit through the installed Git hook. If approval or
   checks are missing, failed, or stale, leave the task uncommitted.

| Situation | Workflow |
| --- | --- |
| Small, understood change | go-change → go-verify |
| Bug or unexpected behavior | go-debug → go-change → go-review → go-verify |
| Multi-step feature | go-design → approve spec → go-plan → approve plan → go-change → go-verify |
| Exploration only | Answer the question; use go-explorer for substantial semantic exploration |
| Review only | go-review; use go-reviewer for an independent assessment |

Read [feature execution](../references/feature-execution.md) for approval and
task rules. On resume, recover plan approval from the user's instructions and
resume from the first unfinished ready task. Send progress updates while working.
Honor design-only and plan-only requests.

Give go-explorer the package boundary, exact symbol or caller question,
module root, starting files, project instructions, and response language.
Request actual semantic references and source locations. Prefer foreground
execution and reuse a current report for the same scope. If it cannot finish,
report it and defer dependent proposals or edits. On a semantic-tool failure,
disclose it and verify source findings before proceeding. Handle small
single-package lookups directly.

Use go-reviewer for substantive changes and bug fixes. Follow go-review for
handoff and evidence. Use the commit gate for any Go source or module commit.

The main agent integrates, verifies final source and revisits affected review
conclusions after fixes.
Without sub-agent support, review directly and disclose the limitation.
