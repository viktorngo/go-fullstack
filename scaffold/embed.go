// Package scaffold embeds the sources a generated project is rendered from:
// the project skeleton (base), the files of each database (database), the SPA
// of each framework (frontend), the example overlay (examples/order) and the
// agent harness (agent-harness).
// internal/project renders them; the go.mod/go.sum that pin a generated
// project's modules are embedded by the root main.go, since go:embed cannot
// reach outside this directory.
package scaffold

import "embed"

// Files holds base, database, frontend, examples/order and agent-harness at
// their paths under scaffold/. The base/web and frontend patterns are selective so local
// node_modules and dist directories there are never embedded.
//
//go:embed base/.gitignore base/.dockerignore base/.gitlab-ci.yml base/.go-arch-lint.yml
//go:embed base/THIRD_PARTY_NOTICES.md base/README.md base/Dockerfile base/Makefile base/compose.yaml
//go:embed all:base/deploy base/buf.yaml base/buf.gen.config.yaml base/oauth2-disabled.go.tmpl
//go:embed all:base/api base/cmd base/configs base/internal
//go:embed base/web/tsconfig.json base/web/eslint.config.mjs base/web/openapi-ts.config.mjs base/web/src
//go:embed frontend/*/package.json frontend/*/package-lock.json frontend/*/index.html frontend/*/vite.config.ts
//go:embed frontend/react/tsconfig.json frontend/vue/eslint.config.mjs frontend/*/src
//go:embed all:database
//go:embed all:agent-harness
//go:embed all:examples/order
var Files embed.FS
