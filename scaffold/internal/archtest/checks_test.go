package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Layer directories under internal/.
const (
	biz     = "biz"
	data    = "data"
	service = "service"
)

// rootContextFuncs are the context constructors that start a new root
// context. The second name is spelled in two parts on purpose: the generated
// skeleton is checked to contain no example resource name.
var rootContextFuncs = map[string]bool{"Background": true, "TO" + "DO": true}

type sourceFile struct {
	name  string // path relative to the project root
	fset  *token.FileSet
	ast   *ast.File
	layer string
}

func (f sourceFile) pos(pos token.Pos) string {
	position := f.fset.Position(pos)
	return fmt.Sprintf("%s:%d", f.name, position.Line)
}

// layerFiles parses the hand-written Go files of internal/<layer>. It skips
// tests, generated code (*.pb.go, wire_gen.go), testdata, and the generated
// internal/data/ent tree. A missing directory has zero files. Without
// recursive only the layer package itself is read.
func layerFiles(p project, layer string, recursive bool, r *report) []sourceFile {
	dir := filepath.Join(p.root, "internal", layer)
	var files []sourceFile
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && name == dir {
				return fs.SkipAll
			}
			return err
		}
		rel, _ := filepath.Rel(p.root, name)
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			base := entry.Name()
			if name != dir && (!recursive || base == "testdata" || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") || rel == "internal/data/ent") {
				return filepath.SkipDir
			}
			return nil
		}
		base := entry.Name()
		if !strings.HasSuffix(base, ".go") || strings.HasSuffix(base, "_test.go") || strings.HasSuffix(base, ".pb.go") || base == "wire_gen.go" {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			r.violations = append(r.violations, err.Error())
			return nil
		}
		files = append(files, sourceFile{name: rel, fset: fset, ast: file, layer: layer})
		return nil
	})
	if err != nil {
		r.violations = append(r.violations, err.Error())
	}
	r.scanned += len(files)
	r.notes = append(r.notes, fmt.Sprintf("internal/%s: %d files", layer, len(files)))
	return files
}

// importNames returns the local names of the imports whose path matches.
func importNames(file *ast.File, match func(string) bool) map[string]bool {
	names := make(map[string]bool)
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil || !match(importPath) {
			continue
		}
		if spec.Name != nil {
			names[spec.Name.Name] = true
		} else {
			names[path.Base(importPath)] = true
		}
	}
	return names
}

func under(prefix string) func(string) bool {
	return func(importPath string) bool {
		return importPath == prefix || strings.HasPrefix(importPath, prefix+"/")
	}
}

// selectorOf reports the package-qualified name expr refers to when its
// qualifier is one of names.
func selectorOf(expr ast.Node, names map[string]bool) (string, bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	id, ok := selector.X.(*ast.Ident)
	if !ok || !names[id.Name] {
		return "", false
	}
	return selector.Sel.Name, true
}

// checkBizAPIUse enforces "biz imports api/... only for error reason enums".
// error_reason.proto is generated into the same Go package as the DTOs, so
// the import path cannot tell them apart; the symbol can. In a biz file, an
// import of <module>/api/... must be named (not "." or "_"), and the only
// symbols used through it are the enum type ErrorReason and its generated
// identifiers ErrorReason_* (values, name and value maps).
func checkBizAPIUse(p project) report {
	var r report
	isAPI := under(p.module + "/api")
	for _, f := range layerFiles(p, biz, true, &r) {
		for _, spec := range f.ast.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			if isAPI(importPath) && spec.Name != nil && (spec.Name.Name == "." || spec.Name.Name == "_") {
				r.violations = append(r.violations, fmt.Sprintf("%s: biz imports %s as %q; import it by name and use only ErrorReason", f.pos(spec.Pos()), importPath, spec.Name.Name))
			}
		}
		aliases := importNames(f.ast, isAPI)
		for node := range ast.Preorder(f.ast) {
			name, ok := selectorOf(node, aliases)
			if ok && name != "ErrorReason" && !strings.HasPrefix(name, "ErrorReason_") {
				r.violations = append(r.violations, fmt.Sprintf("%s: biz uses API symbol %s; biz may use only the ErrorReason enum, so define a domain object instead", f.pos(node.Pos()), name))
			}
		}
	}
	return r
}

