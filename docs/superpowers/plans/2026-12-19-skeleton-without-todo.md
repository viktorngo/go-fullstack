# Generated projects without Todo by default: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `go-fullstack new` generates by default a skeleton that has no Todo but has machine-enforced architecture guardrails and a sample in the harness; the `--example todo` flag generates the full version that exists today.

**Architecture:** Selection changes from `sourcePaths(names)` to `sourcePaths(names, example)`. With `example == "none"`, the Go files that contain Todo today are replaced by variants in `scaffold/skeleton/` at `render` time (the same mechanism as `scaffold/oauth2-disabled.go.tmpl`). The template repo keeps Todo unchanged as the fixture and the source for the harness sample.

**Tech Stack:** Go 1.27, Kratos v3, Wire, ent, Atlas, buf, `github.com/fe3dback/go-arch-lint`, GitHub Actions (template) and GitLab CI (generated project).

**Spec:** `docs/superpowers/specs/2026-12-19-skeleton-without-todo-design.md`

## Global Constraints

- The new flag accepts only `--example todo`; an unknown value returns an error. Old flags, and the old behavior when `--example todo` is used, do not change.
- Do not delete Todo from the template repo; `evals/` stays as it is.
- The default output has no `todo` string (case-insensitive) left in generated files, except `references/examples/` and `references/add-a-resource.md`. The scope includes `web/*/src`, `package.json`, `package-lock.json`.
- `project update` never deletes the Todo files of an old project.
- Do not put secrets into generated files; generated files are in the same commit as their source; Conventional Commits.
- Do not hand-edit `*.pb.go`, `*_grpc.pb.go`, `*_http.pb.go`, `wire_gen.go` in the template repo; use `make api`, `make config`, `make all`. The `wire_gen.go` variants in `scaffold/skeleton/` are generated with `wire` and then committed.
- Layering follows `CLAUDE.md`: service ↔ biz ↔ data; do not reverse the import arrows.

## Review Focus

1. `--example todo` with a set of components in which none uses Todo (for example only `cronjob`): report a clear error, do not ignore it silently. Tested in Task 2.
2. `add rest` to a default project, then `add consumer`: no Todo file appears. Tested in Task 2.
3. An old project (manifest without the `example` key) runs `add`/`update`: treat it as `todo`, and do not delete or replace any file. Tested in Task 2.
4. No default combination of components (including SPA only and `cronjob` only) contains the string `todo`. Tested in Tasks 4 and 5.
5. `archtest` and `go-arch-lint` do not fail on an empty skeleton but fail on wrong fixtures. Tested in Task 6.
6. The real Todo code is changed without running `make harness-examples`: CI fails. Tested in Task 7.

---

### Task 1: go-arch-lint spike (decision gate)

**Files:**
- Modify: `docs/superpowers/specs/2026-12-19-skeleton-without-todo-design.md` (section "Quick spike before planning", record the results)

**Interfaces:**
- Produces: a conclusion for each of points 1-5 of the section "Quick spike before planning", and a working sample `.go-arch-lint.yml` file, used in Task 6.

- [ ] **Step 1: Generate a temporary skeleton project.** There is no skeleton yet, so use a copy of the template repo's `internal/{biz,data,service,server}` directories in the scratchpad directory, replaced with empty packages (one `doc.go` per package), along with a `go.mod`.
- [ ] **Step 2: Run the five experiments** of the spec (empty component, excluding generated files, files that belong to no component, the `tool` directive with Go 1.27, wrong imports and `database/sql` in `biz`). Record the command and output of each experiment.
- [ ] **Step 3: Record the results in the spec.** If point 1 or 2 fails and cannot be fixed, change section 3 of the spec to the option "AST entirely in `archtest`" and tell the user before moving on to Task 6; the other tasks do not depend on it.
- [ ] **Step 4: Commit** `docs: record go-arch-lint spike results`.

### Task 2: The `--example` flag, manifest and source selection

**Files:**
- Modify: `main.go` (flag `example` in `new`, usage), `project.go` (`manifest`, `marshalManifest`, `readManifest`, `newProject`, `addComponents`), `scaffold.go` (`sourcePaths`, `render`), the `marshalManifest` calls in `project_test.go`
- Test: `main_test.go`, `project_test.go`

