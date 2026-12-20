package eval

import (
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

// projectRoot is the generated Kratos project to check. The repository root is
// no longer a Kratos project (the skeleton lives in scaffold/base as .tmpl
// files), so the check runs only when eval.py passes -project.
var projectRoot = flag.String("project", "", "Kratos project to check")

func TestDDDBoundaries(t *testing.T) {
	if *projectRoot == "" {
		t.Skip("pass -project <generated project>; eval.py does")
	}
	goMod, err := os.ReadFile(filepath.Join(*projectRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	module := modfile.ModulePath(goMod)
	if module == "" {
		t.Fatal("missing Go module declaration")
	}
	internal := module + "/internal/"
	api := module + "/api/"
	storage := []string{"database/sql", "entgo.io/ent", "github.com/go-sql-driver/mysql", "modernc.org/sqlite"}
	for _, layer := range []struct {
		name      string
		forbidden []string
	}{
		{"biz", append([]string{internal + "data", internal + "service", internal + "server"}, storage...)},
		{"service", append([]string{internal + "data", internal + "server"}, storage...)},
		{"data", []string{internal + "service", internal + "server"}},
	} {
		t.Run(layer.name, func(t *testing.T) {
			dir := filepath.Join(*projectRoot, "internal", layer.name)
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				name := entry.Name()
				if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
					continue
				}
				checkFile(t, filepath.Join(dir, name), layer.name, api, layer.forbidden)
			}
		})
	}
}

func checkFile(t *testing.T, filename, layer, api string, forbidden []string) {
	t.Helper()
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, filename, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	apiAliases := make(map[string]bool)
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		for _, prefix := range forbidden {
			if importPath == prefix || strings.HasPrefix(importPath, prefix+"/") {
				t.Errorf("%s imports %s across the %s boundary", files.Position(spec.Pos()), importPath, layer)
			}
		}
		if !strings.HasPrefix(importPath, api) {
			continue
		}
		switch layer {
		case "biz":
			alias := path.Base(importPath)
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			if alias == "." || alias == "_" {
				t.Errorf("%s must qualify API error reasons", files.Position(spec.Pos()))
			}
			apiAliases[alias] = true
		case "data":
			// The outbox publisher builds the protobuf record for Kafka.
			if filepath.Base(filename) != "order_event.go" || importPath != api+"order/v1" {
				t.Errorf("%s imports DTOs into data", files.Position(spec.Pos()))
			}
		}
	}
	if layer == "biz" {
		checkDomainTypes(t, file, files, apiAliases)
	}
}

func checkDomainTypes(t *testing.T, file *ast.File, files *token.FileSet, apiAliases map[string]bool) {
	t.Helper()
	for node := range ast.Preorder(file) {
		switch expr := node.(type) {
		case *ast.SelectorExpr:
			id, ok := expr.X.(*ast.Ident)
			if ok && apiAliases[id.Name] && expr.Sel.Name != "ErrorReason" && !strings.HasPrefix(expr.Sel.Name, "ErrorReason_") {
				t.Errorf("%s uses API symbol %s outside the error reason contract", files.Position(expr.Pos()), expr.Sel.Name)
			}
		case *ast.Field:
			if expr.Tag == nil {
				continue
			}
			value, err := strconv.Unquote(expr.Tag.Value)
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"db", "ent", "gorm", "protobuf"} {
				if _, exists := reflect.StructTag(value).Lookup(key); exists {
					t.Errorf("%s has a %s tag in biz", files.Position(expr.Pos()), key)
				}
			}
		}
	}
}