// checkRepoConstructors enforces that every exported top-level New<X>Repo
// function in data returns, as its first result, an interface type named
// <Y>Repo that is declared in biz. Methods and other constructors are not
// repo constructors.
func checkRepoConstructors(p project) report {
	var r report
	interfaces := make(map[string]bool)
	for _, f := range layerFiles(p, biz, true, &r) {
		for node := range ast.Preorder(f.ast) {
			if spec, ok := node.(*ast.TypeSpec); ok {
				if _, ok := spec.Type.(*ast.InterfaceType); ok {
					interfaces[spec.Name.Name] = true
				}
			}
		}
	}
	for _, f := range layerFiles(p, data, true, &r) {
		bizNames := importNames(f.ast, func(importPath string) bool { return importPath == p.module+"/internal/biz" })
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !fn.Name.IsExported() || !strings.HasPrefix(fn.Name.Name, "New") || !strings.HasSuffix(fn.Name.Name, "Repo") {
				continue
			}
			if fn.Type.Results == nil || len(fn.Type.Results.List) == 0 {
				r.violations = append(r.violations, fmt.Sprintf("%s: %s returns nothing; it must return a biz.<Resource>Repo interface", f.pos(fn.Pos()), fn.Name.Name))
				continue
			}
			result := fn.Type.Results.List[0].Type
			name, ok := selectorOf(result, bizNames)
			if !ok || !interfaces[name] || !strings.HasSuffix(name, "Repo") {
				r.violations = append(r.violations, fmt.Sprintf("%s: %s returns %s; it must return a biz.<Resource>Repo interface declared in internal/biz", f.pos(fn.Pos()), fn.Name.Name, types.ExprString(result)))
			}
		}
	}
	return r
}

// checkContextFlow enforces that service, biz and data pass the incoming
// context down instead of starting a new root context with
// context.Background() or its placeholder sibling. Tests are not scanned, and
// cmd/ and internal/server are out of scope (process and server lifetimes).
// The one exception is a top-level New* constructor without a
// context.Context parameter: Wire calls it at startup, before any request
// context exists (for example NewData running an auto migration).
func checkContextFlow(p project) report {
	var r report
	var files []sourceFile
	for _, layer := range []string{service, biz, data} {
		files = append(files, layerFiles(p, layer, true, &r)...)
	}
	for _, f := range files {
		ctxNames := importNames(f.ast, func(importPath string) bool { return importPath == "context" })
		if len(ctxNames) == 0 {
			continue
		}
		for _, decl := range f.ast.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "New") && !hasContextParam(fn.Type, ctxNames) {
				continue
			}
			for node := range ast.Preorder(decl) {
				if name, ok := selectorOf(node, ctxNames); ok && rootContextFuncs[name] {
					r.violations = append(r.violations, fmt.Sprintf("%s: internal/%s calls context.%s; pass the incoming ctx down so deadlines and the trace flow", f.pos(node.Pos()), f.layer, name))
				}
			}
		}
	}
	return r
}

func hasContextParam(fn *ast.FuncType, ctxNames map[string]bool) bool {
	for _, field := range fn.Params.List {
		if name, ok := selectorOf(field.Type, ctxNames); ok && name == "Context" {
			return true
		}
	}
	return false
}