**Interfaces:**
- Produces:
  - `type manifest struct { Version int; Components []string; Example string `json:"example,omitempty"` }`, where `Example` is `"none"` or `"todo"`.
  - `readManifest` sets `Example = "todo"` when the `example` key is absent (old project).
  - `func marshalManifest(names []string, example string) ([]byte, error)`.
  - `func sourcePaths(names []string, example string) []string`. With `"todo"` it returns exactly what the old function did. With `"none"` it does not add the `todo` list, `todoMigrationFiles`, `internal/data/temporal.go` or `internal/data/todo_reminder.go`, and takes infrastructure files in place of the Todo files of the `catalog`.
  - `var skeletonVariants map[string]string`: target path → source in `scaffold/skeleton/`; `render` replaces the content when the example is `"none"`, the way `oauth2DisabledSource` does it today.
  - `func newProject(directory, module string, names []string, example string) error`.
  - `func validateExample(example string, names []string) error`: `""` and `"none"` are valid; `"todo"` requires at least one of `rest`, `grpc`, `consumer`, `worker`, `frontend*`; anything else is the error `unknown example %q`.

- [ ] **Step 1: Write failing tests** in `project_test.go`:
  - `TestSourcePathsTodoMatchesLegacy`: for each combination in `{rest}`, `{grpc}`, `{rest,consumer,worker}`, `{frontend-react}`, `{rest,oauth2}`, `sourcePaths(names, "todo")` equals a golden snapshot of the old `sourcePaths` (taken before the change, placed in the test as a slice).
  - `TestSourcePathsNoneOmitsTodo`: with `"none"`, no element starts with `api/todo`, `internal/biz/todo`, `deploy/migrations`, `internal/data/ent`, and the result does not contain `scaffold/configs/todo.yaml`.
  - `TestValidateExample`: `("", {rest})` nil; `("todo", {cronjob})` error containing `component`; `("x", {rest})` error `unknown example "x"`.
  - `TestAddKeepsNoneProjectTodoFree`: a default `new --components rest`, then `add consumer`; no file has `todo` in its path.
  - `TestLegacyManifestIsTodo`: a manifest with only `version` and `components` gives `Example == "todo"`, and `add` does not change the existing Todo files.
- [ ] **Step 2: Run** `go test -run 'TestSourcePaths|TestValidateExample|TestAddKeeps|TestLegacyManifest' .` and confirm that it fails because it does not compile yet.
- [ ] **Step 3: Implement** the signatures above. Split `sourcePaths` into a shared part and a Todo part; `addComponents` reads `state.Example` to choose the source and does not add `todoMigrationFiles` by itself when it is `"none"`. Update every caller of `marshalManifest` and `newProject`. `usage` in `main.go` gets a line for `--example todo`.
- [ ] **Step 4: Run** `go test .` (except smoke) and confirm that it passes: `go test -run 'Test[^S]' .`.
- [ ] **Step 5: Commit** `feat: add --example flag and manifest field`.

### Task 3: Go skeleton: server and wiring

**Files:**
- Create: `scaffold/skeleton/` with a variant of every Go file in `catalog` and `base` that contains `Todo` today. The list is determined in Step 1; at minimum: `internal/server/{http,grpc,kafka,temporal,oauth2}.go`, `cmd/server/apps.go`, `cmd/server/components/*/{wire.go,wire_gen.go}`, `cmd/server/{wire.go,wire_gen.go}`
- Modify: `scaffold.go` (fill in `skeletonVariants`)
- Test: `skeleton_test.go` (new, at the repo root)

**Interfaces:**
- Consumes: `skeletonVariants`, `newProject(..., "none")` from Task 2.
- Produces: a default project with `rest`, `grpc`, `consumer`, `worker`, `cronjob` that compiles; the servers register empty lists of services/handlers/workflows; the `oauth2.go` variant has no Todo scopes (the project defines its scopes).

