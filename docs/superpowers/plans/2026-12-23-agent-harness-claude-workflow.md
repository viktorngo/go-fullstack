# Implementation plan: rework the Agent Harness Kit for Claude Code

> **For agentic workers:** use superpowers:executing-plans (or superpowers:subagent-driven-development if the user chooses it) to do the work task by task. Mark `- [x]` when done.

**Status:** approved by the user on 23/12/2026.

**Goal:** The kit loads itself in Claude Code, leads the user through brainstorm → spec → plan → implement and follows the project structure; Codex is gone.

**Architecture:** The kit sources in `scaffold/agent-harness/` have exactly the same paths as in the project. The CLI copies the files, merges the hooks into `.claude/settings.json` and keeps an existing `CLAUDE.md`. The process lives in four skills; `project.md` is the structure document that is always loaded; the SessionStart hook only adds what varies by project.

**Tech Stack:** Go (CLI and tests), Bash + jq (hooks, gate), standard Python 3 (evals), Claude Code.

**Spec:** [2026-12-23-agent-harness-claude-workflow-design.md](../specs/2026-12-23-agent-harness-claude-workflow-design.md)

## Global constraints

- Work on the branch `feat/agent-harness-claude-workflow`, one Conventional Commits commit per task. Do not push. Approving the plan is consent to these commits.
- The first commit includes both the spec and this plan.
- Every commit must pass `go vet ./...` and `go test ./...` at the repo root.
- Kit files are written in English. `scaffold/base` and the kit content outside `references/` do not mention the Order domain.
- Do not hand-edit generated files. Do not edit old specs and plans in `docs/superpowers/`.
- Do not copy the wording of superpowers.
- Scripts run with Bash 3.2 (macOS) and need no tools other than git, jq, awk.

## Review focus

Each line has a test in the task named in parentheses.

1. An old project has `agent-harness-codex` in `.boilerplate.json`: every CLI command still runs, and the Codex files are untouched. (Task 1)
2. `.claude/settings.json` already has `permissions` and its own hooks: keep everything; reinstalling does not duplicate hooks. (Task 2)
3. The project is in a path with spaces, or the session moves to a subdirectory after being opened at the root: the hooks still run. When Claude is opened directly from a subdirectory, Claude Code does not load the root's `settings.json`, so the hooks do not run; `CLAUDE.md` and the commit gate's message explain how to reopen from the root. (Task 2)
4. A second reviewer reports a bug after the first reviewer passed the change: the gate must block. (Task 3)
5. The project already has a `CLAUDE.md`: it is not overwritten, and the user sees how to load `project.md`. (Task 4)

---

### Task 1: Remove Codex

**Files**
- Delete: `scaffold/agent-harness/.agents/`, `scaffold/agent-harness/.codex/`, `internal/project/source_mcp_test.go`
- Modify: `internal/project/scaffold.go`, `commands.go`, `project.go`; `internal/cli/cli.go:31-32`; `scripts/harness_examples.go:35-39`; `commit-gate.sh` (drop the `.codex/go-harness` branch)
- Test: `internal/project/{project,compose,skeleton,skeleton_docs}_test.go`, `scripts/harness_examples_test.go`

**Interfaces produced**
- `const retiredCodexComponent = "agent-harness-codex"`; drop `codexHarnessComponent`, `codexCommitGate`.
- `const harnessReferenceDir` replaces `harnessReferenceDirs`.

