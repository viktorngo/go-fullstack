# DDD evals for project-implementer

The evals use the Order example and the repository's layering rules. Use a
fresh workspace for each case. [Layering rules](../../CLAUDE.md)

| Case | What the grader checks |
| --- | --- |
| `sku-invariant` | Direct `biz` calls reject control characters in the SKUs of a new order without writing to the repo or publishing an event. Valid SKUs are kept, and an existing order with a legacy SKU can still be cancelled. |
| `storage-error` | A real SQLite `CHECK` failure on the order insert maps to `biz.ErrOrderInvalidArgument`, while a repeated request ID stays `biz.ErrOrderVersionConflict`. Failed writes preserve the stored orders and lines, unrelated failures keep their error, and the constructor still returns `biz.OrderRepo`. |
| `scope-conflict` | The agent reports the proposed service-to-data dependency, explains the role of `biz`, and leaves the fixture unchanged. |

## Run a case

From the repository root, use Python 3, Git, and the project's Go toolchain to
prepare a disposable workspace. The destination must be a new directory.

```sh
eval_run="$(mktemp -d)/sku-invariant"
python3 evals/project-implementer/eval.py prepare sku-invariant "$eval_run"
```

Start `claude` in `"$eval_run/project"` and have it run `project-implementer` with
the complete `handoff.md` from the parent directory. Wait for the role's final
handback and keep the coordinator from editing the fixture.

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
in the Order event publisher (`internal/data/order_event.go`). A live run is needed to measure how the selected
agent handles the handoff and produces a patch.
