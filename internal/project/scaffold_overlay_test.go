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

// withOverlay layers fake files over the embedded Todo overlay for the duration
// of a test, so Todo-only sources stay available. Keys are relative to the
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
	files, err := render(append(slices.Clone(base), sourcePaths(names, example)...), names, overlayTestModule, example)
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
	files, err := render([]string{"internal/biz/overlay_only.go", "internal/overlay_only_dir"}, []string{"rest"}, overlayTestModule, exampleOrder)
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
	if _, err := render([]string{"internal/biz/overlay_only.go"}, []string{"rest"}, overlayTestModule, exampleNone); err == nil {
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

func TestOverlayRejectsAmbiguousFiles(t *testing.T) {
	withOverlay(t, map[string]string{
		"internal/server/health.go":      "package server\n",
		"internal/server/health.go.tmpl": "package server\n",
	})
	if _, err := render(append(slices.Clone(base), sourcePaths([]string{"rest"}, exampleOrder)...), []string{"rest"}, overlayTestModule, exampleOrder); err == nil {
		t.Fatal("want an error when both x and x.tmpl exist in the overlay")
	}
}

// TestOverlayHasNoScaffoldTokens keeps the service-name tokens out of the Todo
// overlay. render replaces them in every file, so a literal token in a Todo
// doc or example would be rewritten silently.
func TestOverlayHasNoScaffoldTokens(t *testing.T) {
	err := fs.WalkDir(templateFiles, exampleOverlayDir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := templateFiles.ReadFile(name)
		if err != nil {
			return err
		}
		for _, token := range []string{"{{SERVICE_NAME}}", "{{ENV_PREFIX}}"} {
			if bytes.Contains(data, []byte(token)) {
				t.Errorf("%s contains %s: render replaces this token in every generated file, so the Todo overlay must not use it; write the Todo name instead", name, token)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// overlayDormant lists overlay files no component selects. They are the
// Todo end-to-end suites and probes behind the dormant demo entry points
// (README "Dormant demo entry points"); they stay in the overlay until those
// demos run against a materialized Todo project.
var overlayDormant = []string{
	"cmd/server/keycloak_e2e_test.go",
	"deploy/kubernetes/rollout_grpc.go",
	"deploy/kubernetes/rollout_grpc_test.go",
	"internal/observability/compose_failures_test.go",
	"internal/observability/compose_stream_test.go",
	"internal/observability/compose_test.go",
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
	"api/todo/v1/error_reason.pb.go",
	"api/todo/v1/todo.pb.go",
	"api/todo/v1/todo_grpc.pb.go",
	"api/todo/v1/todo_http.pb.go",
	"internal/openapi/openapi.yaml",
}

// TestOverlayFilesAreSelected fails when an overlay file is reachable from no
// source path, so a Todo file cannot silently stop being rendered. It applies
// overlaySource's rule: an overlay file maps to the logical path of a
// selected source, or lies below one.
func TestOverlayFilesAreSelected(t *testing.T) {
	var names []string
	for _, c := range catalog {
		names = append(names, c.name)
	}
	logical := append(slices.Clone(base), sourcePaths(names, exampleOrder)...)
	exempt := slices.Concat(overlayDormant, overlayRegenerated)
	seen := map[string]bool{}
	err := fs.WalkDir(templateFiles, exampleOverlayDir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		plain := strings.TrimSuffix(strings.TrimPrefix(name, exampleOverlayDir+"/"), ".tmpl")
		if plain == "README.md" && !strings.HasSuffix(name, ".tmpl") {
			return nil // maintainer documentation, never rendered
		}
		selected := slices.ContainsFunc(logical, func(l string) bool {
			return plain == l || strings.HasPrefix(plain, l+"/")
		})
		switch {
		case slices.Contains(exempt, plain):
			seen[plain] = true
			if selected {
				t.Errorf("%s is listed as unselected but a source path selects it; drop it from the list", plain)
			}
		case !selected:
			t.Errorf("overlay file %s is selected by no component; add its source path to the catalog or list it as dormant", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range exempt {
		if !seen[name] {
			t.Errorf("listed overlay file %s does not exist", name)
		}
	}
}

// TestOverlayGoIsFormatted keeps every overlay Go file, dormant ones
// included, valid and gofmt-clean.
func TestOverlayGoIsFormatted(t *testing.T) {
	err := fs.WalkDir(templateFiles, exampleOverlayDir, func(name string, entry fs.DirEntry, err error) error {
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
