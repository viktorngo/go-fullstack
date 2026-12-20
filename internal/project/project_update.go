package project

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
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

type updatePlan struct {
	files    map[string][]byte
	rewrites []rewrite
}

func (p updatePlan) empty() bool {
	return len(p.files) == 0 && len(p.rewrites) == 0
}

func updateProject(pins Pins, root *os.Root, dryRun bool) (updatePlan, error) {
	acquire := lockProject
	if dryRun {
		acquire = lockProjectPreview
	}
	lock, err := acquire(root)
	if err != nil {
		return updatePlan{}, err
	}
	if lock != nil {
		defer lock.Close()
	}
	state, _, err := readManifest(root)
	if err != nil || !slices.Contains(state.Components, "rest") {
		return updatePlan{}, err
	}
	plan, err := planRESTSwagger(pins, root)
	if err == nil && dryRun {
		err = checkUpdatePlan(root, plan)
	} else if err == nil && !plan.empty() {
		err = applyAdd(root, plan.files, plan.rewrites)
	}
	if err != nil {
		return updatePlan{}, fmt.Errorf("update REST with Swagger UI: %w", err)
	}
	return plan, nil
}

func planRESTSwagger(pins Pins, root *os.Root) (updatePlan, error) {
	mod, oldMod, err := readProjectMod(root)
	if err != nil {
		return updatePlan{}, err
	}
	oldHTTP, err := root.ReadFile(restHTTPFile)
	if err != nil {
		return updatePlan{}, err
	}
	nextHTTP, err := installSwaggerHook(oldHTTP)
	if err != nil {
		return updatePlan{}, err
	}
	files := make(map[string][]byte)
	var updates []rewrite
	if nextHTTP == nil {
		for _, name := range []string{swaggerFile, openAPIEmbed} {
			if info, err := root.Stat(name); err != nil || !info.Mode().IsRegular() {
				return updatePlan{}, fmt.Errorf("%s has a Swagger hook but %s is missing or invalid", restHTTPFile, name)
			}
		}
	} else {
		for _, name := range []string{swaggerFile, openAPIEmbed} {
			if _, err := root.Lstat(name); err == nil {
				return updatePlan{}, fmt.Errorf("%s already exists; review the existing Swagger integration", name)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return updatePlan{}, err
			}
		}
		if err := checkOpenAPIEmbed(root); err != nil {
			return updatePlan{}, err
		}
		if err := checkSwaggerRoutes(root); err != nil {
			return updatePlan{}, err
		}
		files, err = render([]string{swaggerFile, openAPIEmbedSource}, nil, mod.Module.Mod.Path, exampleOrder)
		if err != nil {
			return updatePlan{}, err
		}
		updates = append(updates, rewrite{restHTTPFile, oldHTTP, nextHTTP})
	}
	deps, err := dependencies(pins, root, mod, oldMod, false, nil, swaggerDep)
	if err != nil {
		return updatePlan{}, err
	}
	updates = append(updates, deps...)
	config, err := updateSwaggerConfig(root)
	if err != nil {
		return updatePlan{}, err
	}
	return updatePlan{files: files, rewrites: append(updates, config...)}, nil
}

func checkUpdatePlan(root *os.Root, plan updatePlan) error {
	if err := checkPreviewJournal(root); err != nil {
		return err
	}
	dirs := make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(plan.files)) {
		if err := checkAddPath(root, name, dirs); err != nil {
			return err
		}
	}
	for _, edit := range plan.rewrites {
		if edit.old == nil {
			if err := checkNewRewrite(root, edit.name); err != nil {
				return err
			}
		} else if _, err := checkRewrite(root, edit.name, edit.old); err != nil {
			return err
		}
	}
	return nil
}

func printUpdatePlan(out io.Writer, plan updatePlan) error {
	if plan.empty() {
		_, err := fmt.Fprintln(out, "Dry run. No files would change.")
		return err
	}
	added := slices.Collect(maps.Keys(plan.files))
	var modified []string
	for _, edit := range plan.rewrites {
		if edit.old == nil {
			added = append(added, edit.name)
		} else {
			modified = append(modified, edit.name)
		}
	}
	slices.Sort(added)
	slices.Sort(modified)
	var summary strings.Builder
	summary.WriteString("Dry run. No files written.\n")
	for _, name := range added {
		fmt.Fprintln(&summary, "  Create", name)
	}
	for _, name := range modified {
		fmt.Fprintln(&summary, "  Modify", name)
	}
	_, err := io.WriteString(out, summary.String())
	return err
}

func installSwaggerHook(source []byte) ([]byte, error) {
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, restHTTPFile, source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	constructor := "newHTTPServer"
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "newHTTPServerWithAuth" {
			constructor = fn.Name.Name
			break
		}
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != constructor || fn.Body == nil {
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
		if len(params) == 0 || len(params[0].Names) != 1 || params[0].Names[0].Name == "_" ||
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
	return nil, fmt.Errorf("cannot safely locate the Swagger hook in %s: expected %s to accept server config and have one return", restHTTPFile, constructor)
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
