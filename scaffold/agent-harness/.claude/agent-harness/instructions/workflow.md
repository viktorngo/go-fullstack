# Workflow selection

Use project-change for implementation and fixes. Follow frontend-change for
frontend work, and use the relevant backend and contract guidance when a change
crosses those boundaries.

For a release check, release branch comparison, or PR review, use project-review.
Start project-reviewer with the actual patch and wait for its final report.

When brainstorming a project change, use project-design. If the design depends on
code across multiple Go packages, start project-explorer and wait for its final
report before proposing approaches, including for design-only requests.

For work using the multi-step feature workflow:

1. Draft and present the spec. Wait for user approval of the current spec
   before drafting a plan. Present the plan and wait for its approval before
   implementation. End the turn for pending spec or plan approval. One plan
   approval covers every task in scope. Run them in the same turn without
   asking the user to approve individual tasks or continue after a handoff.
   Reuse approved artifacts. Individual design replies and worker reports
   do not approve an artifact.
2. If the complete scope spans multiple Go packages, run project-explorer and wait
   for the final report before any Go edit or implementer handoff. Count tests
   and separate single-package tasks. Get an updated report before editing in
   a newly scoped package.
3. Read each task's recorded execution mode before editing.
   Automatically start a fresh project-implementer for delegated tasks. Disjoint
   siblings can be independent even when they share a prerequisite.
4. For every planned task that changes Go code or tests, wait for project-reviewer
   to approve the staged task diff before running the commit gate's checks,
   even in native mode. Commit through the installed Git hook. If approval or
   checks are missing, failed, or stale, leave the task uncommitted.

| Situation | Workflow |
| --- | --- |
| Small, understood change | project-change → project-verify |
| Bug or unexpected behavior | project-debug → project-change → project-review → project-verify |
| Multi-step feature | project-design → approve spec → project-plan → approve plan → project-change → project-verify |
| Exploration only | Answer the question; use project-explorer for substantial semantic exploration |
| Review only | project-review; use project-reviewer for an independent assessment |

Read [feature execution](../references/feature-execution.md) for approval and
task rules. On resume, recover plan approval from the user's instructions and
resume from the first unfinished ready task. Send progress updates while working.
Honor design-only and plan-only requests.

Give project-explorer the component boundary, exact question, project or module
root, starting files, project instructions, and response language. Request
source locations and actual semantic references where available. Prefer foreground
execution and reuse a current report for the same scope. If it cannot finish,
report it and defer dependent proposals or edits. On a semantic-tool failure,
disclose it and verify source findings before proceeding. Handle small
single-package lookups directly.

Use project-reviewer for substantive changes and bug fixes. Follow project-review for
handoff and evidence. Use the commit gate for any Go source or module commit.

The main agent integrates, verifies final source and revisits affected review
conclusions after fixes.
Without sub-agent support, review directly and disclose the limitation.
