# DDD evals for project-explorer

These evals use a read-only snapshot of the Order example to check exact Go
symbols, callers, and source locations. Each case asks the registered explorer
to trace a bounded flow and return a structured handback.

| Case | What the grader checks |
| --- | --- |
| `cancel-signal` | Follow the customer cancel from the service handler through the usecase and its transactional helper to the workflow signaler port and its Temporal implementation. Explain that the signal is sent after commit, only for customer cancellations, and is best effort. |
| `consumer-workflow` | Classify Kafka registration as a method value, distinguish the handler from the identically named usecase method, and trace the workflow starter port to its implementation. Explain why a redelivered event starts no second workflow. |
| `outbox-dispatch` | Distinguish the publisher interface from the concrete method, locate the direct caller and both Order write methods that reach it, and identify when enqueueing occurs relative to commit. |

## Prepare, investigate, and grade

Use Python 3 and Git from the repository root. Prepare a fresh directory with
a neutral name for each tool and case.

Live reference queries use Go and gopls. Set up the semantic tooling for your
integration before starting a run. [Agent Harness Kit setup](../../scaffold/base/README.md#agent-harness-kit)

```sh
eval_run="$(mktemp -d)/exploration"
python3 evals/project-explorer/eval.py prepare cancel-signal "$eval_run"
```

Open your tool inside `"$eval_run/project"`. Delegate the complete
`"$eval_run/handoff.md"` to the registered role and wait for its handback.
Save the explorer's JSON as `"$eval_run/report.json"`.

| Tool | Start in the fixture | Delegate to |
| --- | --- | --- |
| Claude Code | `claude --plugin-dir .claude/agent-harness` | `agent-harness:project-explorer` |
| Codex | `codex` | `project-explorer` with `fork_turns="none"` |

```sh
python3 evals/project-explorer/eval.py grade "$eval_run"
```

A pass requires the expected qualified names and one-based source lines,
the correct classification of calls, registrations, and implementations,
evidence of successful reference queries for the requested targets, and an
unchanged Git snapshot. The grader reads local files and the saved handback.
Use the live tool trace to confirm which semantic queries ran.

```sh
python3 -m unittest discover -s evals/project-explorer
```
