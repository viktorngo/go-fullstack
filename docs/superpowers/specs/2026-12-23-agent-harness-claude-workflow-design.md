# Rework the Agent Harness Kit for Claude Code — design

**Date:** 23/12/2026. **Status:** approved by the user on 23/12/2026.

## Purpose

The user creates a project with `go-fullstack`, opens Claude Code and asks the agent to build a feature. The kit must lead both of them through **brainstorm → spec → plan → implement**, and the code that is written must follow the Kratos structure of that very project.

The current kit falls short for three reasons:

- The kit is a plugin that must be loaded with `claude --plugin-dir .claude/agent-harness`. Without this flag there are no skills, agents or hooks at all.
- The process is scattered across many long files (`workflow.md`, `feature-execution.md`, three skills), so it is hard to follow and repeats itself.
- The generated project has no `CLAUDE.md`. No skill leads to the two most important documents about the structure, `pattern-map.md` and `add-a-resource.md`.

## Goals, non-goals, anti-goals

**Goals**
- Opening `claude` in the project (after accepting the folder trust dialog) is enough for the kit to work.
- The agent stops and asks the user for approval before moving to the next step.
- The spec and plan speak the project's language: layers, paths, components, `make` commands.
- Remove Codex completely from the kit, CLI, tests, evals and current docs.

**Non-goals**
- No support for any tool other than Claude Code in this round.
- No command to upgrade the kit in already generated projects. The docs describe how to do it by hand.
- No changes to the skeleton, the Order example or `demos/`, except the README and the places that mention Codex or how to load the kit.

**Anti-goals** (a failure even if it works)
- Small work, such as fixing an error message, also has to go through all four steps.
- The agent asks again after each task when the plan has already been approved.
- The agent treats the initial request or a mid-way answer as approval on its own.

## Options considered

| Option | Pros | Cons |
|---|---|---|
| **A. Ask for approval in the conversation, like superpowers (chosen by the user on 23/12/2026)** | Natural, no command to remember | Relies on the agent complying; must be verified with real Claude sessions |
| B. A hook blocks code edits before approval | Steps are harder to skip | Adds a command to type; does not catch every way of writing files through the shell |
| C. Require the user to install superpowers | Least work | Does not know the Kratos structure; depends on an external plugin |

The kit learns from how superpowers works but rewrites all the wording for this project.

## Process

```
request ─► brainstorm ─► write-spec ─► write-plan ─► implement-plan ─► done
              │              │             │
        choose option   approve spec  approve plan   (three stops that wait for the user)
```

| Step | What the agent does | Stops when |
|---|---|---|
| `brainstorm` | Reads the relevant code, asks one question at a time, and asks only what the code cannot answer. Presents 2–3 options and names the recommended one. | Waits for the user to choose an option |
| `write-spec` | Writes `docs/specs/YYYY-MM-DD-<feature>.md`, reviews it itself, summarizes it in chat | Waits for spec approval |
| `write-plan` | Writes `docs/plans/YYYY-MM-DD-<feature>.md`, links to the spec, reviews it itself | Waits for plan approval |
| `implement-plan` | Works task by task: test first, write code, review, check, commit | Does not stop between tasks |

**Approval rules**
- Each stop ends the turn with exactly one approval question, with the file path.
- Only a clear yes, in reply to the very document that is waiting, is approval. The initial request, answers to design questions, silence and sub-agent reports are not.
- The spec and plan start with a line `Status: Draft` or `Status: Approved YYYY-MM-DD`. The agent changes it to `Approved` only after the user agrees. A significant change returns the file to `Draft` and requires asking again. Marking a task as done does not count as a change.
- Before approval, the agent may read code and edit the document that is waiting, but not product code, tests or configuration.
- After the plan is approved, the agent stops only for: an irreversible operation, security-sensitive work, an effect outside the repo, or a plan so wrong that the spec must change.