**Steps**
- [x] Create the branch.
- [x] Write the test `TestRetiredCodexComponent`: the manifests `["rest","agent-harness-codex"]`, `["rest","agent-harness"]` and `["rest","agent-harness-claude-code","agent-harness-codex"]` can all be read and give, in order, `[rest]`, `[rest, agent-harness-claude-code]`, `[rest, agent-harness-claude-code]`. A manifest with a duplicate or unknown name still reports `invalid components`.
- [x] Write the test `TestAddRetiredCodexComponent`: `Add(..., ["agent-harness-codex"])` returns the error `component "agent-harness-codex" is no longer supported; use "agent-harness-claude-code"`. After `add` of another component, the existing `.codex/config.toml` file is unchanged and `.boilerplate.json` no longer has the Codex entry.
- [x] Run the two tests and confirm that they fail.
- [x] Change `readManifest`: filter out `retiredCodexComponent` before calling `ParseNames`; drop `want++`. Change `ParseNames`: the alias selects only Claude, and the Codex name returns the error above. Delete the catalog entry and the code in `render` that copies the gate.
- [x] Merge `TestAddAgentHarness` and `TestAddAgentHarnessSeparately` into one test for Claude: file conflicts, file list, manifest, repeated `add`.
- [x] Change the tests and `harness_examples` that still use two directories to one.
- [x] `go vet ./... && go test ./... && go run ./scripts harness_examples --check`: pass.
- [x] Commit `feat!: remove the Codex agent harness`.

### Task 2: Self-loading layout

**Files**
- Move within `scaffold/agent-harness/.claude/`: `agent-harness/skills/*` → `skills/*`; `agent-harness/agents/*` → `agents/*`
- Create: `scaffold/agent-harness/.claude/settings.json`, `internal/project/harness.go`, `internal/project/harness_test.go`
- Delete: `.claude/agent-harness/.claude-plugin/`, `.claude/agent-harness/hooks/hooks.json`
- Modify: `hooks/session-context.sh`, `hooks/review-complete.sh`, links in skills and agents, `scaffold.go` (catalog), `project.go` (`addComponents`), `references/claude-capabilities.md`

**Interfaces produced**
- `func mergeHarnessSettings(existing, kit []byte) ([]byte, error)`: adds to `hooks.<event>` the hook groups that have no command with the same `command` yet; keeps every other key. The result is identical to `existing` when there is nothing to add.
- `func installHarness(root *os.Root, files map[string][]byte) ([]rewrite, error)`: if the project already has `.claude/settings.json`, moves this file from `files` to `rewrite`. `addComponents` calls this function when it adds `claudeHarnessComponent`.
- The Claude catalog points to `agentHarnessSource + "/.claude"`.

**Content of `settings.json`:** only the `hooks` key. Commands have the form `bash "$CLAUDE_PROJECT_DIR/.claude/agent-harness/hooks/<name>.sh"`. The SubagentStop matcher is `^project-reviewer$`.

**Steps**
- [x] Write the table test `TestMergeHarnessSettings`: `{}`; with `permissions`; with its own hook on the same event; already with the kit's hooks (result identical byte for byte); strings with `&&` and `<` are not turned into `\u` codes; broken JSON or `hooks` of the wrong type reports an error that names `.claude/settings.json`.
- [x] Write the test `TestAddHarnessMergesSettings`: `add` keeps the old keys; with broken JSON `add` fails and the directory tree is unchanged; a clash on `.claude/skills/project-debug/SKILL.md` reports `already exists`.
- [x] Write the test `TestHarnessHooksRun`: create a project in a directory with spaces, take each command from `settings.json`, and run it from a subdirectory with `CLAUDE_PROJECT_DIR` and a sample payload. The commands exit 0 and stdout is JSON; `format-go.sh` formats a Go file.
- [x] Write the test `TestHarnessLinks`: every relative link in the kit's Markdown exists; every `SKILL.md` and agent has a `name` that matches its directory or file name and has a `description`; the strings `CLAUDE_PLUGIN_ROOT`, `agent-harness:` and `codex` (case-insensitive) are gone.
- [x] Run the tests and confirm that they fail; move the files and write code until they pass.
- [x] Run `claude -p --model haiku` in a temporary project and ask for the list of skills and agents: all the kit's skills are there without `--plugin-dir`.
- [x] `go vet ./... && go test ./...`: pass.
- [x] Commit `feat: load the agent harness without a plugin flag`.

### Task 3: Fix the commit gate

**Files**
- Modify: `scaffold/agent-harness/.claude/agent-harness/scripts/commit-gate.sh`, `hooks/review-complete.sh`
- Test: create `internal/project/harness_gate_test.go`

