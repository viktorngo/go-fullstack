# One frontend in `web/`, Agent Harness always installed — design

**Date:** 26/12/2026. **Status:** approved by the user on 26/12/2026.

Items marked *(proposed)* are the author's choices, approved together with this document rather than requested separately by the user. Everything else is a user requirement or a direct consequence of one.

## Purpose

The CLI currently allows `frontend`, `frontend-react` and `frontend-vue` to be selected together. The project then has three SPAs with the same features, three ports and three Docker stages, and nothing says which app is the main one. The user describes this as "not knowing what is going on".

The frontend structure also suffers from having to hold three apps:

- The apps live in `web/<app>`, the shared tsconfig in `web/`, ESLint is a separate package in `web/.lint`, and the SDK is in `clients/typescript`. Running one app means putting four places together.
- The Order example imports from outside the app (`../../orders.js`), so the Dockerfile has to copy individual files.
- There is no `npm run dev`. React has no `vite.config.ts`.

The Agent Harness is what guides Claude Code to follow the project structure, but the user has to remember to select it.

## Goals, non-goals, anti-goals

**Goals**
- Each project has at most one frontend. The CLI does not allow any other state to be created.
- `web/` is an ordinary Vite app: enter the directory, run `npm ci`, `npm run dev`.
- The app, lint and the TypeScript SDK all live in `web/`. A backend-only project has no TypeScript SDK.
- `go-fullstack new` always installs the Agent Harness.

**Non-goals**
- No support for projects created with v0.2.0 or earlier: no migration, no old names kept.
- No command to change the framework after a project is created.
- No preinstalled Tailwind, shadcn, router or state management library. The harness still explains how to install shadcn when needed.
- No change to the UI or business logic of the Order example.
- No edits to `demos/` or to old specs and plans. No release in this round.

**Anti-goals** (a failure even if it works)
- A React project still has traces of Vue, or the reverse: dependencies, parsers, configuration files.
- A new project has no proto yet, and `npm run build`, `npm test` or `npm run lint` already fails.
- All three frameworks exist in the template but CI checks only one.

## Constraints

- `scaffold/base` must not mention Order or todo (`TestRootTreeHasNoOrder`, `TestRootTreeHasNoTodo`).
- Do not edit generated files by hand; update them with the process in `CLAUDE.md`.
- `go-fullstack add` does not overwrite files the user already has. If a file already exists, it reports an error and writes nothing.
- The last stage of the `Dockerfile` is still `backend`. The line `FROM runtime AS migration` must stay as it is because `canMigrate` looks for it.
- npm versions are pinned exactly and there is a `package-lock.json`.

## Options considered

| Option | Pros | Cons |
|---|---|---|
| **A. Put everything in `web/` (chosen by the user on 26/12/2026)** | One directory, one `package.json`; Docker copies only `web/`; same as any Vite project | Changes many paths in the template, tests and docs; backend-only loses the SDK |
| B. App in `web/`, SDK stays in `clients/typescript` | Backend-only can still generate the SDK for others to use | The app still imports from outside its directory; Docker copies two places |
| C. Keep `web/<framework>`, only block selecting two | Fewest changes | Does not solve the structure that the user wants to standardize |

## Selecting components in the CLI

| Name | Content |
|---|---|
| `frontend-react` | React |
| `frontend-vue` | Vue |
| `frontend-vanilla` | Plain TypeScript, replaces the old name `frontend` *(proposed)* |

**`new` in interactive mode** asks in two steps *(proposed)*:

```
Select components with ↑/↓, Space to toggle, Enter to confirm.
> [x] rest                      REST API
  [ ] grpc                      gRPC API
  ...

Select a frontend with ↑/↓, Enter to confirm.
> none
  frontend-react                React SPA
  frontend-vue                  Vue SPA
  frontend-vanilla              Vanilla TypeScript SPA
```

- Step one no longer lists the frontends and the harness, and may be left empty.
- If step one is left empty, step two has no `none`, because a project needs at least one runnable component.
- Selecting only `oauth2` still reports the dependency error, as it does today.

**`add` in interactive mode** lists only what is not installed yet. If the project already has a frontend, step two is not asked and step one requires at least one item. If only a frontend is missing, it goes straight to step two, without `none`.

**Non-interactive** (`--components`, the arguments of `add`, or piped input) keeps a single comma-separated list.

**Error messages** (in English like the other CLI errors; the exact wording is up to the implementer):

| Situation | Result |
|---|---|
| The list has two frontends | Error: choose only one, naming the ones given. Nothing is created |
| `add frontend-vue` when `frontend-react` is installed | Error: says which frontend the project already has. Nothing is written |
| `add frontend-react` when it is already installed | Same as any installed component: does nothing |
| The name `frontend` | Error: names the three valid names |
| The names `agent-harness`, `agent-harness-claude-code` | Error: the harness is part of every new project and does not need to be selected |

