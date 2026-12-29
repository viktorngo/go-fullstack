# One frontend per project — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Each project has at most one frontend, entirely inside `web/`, and every new project has the Agent Harness Kit.

**Architecture:** The CLI drops the harness from the catalog and always installs the kit on `new`; the three frontend components exclude each other. The files of `web/` are merged from four layers: base, framework, shared Order, Order per framework; a later layer replaces an earlier one file by file. Outside `web/`, everything (mode, Compose, Docker, Make, CI) knows only the name `frontend`.

**Tech Stack:** Go (CLI, test), Kratos v3, Vite 7.3.8, Vitest 5.1.2, TypeScript 5.9.3, React 19.2.9, Vue 3.5.47, ESLint 10.16.0, `@hey-api/openapi-ts` 0.99.0, Docker Compose, GitHub Actions.

**Spec:** [2026-12-26-single-frontend-design.md](../specs/2026-12-26-single-frontend-design.md)

## Global Constraints

- Work on the branch `feat/single-frontend`, with at least one commit per task following Conventional Commits. The first commit is `docs:` and contains the spec and this plan. Do not push.
- Every commit must pass `go vet ./...` and `go test ./...` at the repo root. Generated files go in the same commit as their source.
- Do not edit generated files by hand: `wire_gen.go.tmpl`, `*.pb.go.tmpl`, `openapi.yaml`, `src/api/generated/`.
- `scaffold/base` and `scaffold/frontend` do not mention Order; only `scaffold/base/compose.yaml` may mention todo.
- Component names: `frontend-react` "React SPA", `frontend-vue` "Vue SPA", `frontend-vanilla` "Vanilla TypeScript SPA". `frontend`, `agent-harness`, `agent-harness-claude-code`, `agent-harness-codex` no longer exist.
- `.boilerplate.json` has `version: 3` for both examples; versions 1 and 2 are rejected, with an error that says to use CLI v0.2.0.
- `add` never overwrites the user's files: an existing file is an error and nothing is written. `add` and `update` do not touch the kit's files.
- Dockerfile: the last stage is still `backend`; keep the line `FROM runtime AS migration` as it is.
- npm pins exact versions, with a lock. `@vitejs/plugin-react` is pinned to **5.2.0** (version 6 requires Vite 8).
- Do not do: an upgrade path for old projects, a command to change the framework, preinstalled Tailwind/shadcn/router/state, changes to the Order UI or business logic, edits to `demos/`, edits to old specs and plans, a release.
- When running grep in zsh, put globs in quotes.

## Review Focus

1. The user already has their own `web/package.json` and runs `add frontend-react`: it reports the file conflict and the directory tree does not change. (Task 5)
2. `frontend-vue` is piped into the `add` menu when React is installed: it reports that the project already has React, not a wrong "already installed". (Task 2)
3. The user presses Ctrl+C at the frontend step: the whole command is canceled and the components selected in step 1 are not returned. (Task 3)
4. `make client-ts` runs for the first time without `web/node_modules`: it installs by itself, then generates the SDK. (Task 6)
5. The dev proxy forwards only `/v1` and `/v1/...`, not `/v1foo`; `FRONTEND_API` can change the target. (Task 5)

## Source file structure

```
scaffold/base/web/                        shared by every framework
  tsconfig.json  eslint.config.mjs  openapi-ts.config.mjs
  src/main.test.ts  src/api/config.ts
scaffold/frontend/<react|vue|vanilla>/    root = web/
  package.json  package-lock.json  index.html  vite.config.ts  src/main.ts(x)
  (react) tsconfig.json
  (vue)   eslint.config.mjs  src/App.vue
scaffold/examples/order/web/              shared Order
  src/main.test.ts  src/order.css  src/api/{orders.ts,orders.test.ts,generated/}
  src/lib/{order-view.ts,order-view.test.ts}
scaffold/examples/order/frontend/<fw>/    Order per framework, root = web/
  index.html  src/main.ts(x)  src/pages/  (vue) src/App.vue
```

---

### Task 1: The harness is in every new project, manifest version 3

**Files:**
- Modify: `internal/project/scaffold.go` (harness constants l.21-37, `catalog`, `sourcePaths`), `internal/project/project.go` (`manifestVersion`, `marshalManifest`, `readManifest`, `newProject`, `addComponents`), `internal/project/commands.go` (`ParseNames`), `internal/cli/cli.go` (`usage`)
- Delete: `internal/project/harness.go`
- Modify: `scaffold/agent-harness/.claude/agent-harness/hooks/session-context.sh:14`, `evals/workspace.py:22`, `evals/workflow/eval.py:205`, `README.md` (section "Update a project created before this layout")
- Test: `internal/project/harness_test.go`, `project_test.go`, `project_update_test.go`, `compose_test.go`, `skeleton_test.go`, `smoke_test.go`, `internal/cli/cli_test.go`

