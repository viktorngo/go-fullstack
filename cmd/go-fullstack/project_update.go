package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
)

const (
	restHTTPFile = "internal/server/http.go"
	swaggerFile  = "internal/server/swagger.go"
	openAPIEmbed = "openapi.go"
	swaggerDep   = "github.com/swaggo/files/v2"
)

func updateProject(root *os.Root) (bool, error) {
	lock, err := lockProject(root)
	if err != nil {
		return false, err
	}
	defer lock.Close()
	state, _, err := readManifest(root)
	if err != nil || !slices.Contains(state.Components, "rest") {
		return false, err
	}
	updated, err := updateRESTSwagger(root)
	if err != nil {
		return false, fmt.Errorf("update REST with Swagger UI: %w", err)
	}
	return updated, nil
}

func updateRESTSwagger(root *os.Root) (bool, error) {
	mod, oldMod, err := readProjectMod(root)
	if err != nil {
		return false, err
	}
	oldHTTP, err := root.ReadFile(restHTTPFile)
	if err != nil {
		return false, err
	}
	nextHTTP, err := installSwaggerHook(oldHTTP)
	if err != nil {
		return false, err
	}
	files := make(map[string][]byte)
	var updates []rewrite
	if nextHTTP == nil {
		for _, name := range []string{swaggerFile, openAPIEmbed} {
			if info, err := root.Stat(name); err != nil || !info.Mode().IsRegular() {
				return false, fmt.Errorf("%s has a Swagger hook but %s is missing or invalid", restHTTPFile, name)
			}
		}
	} else {
		for _, name := range []string{swaggerFile, openAPIEmbed} {
			if _, err := root.Lstat(name); err == nil {
				return false, fmt.Errorf("%s already exists; review the existing Swagger integration", name)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
		}
		if err := checkOpenAPIEmbed(root); err != nil {
			return false, err
		}
		if err := checkSwaggerRoutes(root); err != nil {
			return false, err
		}
		files, err = render([]string{swaggerFile, openAPIEmbed}, nil, mod.Module.Mod.Path)
		if err != nil {
			return false, err
		}
		updates = append(updates, rewrite{restHTTPFile, oldHTTP, nextHTTP})
	}
	deps, err := dependencies(root, mod, oldMod, swaggerDep)
	if err != nil {
		return false, err
	}
	updates = append(updates, deps...)
	config, err := updateSwaggerConfig(root)
	if err != nil {
		return false, err
	}
	updates = append(updates, config...)
	if len(files) == 0 && len(updates) == 0 {
		return false, nil
	}
	if err := applyAdd(root, files, updates); err != nil {
		return false, err
	}
	return true, nil
}

func installSwaggerHook(source []byte) ([]byte, error) {
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, restHTTPFile, source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "newHTTPServer" || fn.Body == nil {
			continue
		}
		var returns []*ast.ReturnStmt
		installed := false
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			switch x := node.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				returns = append(returns, x)
			case *ast.CallExpr:
				switch callee := x.Fun.(type) {
				case *ast.Ident:
					installed = installed || callee.Name == "withSwaggerUI"
				case *ast.SelectorExpr:
					installed = installed || callee.Sel.Name == "registerSwaggerUI"
				}
			}
			return true
		})
		if installed {
			return nil, nil
		}
		params := fn.Type.Params.List
		if len(params) != 1 || len(params[0].Names) != 1 || params[0].Names[0].Name == "_" ||
			len(returns) != 1 || len(returns[0].Results) != 1 || returns[0] != fn.Body.List[len(fn.Body.List)-1] {
			break
		}
		pointer, ok := params[0].Type.(*ast.StarExpr)
		if !ok {
			break
		}
		paramType, ok := pointer.X.(*ast.SelectorExpr)
		if !ok || paramType.Sel.Name != "Server" {
			break
		}
		// Wrap the existing return expression, preserving the construction and all user code.
		expr := returns[0].Results[0]
		start := positions.PositionFor(expr.Pos(), false).Offset
		end := positions.PositionFor(expr.End(), false).Offset
		var result bytes.Buffer
		result.Write(source[:start])
		result.WriteString("withSwaggerUI(")
		result.Write(source[start:end])
		fmt.Fprintf(&result, ", %s.GetHttp())", params[0].Names[0].Name)
		result.Write(source[end:])
		return result.Bytes(), nil
	}
	return nil, fmt.Errorf("cannot safely locate the Swagger hook in %s: expected newHTTPServer to accept server config and have one return", restHTTPFile)
}

func checkOpenAPIEmbed(root *os.Root) error {
	if info, err := root.Lstat("openapi.yaml"); err != nil || !info.Mode().IsRegular() {
		return errors.New("openapi.yaml is required; regenerate the project's OpenAPI spec before retrying")
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := root.ReadFile(name)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.PackageClauseOnly)
		if err != nil {
			return err
		}
		if file.Name.Name != "boilerplate" {
			return fmt.Errorf("cannot add %s alongside %s in package %s", openAPIEmbed, name, file.Name.Name)
		}
	}
	return nil
}

func checkSwaggerRoutes(root *os.Root) error {
	entries, err := fs.ReadDir(root.FS(), "internal/server")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		name = "internal/server/" + name
		source, err := root.ReadFile(name)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		conflict := false
		ast.Inspect(file, func(node ast.Node) bool {
			if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
				value, _ := strconv.Unquote(literal.Value)
				_, path, hasMethod := strings.Cut(value, " ")
				if !hasMethod {
					path = value
				}
				conflict = conflict || path == "/api/docs" || strings.HasPrefix(path, "/api/docs/")
			}
			return !conflict
		})
		if conflict {
			return fmt.Errorf("%s already uses /api/docs; review the existing route", name)
		}
	}
	return nil
}