- [ ] **Step 1: Write the failing test** `TestSkeletonBuilds` in `skeleton_test.go`: generate into `t.TempDir()` with `--components rest,grpc,consumer,worker,cronjob,oauth2`, default `none`, then run `go build ./...` and `go vet ./...`. Add `TestSkeletonHasNoTodo`: walk every file of the generated project and fail if a file name or content contains `todo` (case-insensitive). The list of exceptions is the constant `allowTodoUnder = []string{"references/examples/", "references/add-a-resource.md"}`.
- [ ] **Step 2: Run** `go test -run TestSkeleton .` and confirm that it fails with the list of files that still have Todo; that list is the work of Step 3.
- [ ] **Step 3: Write the variants** from the list of Step 2. Convention: keep the public function signatures and `ProviderSet` unchanged; replace the Todo registration with an empty list that has a one-line comment showing where to add a service. `kafka.go` and `temporal.go` build the server from `internal/transport/...` without registering a handler. Generate `wire_gen.go` with `wire` in the variant directory, then commit it.
- [ ] **Step 4: Run** `go test -run TestSkeleton .` and confirm that it passes.
- [ ] **Step 5: Commit** `feat: add Todo-free server and wiring skeleton`.

### Task 4: Data skeleton, empty API, configuration and generated docs

**Files:**
- Create: `scaffold/skeleton/` for `internal/data/{data.go,providers.go}`, `scaffold/skeleton/api/.gitkeep`, `scaffold/skeleton/internal/data/ent/schema/mixin.go`, `scaffold/skeleton/README.md`, `scaffold/skeleton/configs/*.yaml`, `scaffold/skeleton/.gitlab-ci.yml`, `scaffold/skeleton/compose.yaml`
- Modify: `scaffold.go`, `project.go` (proto generation when `api/` is empty), `compose.go` (`TODO_*` variables renamed after the module name)
- Test: `skeleton_test.go`

**Interfaces:**
- Consumes: Task 3.
- Produces: `*Data` holds the shared clients (DB, Kafka, Temporal) according to config; the ent and Atlas configuration has no schema and no migration; `make api` succeeds when there is no proto; the README, compose and CI of the default output have no Todo; environment variables are named after `strings.ToUpper(path.Base(module))`.

- [ ] **Step 1: Write failing tests** added to `skeleton_test.go`: `TestSkeletonMakeAPIWithoutProto` runs `make api` in the generated project and expects exit 0; `TestSkeletonComposeAndCI` checks that `compose.yaml` and `.gitlab-ci.yml` have no `todo` and that `.gitlab-ci.yml` has no `mysql-outbox` job.
- [ ] **Step 2: Run** and confirm that they fail.
- [ ] **Step 3: Implement.** If ent does not run with an empty schema, ask the user to choose an alternative (spec, section "My decisions", number 2); do not change the design on your own. `generateProtos` skips the `api` part when there is no proto.
- [ ] **Step 4: Run** `go test -run TestSkeleton .` and confirm that it passes; rerun the Task 3 tests to make sure there is no regression.
- [ ] **Step 5: Commit** `feat: add Todo-free data layer and generated docs`.

### Task 5: Introduction SPAs and separating the shared part from Todo

**Files:**
- Create: `scaffold/skeleton/web/{frontend,frontend-react,frontend-vue}/` (`package.json`, `package-lock.json`, `index.html`, `src/*`)
- Modify: `scaffold.go` (split `frontendShared` into `frontendCore` and `frontendTodo`: `web/todo.css`, `web/todos.ts`, `web/list-page.ts`, `clients/typescript`, `web/.lint/pagination.test.mjs`, `.github/workflows/frontend-contract.yml`), the `internal/server/spa.go` variant in `scaffold/skeleton/`
- Test: `skeleton_test.go`

**Interfaces:**
- Produces: each default SPA builds (`npm ci && npm run build`) and shows a static Go-fullstack introduction page, without calling an API; the `spa.go` variant has no `FRONTEND_TODO_API`.