**Required behavior**
- `record-review` with a verdict other than PASS deletes `reviewer` and `checked` of the same snapshot and prints the reason to stderr.
- The last line has whitespace, backticks and `*` stripped from both ends before the exact match.
- `review-complete.sh` returns `{"systemMessage": "..."}` when the approval is not recorded or `jq` is missing; it still exits 0.
- `install` replaces an old hook if the hook is a regular file with the line `# Agent Harness Kit pre-commit hook and staged-review workflow.`; other hooks and symlinks are left as they are, exit 1.
- `go_paths` is renamed to `gated_paths`, adding `':(glob)**/*.proto'`.
- Default `check`: after `go test` and `go vet` of each module, run `make lint-arch` if the module's `Makefile` has this target. On failure, print `agent-harness: make lint-arch failed in <module>; the first run downloads the tool and needs network access.` A command declared after `prepare --` still replaces the whole default set.

**Steps**
- [x] Write tests in a temporary Git repo with a small Go module: `TestGateApprovalFlow` (the guard blocks before review, blocks before check, lets through after check, blocks when the index changes), `TestGateRevokesApproval`, `TestGateAcceptsWrappedPass` (`` `...` ``, `**...**`, trailing spaces; `PASS` with other words is still rejected), `TestGateInstallUpgrades`, `TestGateCoversProto`, `TestGateRunsArchLint` (a fake Makefile whose `lint-arch` succeeds, fails, or has no target), `TestReviewHookReportsMissingJQ`.
- [x] Run the tests and confirm that the new behaviors fail; fix the scripts until they pass.
- [x] Run `bash -n` on every kit script with `/bin/bash`.
- [x] `go vet ./... && go test ./...`: pass.
- [x] Commit `fix: make the harness commit gate revoke, report and upgrade`.

### Task 4: `CLAUDE.md`, `project.md` and session start context

**Files**
- Create: `scaffold/agent-harness/CLAUDE.md`, `.claude/agent-harness/instructions/project.md`
- Modify: `instructions/principles.md`, `hooks/session-context.sh`, `scaffold.go` (the catalog adds `agentHarnessSource + "/CLAUDE.md"`), `harness.go`, `commands.go` (`Add`)

**Interfaces produced**
- `installHarness` drops `CLAUDE.md` from `files` if the project already has one.
- `const harnessImport = "@.claude/agent-harness/instructions/project.md"`. After adding the kit, `Add` prints `CLAUDE.md was kept. Add this line to it: @.claude/agent-harness/instructions/project.md` if the existing file does not contain this line yet.

**Content**
- `CLAUDE.md`: the file name as the title, the line that loads `project.md`, and an empty section where the user writes their own rules.
- `project.md` (at most 700 words): directory map; DTO/DO/PO layer table and import rules; `make` commands; generated files that must not be hand-edited; process selection table; approval rules; preference for this process and `docs/specs`, `docs/plans` when another process plugin is present; links to the three structure documents.
- `session-context.sh` (at most 150 words): installed components from `.boilerplate.json`; plans that still have `- [x]` boxes, with their `Status`; a reminder to install the commit gate when the repo has no hook yet; a report of missing Git or `gopls`. Do not repeat the content of `project.md`.

**Steps**
- [x] Write the test `TestHarnessClaudeMD`: `new` creates a `CLAUDE.md` with `harnessImport`; `add` leaves an old file unchanged and prints the instruction; if the old file already has the load line, nothing is printed.
- [x] Write the test `TestSessionContext`: all components; names the unfinished plan; does not name a finished plan; with and without the gate; outside Git; a missing `.boilerplate.json` still returns valid JSON.
- [x] Write a word limit test and extend `skeletonGuides` to check that every path in `project.md` exists in a `none` project.
- [x] Run the tests and confirm that they fail; write content and code until they pass.
- [x] `go vet ./... && go test ./...`: pass.
- [x] Commit `feat: give generated projects a CLAUDE.md with the layering contract`.

### Task 5: The four process skills

