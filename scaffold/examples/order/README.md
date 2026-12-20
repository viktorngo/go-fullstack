# Example overlay

> Note: the content of this overlay is still the Todo example. It is being
> replaced by the Order example, step by step; see
> `docs/superpowers/plans/2026-12-20-order-example.md`.

This directory is the example, kept as an overlay on the project
skeleton in `scaffold/base/`. The generator applies it only for
`go-fullstack new --example order` (and `add` on an `order` project); example
`none` never reads it.

Base and overlay share one path space, the logical path: a file's path in
a generated project before render moves or renames it.

- `scaffold/base/` holds every example-free file of the skeleton. Example
  `none` is rendered from it alone; `TestRootTreeHasNoOrder` and
  `TestRootTreeHasNoTodo` keep it free of the example's domain.
- This directory holds only what Todo changes: files that replace a base
  file (for example `internal/data/data.go.tmpl`, which adds the Ent
  client) and Todo-only files (`api/todo/`, `internal/biz/todo.go.tmpl`,
  `configs/todo.yaml`, Ent code, migrations, the Todo SPAs).

Convention:

- A file here at `<path>` replaces, or adds, the template file at the
  logical path `<path>`, the path `sourcePaths` in
  `internal/project/scaffold.go` returns. For example `internal/openapi/openapi.go.tmpl` replaces
  `scaffold/base/internal/openapi/openapi.go.tmpl`, even though a project
  receives that file as `openapi.go` at its root, and `configs/todo.yaml`
  is added because the base has no such file. The overlay wins over the
  base file with the same logical path.
- A `.tmpl` suffix is stripped from the target name: `x.go.tmpl` becomes
  `x.go`. Every Go file uses it, as in `scaffold/base`, so the CLI module
  never compiles template code. Use it also for any file whose target name
  would otherwise clash with a file here, such as the project `README.md`
  (`README.md.tmpl`). Do not keep both `x` and `x.tmpl`.
- An overlay file is rendered only when its path is selected by the
  components (`sourcePaths(names, "order")` in
  `internal/project/scaffold.go`): a file under a directory of an unselected
  component is skipped.
- Overlay files get the same rewrites as base files (module path,
  `{{MODULE}}` in the README, ...).
- Never write the service-name tokens (`SERVICE_NAME` or `ENV_PREFIX` in
  double braces) here: render replaces them in every file, overlay included.
  `TestOverlayHasNoScaffoldTokens` enforces this.
- No nested `go.mod`.

## Work on the example

The overlay does not build on its own. Edit it through a generated project:

1. Materialize the project: `make example-order` (into a temporary directory,
   printed at the end) or `make example-order DIR=/path/to/new-dir`. It runs
   `go run ./scripts example_order materialize <dir>`, which calls
   `go-fullstack new --example order` with every runtime component (`rest`,
   `grpc`, `consumer`, `worker`, `oauth2`, `cronjob`, `frontend`,
   `frontend-react`, `frontend-vue`) and the template module, so import paths
   match the overlay. `<dir>` must not exist.
2. Change, regenerate (`make api`, `make generate`, `make client-ts`) and test
   in that project.
3. Copy back only Todo files. A changed file that already exists here, or a
   new Todo-only file, goes to the same logical path, adding `.tmpl` to Go
   files (`x.go` becomes `x.go.tmpl`). Files the generator renames
   (`openapi.go`, `openapi.yaml`, `buf.api.yaml`, configs) go back to their
   logical path. A change to a shared file, one that exists only in
   `scaffold/base`, is made there (see the root `AGENTS.md`, "Change the
   skeleton"). Never copy it here: the generated copy already has the
   service-name tokens substituted, and an overlay copy would shadow the
   base file in every example project. Run
   `go run ./scripts harness_examples` if a file listed in
   `scripts/harness_examples.go` changed.

CI job `example-order` in `.github/workflows/go.yml` materializes the same
project, lints all three SPAs, and fails when its Ent, Wire, OpenAPI or
TypeScript SDK output differs from a fresh generation, or when the overlay's
copies of the generated protobuf code (`api/todo/v1/*.pb.go.tmpl`) and
`internal/openapi/openapi.yaml` differ from what `new` regenerates. The CLI
gofmt-formats rendered Go; `TestOverlayGoIsFormatted` keeps the `.go.tmpl`
sources here gofmt-clean.

This README is documentation for template maintainers and is never rendered
into a generated project.