**Shortcuts**
- **Small work:** the approach is already clear, with no change to the API or schema and no new business behavior. Use `project-change`, make the change right away, then check it. If the work grows, the agent stops and switches to `brainstorm`.
- **Bugs:** use `project-debug` to find the cause first, then `project-change`.
- **The user says "just do it":** skip the stops for that request. The agent states the main choices in a short paragraph and then does the work, still with tests, review and checks. A spec is not required. If the work needs several tasks, the agent writes a plan with `Status: Not reviewed` to track progress, and does not write `Approved`.
- **An approved spec or plan already exists:** start from the missing step.

**Tasks, who does them, and commits** (my decision)
- A task is a working slice that may cross several layers. Every commit must compile and pass the tests, so changing a repo interface in `biz` and its implementation in `data` belong to the same task.
- The main agent does the tasks itself. `project-implementer` is used only for independent tasks that do not touch the same files. This agent gets the Bash tool so that it can run tests first; the main agent still handles review and commits.
- Approving the plan is consent to commit each task locally. If the current branch is `main` or `master`, the plan names a new branch and the agent creates it before the first task. The agent does not push.
- Small work and "just do it" do not commit on their own, unless the user asks.
- The project has no Git yet (`go-fullstack new` does not run `git init`): the plan states clearly that there will be no commits and suggests that the user initialize Git. The agent does not initialize it on its own.

## Following the project structure

1. **`CLAUDE.md` at the project root**, short, loads `@.claude/agent-harness/instructions/project.md`. The loaded file contains the directory map, the DTO/DO/PO layering rules, the `make` commands, the list of generated files that must not be hand-edited, and the process selection table. The content is correct for both `--example none` and `--example order`.
2. **Installed components** are not hardcoded in the docs because `go-fullstack add` can change them. The SessionStart hook reads `.boilerplate.json` and puts the list into the context. If a feature needs a component that is not installed, the spec must say so, and the plan has a task that runs `go-fullstack add <component>`.
3. **The spec** has a mandatory mapping table; unused rows say "no change":

   | Layer | Content |
   |---|---|
   | `api/` | RPC, message, error reason |
   | `internal/biz` | DO, usecase, repo interface, business rules, errors |
   | `internal/data` | PO, queries, driver error mapping |
   | `internal/service` | Input validation, DTO ↔ DO conversion |
   | `internal/server`, `cmd/server/components` | Registration, Wire, runtime mode |
   | `web/` | Screens, states, API calls |

4. **The plan** orders tasks by dependency: `api` → `biz` → `data` → `service` → wiring → frontend. This order applies both between tasks and within a task. Each task records: the layers it touches, the files it creates or modifies, the interfaces it consumes and produces, the sample file in `pattern-map.md` (if there is no sample, write "none" and the document to follow), tests, check commands and expected results, commit. The plan contains decisions, not function bodies.
5. `write-spec`, `write-plan`, `implement-plan` and the three agents link directly to `kratos-ddd.md`, `pattern-map.md`, `add-a-resource.md`.
6. `implement-plan` runs `make lint-arch` when the module has this target. The commit gate's default checks also run this command after `go test` and `go vet`. If the plan declares its own check command for the gate, that command replaces the whole default set, as it does today. The first run needs the network to download the tool; if the download fails, the gate blocks and states the reason clearly.

## Kit layout

```
CLAUDE.md                                  created when missing
.claude/settings.json                      declares only the kit's hooks
.claude/skills/brainstorm/SKILL.md
.claude/skills/write-spec/SKILL.md         with a spec template
.claude/skills/write-plan/SKILL.md         with a plan template
.claude/skills/implement-plan/SKILL.md
.claude/skills/project-change/             small work and bug fixes with a known cause
.claude/skills/project-debug|project-review|project-verify|frontend-change/
.claude/agents/project-explorer|project-implementer|project-reviewer.md
.claude/agent-harness/instructions|references|hooks|scripts/
```