- [ ] **Step 1: Write the failing test** `TestFrontendSkeleton`: for each of `frontend`, `frontend-react`, `frontend-vue`, generate a default project, and check that there is no `todo` in `web/` (including the package name in the lock file) and that `web/<name>/src` does not import `todos`. The test uses `testing.Short()` to skip the `npm` part for a fast run.
- [ ] **Step 2: Run** and confirm that it fails.
- [ ] **Step 3: Implement** the three introduction pages (project name, stack description and documentation links; the builder writes the content) and split the lists according to the signatures above. `addComponents` uses `frontendCore` for a `none` project and `frontendCore + frontendTodo` for `todo`.
- [ ] **Step 4: Run** `go test -run TestFrontendSkeleton .`, then try building each SPA with `npm --prefix web/<name> ci && npm --prefix web/<name> run build` in the generated project, and confirm that it passes.
- [ ] **Step 5: Commit** `feat: add intro SPAs for the default project`.

### Task 6: Architecture guardrails in the generated project

**Files:**
- Create: `scaffold/.go-arch-lint.yml`, `scaffold/internal/archtest/{archtest_test.go,testdata/}`, the wrong fixtures in `testdata/`
- Modify: `scaffold.go` (add to `base`), `scaffold/Makefile` (`lint-arch`), `scaffold/.gitlab-ci.yml` (a job that runs `go run github.com/fe3dback/go-arch-lint@v1.19.3 check`); do not add a `tool` directive to the `go.mod` of the generated project (spike: it pulls in 41 indirect lines)
- Test: `archtest_test.go` inside the template, plus `skeleton_test.go`

**Interfaces:**
- Consumes: the results of Task 1 and the skeleton from Tasks 3-4.
- Produces:
  - `.go-arch-lint.yml`: components `biz`, `data`, `service`, `server`, `cmd`; `biz` does not import `data`, `service`, `server`, `entgo.io/ent`; `service` does not import `data`, `server`; `data` does not import `service`, `server`; `ent`, `*.pb.go`, `wire_gen.go` are excluded.
  - `archtest`: `func TestBizImportsAPIOnlyForErrorReasons(t *testing.T)`, `func TestRepoConstructorsReturnBizInterface(t *testing.T)`, `func TestNoBackgroundContext(t *testing.T)`, `func TestDataExportsNoEntTypes(t *testing.T)`, `func TestEachLayerHasProviderSet(t *testing.T)`, `func TestBizDoesNotImportDatabaseSQL(t *testing.T)` (go-arch-lint always allows the standard library, so this rule lives here). The regex that excludes generated files must have the form `^.*/internal/data/ent/.*$` (the anchored regex `^internal/...` does not match, see the spike results in the spec). Each test logs the number of files scanned.

- [ ] **Step 1: Write failing tests.** Put the wrong fixtures in `testdata/` (biz imports a DTO that is not an enum, `NewXRepo` returns a struct, `context.Background()` in service, an exported data function returns an ent type, a missing `ProviderSet`). Each `archtest` test runs on the fixture and expects an error, and on the real tree expects a clean result. Add `TestArchLintFailsOnBadImport` in `skeleton_test.go`: insert an import of `.../internal/data` into a `biz` file in the generated project and expect `go run github.com/fe3dback/go-arch-lint@v1.19.3 check` to return a nonzero code; without the insertion the code is 0.
- [ ] **Step 2: Run** and confirm that they fail.
- [ ] **Step 3: Implement** the signatures above. `archtest` uses `go/parser` like `evals/project-implementer/boundaries_test.go` (see how it tracks the alias of `api`). Attach it to the hook: either a separate design for `commit-gate.sh` based on the working tree, or drop the hook part and run only in CI if the tool needs a working tree (record the choice in the spec).
- [ ] **Step 4: Run** `go test ./internal/archtest/...` and `go test -run 'TestArchLint|TestSkeleton' .`, then confirm that they pass.
- [ ] **Step 5: Commit** `feat: add architecture guards to generated projects`.

### Task 7: Sample in the harness and drift check

**Files:**
- Create: `scripts/harness_examples.go` (the `go run` command called by `make harness-examples`), `scaffold/agent-harness/.claude/agent-harness/references/examples/todo/` and `.agents/references/examples/todo/` (generated), two `add-a-resource.md` files
- Modify: `Makefile` (`harness-examples`), `.github/workflows/go.yml` (drift check job)
- Test: `scripts/harness_examples_test.go`

