# Todo example overlay

This directory is the Todo example, kept as an overlay on the repository root.
The generator applies it only for `go-fullstack new --example todo` (and `add`
on a Todo project); example `none` never reads it.

Convention:

- A file here at `<path>` replaces, or adds, the generated file `<path>`.
  The overlay wins over the root file with the same path.
- A `.tmpl` suffix is stripped from the target name: `x.go.tmpl` becomes
  `x.go`. Use it for Go code that would not compile in the template's own
  build (it imports Todo-only packages), and for any file whose target name
  would otherwise clash with a file here, such as the project `README.md`
  (`README.md.tmpl`). Do not keep both `x` and `x.tmpl`.
- An overlay file is rendered only when its path is selected by the
  components (`sourcePaths(names, "todo")` in `scaffold.go`): a file under a
  directory of an unselected component is skipped.
- Overlay files get the same rewrites as root files (module path,
  `{{MODULE}}` in the README, ...).
- Never write the service-name tokens (`SERVICE_NAME` or `ENV_PREFIX` in
  double braces) here: render replaces them in every file, overlay included.
  `TestOverlayHasNoScaffoldTokens` enforces this.
- No nested `go.mod`.

This README is documentation for template maintainers and is never rendered
into a generated project.
