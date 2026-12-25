// Package scaffold embeds the sources a generated project is rendered from:
// the project skeleton (base), the example overlay (examples/order) and
// the agent harness (agent-harness). internal/project renders them; the
// go.mod/go.sum that pin a generated project's modules are embedded by the
// root main.go, since go:embed cannot reach outside this directory.
package scaffold

import "embed"

// Files holds base, examples/order and agent-harness at their paths under
// scaffold/. The base/web patterns are selective so local node_modules and
// dist directories under base/web are never embedded.
//
//go:embed base/.gitignore base/.dockerignore base/.gitlab-ci.yml base/.go-arch-lint.yml
//go:embed base/LICENSE base/README.md base/Dockerfile base/Makefile base/compose.yaml
//go:embed base/atlas.hcl all:base/deploy base/buf.yaml base/buf.gen.config.yaml base/openapi-ts.config.mjs base/oauth2-disabled.go.tmpl
//go:embed all:base/api base/clients/typescript/config.ts base/cmd base/configs base/internal
//go:embed base/web/tsconfig.json base/web/*/package.json base/web/*/package-lock.json base/web/*/index.html
//go:embed base/web/*/tsconfig.json base/web/*/src base/web/frontend-vue/vite.config.ts
//go:embed base/web/.lint/package.json base/web/.lint/package-lock.json base/web/.lint/eslint.config.mjs base/web/.lint/eslint.test.mjs
//go:embed all:agent-harness
//go:embed all:examples/order
var Files embed.FS
