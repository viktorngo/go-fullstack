// Package boilerplate embeds the files used by the project generator.
package boilerplate

import "embed"

// Files is the source of the scaffold, including the shared Kratos example.
//
//go:embed .gitignore .dockerignore LICENSE go.mod go.sum buf.gen.yaml buf.gen.config.yaml buf.lock api cmd/server/main.go cmd/server/telemetry.go cmd/server/components deploy/migrations internal scaffold
var Files embed.FS
