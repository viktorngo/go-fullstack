package main

import "embed"

// templateFiles contains the scaffold and the shared Kratos example.
//
//go:embed .gitignore .dockerignore LICENSE go.mod go.sum compose.yaml buf.gen.yaml buf.gen.config.yaml buf.lock api openapi-ts.config.mjs clients/typescript/config.ts clients/typescript/generated cmd/server/main.go cmd/server/migrate.go cmd/server/telemetry.go cmd/server/components atlas.hcl deploy/migrations internal scaffold
//go:embed web/todo.css web/todos.ts web/list-page.ts web/tsconfig.json web/*/package.json web/*/package-lock.json web/*/index.html web/*/tsconfig.json web/*/src web/frontend-vue/vite.config.ts
//go:embed web/.lint/package.json web/.lint/package-lock.json web/.lint/eslint.config.mjs web/.lint/eslint.test.mjs web/.lint/pagination.test.mjs
//go:embed .github/workflows/frontend-contract.yml
//go:embed scaffold/.gitlab-ci.yml scaffold/.go-arch-lint.yml
//go:embed all:scaffold/skeleton
//go:embed all:scaffold/agent-harness
//go:embed all:scaffold/examples/todo
var templateFiles embed.FS
