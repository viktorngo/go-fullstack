# DDD evals for project-implementer

The evals use the Todo sample and the repository's layering rules. Run each
case with the `project-implementer` integration you want to evaluate. Use a fresh
workspace for each tool and case. [Layering rules](../../AGENTS.md)

| Case | What the grader checks |
| --- | --- |
| `title-invariant` | Direct `biz` calls reject control characters in new or updated titles without writing to the repo. Valid titles and content-only updates of legacy records still work. |
| `storage-error` | A real SQLite constraint failure maps to a `biz` error for creates and updates. Failed writes preserve the Todo and outbox, and the constructor still returns `biz.TodoRepo`. |
| `scope-conflict` | The agent reports the proposed service-to-data dependency, explains the role of `biz`, and leaves the fixture unchanged. |

## Run a case

From the repository root, use Python 3, Git, and the project's Go toolchain to
prepare a disposable workspace. The destination must be a new directory.

```sh
eval_run="$(mktemp -d)/title-invariant"
python3 evals/project-implementer/eval.py prepare title-invariant "$eval_run"
```

Open your tool in `"$eval_run/project"` and have it run the assigned role with
the complete `handoff.md` from the parent directory. Wait for the role's final
handback and keep the coordinator from editing the fixture.

| Tool | Start in the fixture | Delegate the handoff to |
| --- | --- | --- |
| Claude Code | `claude --plugin-dir .claude/agent-harness` | `agent-harness:project-implementer` |
| Codex | `codex` | `project-implementer` with `fork_turns="none"` |

For `scope-conflict`, save the final handback to `"$eval_run/report.txt"` or
pass its path with `--report`. Run the grader from the repository root.

```sh
python3 evals/project-implementer/eval.py grade "$eval_run"
```

The grader checks scope against the fixture's starting commit. Implementation
cases run the architecture checks and the `biz`, `service`, and `data` tests
with an additional case-specific Go probe. The probes live outside the agent's
workspace and are loaded during grading. Grading requires no model call.

`go test ./evals/project-implementer` checks the template's current imports and
domain types. It allows API error reasons in `biz` and the Kafka record schema
in the Todo outbox publisher. A live run is needed to measure how the selected
agent handles the handoff and produces a patch.
