//go:build tools

// The root go.mod is the dependency set every generated project starts from.
// The Todo example's Go code lives in scaffold/examples/todo as .tmpl files,
// which the go tool does not see, so the packages only that code imports
// (including its tagged end-to-end tests) are listed here to keep `go mod tidy`
// from dropping or demoting their modules.
package main

import (
	_ "entgo.io/ent/dialect/entsql"
	_ "entgo.io/ent/dialect/sql/schema"
	_ "entgo.io/ent/dialect/sql/sqlgraph"
	_ "entgo.io/ent/schema/field"
	_ "entgo.io/ent/schema/index"
	_ "entgo.io/ent/schema/mixin"
	_ "github.com/go-kratos/aip-go/ents"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/google/uuid"
	_ "go.einride.tech/aip/fieldbehavior"
	_ "go.einride.tech/aip/fieldmask"
	_ "go.einride.tech/aip/filtering"
	_ "go.einride.tech/aip/ordering"
	_ "go.einride.tech/aip/pagination"
	_ "go.opentelemetry.io/proto/otlp/trace/v1"
	_ "google.golang.org/genproto/googleapis/api/annotations"
	_ "modernc.org/sqlite"
)
