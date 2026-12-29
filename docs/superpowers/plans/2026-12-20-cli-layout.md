# CLI code layout — Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:subagent-driven-development.

**Goal:** Move the CLI code out of the repo root; only `main.go` stays at the root.

**Spec:** docs/superpowers/specs/2026-12-20-cli-layout-design.md (approved by the user on 20/12/2026).

## Global Constraints
- Target layout: `main.go` (calls `cli.Run`, embeds `go.mod`/`go.sum` and passes them down); `internal/cli` (usage, run, prompt, flag from main.go); `internal/project` (scaffold.go, project*.go, compose.go, update_swagger_config.go, template; the go.mod embedding becomes a parameter); `scaffold/embed.go` (package scaffold, embeds base/examples/agent-harness); `internal/tools/tools.go` (build tag tools).
- Tests move with the code they cover; tests that need the repo root walk up to `go.mod`.
- `go install github.com/viktorngo/go-fullstack@latest`, `go run .`, `go build .` do not change.
- Generated projects are the same BYTE FOR BYTE as from the CLI at commit a05f8cd: none (9 components), todo (9 components), rest-only, module `github.com/viktorngo/go-fullstack`, harness.
- Root: `go build ./... && go vet ./... && go test ./...` is green; `go mod tidy` is stable; `make test-skeleton`, `make example-todo` (vet+test in the project), `harness_examples --check` are green; the CI YAML is valid.
- Update every reference to the moved files (Makefile, CI, scripts, AGENTS.md/CLAUDE.md, README, docs/cli.md, scaffold README); do not edit historical specs/plans.
- Do not push. Every commit keeps build/vet/test green.

## Tasks
### Task 1: Move the CLI code into internal/ and scaffold/embed.go
Implement the whole target layout, fix tests, documentation, the Makefile, CI, and `.gitattributes`/`.gitignore` if needed, and check the byte comparison.