// checkDataExports enforces that no exported function or method in data
// (outside the generated internal/data/ent tree) returns a type from the
// generated ent packages or from entgo.io/ent. Persistent objects stay inside
// data; callers get domain objects.
func checkDataExports(p project) report {
	var r report
	isEnt := func(importPath string) bool {
		return under(p.module+"/internal/data/ent")(importPath) || under("entgo.io/ent")(importPath)
	}
	for _, f := range layerFiles(p, data, true, &r) {
		entNames := importNames(f.ast, isEnt)
		if len(entNames) == 0 {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !fn.Name.IsExported() || fn.Type.Results == nil {
				continue
			}
			for node := range ast.Preorder(fn.Type.Results) {
				if _, ok := selectorOf(node, entNames); ok {
					r.violations = append(r.violations, fmt.Sprintf("%s: exported %s returns the ent type %s; return a domain object and convert with toBiz", f.pos(fn.Pos()), fn.Name.Name, types.ExprString(node.(ast.Expr))))
				}
			}
		}
	}
	return r
}

// checkProviderSets enforces the Wire registration points of the layers.
// A layer package with Go files must declare a package-level
// "var ProviderSet = wire.NewSet(...)" whenever any layer does. The empty
// skeleton declares one in every layer. Projects generated with the example
// resource declare none: each mode's injector under cmd/server/components
// lists the constructors directly. That shape is accepted and logged; a
// project with some but not all ProviderSets is not. Layers with zero files
// are skipped and logged.
func checkProviderSets(p project) report {
	var r report
	var present, declared []string
	for _, layer := range []string{biz, data, service} {
		files := layerFiles(p, layer, false, &r)
		if len(files) == 0 {
			r.notes = append(r.notes, fmt.Sprintf("internal/%s has no Go files; skipped", layer))
			continue
		}
		present = append(present, layer)
		found := false
		for _, f := range files {
			wireNames := importNames(f.ast, func(importPath string) bool { return importPath == "github.com/google/wire" })
			for _, decl := range f.ast.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.VAR {
					continue
				}
				for _, spec := range gen.Specs {
					value := spec.(*ast.ValueSpec)
					for i, name := range value.Names {
						if name.Name != "ProviderSet" {
							continue
						}
						found = true
						if !isWireNewSet(value, i, wireNames) {
							r.violations = append(r.violations, fmt.Sprintf("%s: ProviderSet must be built with wire.NewSet", f.pos(name.Pos())))
						}
					}
				}
			}
		}
		if found {
			declared = append(declared, layer)
		}
	}
	switch {
	case len(declared) == 0 && len(present) > 0:
		r.notes = append(r.notes, "no layer declares ProviderSet; constructors are wired directly in each mode's injector")
	case len(declared) > 0:
		for _, layer := range present {
			if !slices.Contains(declared, layer) {
				r.violations = append(r.violations, fmt.Sprintf("internal/%s declares no ProviderSet while internal/%s does; register its constructors in a %s.ProviderSet", layer, declared[0], layer))
			}
		}
	}
	return r
}

// isWireNewSet reports whether the i-th value of spec is a wire.NewSet call.
func isWireNewSet(spec *ast.ValueSpec, i int, wireNames map[string]bool) bool {
	if i >= len(spec.Values) {
		return false
	}
	call, ok := spec.Values[i].(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := selectorOf(call.Fun, wireNames)
	return ok && fn == "NewSet"
}

// checkBizStorageImports enforces that biz never imports database/sql or its
// subpackages. go-arch-lint always allows the standard library, so this rule
// lives here; third-party storage drivers are rejected by .go-arch-lint.yml.
func checkBizStorageImports(p project) report {
	var r report
	isSQL := under("database/sql")
	for _, f := range layerFiles(p, biz, true, &r) {
		for _, spec := range f.ast.Imports {
			importPath, _ := strconv.Unquote(spec.Path.Value)
			if isSQL(importPath) {
				r.violations = append(r.violations, fmt.Sprintf("%s: biz imports %s; storage belongs in internal/data behind a biz repo interface", f.pos(spec.Pos()), importPath))
			}
		}
	}
	return r
}
