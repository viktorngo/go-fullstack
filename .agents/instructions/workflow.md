# Workflow selection

Use the existing design or plan when it is sufficient. Scale the process to the
task rather than invoking every skill on every change.

| Situation | Workflow |
| --- | --- |
| Small, understood change | go-change → go-verify |
| Bug or unexpected behavior | go-debug → go-change → go-review → go-verify |
| Multi-step feature, including settled requirements | go-design (written spec) → go-plan (written task plan) → go-change (check and commit each task) → go-verify |
| Exploration only | Answer the question; use go-explorer for substantial semantic exploration |
| Review only | go-review; use go-reviewer for an independent assessment |

Read [feature execution](../references/feature-execution.md) for artifact paths,
native and sub-agent execution, review, and task commit boundaries. Respect a
request to stop after design or planning. Use the short path for small understood
edits, including mechanical changes whose scope is already known.

Before the first edit for a Go change that will modify two or more Go packages,
run go-explorer in the foreground and wait for the worker to finish and return
its final report. This applies to test-first edits and
to changes with an existing plan. If the scope expands to another package during
implementation, pause and get the report before expanding the change. Reuse a
current report that already covers the affected packages and symbols.

Give go-explorer the package boundary, exact symbol or caller question, module
root, starting files, relevant project instructions, and response language. Ask
for actual semantic references and source locations for the affected callers or
types. If delegation or semantic tooling fails, report the observed limitation
and use bounded source navigation before editing. Small single-package lookups
can stay in the main conversation. Use go-explorer for substantial unfamiliar
flows or impact analysis when a separate exploration will help.

Use go-reviewer for requested reviews and substantial logic, bug fixes, API contracts,
concurrency, resource lifecycle, or transactions. Supply acceptance criteria, an
explicit diff, relevant files, check output, known limits, and response language.
Include the exact symbol question and semantic-evidence requirement when caller/type
impact is in scope. It cannot obtain a diff through a shell. A reviewer report is evidence to assess,
not proof that tests ran or every requirement is satisfied.

The main agent owns integration, runs checks, and owns delivery. Review the
current change; after fixing findings, verify the final source and revisit affected
review conclusions. Without sub-agent support, apply the same guidance yourself
and disclose that review was not independent.