**Interfaces:**
- Produces: `func exampleSources() []string` returns the explicit list of Todo files used as the sample (proto, `internal/{biz,data,service}/todo*.go`, tests, publisher, workflow); `func renderExample(name string, content []byte) (target string, out []byte)` changes `.go` to `.go.txt` and replaces `github.com/viktorngo/go-fullstack` with `example.com/your-module`. The command `go run ./scripts harness_examples --check` exits with code 1 when the sample directory drifts from the source.
- `add-a-resource.md` follows the checklist in `CLAUDE.md` and points only to files present in `examples/`.

- [ ] **Step 1: Write failing tests:** `TestRenderExample` (`internal/biz/todo.go` becomes `internal/biz/todo.go.txt`, the module is replaced), `TestExamplesNotDrifted` (runs `--check` on the current tree, expecting code 0 after generation and code 1 after one line in `internal/biz/todo.go` is changed in a temporary directory), `TestExampleReferencesResolve` (every path in `add-a-resource.md` exists).
- [ ] **Step 2: Run** and confirm that they fail.
- [ ] **Step 3: Implement** the script and run `make harness-examples` to generate the sample directory for both harnesses; `template.go` already embeds `scaffold/agent-harness`, so the sample ships with the harness. Add to `go.yml` a `harness-examples-check` job that runs `go run ./scripts harness_examples --check`, and a step that generates an `--example todo` project, reverses the `.go.txt` rename in `references/examples/` and compares with the files of that project.
- [ ] **Step 4: Run** `go test ./scripts/...` and `make harness-examples && git diff --exit-code`, then confirm that they pass.
- [ ] **Step 5: Commit** `feat: ship Todo reference examples in the agent harness`.

### Task 8: Smoke tests, docs and `project update`

**Files:**
- Modify: `smoke_test.go`, `smoke_frontend_test.go` (use `--example todo` for the existing cases; add a default case), `README.md`, `docs/cli.md`, `project_update_test.go`, `scaffold/README.md`
- Test: the files above

**Interfaces:**
- Consumes: every previous task.

- [ ] **Step 1: Write failing tests:** `TestSmokeSkeleton` (in `smoke_test.go`) generates a default project with `rest,grpc,consumer,worker`, runs `go build ./...` and `go test ./...` in the generated project, and expects them to pass; `TestUpdateKeepsLegacyTodoProject` (`project_update_test.go`) takes an old project whose manifest has no `example` key, runs `update`, and expects no Todo file to be deleted or changed.
- [ ] **Step 2: Run** and confirm that the default case fails (the old cases must use `--example todo` to keep passing).
- [ ] **Step 3: Update** the existing smoke cases to call `new ... --example todo`; document the new flag in `README.md` and `docs/cli.md`.
- [ ] **Step 4: Run** `go test ./...` (smoke needs Docker) and confirm that everything passes. If the environment has no Docker, run `go test -short ./...` and state clearly that the smoke part has not run.
- [ ] **Step 5: Commit** `test: cover Todo-free default and --example todo in smoke tests`.

---

## Self-review

- **Spec coverage:** section 1 (skeleton) is Tasks 3-5; section 2 (flag) is Task 2; section 3 (guardrails) is Tasks 1 and 6; section 4 (harness sample) is Task 7; section 5 (tests, docs) is Task 8. Decisions 1-7 are covered: 1 in Tasks 2-3, 2-3 in Task 4, 4 in Task 6, 5 in Task 7, 6 in Tasks 2 and 5, 7 in Tasks 2 and 8.
- **Consistent signatures:** `sourcePaths(names, example)`, `newProject(..., example)`, `marshalManifest(names, example)` and `Example` with `"none"`/`"todo"` are used consistently across Tasks 2-8.
- **What I have not verified:** the full list of Go files that contain Todo (Task 3 produces it with a failing test), whether ent runs with an empty schema (Task 4), the full behavior of `go-arch-lint` (Task 1), and the content of `commit-gate.sh` in the part that runs lint (Task 6).
