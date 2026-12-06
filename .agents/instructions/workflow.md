# Workflow selection

Use the existing design or plan when it is sufficient. Scale the process to the
task rather than invoking every skill on every change.

| Situation | Workflow |
| --- | --- |
| Small, understood change | go-change → go-verify |
| Bug or unexpected behavior | go-debug → go-change → go-review → go-verify |
| Feature with unresolved choices | go-design → go-plan → go-change → go-review → go-verify |
| Exploration only | Answer the question; use go-explorer for substantial semantic exploration |
| Review only | go-review; use go-reviewer for an independent assessment |

Use go-explorer when the relevant flow is unfamiliar, spans packages, or needs
references, implementations, or impact analysis. Give it a bounded question,
project/module root, starting symbols, relevant project instructions, known facts,
and response language. Small lookups can stay in the main conversation.

Use go-reviewer for requested reviews and substantial logic, bug fixes, API contracts,
concurrency, resource lifecycle, or transactions. Supply acceptance criteria, an
explicit diff, relevant files, check output, known limits, and response language.
Include the exact symbol question and semantic-evidence requirement when caller/type
impact is in scope. It cannot obtain a diff through a shell. A reviewer report is evidence to assess,
not proof that tests ran or every requirement is satisfied.

The main agent implements changes, runs checks, and owns delivery. Review the
current change; after fixing findings, verify the final source and revisit affected
review conclusions. Without sub-agent support, apply the same guidance yourself
and disclose that review was not independent.