**Interfaces:**
- Produces: `const manifestVersion = 3`; `marshalManifest(names []string, example string) ([]byte, error)` keeps its signature; `var harnessPaths = []string{"CLAUDE.md", ".claude"}`, which only `newProject` adds to the render list; test helper `readTree(t *testing.T, dir string) map[string][]byte` (extracted from `TestAddOnOrderProjectMatchesNew`, skips `.boilerplate.json`).

- [ ] **Step 1: Write failing tests** in `harness_test.go` and `project_test.go`

```go
func TestEveryNewProjectHasHarness(t *testing.T) {
	want, err := layerFiles(templateFiles, agentHarnessSource, ".claude", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, names := range [][]string{{"rest"}, {"rest", "grpc", "consumer"}} {
			dir := filepath.Join(t.TempDir(), "service")
			if err := newProject(testPins, dir, "example.com/service", names, example); err != nil {
				t.Fatal(err)
			}
			tree := readTree(t, dir)
			for name := range want {
				if _, ok := tree[name]; !ok {
					t.Errorf("%s %v: missing %s", example, names, name)
				}
			}
			if _, ok := tree["CLAUDE.md"]; !ok {
				t.Errorf("%s %v: missing CLAUDE.md", example, names)
			}
			if state := readFile(t, dir, manifestName); strings.Contains(state, "harness") || !strings.Contains(state, `"version": 3`) {
				t.Errorf("manifest:\n%s", state)
			}
		}
	}
}
```

  (Adjust the string `"version": 3` to the way `marshalManifest` currently formats it.) Add:
  - `TestAddLeavesHarnessAlone`: create a `rest` project, write `"mine\n"` to `CLAUDE.md` and delete `.claude/settings.json`; after `addComponents(…, {"grpc"})`, `CLAUDE.md` is still `"mine\n"` and `settings.json` still does not exist.
  - `TestParseNamesRejectsHarness`: for `agent-harness` and `agent-harness-claude-code`, the error is exactly `the agent harness is part of every new project; remove "agent-harness" from the component list` (the name in quotes is the name the user typed).
  - `TestOldManifestRejected`: manifest versions 1 and 2 give an error containing `.boilerplate.json was created by an older go-fullstack version; use go-fullstack v0.2.0 for this project` with `add`, `list` and `update`; version 4 still gives the `unsupported` error.

