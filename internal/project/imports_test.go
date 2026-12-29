package project

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestEveryComponentShipsItsPackages creates a project with each component by itself: a
// package of the project that a Go file imports must be in the project too.
// Without it the project does not compile.
func TestEveryComponentShipsItsPackages(t *testing.T) {
	const module = "example.com/shop"
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, item := range catalog {
			if !isRuntimeComponent(item.name) {
				continue
			}
			t.Run(example+" "+item.name, func(t *testing.T) {
				t.Parallel()
				dir := filepath.Join(t.TempDir(), "proj")
				if err := newProject(testPins, dir, module, []string{item.name}, example, ""); err != nil {
					t.Fatal(err)
				}
				files := map[string]bool{}
				if err := fs.WalkDir(os.DirFS(dir), ".", func(name string, entry fs.DirEntry, err error) error {
					if err == nil && !entry.IsDir() && strings.HasSuffix(name, ".go") {
						files[name] = true
					}
					return err
				}); err != nil {
					t.Fatal(err)
				}
				packages := map[string]bool{}
				for name := range files {
					if !strings.HasSuffix(name, "_test.go") {
						packages[path.Join(module, path.Dir(name))] = true
					}
				}
				if len(packages) == 0 {
					t.Fatal("the project has no Go package")
				}
				for name := range files {
					file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, name), nil, parser.ImportsOnly)
					if err != nil {
						t.Fatal(err)
					}
					for _, spec := range file.Imports {
						imported, err := strconv.Unquote(spec.Path.Value)
						if err != nil {
							t.Fatal(err)
						}
						if strings.HasPrefix(imported, module+"/") && !packages[imported] {
							t.Errorf("%s imports %s, which the project lacks", name, imported)
						}
					}
				}
			})
		}
	}
}
