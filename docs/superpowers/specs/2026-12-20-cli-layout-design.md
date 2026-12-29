# CLI code layout — short design

**Date:** 20/12/2026. **Status:** awaiting user approval.

## Purpose
The repo root still has 22 `.go` files of the CLI (about 6,600 lines including tests), all in one `main` package. The user finds this messy and wants them moved out of the root. `main.go` stays at the root so that `go install github.com/viktorngo/go-fullstack@latest` does not change (user decision, 20/12/2026).

## Goals / non-goals
- Goal: the root has only `main.go`, `go.mod`, `go.sum`, `Makefile`, documentation, and the directories `internal/`, `scaffold/`, `docs/`, `scripts/`, `demos/`, `evals/`.
- Goal: CLI behavior and the output of generated projects do not change, checked by a byte-for-byte comparison with the CLI at the current HEAD.
- Non-goal: renaming commands, changing the content of `scaffold/`, splitting into smaller packages than needed.

## Options considered
1. **One package `internal/generator` holding both the commands and the engine.** Easiest, but `main.go` becomes an empty shell and the package is still large.
2. **Two packages: `internal/cli` (command parsing, interactive prompts) and `internal/project` (render, update, lock, transaction, oauth2, compose, swagger).** This option is chosen. The current code shares many types (`rewrite`, `*os.Root`), so the engine stays in one package instead of being split further.
3. Split the engine into several packages (`compose`, `swagger`, ...). Rejected: it must export many names and creates circular dependencies, for little benefit.

## Target layout
```
main.go                       calls cli.Run; holds //go:embed go.mod go.sum
internal/cli/                 from main.go: usage, run, prompt, flag
internal/project/             scaffold.go, project*.go, compose.go, update_swagger_config.go
scaffold/embed.go             package scaffold, //go:embed base, examples, agent-harness
scaffold/{base,examples,agent-harness}
internal/tools/tools.go       from tools.go (build tag tools, keeps the go.mod pins)
```
Tests move with the code they cover. Tests that need the repo root path (`skeleton_*_test`, `smoke_*_test`, `source_mcp_test`) find the root by walking up to `go.mod`.

## Constraints
- `go:embed` cannot read `..`: `go.mod`/`go.sum` must be embedded from `main.go` at the root and passed down to `project` (pinnedMod); the `scaffold/` part is embedded from package `scaffold`.
- The Makefile, CI, `scripts/` and documentation currently call `go run .`/`go build .`: these stay correct because `main.go` is at the root. Only change the places that point to moved Go files.
- The output of generated projects is byte-for-byte the same as the previous version (none, todo with 9 components, rest-only, template module).
- Do not push.

## Left to the builder
The names of the functions exported between `cli` and `project`; how `scripts/` reuses the engine (it currently calls the CLI through `go run`).