- [ ] **Step 2: Run** `go test ./internal/project -run 'Harness|OldManifest' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Remove the harness from `catalog` and `sourcePaths`, and remove the codex part; `newProject` also renders `harnessPaths`; delete `harness.go` and its call in `addComponents`; constants that tests still use move to the test file.
- [ ] **Step 4: Clean up old tests.** Delete `TestRetiredCodexComponent`, `TestAddRetiredCodexComponent`, `TestAddAgentHarness`, `TestMergeHarnessSettings`, `TestAddHarnessMergesSettings`, `TestUpgradeGuideNamesEveryRecordedKit` and the import notice part of `TestHarnessClaudeMD`. `writeHarness` renders `harnessPaths`. Manifests in the other tests move to version 3; delete tests that only prove that v1/v2 projects still work.
- [ ] **Step 5: Fix the places that use the harness component.** Remove the `agent-harness*` filter in the hook, and remove `agent-harness` from the two evals files and `usage`. The README section above is reduced to a short note: to get the new kit, create a temporary project with the new CLI and copy `.claude/`.
- [ ] **Step 6: Run** `go vet ./... && go vet -tags boilerplate_e2e ./... && go test ./...` and the evals test command that the `Build` job in `.github/workflows/go.yml` runs. Expected: PASS.
- [ ] **Step 7: Commit** `feat(cli)!: install the agent harness in every new project`

---

### Task 2: At most one frontend per project

**Files:**
- Rename: `scaffold/base/web/frontend` → `frontend-vanilla`; `scaffold/examples/order/web/frontend` → `frontend-vanilla` (same name in `package.json`, lock, Dockerfile, Makefile, compose, CI, embed)
- Modify: `internal/project/{scaffold,commands,project,compose}.go`, `internal/cli/cli.go:165-186`, `Makefile`, `scripts/example_order.go`
- Test: `internal/project/{project,skeleton,scaffold_overlay,compose}_test.go`, `internal/cli/cli_test.go`, `scripts/example_order_test.go`

**Interfaces:**
- Consumes: `readTree`, manifest version 3 (Task 1).
- Produces: `Component{Name, Description string; Frontend bool}`; `frontendOf(names []string) string` (the frontend name in the list, or `""`); `exampleOrderArgs(dir, frontend string) []string`; `materializeOrder(root, dir, frontend string, stdout io.Writer) error`; `make test-skeleton|example-order|skeleton-generated FRONTEND=react|vue|vanilla`, default `react`.

- [ ] **Step 1: Write a failing test** `TestOneFrontendPerProject` with the following cases; errors are matched in full:

| Case | Result |
|---|---|
| `new` with `rest,frontend-react,frontend-vue` | `a project has one frontend; choose one of frontend-react, frontend-vue`; the directory is not created |
| `new` with `frontend-react,frontend-react` | succeeds, the manifest has one `frontend-react` |
| `Add(…, {"frontend-vue"}, …)` when React is installed | `frontend-react is already installed and a project has one frontend; frontend-vue cannot be added`; `readTree` and the manifest do not change |
| `Add(…, {"frontend-react"}, …)` when React is installed | no error, `readTree` does not change |
| `ParseNames({"frontend"})` | `unknown component "frontend"; choose frontend-react, frontend-vue or frontend-vanilla` |
| a handwritten manifest with two frontends | `list` and `add` report an error naming both |

  In `cli_test.go`, turn `TestAddMenuOffersOnlyMissingComponents` into a table, with the manifest `{"version":3,"components":["rest","frontend-react"],"example":"none"}`:

```go
for input, want := range map[string]string{
	"rest\n":         "rest is already installed",
	"frontend-vue\n": "frontend-react is already installed and a project has one frontend; frontend-vue cannot be added",
} { /* run Run(add) through a pipe like the old test */ }
// the menu has "  cronjob " and has no "  frontend-"
```

- [ ] **Step 2: Run** `go test ./internal/project ./internal/cli -run 'OneFrontend|AddMenu' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** The one-frontend rule lives in `validateComponentDependencies` and `readManifest` calls it again. `Add` filters the list it passes to `Chooser`: it drops installed components, and drops every frontend if there already is one. Once it has the names, `Add` checks for a frontend conflict first, and only then checks "already installed" for names that come from `Chooser`; remove that check from `choose`.
- [ ] **Step 4: The `FRONTEND` parameter.** `scripts/example_order.go` has the usage `example_order materialize <dir> [react|vue|vanilla]`; any other value is rejected. `TestExampleOrderArgs` compares the exact argument string for the default and for `vue`. `exampleOrderComponents` keeps only the components that are not frontends.
- [ ] **Step 5: Split the tests that select all three frontends** (`newFrontendSkeleton`, `TestRenderComposeServiceSelection`, `TestSourcePathsOrderMatchesLegacy`, `TestOverlayFilesAreSelected`, the drift test suite) into one pass per frontend. `newFrontendSkeleton(t, name string)` takes exactly one name. Delete `TestAddReactAndVueToExistingFrontend`. The `example-order` job in `go.yml` runs with React for now so that CI does not break; the full matrix comes in Task 9.
- [ ] **Step 6: Run** `go test ./...` and `make example-order FRONTEND=vue DIR=<new directory>`. Expected: PASS; the project's manifest has exactly one frontend.
- [ ] **Step 7: Commit** `feat(cli)!: allow one frontend per project`

---

### Task 3: Two-step menu

**Files:**
- Modify: `internal/cli/cli.go` (`choose`)
- Test: `internal/cli/cli_test.go`

**Interfaces:**
- Consumes: `project.Component.Frontend` (Task 2).
- Produces: `selectComponents(keys *bufio.Reader, out io.Writer, items []project.Component) ([]string, error)`. `choose` only turns on raw mode and calls this function.

The rules depend only on `items`, so `new` and `add` share them:
- No items other than frontends: skip step 1. No frontends: skip step 2, and step 1 requires at least one item.
- Both present: step 1 may be left empty. Step 2 has an extra `none` line at the top only when step 1 selected something. The cursor starts on the first line.

- [ ] **Step 1: Write a failing test**

```go
func TestSelectComponents(t *testing.T) {
	rest := project.Component{Name: "rest"}
	grpc := project.Component{Name: "grpc"}
	react := project.Component{Name: "frontend-react", Frontend: true}
	vue := project.Component{Name: "frontend-vue", Frontend: true}
	all := []project.Component{rest, grpc, react, vue}
	for name, test := range map[string]struct {
		items []project.Component
		keys  string
		want  []string
		err   string
	}{
		"component and frontend":    {all, " \rj\r", []string{"rest", "frontend-react"}, ""},
		"component without a UI":    {all, " \r\r", []string{"rest"}, ""},
		"frontend only":             {all, "\rj\r", []string{"frontend-vue"}, ""},
		"arrow keys":                {all, "\x1b[B \r\x1b[B\x1b[B\r", []string{"grpc", "frontend-vue"}, ""},
		"frontend installed":        {[]project.Component{rest, grpc}, "\r \r", []string{"rest"}, ""},
		"only frontend missing":     {[]project.Component{react, vue}, "\r", []string{"frontend-react"}, ""},
		"cancel in the first step":  {all, " \x03", nil, "selection canceled"},
		"cancel in the second step": {all, " \r\x03", nil, "selection canceled"},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := selectComponents(bufio.NewReader(strings.NewReader(test.keys)), &out, test.items)
			if (err == nil) != (test.err == "") || (err != nil && err.Error() != test.err) {
				t.Fatalf("error %v, want %q", err, test.err)
			}
			if !slices.Equal(got, test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}
```

  Add `TestSelectComponentsText`: with the keys `" \r\r"`, the output contains `Select components with ↑/↓, Space to toggle, Enter to confirm.`, then `Select a frontend with ↑/↓, Enter to confirm.` and a `none` line; the part printed before the second title does not contain `frontend-`. With the keys `"\r\r"`, the output has no `none`.