The "at most one frontend" rule is also checked when `.boilerplate.json` is read, so a hand-edited manifest cannot get around it.

## Agent Harness

- `new` always installs the kit, for every combination of components and for both examples. There is no flag to turn it off; anyone who does not need it deletes `.claude/` and `CLAUDE.md`.
- The harness is no longer a component: it does not appear in `list`, the menu, the manifest's `components` or the `Created ... with ...` line.
- `add` and `update` do not touch the kit's files.
- Keep the `update` command *(proposed)*, even though it currently only adds Swagger UI to old REST projects. Removing the command is separate work, outside the scope of this round.
- Because the kit is only written into new projects, remove the code that merges `.claude/settings.json`, the code that keeps an existing `CLAUDE.md`, the import reminder line, the handling of `agent-harness-codex` and the corresponding tests *(proposed)*.
- The README section "Update a project created before this layout" is replaced by a short paragraph: to get the new kit, create a temporary project with the new CLI and copy `.claude/` over *(proposed)*.

## Manifest

`.boilerplate.json` uses `version: 3` for both examples *(proposed)*. When the new CLI meets version 1 or 2, it stops with an error that says the project was created by an old version and must use CLI v0.2.0. This way `add` does not mix the new structure into an old project. `components` records the names the user selected, for example `["rest", "frontend-react"]`.

## Structure of `web/`

```
web/
  package.json            dev, build, test, lint
  package-lock.json
  index.html
  vite.config.ts          framework plugin, dev proxy, Vitest configuration
  tsconfig.json
  eslint.config.mjs
  openapi-ts.config.mjs   only with rest
  src/
    main.tsx              main.ts for Vue and plain TypeScript
    main.test.ts
    api/                  the only place allowed to call the network
      config.ts           protojson client configuration, only with rest
      generated/          SDK generated by `make client-ts`, committed
```

The Order example adds to the structure above:

```
  src/
    api/orders.ts         replaces web/orders.ts
    lib/order-view.ts     replaces web/order-view.ts
    pages/                Order pages of the selected framework
    order.css
```

**npm commands**

| Command | What it does |
|---|---|
| `npm run dev` | Vite dev server on the default port 5173, forwards `/v1` to `FRONTEND_API`, default `http://127.0.0.1:8000` |
| `npm run build` | Type-checks, then builds to `web/dist` |
| `npm test` | Vitest with jsdom |
| `npm run lint` | ESLint, no warnings allowed |

**Dependencies**
- ESLint and the parser are in the app's `devDependencies`. Only a Vue project has `vue-eslint-parser`.
- React adds `@vitejs/plugin-react` to get Fast Refresh *(proposed)*. The implementer picks a version compatible with the pinned Vite.
- `@hey-api/openapi-ts` becomes a `devDependency` at exactly the version in use, 0.99.0, instead of `npx --yes` *(proposed)*. It is present even when there is no `rest` yet, because `add rest` does not edit `package.json`.
- `package.json` sets `name` to `web` in every project *(proposed)*. This lets the Order example share `package.json` and the lock file with the skeleton.

**Lint rules** *(proposed)*
- Outside `src/api/`: `fetch`, `XMLHttpRequest`, `EventSource` and `WebSocket` are forbidden, the HTTP packages in the current list are forbidden, and importing `src/api/generated` is forbidden.
- Inside `src/api/`: the APIs above and the SDK are allowed. The user no longer has to edit the ESLint configuration before the first API call.
- `noInlineConfig` stays as it is. Both examples use the same configuration.

## TypeScript SDK

- `web/openapi-ts.config.mjs` and `web/src/api/config.ts` are installed only when the project has **both** `rest` and a frontend, whichever is added first. Running `add` for the second one adds these two files.
- `make client-ts` exists only when there is a `web/openapi-ts.config.mjs`. The command runs `make api`, then generates from `openapi.yaml` at the project root into `web/src/api/generated`.
- `config.ts` is covered by the app's type check, while `generated/` does not exist yet in a new project. So `config.ts` must not import from `generated/`. It must compile both before and after the first generation.
- An Order example with a frontend always has `src/api/generated` and `src/api/config.ts`, even without `rest`, because the Order pages need them. The file `openapi-ts.config.mjs` still follows the rule above: `add rest` in such a project adds only this file and keeps the existing `config.ts` and SDK unchanged.
- `clients/` is removed from the template.

## Run, build and Compose

The framework only affects the content of `web/`. Everything outside uses the single name `frontend` *(proposed)*:

