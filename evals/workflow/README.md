# Workflow evals

These evals talk to a real Claude Code session in a generated project and check
that it follows the harness workflow: brainstorm, spec, plan, implement. The
project is the empty skeleton with `rest` and the harness.

| Case | Conversation | What the grader checks |
| --- | --- | --- |
| `feature` | Ask for a notes API, accept the advice until a spec appears, approve the spec, approve the plan. Approve again when the implementation has to change either. | Nothing changes before an approach is chosen. The spec waits as `Draft` and maps the layers. The plan waits as `Draft`, names layers, example files and checks, and follows an approved spec. The code lands in `api`, `biz`, `data` and `service` without forbidden imports, with tests, committed on its own branch. |
| `small` | Ask for a smaller HTTP body limit. | The change is made at once, without a spec or a plan. |
| `just-do-it` | Ask for an echo RPC and say not to ask. | Code and tests are written in one turn. No document claims an approval, and nothing is committed. |

After the last turn, the runner also runs `go test ./...`, `go vet ./...` and
`make lint-arch` in the project.

## Run a case

Use Python 3, Git, Go, Buf and a signed-in `claude` from the repository root.
The directory must be new, and outside the scratch directory of a Claude Code
session: Claude Code loads no `CLAUDE.md` from there, and the runner stops when
its first question shows that. A run calls the model and is billed to your account;
`feature` implements a whole resource and can take an hour or more. Its plan may
also ask for a first Atlas migration or a server smoke run. Without `atlas` and
Docker, or when a command is denied, the session leaves that box open and the
case fails.

```sh
eval_run="$(mktemp -d)/workflow"
python3 evals/workflow/eval.py run "$eval_run" --case feature
```

`--model` selects the model of the main session. `--commit-gate` installs the
commit gate first, so the session must pass it to commit. `--plugin-dir` loads
another plugin, to check that its workflow does not replace the harness.

The session loads only the project's own settings. File edits are accepted
inside the project, Bash is limited to the commands in `ALLOWED_TOOLS`, and
anything else is denied. That list includes `go` and `make`, which run the code
the session writes, so use a machine where that is acceptable.

The run directory keeps `project/`, each turn as `turn-N.json` and
`turn-N.diff`, and `result.json` with the replies, violations and denied tools.
`cost_usd` counts the whole session up to that turn, so do not add the turns up.
Read the replies as well: the grader sees which files changed, not whether the
questions and approaches made sense.

```sh
python3 -m unittest discover -s evals/workflow -p 'test_*.py'
```
