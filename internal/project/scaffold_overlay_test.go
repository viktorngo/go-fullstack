package project

import (
	"bytes"
	"go/format"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const overlayTestModule = "example.com/overlay"

// withOverlay layers fake files over the embedded order overlay for the
// duration of a test, so example-only sources stay available. Keys are relative to the
// overlay root.
func withOverlay(t *testing.T, files map[string]string) {
	t.Helper()
	fake := fstest.MapFS{}
	err := fs.WalkDir(templateFiles, exampleOverlayDir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := templateFiles.ReadFile(name)
		fake[name] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		fake[exampleOverlayDir+"/"+name] = &fstest.MapFile{Data: []byte(content)}
	}
	previous := overlayFiles
	overlayFiles = fake
	t.Cleanup(func() { overlayFiles = previous })
}

func renderFor(t *testing.T, names []string, example string) map[string][]byte {
	t.Helper()
	files, err := render(append(slices.Clone(base), sourcePaths(names, example, DatabaseMySQL)...), names, overlayTestModule, example, DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestOverlayReplacesBaseFile(t *testing.T) {
	withOverlay(t, map[string]string{
		"internal/server/health.go": "package server\n\n// overlay\nimport _ \"github.com/viktorngo/go-fullstack/internal/conf\"\n",
	})
	got := string(renderFor(t, []string{"rest"}, exampleOrder)["internal/server/health.go"])
	if !strings.Contains(got, "// overlay") {
		t.Fatalf("overlay did not replace the base file:\n%s", got)
	}
	// Overlay content goes through the same module rewrite as base files.
	if !strings.Contains(got, overlayTestModule+"/internal/conf") || strings.Contains(got, templateModule) {
		t.Fatalf("module was not rewritten in overlay content:\n%s", got)
	}
}

func TestOverlayAddsFilesAndStripsTmpl(t *testing.T) {
	withOverlay(t, map[string]string{
		// A new file inside a directory source the base already has.
		"internal/data/ent/overlay_extra.go.tmpl": "package ent\n",
	})
	files := renderFor(t, []string{"rest"}, exampleOrder)
	if string(files["internal/data/ent/overlay_extra.go"]) != "package ent\n" {
		t.Fatalf("overlay-only file missing or wrong: %q", files["internal/data/ent/overlay_extra.go"])
	}
	if _, ok := files["internal/data/ent/overlay_extra.go.tmpl"]; ok {
		t.Fatal(".tmpl suffix was not stripped")
	}
}

func TestOverlaySuppliesSourceMissingFromBase(t *testing.T) {
	withOverlay(t, map[string]string{
		"internal/biz/overlay_only.go.tmpl":    "package biz\n",
		"internal/overlay_only_dir/a.go.tmpl":  "package dir\n",
		"internal/overlay_only_dir/sub/b.yaml": "b: 1\n",
	})
	files, err := render([]string{"internal/biz/overlay_only.go", "internal/overlay_only_dir"}, []string{"rest"}, overlayTestModule, exampleOrder, DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"internal/biz/overlay_only.go":         "package biz\n",
		"internal/overlay_only_dir/a.go":       "package dir\n",
		"internal/overlay_only_dir/sub/b.yaml": "b: 1\n",
	} {
		if string(files[name]) != want {
			t.Errorf("%s = %q, want %q", name, files[name], want)
		}
	}
	// Without the overlay a missing source is still an error.
	if _, err := render([]string{"internal/biz/overlay_only.go"}, []string{"rest"}, overlayTestModule, exampleNone, DatabaseMySQL); err == nil {
		t.Fatal("example none rendered a source that exists only in the overlay")
	}
}

func TestOverlayIgnoredForNone(t *testing.T) {
	names := []string{"rest"}
	want := renderFor(t, names, exampleNone)
	withOverlay(t, map[string]string{
		"internal/server/health.go":          "package server\n// overlay\n",
		"internal/server/overlay_extra.go":   "package server\n",
		"internal/data/ent/overlay_extra.go": "package ent\n",
	})
	got := renderFor(t, names, exampleNone)
	if len(got) != len(want) {
		t.Fatalf("overlay changed the none file set: %d files, want %d", len(got), len(want))
	}
	for name, content := range want {
		if !bytes.Equal(got[name], content) {
			t.Errorf("overlay changed %s for example none", name)
		}
	}
}

func TestOverlayRespectsComponentGating(t *testing.T) {
	withOverlay(t, map[string]string{
		"internal/transport/temporal/overlay_extra.go.tmpl": "package temporal\n",
	})
	if _, ok := renderFor(t, []string{"rest"}, exampleOrder)["internal/transport/temporal/overlay_extra.go"]; ok {
		t.Fatal("overlay file under an unselected component was rendered")
	}
	if _, ok := renderFor(t, []string{"rest", "worker"}, exampleOrder)["internal/transport/temporal/overlay_extra.go"]; !ok {
		t.Fatal("overlay file under a selected component was not rendered")
	}
}

func TestOverlayReadmeIsNotRendered(t *testing.T) {
	// The real embedded overlay carries the convention README.
	note, err := fs.ReadFile(templateFiles, exampleOverlayDir+"/README.md")
	if err != nil {
		t.Fatal(err)
	}
	files := renderFor(t, []string{"rest", "grpc", "consumer", "worker", "frontend-react"}, exampleOrder)
	for name, content := range files {
		if bytes.Equal(content, note) {
			t.Fatalf("overlay README was rendered as %s", name)
		}
	}
	// A project README in the overlay must use the .tmpl suffix.
	withOverlay(t, map[string]string{"README.md": "convention", "README.md.tmpl": "project {{MODULE}}"})
	if got := string(renderFor(t, []string{"rest"}, exampleOrder)["README.md"]); got != "project "+overlayTestModule {
		t.Fatalf("README.md = %q", got)
	}
}

// TestFrontendLayers checks which copy of a web/ file a project receives: the
// example's form for the framework wins, then the example's common form, the
// framework's and base's. Example none never reads the example's layers.
func TestFrontendLayers(t *testing.T) {
	common, framework := baseDir+"/web", frontendDir+"/react"
	example, exampleFramework := exampleOverlayDir+"/web", exampleOverlayDir+"/frontend/react"
	if got, want := frontendLayers("react", exampleOrder), []string{common, framework, example, exampleFramework}; !slices.Equal(got, want) {
		t.Errorf("frontendLayers(react, order) = %q, want %q", got, want)
	}
	if got, want := frontendLayers("react", exampleNone), []string{common, framework}; !slices.Equal(got, want) {
		t.Errorf("frontendLayers(react, none) = %q, want %q", got, want)
	}

	read := func(layer, name string) string {
		t.Helper()
		data, err := fs.ReadFile(templateFiles, layer+"/"+name)
		if err != nil {
			t.Fatal(err)
		}
		return string(bytes.ReplaceAll(data, []byte("{{SERVICE_NAME}}"), []byte("overlay")))
	}
	tsconfig, manifest := read(framework, "tsconfig.json"), read(framework, "package.json")
	if tsconfig == read(common, "tsconfig.json") {
		t.Fatal("the React tsconfig.json equals the common one, so it proves nothing")
	}
	check := func(example string, want map[string]string) {
		t.Helper()
		files := renderFor(t, []string{"frontend-react"}, example)
		for name, content := range want {
			if got := string(files["web/"+name]); got != content {
				t.Errorf("example %s: web/%s comes from the wrong layer:\n%s", example, name, got)
			}
		}
	}
	none := map[string]string{
		"tsconfig.json":    tsconfig,
		"package.json":     manifest,
		"index.html":       read(framework, "index.html"),
		"src/main.test.ts": read(common, "src/main.test.ts"),
	}
	check(exampleNone, none)
	check(exampleOrder, map[string]string{
		"tsconfig.json":    tsconfig,
		"package.json":     manifest,
		"index.html":       read(exampleFramework, "index.html"),
		"src/main.test.ts": read(example, "src/main.test.ts"),
	})

	withOverlay(t, map[string]string{
		"web/package.json":              "example",
		"web/tsconfig.json":             "example",
		"frontend/react/tsconfig.json":  "example react",
		"frontend/vue/package.json":     "example vue",
		"frontend/react/src/extra.ts":   "example react",
		"frontend/vue/src/extra-vue.ts": "example vue",
	})
	check(exampleNone, none)
	check(exampleOrder, map[string]string{
		"package.json": "example", "tsconfig.json": "example react", "src/extra.ts": "example react", "src/extra-vue.ts": "",
	})
}

func TestOverlayRejectsAmbiguousFiles(t *testing.T) {
	withOverlay(t, map[string]string{
		"internal/server/health.go":      "package server\n",
		"internal/server/health.go.tmpl": "package server\n",
	})
	if _, err := render(append(slices.Clone(base), sourcePaths([]string{"rest"}, exampleOrder, DatabaseMySQL)...), []string{"rest"}, overlayTestModule, exampleOrder, DatabaseMySQL); err == nil {
		t.Fatal("want an error when both x and x.tmpl exist in the overlay")
	}
}

// TestOverlayHasNoScaffoldTokens keeps the service-name tokens out of the
// order overlay. render replaces them in every file, so a literal token in an
// example doc or file would be rewritten silently.
func TestOverlayHasNoScaffoldTokens(t *testing.T) {
	err := fs.WalkDir(templateFiles, exampleOverlayDir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := templateFiles.ReadFile(name)
		if err != nil {
			return err
		}
		for _, token := range []string{"{{SERVICE_NAME}}", "{{ENV_PREFIX}}", "{{KUBE_NAME}}", "{{METRIC_PREFIX}}"} {
			if bytes.Contains(data, []byte(token)) {
				t.Errorf("%s contains %s: render replaces this token in every generated file, so the order overlay must not use it; write the order name instead", name, token)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// overlayRegenerated lists overlay files that are selected only indirectly:
// `new` regenerates them from the example protos with Buf (generateProtos), so
// the overlay copy is the reviewed reference of that output, not a source.
// CI job example-order checks the copies against the fresh output.
var overlayRegenerated = []string{
	"api/order/v1/error_reason.pb.go",
	"api/order/v1/inventory.pb.go",
	"api/order/v1/inventory_grpc.pb.go",
	"api/order/v1/inventory_http.pb.go",
	"api/order/v1/order.pb.go",
	"api/order/v1/order_event.pb.go",
	"api/order/v1/order_grpc.pb.go",
	"api/order/v1/order_http.pb.go",
	"internal/openapi/openapi.yaml",
}

// TestOverlayFilesAreSelected fails when an overlay or framework file is
// reachable from no source path, so it cannot silently stop being rendered. It
// applies the rules of overlaySource and webFiles: a file maps to the logical
// path of a selected source, or lies below one. A framework's files map to web/
// and count only for a project with that framework.
func TestOverlayFilesAreSelected(t *testing.T) {
	// A project has one frontend: take each in its own pass.
	sources := map[string][]string{}
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, frontend := range frontendNames {
			names := []string{frontend}
			for _, c := range catalog {
				if !isFrontendComponent(c.name) {
					names = append(names, c.name)
				}
			}
			sources[example+frameworkOf(names)] = slices.Concat(base, sourcePaths(names, example, DatabaseMySQL))
		}
	}
	selected := func(example, framework, logical string) bool {
		return slices.ContainsFunc(sources[example+framework], func(source string) bool {
			return logical == source || strings.HasPrefix(logical, source+"/")
		})
	}
	// frameworkPath splits <framework>/x into the framework and web/x.
	frameworkPath := func(name string) (framework, logical string) {
		framework, logical, _ = strings.Cut(name, "/")
		return framework, "web/" + logical
	}
	seen := map[string]bool{}
	err := fs.WalkDir(templateFiles, exampleOverlayDir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		plain := strings.TrimSuffix(strings.TrimPrefix(name, exampleOverlayDir+"/"), ".tmpl")
		if plain == "README.md" && !strings.HasSuffix(name, ".tmpl") {
			return nil // maintainer documentation, never rendered
		}
		var ok bool
		if rest, found := strings.CutPrefix(plain, "frontend/"); found {
			framework, logical := frameworkPath(rest)
			ok = selected(exampleOrder, framework, logical)
		} else {
			// Every framework selects the same paths outside its own directory.
			ok = selected(exampleOrder, "react", plain)
		}
		switch {
		case slices.Contains(overlayRegenerated, plain):
			seen[plain] = true
			if ok {
				t.Errorf("%s is listed as unselected but a source path selects it; drop it from the list", plain)
			}
		case !ok:
			t.Errorf("overlay file %s is selected by no component; add its source path to the catalog or delete it", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range overlayRegenerated {
		if !seen[name] {
			t.Errorf("listed overlay file %s does not exist", name)
		}
	}
	err = fs.WalkDir(templateFiles, frontendDir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		framework, logical := frameworkPath(strings.TrimPrefix(name, frontendDir+"/"))
		for _, example := range []string{exampleNone, exampleOrder} {
			if !selected(example, framework, logical) {
				t.Errorf("%s is not selected with example %s; add it to frontendFiles or delete it", name, example)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestOverlayGoIsFormatted keeps every overlay Go file valid and gofmt-clean.
func TestOverlayGoIsFormatted(t *testing.T) {
	for _, dir := range []string{databaseDir, exampleOverlayDir} {
		err := fs.WalkDir(templateFiles, dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".go.tmpl") {
				return err
			}
			data, err := templateFiles.ReadFile(name)
			if err != nil {
				return err
			}
			formatted, err := format.Source(data)
			if err != nil {
				t.Errorf("%s: %v", name, err)
			} else if !bytes.Equal(formatted, data) {
				t.Errorf("%s is not gofmt-formatted", name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestRenderFormatsGo checks that every rendered Go file is gofmt output for
// a module that sorts before the dependencies, so the module rewrite cannot
// leave imports in an order Wire or gofmt would change.
func TestRenderFormatsGo(t *testing.T) {
	var names []string
	for _, c := range catalog {
		if isRuntimeComponent(c.name) || c.name == oauth2Component {
			names = append(names, c.name)
		}
	}
	for _, example := range []string{exampleNone, exampleOrder} {
		files := renderFor(t, names, example)
		for name, content := range files {
			if !strings.HasSuffix(name, ".go") {
				continue
			}
			formatted, err := format.Source(content)
			if err != nil {
				t.Errorf("%s %s: %v", example, name, err)
			} else if !bytes.Equal(formatted, content) {
				t.Errorf("%s: rendered %s is not gofmt-formatted", example, name)
			}
		}
	}
	// The mode template lists kratos last; it must come out sorted.
	got := string(renderFor(t, []string{"rest"}, exampleNone)["cmd/server/rest_mode.go"])
	if strings.Index(got, overlayTestModule+"/internal/conf") > strings.Index(got, "github.com/go-kratos/kratos/v3") {
		t.Fatalf("imports of rest_mode.go are not sorted:\n%s", got)
	}
}