- [ ] **Step 2: Run** `go test ./internal/cli -run SelectComponents -count=1`. Expected: FAIL, `undefined: selectComponents`.
- [ ] **Step 3: Implement.** One key-reading loop shared by both steps (parameters: title, list, multiple or single choice, whether a choice is required). The single-choice step does not draw the `[ ]` box.
- [ ] **Step 4: Run again**; Expected: PASS. Run `go run . new <new directory>` in a real terminal, select `rest`, then React. Expected: `Created <dir> with rest, frontend-react`.
- [ ] **Step 5: Commit** `feat(cli): choose the frontend in its own menu step`

---

### Task 4: The name `frontend` outside `web/`

**Files:**
- Modify: `internal/project/scaffold.go` (`render`), `internal/project/project.go` (`defaults.go`), `internal/project/compose.go:120-215`, `scaffold/base/compose.yaml`, the READMEs of the skeleton and Order (the part on running the frontend)
- Delete: `scaffold/examples/order/internal/server/spa.go.tmpl`, `spa_test.go.tmpl`
- Test: `internal/project/{compose,project,skeleton,skeleton_drift,smoke_frontend}_test.go`

**Interfaces:**
- Consumes: `isFrontendComponent`, `frontendOf` (Task 2).
- Produces: `processName(component string) string` returns `frontend` for all three frontends and leaves other names unchanged. Mode `server frontend`, file `cmd/server/frontend_mode.go`, Compose service `frontend`, port variable `<PREFIX>_FRONTEND_PORT`, API variable `FRONTEND_API`.

- [ ] **Step 1: Write a failing test** `TestFrontendProcessName`, run for all three frameworks and both examples, selecting `rest` + frontend:
  - `cmd/server/frontend_mode.go` exists, and no file matches `cmd/server/frontend_*_mode.go`;
  - Compose has the service `frontend`, port `127.0.0.1:${SERVICE_FRONTEND_PORT:-3000}:3000` (Order: `ORDER_FRONTEND_PORT`), `FRONTEND_API: http://rest:8000`, and `depends_on` has `rest`;
  - apart from the `target:` line, Compose does not contain `frontend-react`, `frontend-vue`, `frontend-vanilla`; there is no `FRONTEND_TODO_API` or `FRONTEND_ORDER_API`;
  - without `rest`: `FRONTEND_API: ${FRONTEND_API:-http://host.docker.internal:8000}` and `extra_hosts`;
  - a frontend-only project: `cmd/server/defaults.go` has the default mode `frontend`; a `rest` + frontend project keeps the default mode `rest`.