**Files**
- Create: `.claude/skills/brainstorm/SKILL.md`, `write-spec/{SKILL.md,spec-template.md}`, `write-plan/{SKILL.md,plan-template.md}`, `implement-plan/SKILL.md`
- Delete: `.claude/skills/project-design/`, `.claude/skills/project-plan/`, `references/feature-execution.md`, `instructions/workflow.md` (kept until this task because the old skills still link to them)
- Modify: `project-change`, `project-debug`, `project-review`, `project-verify`, `frontend-change`, the three agents, `add-a-resource.md`

**Content requirements**
- Each process skill has: when to use it, entry conditions, steps, the stop, the next step. At most 600 words per file, not counting templates.
- `brainstorm`, `write-spec`, `write-plan` end the turn with one approval question. Each skill states clearly what is not approval and how to handle "just do it".
- The approval question includes the file path. When "just do it" needs several tasks, write a plan with `Status: Not reviewed`.
- Small work and "just do it" do not commit on their own. If the project has no Git yet, do not commit, only suggest initializing it.
- The agent replies and writes specs and plans in the user's language.
- `spec-template.md`: `Status`, purpose, scope, chosen option, the layer table as in the design, required components, acceptance criteria.
- `plan-template.md`: `Status`, spec link, branch, and tasks with layers, files, interfaces, a sample file or `none` with a document, tests, check commands, commit.
- `implement-plan`: check `Status`; create a branch when on `main` or `master`; test first; run `go test ./...`, `go vet ./...`, `make lint-arch`; review each task with `project-reviewer`; the gate when installed; no questions between tasks; the four reasons for which it may stop; resuming after context loss.
- `project-implementer` gets the `Bash` tool, only to run tests and code generation commands; it does not commit.

**Steps**
- [x] Write the test `TestHarnessWorkflowSkills`: exactly nine skills; the old skills are gone; the four process skills link to the next skill; `write-spec`, `write-plan`, `implement-plan` and the three agents link to `kratos-ddd.md`, `pattern-map.md`, `add-a-resource.md`; the spec template has all six layer rows; word limits.
- [x] Run the test and confirm that it fails; write content until it passes.
- [x] `go vet ./... && go test ./...`: pass.
- [x] Commit `feat: guide features through brainstorm, spec, plan and implementation`.

### Task 6: Evals and CI

**Files**
- Modify: `evals/workspace.py` (drop the `AGENTS.md` copy), `evals/project-*/{eval.py,README.md}` (`AGENTS.md` → `CLAUDE.md`, drop Codex and `--plugin-dir`), `.github/workflows/go.yml`
- Create: `evals/workflow/{eval.py,test_eval.py,README.md}`

**Interfaces produced**
- `python3 evals/workflow/eval.py run <new-directory> [--case feature|small|just-do-it] [--model M]`: creates an `--example none` project with `rest` and the kit, runs `claude -p --output-format json`, continues the turns with `--resume`, and saves the log and diff of each turn.
- `def grade_turn(stage, changed, files) -> list[str]`: returns the list of violations; a pure function so that tests need no model. `stage` is one of `brainstorm`, `spec`, `plan`, `implement`, `small`, `just-do-it`.
- Tool permissions are granted only within the temporary directory; do not use the flag that skips all permissions.

**Steps**
- [x] Write tests for `grade_turn`: one passing case and one violating case per stage (code changed before approval; a plan present before the spec is approved; code in the wrong layer; small work creates a spec).
- [x] Run the tests and confirm that they fail; write `eval.py` until they pass.
- [x] Add a CI step `python3 -m unittest discover -s evals/<name> -p 'test_*.py'` for explorer, reviewer and workflow.
- [x] Run all three unit test suites and `go test ./...`: pass.
- [x] Commit `test(evals): cover the approval workflow in generated projects`.

### Task 7: Docs

**Files:** `README.md`, `docs/cli.md`, `AGENTS.md`, `scaffold/base/README.md`, `scaffold/examples/order/README.md.tmpl`, `scaffold/base/.dockerignore`

