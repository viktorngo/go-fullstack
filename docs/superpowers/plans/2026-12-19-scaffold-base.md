# Split the skeleton into scaffold/base — Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:subagent-driven-development.

**Goal:** The repo root keeps only the CLI code, `scaffold/`, `docs/`, `scripts/`, `evals/`, `examples/`. The whole project skeleton (without Todo) moves into `scaffold/base/`; the Todo overlay stays in `scaffold/examples/todo/`.

**User's decision (19/12/2026):** option B, "split the skeleton into scaffold/base". The user still allows dropping compatibility with old projects and the operations demos; tests that are lost get rewritten.

## Global Constraints
- Generated projects (`none` and `--example todo`, 9 components) must match the output at HEAD 861fa65 byte for byte except for justified changes; acceptance criteria: build, vet, test, archtest, go-arch-lint v1.19.3, gofmt, no drift after `make generate`.
- The skeleton's Go code in `scaffold/base/**` has the suffix `.go.tmpl`, otherwise it is compiled as part of the CLI module with wrong imports; do not place a nested `go.mod` (go:embed rejects it). The skeleton's `*_test.go` files are also `.go.tmpl`.
- Skeleton tests that used to run at the root (internal/server, transport/kafka, transport/temporal, cmd/server, archtest...) now run through a generated project: add a CI job and `make test-skeleton` (generate `none` with every component into a temporary directory, then `go vet ./... && go test ./...`); the CLI tests at the root stay as they are.
- The root `go.mod/go.sum/tools.go` remain the pin source for `pinnedMod`; `tools.go` must still have all the blank imports so that `go mod tidy` at the root does not drop modules that the skeleton needs, and the root still passes `go build ./...`, `go vet ./...`, `go test ./...`.
- Clean up the files with the same name: `scaffold/Makefile|Dockerfile|README.md|buf.yaml|configs|internal|oauth2-disabled.go.tmpl` become a single set in `scaffold/base/`; the repo README (root) covers only the CLI. `agent-harness` stays where it is (`scaffold/agent-harness`).
- Gather the demos (`deploy/`, `compose.yaml`, `examples/`, `evals/`) into `demos/` (or keep `examples/`+`evals/`) and update the references; they remain dormant, stated clearly in the README.
- Do not push. Every commit keeps `go vet ./...` and `go test -short ./...` green at the root.

## Tasks
### Task 1: Move the skeleton into scaffold/base
`git mv` every skeleton file (api, cmd, internal, web, configs, clients, Makefile, Dockerfile, README, buf*, openapi-ts.config.mjs, .gitlab-ci, .dockerignore... whatever `sourcePaths` renders from the root) into `scaffold/base/<same path>`, renaming `.go` to `.go.tmpl`; change `render`/`sourcePaths`/`template.go`/the overlay resolver so that the source root is `scaffold/base`; merge the set of files with the same name in `scaffold/`; fix the tests, the drift test, `TestRootTreeHasNoTodo` (scans `scaffold/base`), harness_examples and the root Makefile.
### Task 2: Test the skeleton through a generated project + clean up demos + docs
`make test-skeleton`, the CI job, move the skeleton tests, gather the demos, update README/AGENTS.md/CLAUDE.md/docs/cli.md/the overlay README for the new structure, fix the "dormant demos" section.