| Part | Value |
|---|---|
| Mode | `server frontend`, file `cmd/server/frontend_mode.go`, serves `web/dist` |
| Docker | stage `frontend-build` copies `web/`; target `frontend` |
| Compose | service `frontend`, `127.0.0.1:${<PREFIX>_FRONTEND_PORT:-3000}:3000` |
| API address variable | `FRONTEND_API` in both examples, replaces `FRONTEND_ORDER_API` |
| Make | `make frontend` (install and build), `make test-frontend`, `make lint-frontend`, `make client-ts` |

- `defaultMode` in `cmd/server/defaults.go` is set to `frontend` when the frontend is the only runnable component.
- The `Dockerfile` in every project, backend-only included, has both frontend stages *(proposed)*. BuildKit skips unused stages, so `add frontend-*` does not have to edit the user's `Dockerfile`. Similarly, the Make targets and the GitLab job `frontend-check` only work when there is a `web/package.json`.
- `frontend-check` runs lint, test and build in `web/`.
- `.github/workflows/frontend-contract.yml` of the Order example moves to the new paths and keeps the SDK check step when there is `rest`.
- `.gitignore`, `.dockerignore` and the exclusions in `.go-arch-lint.yml` change to `web/node_modules` and `web/dist`.

## Template sources

All three frameworks render to `web/`, so they cannot all live in `scaffold/base/web/`. Layout *(proposed)*:

```
scaffold/base/web/                      the part shared by all three
scaffold/frontend/<react|vue|vanilla>/  the specific part, its root maps to web/
scaffold/examples/order/web/            the shared Order part: src/api, src/lib, order.css
scaffold/examples/order/frontend/<react|vue|vanilla>/
                                        Order pages of each framework
```

- Merge order: base, framework, shared Order, Order per framework. A file in a later layer replaces the file at the same path in an earlier layer.
- Only the selected framework is read.
- `package.json` and `package-lock.json` are complete files for each framework; the CLI does not merge JSON.
- `TestRootTreeHasNoOrder` and `TestRootTreeHasNoTodo` also scan `scaffold/frontend`.
- Copies in the overlay that are identical to base after this change are deleted.
- Delete `list-page.ts` of the Order example *(proposed)*. This file exists only to accept the adapter of old projects; without that part, the pages call `src/api/orders.ts` directly.

## Tests shipped with the project

- `pagination.test.mjs` and `order-view.test.mjs` become Vitest tests next to the source files and keep the cases they check today, except the case where the adapter of an old project returns an array. Tests that need the SDK live in `src/api/` so they do not break the lint rules.
- `eslint.test.mjs` is no longer shipped with the project *(proposed)*. Its cases move to a Go test in this repo: run `npm run lint` on a project with a violating file and check that the right rule is reported, for all three frameworks.

## Harness and documentation

- `frontend-change`, `shadcn.md`, `project.md`, `testing.md`, `add-a-resource.md`, `review-criteria.md`, and the other skills and agents: switch to `web/`, `web/src/api/` and the new commands.
- The kit's content is the same in every project. The agent learns the framework from the component list that the SessionStart hook reads from `.boilerplate.json`.
- `shadcn.md`: React already has `vite.config.ts`, so the step that creates this file becomes editing the existing file. Recheck the `init` commands with the new structure. Plain TypeScript still cannot use shadcn.
- Update `README.md`, `docs/cli.md`, `CLAUDE.md`, and the READMEs of the skeleton and of Order. `docs/cli.md` states clearly: one frontend per project, the CLI does not change the framework, old projects are not supported.

## Verification

**Go tests**
- Selecting two frontends, adding a second frontend, the name `frontend` and the harness names all report an error and write nothing.
- The interactive flows of `new` and `add`, including the cases where step one is left empty.
- Manifest versions 1 and 2 are rejected.
- Every new project has the full kit; `add` does not change the kit's files.
- `rest` first and then the frontend, and the reverse, give the same set of files as `new` with both.
- A project of one framework contains no files or dependencies specific to another framework.
- Backend-only has no `web/`, no `clients/` and no `client-ts` target.

**For each framework** (needs network)
- Skeleton: `npm ci`, lint, test, build while there is no proto. With a sample proto: `make client-ts`, then build again.
- Order: lint, test, build, and no SDK drift.

**CI**
- `make test-skeleton` and `make example-order` accept the variable `FRONTEND`, default `react`.
- The Go part runs once. The frontend part runs as a matrix of `react`, `vue`, `vanilla`.
- `make skeleton-generated` needs only one frontend.

**Real run, once before finishing**
- `make smoke-boilerplate` with React and Vue.
- With React: run `rest`, run `npm run dev`, open the Order page in a browser and create an order through the proxy.

## Left to the implementer

- Function names, how `catalog` is organized and how the framework directory maps to `web/`.
- How to keep the shared ESLint rules from drifting between the copies with and without the Vue parser.
- How to type `config.ts`, as long as it meets the requirements in the SDK section.
- How to split the commits and the order of the work, as long as every commit passes `go test ./...`.
