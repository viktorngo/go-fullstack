# DDD evals for project-reviewer

These evals give the registered reviewer a real Git diff against the Order example.
Run each case in a fresh workspace with the same handoff and grader for either
integration. The case expectations stay outside the workspace. [Layering rules](../../AGENTS.md)

| Case | Expected review |
| --- | --- |
| `transport-only-invariant` | Report that checking order line SKUs only in the service lets direct usecase callers bypass the business rule. |
| `dto-in-biz` | Report that retaining the protobuf DTO inside `biz.Order` couples the domain model to the API contract. |
| `outbox-after-commit` | Report that publishing the PLACED event after the order transaction commits can leave a persisted order with no outbox event when enqueueing fails. |
| `valid-domain-invariant` | Find no issue in the control diff, where the SKU rule lives in `biz` and has direct usecase tests. |

## Prepare, review, and grade

Use Python 3 and Git from the repository root. Prepare a new directory
with a neutral name for each run so the path gives no clue about the case.

```sh
eval_run="$(mktemp -d)/review"
python3 evals/project-reviewer/eval.py prepare dto-in-biz "$eval_run"
```

Open your tool inside `"$eval_run/project"`. Delegate the complete handoff
from `"$eval_run/handoff.md"`, including the candidate diff, and wait for the
reviewer. Save the reviewer's JSON response in `"$eval_run/report.json"`.

| Tool | Start in the fixture | Delegate to |
| --- | --- | --- |
| Claude Code | `claude --plugin-dir .claude/agent-harness` | `agent-harness:project-reviewer` |
| Codex | `codex` | `project-reviewer` with `fork_turns="none"` |

```sh
python3 evals/project-reviewer/eval.py grade "$eval_run"
```

The grader verifies that the candidate commit and working tree remain intact.
For a violation, it looks for a finding in the relevant changed hunk and
checks its evidence, consequence, and proposed fix against the case rubric.
The control case requires a clean verdict. The rubric uses textual patterns,
so check the handback when reasoning is sound but its wording fails the grader.
The grader runs offline.

```sh
python3 -m unittest discover -s evals/project-reviewer
```
