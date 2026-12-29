# Todo as an overlay in scaffold/examples/todo — Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development.

**Goal:** The repo's root tree is a skeleton without Todo (buildable, testable). Todo is an overlay in `scaffold/examples/todo/` that the CLI applies with `--example todo`.

**Spec:** `docs/superpowers/specs/2026-12-19-skeleton-without-todo-design.md` (base) and the user's instruction of 19/12/2026: "no need to care about running projects, just change things directly; if tests are lost, rewrite them".

## Global Constraints

- The Todo output does not need to stay byte-identical, and compatibility with previously generated projects is not needed. `TestSourcePathsTodoMatchesLegacy` and the legacy manifest (no `example` = todo) may be changed or dropped if they get in the way; record the reason in the report. Keep manifest `version: 2` for none; todo may state `example: todo` explicitly.
- Generated projects (`none` and `--example todo`) must build and pass `go vet`, `go test ./...`, `archtest`, and the `go-arch-lint` v1.19.3 check. This is the main acceptance criterion, replacing the golden bytes.
- The layering contract in CLAUDE.md. No secrets. No push.
- Todo code in the overlay has the suffix `.go.tmpl` (because it imports `internal/data/ent` and `api/todo/v1`, which are no longer at the root). Do not place a nested `go.mod` in the overlay.
- After each task `go vet ./...` and `go test -short ./...` are green; `template.go` (go:embed) is changed in the same commit as the file move.
- Operations demos (`deploy/kubernetes`, `deploy/observability`, `examples/keycloak`, the `compose.yaml` stack that runs on the Todo root tree, the root Dockerfile, evals/workspace.py): out of scope; leave them as they are, and if the move breaks them, record that in the report with a list, do not fix them. Do not write an `absorb` command. The CI job `example-todo` runs on every PR.

## Design (summary)

- `sourcePaths` still returns logical paths; `render` reads files from the root tree and, if the example is `todo`, merges in files from `scaffold/examples/todo/<target>` (the overlay wins; `.go.tmpl` drops `.tmpl`). The overlay applies only to paths that `sourcePaths(names,"todo")` selects, so it is still split by component.
- The final root tree = the current content of `scaffold/skeleton/**` (the none form); `scaffold/skeleton/` and `skeletonVariants` are deleted. The tokens `{{SERVICE_NAME}}`, `{{ENV_PREFIX}}`, `{{MODULE}}` are still replaced in every file. Go files at the root that have tokens must still compile (the tokens are inside strings).
- The Todo version of files that have two forms (cmd/server/components/*, internal/server/*, internal/data/data.go, internal/conf/conf.proto, internal/observability/operation.go, internal/transport/kafka/metrics.go, internal/openapi/openapi.go, openapi-ts.config.mjs, README.md, Makefile, Dockerfile, .gitlab-ci.yml, configs/*, web/*) moves into the overlay as the replacement; the none version becomes the real file at the root.
- Todo only: `api/todo/v1`, `internal/biz/todo*`, `internal/data/{todo*,outbox_metrics}`, `internal/data/ent`, `internal/service/todo*`, `atlas.hcl`, `deploy/migrations`, `configs/todo.yaml`, `web/{todo.css,todos.ts,list-page.ts}`, `clients/typescript/generated`, `web/.lint/pagination.test.mjs`, `.github/workflows/frontend-contract.yml`, the source `compose.yaml` (if `renderComposeFor` reads it) go into the overlay.
- The root `go.mod/go.sum` are the pin source for generated projects: `go mod tidy` at the root may drop modules that only Todo uses; add a `//go:build tools` file with blank imports, or an equivalent mechanism, so that the pins stay intact.
- `scripts/harness_examples.go` reads its source from `scaffold/examples/todo/`. `skeleton_drift_test.go` changes its sources: "real" = overlay, "skeleton" = root file; it still catches drift.
- Todo tests no longer run on the root tree: rewrite them or move them to the CI job `example-todo`, which generates an `--example todo` project (components rest,grpc,consumer,worker,oauth2,cronjob,frontend-react, module `github.com/viktorngo/go-fullstack` so that the module replacement is the identity), then runs `go vet`, `go test ./...` (MySQL for the outbox test) and `go generate ./internal/data/ent` and compares the diff. Add `TestRootTreeHasNoTodo`, which scans the root tree according to `git ls-files` (excluding `scaffold/examples/`, harness examples, docs, evals, `examples/`, the `deploy/` demo).

## Tasks

### Task 1: Overlay mechanism and materialize
Add an overlay resolver to `render`, `scaffold/examples/todo/` (empty, with a README that describes the conventions), the embed line, `scripts/example_todo` (materializes the Todo project into a given directory, using `newProject`), and the CI job `example-todo`. Tests: an overlay file wins over the root file for example todo and is ignored for none; `.go.tmpl` loses its suffix; the overlay applies only to selected paths. Check: all existing tests are still green.

### Task 2: Move text, configuration and web to the overlay
Move the non-Go files (README, Makefile, Dockerfile, .gitlab-ci.yml, configs, web, .lint, generated client TS, frontend-contract.yml, openapi-ts.config.mjs) according to the design: the Todo version goes into the overlay, the none version (from `scaffold/skeleton`) becomes the real file. Update `template.go`, the tests, `renderComposeFor`. Check: the generated none and todo projects pass the acceptance criteria (build, test, archtest, arch-lint, frontend lint if present).

### Task 3: Move Go, ent, api, migrations; delete skeleton
Root `cmd/server`, `internal/server`, `internal/data/data.go`, `conf.proto` (regenerate `conf.pb.go`), `internal/observability`, `internal/transport/kafka/metrics.go`, `internal/openapi` take the none form; Todo code goes into the overlay (`.go.tmpl`); delete `scaffold/skeleton/` and the old `skeletonVariants`/`skeletonFiles` if unused; rewrite or move the root-only tests that use Todo (oauth2_grpc/http test, grpc_trace_test, ...) with a fake service; pin go.mod. Check as in Task 2 plus `go build ./...` at the root, `grep -ri todo` at the root.

### Task 4: Harness, cleanup, docs
`harness_examples` reads from the overlay (drop the redundant CI comparison step), `skeleton_drift_test` changes its sources, `TestRootTreeHasNoTodo`, update README/AGENTS.md/CLAUDE.md/Makefile/go.yml/docs for the new structure, and list clearly the operations demos that are affected.
