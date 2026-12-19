package main

import "embed"

// templateFiles contains the project skeleton (scaffold/base), the Todo
// example overlay, the agent harness, and the root go.mod/go.sum that pin a
// generated project's modules. The web/ patterns are selective so local
// node_modules and dist directories under scaffold/base/web are never embedded.
//
//go:embed go.mod go.sum
//go:embed scaffold/base/.gitignore scaffold/base/.dockerignore scaffold/base/.gitlab-ci.yml scaffold/base/.go-arch-lint.yml
//go:embed scaffold/base/LICENSE scaffold/base/README.md scaffold/base/Dockerfile scaffold/base/Makefile scaffold/base/compose.yaml
//go:embed scaffold/base/buf.yaml scaffold/base/buf.gen.config.yaml scaffold/base/openapi-ts.config.mjs scaffold/base/oauth2-disabled.go.tmpl
//go:embed all:scaffold/base/api scaffold/base/clients/typescript/config.ts scaffold/base/cmd scaffold/base/configs scaffold/base/internal
//go:embed scaffold/base/web/tsconfig.json scaffold/base/web/*/package.json scaffold/base/web/*/package-lock.json scaffold/base/web/*/index.html
//go:embed scaffold/base/web/*/tsconfig.json scaffold/base/web/*/src scaffold/base/web/frontend-vue/vite.config.ts
//go:embed scaffold/base/web/.lint/package.json scaffold/base/web/.lint/package-lock.json scaffold/base/web/.lint/eslint.config.mjs scaffold/base/web/.lint/eslint.test.mjs
//go:embed all:scaffold/agent-harness
//go:embed all:scaffold/examples/todo
var templateFiles embed.FS