- [ ] **Step 2: Run** `go test ./internal/project -run FrontendProcessName -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Remove the `frontendPorts` table and the step that renames variables per example. The Dockerfile does not change yet: until the end of this task, Compose still uses `target: <component>` and the mode still serves `web/<component>/dist`; Task 5 changes both.
- [ ] **Step 4: Update** the drift rules for the two deleted `spa` files, the two READMEs, and the service/variable names in `smoke_frontend_test.go`.
- [ ] **Step 5: Run** `go vet -tags boilerplate_e2e ./... && go test ./...`. Expected: PASS.
- [ ] **Step 6: Commit** `refactor!: name the SPA process frontend for every framework`

---

### Task 5: One Vite application in `web/`

**Files:**
- Create: the source tree in the section "Source file structure", except `openapi-ts.config.mjs` (Task 6) and `eslint.config.mjs` (Task 7)
- Move: `scaffold/examples/order/clients/typescript/generated/` → `scaffold/examples/order/web/src/api/generated/`; `scaffold/base/clients/typescript/config.ts` → `scaffold/base/web/src/api/config.ts`
- Delete: `scaffold/{base,examples/order}/clients/`, `scaffold/{base,examples/order}/web/frontend-*`, `scaffold/examples/order/web/list-page.ts`, `scaffold/examples/order/Dockerfile`
- Modify: `scaffold/embed.go`, `internal/project/scaffold.go`, `scaffold/base/{Dockerfile,Makefile,.gitignore,.dockerignore,.go-arch-lint.yml}`, `scaffold/examples/order/Makefile`, `.gitlab-ci.yml` of base and Order
- Test: `internal/project/{scaffold_overlay,skeleton,skeleton_drift,project,smoke_frontend}_test.go`

**Interfaces:**
- Consumes: `processName` (Task 4).
- Produces: `frontendDir = "scaffold/frontend"`; `frontendLayers(framework, example string) []string` (the source directories in increasing order of precedence); `frontendFiles(framework, example string) []string` (paths `web/…`, not including `web/openapi-ts.config.mjs`, and for `none` not including `web/src/api/config.ts`). `sourcePaths` selects `config.ts` when there is `rest` and a frontend, or when Order has a frontend. `export const createClientConfig = <T extends object>(config?: T) => …` in `config.ts`. The framework is `react`, `vue` or `vanilla`. Make: `frontend`, `test-frontend`; the install rule `web/node_modules/.package-lock.json`.

- [ ] **Step 1: Write failing tests**
  - `TestFrontendLayers`: a file present in several layers is taken in the order Order per framework, shared Order, framework, base; `none` does not read the Order layers.
  - `TestProjectHasOnlyItsFramework`, for three frameworks and two examples: `web/package.json` has `"name": "web"`; dependencies of other frameworks are absent (`react`, `react-dom`, `@vitejs/plugin-react` only in React; `vue`, `vue-tsc`, `@vitejs/plugin-vue` only in Vue); no `.vue` or `.tsx` outside its framework; `tsconfig.json` has `jsx` only in React; there is no `web/frontend*` directory.
  - `TestBackendOnlyProjectHasNoWeb`: `rest,grpc` has no `web/`; the Dockerfile still has exactly the two stages `frontend-build` and `frontend`, and the last stage is `backend`.
  - `TestAddFrontendRefusesUserFiles`: a `rest` project already has `web/package.json` with the content `{}`; `addComponents(…, {"frontend-react"})` reports an error naming `web/package.json`, and `readTree` before and after are equal.
  - `TestRootTreeHasNoOrder`, `TestRootTreeHasNoTodo` also scan `scaffold/frontend`: `rootTreeDirs = []string{baseDir, frontendDir}`.
  - `TestDevProxy` (needs npm, skipped with `-short`), for three frameworks. Load `web/vite.config.ts` with Vite's `loadConfigFromFile` through a `node` script, then check that `server.proxy` has exactly one key and it is a regex: it matches `/v1`, `/v1/items`, `/v1?x=1`; it does not match `/v1foo`, `/src/v1/`. The target is `http://127.0.0.1:8000`, and is `http://127.0.0.1:9000` when `FRONTEND_API=http://127.0.0.1:9000` is set.
- [ ] **Step 2: Run** `go test ./internal/project -run 'FrontendLayers|OnlyItsFramework|BackendOnly|RefusesUserFiles|DevProxy' -count=1`. Expected: FAIL.
- [ ] **Step 3: Move the sources with `git mv`** following the tree above.
  - `package.json`: scripts `dev` = `vite`, `build` = `tsc && vite build` (Vue: `vue-tsc && vite build`), `test` = `vitest run`. React adds `@vitejs/plugin-react` 5.2.0. Order has no `package.json` of its own. Generate the lock with `npm install --package-lock-only`.
  - `vite.config.ts`: `defineConfig` from `vitest/config`, the framework's plugin, `test.environment: 'jsdom'`, port 5173, proxy key `'^/v1(/|\\?|$)'`.
  - `web/tsconfig.json` in base has no `jsx`; React has its own copy with `jsx: react-jsx`; Vue and vanilla use the base copy. Do not use `extends`.
  - Order: the pages live in `src/pages/` (including `cell.ts` of vanilla), `web/orders.ts` → `src/api/orders.ts`, `web/order-view.ts` → `src/lib/order-view.ts`. The pages call `listOrders(status, pageToken)` and `listInventory(pageToken)` directly.
  - SDK: `generated/` moves byte for byte, because it imports `../config.js` and that relative path does not change. `config.ts` currently imports types from `generated/`, so it must be rewritten as a generic function with the same behavior (`baseUrl: ''`, header `Accept: application/protojson`, `parseAs: 'json' as const`, changes `Content-Type: application/json` to `application/protojson` and then calls `globalThis.fetch`). The file must pass the typecheck both with and without `generated/`.
  - Until Tasks 6 and 7, `openapi-ts.config.mjs` at the root points the output and `runtimeConfigPath` into `web/src/api/`; `web/.lint` lints `web/src/`, with `web/src/api/` as the place allowed to call the network and import the SDK.