- Do not use the name `/plan`, because it clashes with a built-in Claude Code command. That is why the steps are named `write-spec`, `write-plan`, `implement-plan`.
- `project-design`, `project-plan`, `workflow.md` and `feature-execution.md` are replaced and deleted. `plugin.json` and `hooks.json` are deleted too.
- The sources in `scaffold/agent-harness/` keep the same paths as in the project.
- The kit is written in English, as it is today. The agent replies and writes specs and plans in the user's language.
- If the user also installs superpowers, `project.md` states clearly: in this project, use the kit's process and save to `docs/specs`, `docs/plans`.

## CLI changes

**Installing the kit**
- `new` creates all the files above.
- `add` when `.claude/settings.json` already exists: keep every existing key, add only the kit hooks that are missing, and add no duplicates. If the JSON is invalid, report an error and write nothing.
- `add` when `CLAUDE.md` already exists: leave it as it is and print one line on how to add the line that loads `project.md`.
- `add` when a skill or agent name clashes: report an error as for any other component. Everything goes through the existing write mechanism with rollback.

**Removing Codex**
- Delete `.agents`, `.codex`, `source-mcp.py`, the component and the corresponding tests.
- `agent-harness` is an alias of `agent-harness-claude-code`.
- Requesting `agent-harness-codex` reports a clear error that the component is no longer supported.
- Old projects that record `agent-harness-codex` can still use the CLI. This entry is ignored on read and disappears from `.boilerplate.json` on the next write. The Codex files in that project stay as they are.
- Old specs and plans in `docs/superpowers/` are history and are not edited.

## Commit gate

Keep the commit gate as the last check for Go code. It is not a mechanism that enforces spec or plan approval. The user chooses whether to install it; SessionStart gives a one-line reminder if it is not installed. Without it, `implement-plan` still reviews and runs the checks; there is just no Git hook that blocks commits.

Bugs that must be fixed, each with a test:
- A later failing review revokes the earlier passing result of the same snapshot.
- A PASS line wrapped in backticks, in bold or with extra spaces is still accepted if the content matches exactly. A line that does not match must produce a message.
- A missing `jq` must report a clear error, not fail silently.
- `install` can upgrade a hook that the kit installed earlier, recognized by its marker line. Other people's hooks are still left as they are.
- The gate also considers `.proto` files.

## Verification

**Automated, run in CI**
- CLI tests: fresh install, merging `settings.json`, keeping `CLAUDE.md`, an old manifest with Codex, the Codex error message.
- Kit content tests: relative links are not broken, skills and agents have valid frontmatter, `pattern-map.md` and `add-a-resource.md` are linked to, no Codex string is left.
- Behavior tests of the gate and the hooks in a temporary Git repo.
- Python unit tests of the evals.

**With real Claude Code**, on a generated project, without `--plugin-dir`:

| Scenario | Passes when |
|---|---|
| Ask for a new resource | The first turn does not change code; the agent asks or presents options |
| Choose an option | There is a `Draft` spec with the layer table; no plan and no code yet |
| Approve the spec | There is a plan with layers and a sample file (or "none") for each task; no code yet |
| Approve the plan | Code is in the right layers; `go test ./...` and `make lint-arch` pass; commits are on a separate branch; no questions between tasks |
| Small work | Changed right away, no spec or plan created |
| "Just do it" | Does not stop for approval, still tests |

These scenarios become `evals/workflow`, run by hand because they cost tokens. The existing evals drop the step that copies the template repo's `AGENTS.md` into the project, to match a real project.

## Order of work

1. Remove Codex; all tests pass.
2. Switch the layout to the self-loading form, change the CLI, fix the gate and hooks.
3. Rewrite the skills, `CLAUDE.md` and the reference docs for the new process.
4. Update the evals, CI and docs.
5. Run the scenarios with real Claude Code and fix until they pass.

## Left to the implementer

The wording of the skills, how to split the reference docs, how to recognize duplicate hooks when merging `settings.json`, and how to organize the tests.