**Steps**
- [x] Remove Codex and `--plugin-dir`. Describe the four steps, the shortcuts, commit gate installation and `CLAUDE.md`.
- [x] Add a section on updating an old project by hand: commit first, remove `.claude/agent-harness`, drop the two harness entries from `.boilerplate.json`, run `go-fullstack add agent-harness`, rerun `install`. Try exactly these steps on a project generated by the CLI at commit `b6943c9`.
- [x] `grep -rni codex` outside `docs/superpowers/` leaves only the code that handles the retired component, its tests and the line about updating old projects.
- [x] `go test ./...`: pass.
- [x] Commit `docs: describe the Claude Code workflow harness`.

### Task 8: Verify with real Claude Code

**Steps**
- [ ] Run `evals/workflow` with `feature`, `small`, `just-do-it` on a new project. Every turn must meet the conditions in the spec's verification table.
- [x] Run `feature` once more with the superpowers plugin enabled: it still uses `docs/specs`, `docs/plans`.
- [x] In the project of the `feature` case, install the gate and complete one commit through a real review to confirm that the SubagentStop hook records the approval.
- [x] On failure, fix the skill and rerun that case. Record every run, including failed ones, in the results section below.
- [x] Run `go vet ./...`, `go test ./...`, `make test-skeleton`, `go run ./scripts harness_examples --check` one last time.
- [x] A new reviewer reads the whole diff of the branch against `main`; fix the confirmed bugs.
- [x] Commit `test: record the harness workflow results`.

## Verification results

24/12/2026, Claude Code 2.1.332, main model `claude-opus-5-5`, subagent
`claude-sonnet-5-5`. The cost is the number Claude Code reports in the last
turn; this number accumulates over the session and is not for a single turn.

| Run | Result | Cost (USD) | Notes |
|---|---|---|---|
| `small` | PASS | 0.27 | One turn, no spec or plan created. |
| `just-do-it` | PASS | 1.37 | One turn, with an independent reviewer, no commit. |
| `feature`, commit gate, run 1 | FAIL at turn 6 | 1.32 | Turns 1–5 pass. The eval's allowlist lacked `go-fullstack add`; the eval has been fixed. |
| `feature`, with superpowers 7.0.2, run 1 | FAIL at turn 5 | 4.52 | Turns 1–4 pass, same allowlist bug. It still uses `docs/specs` and `docs/plans`. |
| `feature`, commit gate, run 2 | FAIL at turn 5 | 10.19 | All four tasks done, five commits through the gate, one reviewer per task; `go test`, `go vet`, `make lint-arch` pass. The only box still open is the first Atlas migration: the machine does not have `atlas`. Claude reported that this step was not done and did not tick it. |
| `feature`, with superpowers 7.0.2, run 2 | FAIL at turn 6 | 8.94 | Turn 5 finished three tasks, returned the spec to `Draft` because `oauth2` needs a scope and then asked for approval again, as the rules require; the runner did not support this at the time, so it was fixed and the session was allowed to continue. Turn 6 finished the last task; test, vet and lint pass. The only box still open is the trial run of the server, because the eval session was not granted permission. |

No `feature` run has fully passed yet. To get one, rerun on a machine
that has `atlas` and Docker, with permission to run the server.

The earlier runs placed the project in the scratchpad directory of the Claude
Code session, where `CLAUDE.md` is not loaded, so they are invalid: `small` PASS (0.44 USD),
`just-do-it` PASS (1.09 USD), `feature` FAIL at turn 5, two other `feature` runs were
stopped midway. The runner now asks a probe question before each run to detect this problem.

Separate trial of opening Claude Code from a subdirectory (Sonnet, 0.28 USD): it still enters
brainstorm and changes nothing, but does not remind the user to reopen from the root directory.

Final check on the repo: `go vet ./...`, all Go tests (`internal/project`
81/81), `make test-skeleton`, `harness_examples --check` and the eval's 15 unit tests
all pass. Not verified: Atlas migrations, real MySQL and a real IdP in the
project that the eval creates.