- [ ] **Step 4: Move the Order logic tests to Vitest**, keeping the case names.
  - `src/lib/order-view.test.ts`: the 17 cases of `order-view.test.mjs`, except "the adapter sends order requests and throws the API error body".
  - `src/api/orders.test.ts`: the case just excluded and the cases of `pagination.test.mjs`, except the case where the adapter returns an array.
- [ ] **Step 5: Change the generation and build parts.**
  - `embed.go`: add selective patterns for `frontend/*` (each configuration file and `src`), so that local `node_modules` and `dist` are not embedded.
  - Compose uses `target: frontend`; remove the exception for the `target:` line in `TestFrontendProcessName`.
  - Dockerfile: `frontend-build` copies `web/package.json` and the lock, `npm ci`, `COPY web/ ./`, `npm run build`; stage `frontend` takes `web/dist`. Remove the per-framework stages and `spa-source`. `render` writes `spa.Mode("web/dist", …)`.
  - Makefile (base and Order): the frontend targets exist only when `web/package.json` exists. The rule `web/node_modules/.package-lock.json: web/package.json web/package-lock.json` runs `npm --prefix web ci --no-audit --no-fund` and then `touch $@`; the other targets depend on this file.
  - GitLab `frontend-check` runs only when there is a `web/package.json`: test and build in `web/` (lint is added in Task 7). The ignore files use `web/node_modules` and `web/dist`.
- [ ] **Step 6: Fix old tests.** `TestFrontendSkeleton` reads `web/` instead of `web/<name>/`; the forbidden string `fetch(` applies only outside `src/api/`. `TestOverlayFilesAreSelected` maps `examples/order/frontend/<fw>/x` and `frontend/<fw>/x` to `web/x`. `TestArchLintFailsOnBadImport` creates the fake directory at `web/node_modules/flatted/golang/pkg/flatted`. Remove the drift rules of `web/*` and the Dockerfile. Delete `TestFrontendImageCopiesTypeScriptSDK`.
- [ ] **Step 7: Run** `go vet -tags boilerplate_e2e ./... && go test ./...`; then for each framework, `make example-order FRONTEND=<fw> DIR=<new>` and, in the project, `make frontend test-frontend`. Expected: PASS, `web/dist/index.html` exists.
- [ ] **Step 8: Commit** `refactor!: keep the frontend and its SDK as one Vite app in web/`

---

### Task 6: `make client-ts` runs from `web/`

**Files:**
- Move: `scaffold/base/openapi-ts.config.mjs` → `scaffold/base/web/openapi-ts.config.mjs`
- Modify: `internal/project/scaffold.go`, `scaffold/embed.go`, the two Makefiles, `frontend-contract.yml`, the three `package.json` files and locks
- Test: `internal/project/{project,skeleton,scaffold_overlay,smoke_frontend}_test.go`

**Interfaces:**
- Consumes: `frontendFiles`, `config.ts`, the npm install rule (Task 5).
- Produces: `sourcePaths` selects `web/openapi-ts.config.mjs` if and only if there is `rest` and a frontend.

- [ ] **Step 1: Write failing tests**
  - `TestRestAndFrontendInEitherOrder`, for two examples and three frameworks: `new rest` then `add` frontend, `new` frontend then `add rest`, and `new` with both give the same `readTree`, except `cmd/server/defaults.go`: `add` does not change the default mode of an existing project.
  - `TestAddRestKeepsUserAPIConfig`: Order with only a frontend; append `// mine` to the end of `web/src/api/config.ts`; `add rest` succeeds, the file is unchanged, and `web/` gains only `openapi-ts.config.mjs`.
  - `TestClientTSOnlyWithRestAndFrontend`: `rest` alone and a frontend alone have no `web/openapi-ts.config.mjs`; `make -n client-ts` there reports that the target does not exist; no project has `clients/` or an `openapi-ts.config.mjs` at the root.
  - `TestClientTSGeneratesForNewProto` (needs npm and Buf, skipped with `-short`), for three frameworks: a `none` project with `rest`, add a sample proto like `addSmokeGreeter`, do **not** install npm first, run `make client-ts`. Expected: `web/src/api/generated/sdk.gen.ts` and `web/node_modules` exist; after that `npm --prefix web run build` and `npm --prefix web test` pass.
- [ ] **Step 2: Run** `go test ./internal/project -run 'EitherOrder|UserAPIConfig|ClientTS' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `openapi-ts.config.mjs`: `input: '../openapi.yaml'`, output `src/api/generated` with `importFileExtension: '.js'`, `runtimeConfigPath` points to `src/api/config.ts`. Remove the part of `render` that rewrites paths for this file.
  - `client-ts`: exists only when `web/openapi-ts.config.mjs` exists; depends on `api` and the npm install rule; runs `cd web && npx --no-install openapi-ts`. `@hey-api/openapi-ts` 0.99.0 is a devDependency of all three frameworks.
- [ ] **Step 4: Regenerate the Order SDK.** `make example-order FRONTEND=react DIR=<new>`, `make client-ts` in the project, copy `web/src/api/generated/` back to the overlay. Run again with Vue and vanilla. Expected: the three frameworks give byte-for-byte identical SDKs.
- [ ] **Step 5: Update** `frontend-contract.yml` and `addSmokeGreeter` to the new paths.
- [ ] **Step 6: Run** `go vet -tags boilerplate_e2e ./... && go test ./...`. Expected: PASS.
- [ ] **Step 7: Commit** `refactor!: generate the TypeScript SDK from web/`

---

### Task 7: ESLint inside the application

**Files:**
- Create: `scaffold/base/web/eslint.config.mjs`, `scaffold/frontend/vue/eslint.config.mjs`, `internal/project/frontend_lint_test.go`
- Delete: `scaffold/{base,examples/order}/web/.lint/`
- Modify: the three `package.json` files and locks, `scaffold/embed.go`, `internal/project/scaffold.go`, the two Makefiles, the two `.gitlab-ci.yml` files, `frontend-contract.yml`, the ignore files

**Interfaces:**
- Consumes: the `src/api/` layout (Task 6).
- Produces: script `lint` = `eslint . --max-warnings 0`; Make `lint-frontend`.

- [ ] **Step 1: Write a failing test** `TestFrontendLint` (needs npm, skipped with `-short`), for three frameworks on a `none` project with `rest`: `npm ci`, and `npm run lint` passes before any change; then write each file below, run lint, require a non-zero exit code and the rule name in the output, and delete the file.

| File | Content | Rule |
|---|---|---|
| `src/a.ts` | `fetch("/v1/items/list")` | `no-restricted-globals` |
| `src/a.ts` | `new XMLHttpRequest()` | `no-restricted-globals` |
| `src/a.ts` | `new WebSocket("/v1/x")`, `new EventSource("/v1/x")` | `no-restricted-globals` |
| `src/a.ts` | `import axios from "axios"` | `no-restricted-imports` |
| `src/a.ts` | `import("axios")` | `no-restricted-syntax` |
| `src/a.ts` | `require("ky")` | `no-restricted-syntax` |
| `src/a.ts` | `/* eslint-disable */ fetch("/v1/x")` | `no-restricted-globals` |
| `src/pages/a.ts` | `import { client } from "../api/generated/client.gen.js"` | `no-restricted-imports` |
| `src/a.tsx` (React) | `window.fetch` in `onClick` | `no-restricted-globals` |
| `src/A.vue` (Vue) | `globalThis.fetch` in `<script setup lang="ts">` | `no-restricted-globals` |

  Cases that must pass: `src/api/a.ts` calls `fetch` and imports `./generated/client.gen.js`; `src/pages/a.ts` imports `../api/a.js`.
  Add `TestVueESLintConfigMatchesBase`: remove the `vue-eslint-parser` import and the `**/*.vue` block from the Vue copy with `cutHunks`; the rest must equal the base copy byte for byte.
- [ ] **Step 2: Run** `go test ./internal/project -run 'FrontendLint|VueESLint' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Build from the existing `.lint/eslint.config.mjs`, keeping `noInlineConfig`. Ignore `dist/` and `src/api/generated/`. The error message says to call the API through a module in `src/api/` and does not mention Order. devDependencies: `eslint` 10.16.0, `@typescript-eslint/parser` 8.75.0; only Vue has `vue-eslint-parser` 10.5.1.
- [ ] **Step 4: Move the lint callers.** `lint-frontend` runs `npm --prefix web run lint`; GitLab `frontend-check` runs lint, test, build; `frontend-contract.yml` keys the npm cache on `web/package-lock.json`. Delete `TestFrontendSkeletonLint` and the drift rule of `.lint`.
- [ ] **Step 5: Run** `go test ./...`, and `make lint-frontend` in the Order project of all three frameworks. Expected: PASS, no warnings.
- [ ] **Step 6: Commit** `refactor!: lint the frontend from its own package`

---

### Task 8: Guidance in the Agent Harness Kit

**Files (under `scaffold/agent-harness/.claude/`; written in English):**
- Modify: `agent-harness/instructions/project.md:19,50,53`; `agent-harness/references/{testing.md:37,add-a-resource.md:192,review-criteria.md:17,22,shadcn.md}`; `agents/{project-implementer.md:25,project-reviewer.md:29}`; `skills/{frontend-change,project-review,project-change,project-verify,write-spec,implement-plan,write-plan}`
- Test: `internal/project/harness_test.go`

**Interfaces:**
- Consumes: `web/`, `web/src/api`, `make lint-frontend|test-frontend|frontend|client-ts`, service `frontend`.

- [ ] **Step 1: Write a failing test** `TestHarnessUsesOneFrontendLayout`: no file of the kit contains `web/frontend`, `web/.lint`, `clients/typescript`, `web/orders.ts`, `list-page`, `web/order-view`; `frontend-change` has `web/src/api`, `make lint-frontend` and `make client-ts`. `harnessWordLimits` stays as it is.
- [ ] **Step 2: Run** `go test ./internal/project -run Harness -count=1`. Expected: FAIL, listing the files that still have old paths.
- [ ] **Step 3: Rewrite.** The agent learns the framework from the component list that the SessionStart hook prints. Each project has one application, so remove the guidance on choosing an application. State clearly that `web/src/api/` is the only place that calls HTTP and uses the SDK. Run `make harness-examples` if a source in `scripts/harness_examples.go` changed.
- [ ] **Step 4: Try out `shadcn.md`** in temporary React and Vue projects (shadcn 4.24.1, shadcn-vue 2.9.0, Tailwind 4.3.5): put the alias `@/*` directly in `web/tsconfig.json`; edit the existing `vite.config.ts` in both frameworks, keeping the proxy and the Vitest configuration; add a `button` component and use it in the page. Expected: `make lint-frontend test-frontend frontend` and `docker compose build frontend` pass. The document records exactly the commands that were run.
- [ ] **Step 5: Run** `go test ./...` and `go run ./scripts harness_examples --check`. Expected: PASS.
- [ ] **Step 6: Commit** `docs(harness): follow the single frontend layout`

---

### Task 9: CI and repo documentation

**Files:**
- Modify: `.github/workflows/go.yml`, `README.md`, `docs/cli.md`, `AGENTS.md` (`CLAUDE.md` is a symlink to this file), `scaffold/base/README.md`, `scaffold/examples/order/README.md`, `README.md.tmpl`
- Test: `internal/project/skeleton_docs_test.go`

- [ ] **Step 1: CI.** In `go.yml`, the Go part of the skeleton and Order runs once with React. Add a job `frontend`, matrix `[react, vue, vanilla]`: create an Order project with `make example-order FRONTEND=${{ matrix.frontend }}`, run `make lint-frontend test-frontend frontend`, then `make client-ts` and require that `openapi.yaml` and `web/src/api/generated` do not change. This job installs Buf like the `example-order` job. Key the npm cache on `scaffold/frontend/${{ matrix.frontend }}/package-lock.json`. The skeletons of the three frameworks are already checked by `go test ./...` in the Build job.
- [ ] **Step 2: Documentation test.** Add `TestDocsUseCurrentFrontendLayout`: the files in the Files section (except `go.yml`) do not contain `web/frontend`, `web/.lint`, `clients/typescript`, `FRONTEND_ORDER_API`, `FRONTEND_TODO_API`. For `README.md`, skip the section "Dormant demo entry points". Run it, expected: FAIL.
- [ ] **Step 3: Rewrite the documentation.** `README.md` and `docs/cli.md` state: one frontend per project; to change the framework, create a new project; the harness is always installed; projects created by an old CLI are not supported; the two-step menu. `AGENTS.md`: the repo layout has `scaffold/frontend/`, the order of the four layers, how to edit the frontend sources, the `FRONTEND` parameter, and "all three SPAs" is removed.
- [ ] **Step 4: Run** `go test ./...`, and `go run github.com/rhysd/actionlint/cmd/actionlint@latest .github/workflows/go.yml` if the machine can download it. Expected: PASS; if actionlint is skipped, say so in the report.
- [ ] **Step 5: Commit** `docs: describe the single frontend layout` and `ci: check each frontend framework`

---

### Task 10: Full verification

**Files:** edit only when a step below reveals a bug; each bug gets a reproducing test and its own `fix:` commit.

- [ ] **Step 1:** `go vet ./... && go vet -tags boilerplate_e2e ./... && go test -count=1 ./...`. Expected: PASS.
- [ ] **Step 2:** `make skeleton-generated`. Expected: `git status --short` is empty.
- [ ] **Step 3:** `make smoke-boilerplate` (needs Docker). Expected: PASS with React and Vue.
- [ ] **Step 4: Real run.** Create an Order project with React, start the dependencies and `rest` with Compose, run `npm run dev` in `web/`. Open `http://localhost:5173` and create an order through the UI. Expected: the order appears in the list, the `/v1/...` requests go through port 5173, and the console has no errors. Clean up exactly the containers and processes that were started.
- [ ] **Step 5: Report** the result of each step, including steps that could not run and why.
