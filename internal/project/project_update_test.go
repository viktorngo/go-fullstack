package project

import (
	"bytes"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestUpdateSwaggerPreservesExistingProject(t *testing.T) {
	const beforeHTTP = `package server

func newHTTPServer(cfg *conf.Server) *HTTPServer {
	srv := newCustomServer(cfg)
	srv.HandleFunc("/custom", customHandler)
	return srv // keep this comment
}
`
	const compose = "services:\n  rest:\n    environment:\n      # Keep the custom port\n      CUSTOM_PORT: 7400\n"
	const settings = "server:\n  http:\n    # Keep this comment\n    addr: 0.0.0.0:7500\n"
	fixtures := map[string][]byte{
		manifestName:         []byte(`{"version":3,"components":["rest"],"example":"order"}`),
		"go.mod":             []byte("module example.com/custom\n\ngo 1.27.4\n\nrequire example.org/custom v1.2.3\n"),
		"README.md":          []byte("Custom project README\n"),
		"openapi.yaml":       []byte("openapi: 3.0.3\n"),
		"configs/rest.yaml":  []byte(settings),
		generatedComposeFile: []byte(compose),
		restHTTPFile:         []byte(beforeHTTP),
	}
	for _, name := range []string{configProto, configBindings} {
		data, err := readBase(name)
		if err != nil {
			t.Fatal(err)
		}
		fixtures[name] = data
	}
	for _, conflict := range []bool{false, true} {
		name := "upgrade and retry"
		if conflict {
			name = "user-owned Swagger file"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := writeStage(dir, fixtures); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			t.Chdir(dir)
			if conflict {
				if err := root.WriteFile(swaggerFile, []byte("package server\n// Owned by the project\n"), 0644); err != nil {
					t.Fatal(err)
				}
				if err := Update(testPins, &bytes.Buffer{}, true); err == nil || !strings.Contains(err.Error(), swaggerFile) {
					t.Fatalf("dry-run conflict = %v", err)
				}
				if _, err := root.Stat(lockName); !os.IsNotExist(err) {
					t.Fatalf("preview created or checked a lock path unexpectedly: %v", err)
				}
				if err := Update(testPins, &bytes.Buffer{}, false); err == nil || !strings.Contains(err.Error(), swaggerFile) {
					t.Fatalf("update conflict = %v", err)
				}
				for name, source := range fixtures {
					if got, err := root.ReadFile(name); err != nil || !bytes.Equal(got, source) {
						t.Errorf("%s changed after conflict: %v", name, err)
					}
				}
				if _, err := root.Stat(openAPIEmbed); !os.IsNotExist(err) {
					t.Errorf("%s was created during a conflict: %v", openAPIEmbed, err)
				}
				return
			}
			var out bytes.Buffer
			const expected = "Dry run. No files written.\n" +
				"  Create go.sum\n  Create internal/server/swagger.go\n  Create openapi.go\n" +
				"  Modify compose.boilerplate.yaml\n  Modify configs/rest.yaml\n  Modify go.mod\n  Modify internal/server/http.go\n"
			if err := Update(testPins, &out, true); err != nil || out.String() != expected {
				t.Fatalf("dry run = %q, %v, want %q", &out, err, expected)
			}
			for name, source := range fixtures {
				if got, err := root.ReadFile(name); err != nil || !bytes.Equal(got, source) {
					t.Errorf("%s changed during preview: %v", name, err)
				}
			}
			for _, name := range []string{lockName, "go.sum", swaggerFile, openAPIEmbed} {
				if _, err := root.Stat(name); !os.IsNotExist(err) {
					t.Fatalf("unexpected %s after preview: %v", name, err)
				}
			}
			out.Reset()
			if err := Update(testPins, &out, false); err != nil || !strings.Contains(out.String(), "Updated rest") {
				t.Fatalf("update = %q, %v", &out, err)
			}
			for name, want := range map[string]string{
				restHTTPFile:         strings.Replace(beforeHTTP, "return srv", "return withSwaggerUI(srv, cfg.GetHttp())", 1),
				"configs/rest.yaml":  strings.Replace(settings, "  http:\n", "  http:\n    swagger_enabled: ${SWAGGER_ENABLED:false}\n", 1),
				generatedComposeFile: strings.Replace(compose, "    environment:\n", "    environment:\n      "+swaggerEnv+": "+swaggerComposeVar+"\n", 1),
				"README.md":          string(fixtures["README.md"]),
				manifestName:         string(fixtures[manifestName]),
				"openapi.yaml":       string(fixtures["openapi.yaml"]),
			} {
				if got, err := root.ReadFile(name); err != nil || string(got) != want {
					t.Errorf("%s = %q, want %q, err = %v", name, got, want, err)
				}
			}
			mod, _, err := readProjectMod(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(mod.Require) != 2 || mod.Require[0].Mod.Path != "example.org/custom" || mod.Require[0].Mod.Version != "v1.2.3" || mod.Require[1].Mod.Path != swaggerDep {
				t.Fatalf("unexpected dependencies: %v", mod.Require)
			}
			out.Reset()
			if err := Update(testPins, &out, false); err != nil || !strings.Contains(out.String(), "up to date") {
				t.Fatalf("second update = %q, %v", &out, err)
			}
			out.Reset()
			if err := Update(testPins, &out, true); err != nil || out.String() != "Dry run. No files would change.\n" {
				t.Fatalf("preview after update = %q, %v", &out, err)
			}
		})
	}
}

// TestUpdateKeepsBooleanSwaggerSetting covers a project of v0.3.0 or earlier,
// whose swagger_enabled is a bool that a placeholder cannot fill: update leaves
// a working project alone, and refuses to add a hook that would not compile.
func TestUpdateKeepsBooleanSwaggerSetting(t *testing.T) {
	names := []string{"rest"}
	files, err := render(sourcePaths(names, exampleNone, DatabaseMySQL), names, "example.com/service", exampleNone, DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	files[manifestName], err = marshalManifest(names, exampleNone, "")
	if err != nil {
		t.Fatal(err)
	}
	files["go.mod"] = []byte("module example.com/service\n\ngo 1.27.4\n")
	for name, pair := range map[string][2]string{
		configProto:    {"string swagger_enabled = 4;", "bool swagger_enabled = 4;"},
		configBindings: {swaggerGetter, "func (x *Server_HTTP) GetSwaggerEnabled() bool"},
	} {
		source, err := readBase(name)
		if err != nil || !bytes.Contains(source, []byte(pair[0])) {
			t.Fatalf("%s does not contain %q: %v", name, pair[0], err)
		}
		files[name] = bytes.Replace(source, []byte(pair[0]), []byte(pair[1]), 1)
	}
	files["configs/rest.yaml"] = []byte("server:\n  http:\n    addr: 0.0.0.0:8000\n")
	for name, hooked := range map[string]bool{"hook installed": true, "hook missing": false} {
		t.Run(name, func(t *testing.T) {
			fixture := maps.Clone(files)
			if !hooked {
				fixture[restHTTPFile] = []byte("package server\n\nfunc newHTTPServer(cfg *conf.Server) *HTTPServer {\n\tsrv := newCustomServer(cfg)\n\treturn srv\n}\n")
				delete(fixture, swaggerFile)
				delete(fixture, openAPIEmbed)
				fixture["openapi.yaml"] = []byte("openapi: 3.0.3\n")
			}
			dir := t.TempDir()
			if err := writeStage(dir, fixture); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			err := Update(testPins, &bytes.Buffer{}, false)
			if hooked && err != nil {
				t.Fatalf("update = %v", err)
			}
			if !hooked && (err == nil || !strings.Contains(err.Error(), "bool swagger_enabled")) {
				t.Fatalf("update = %v, want an error about the bool swagger_enabled", err)
			}
			for _, name := range []string{configProto, configBindings, "configs/rest.yaml", restHTTPFile} {
				if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, fixture[name]) {
					t.Errorf("update changed %s: %v", name, err)
				}
			}
		})
	}
}

func TestUpdateDryRunPreservesPendingTransaction(t *testing.T) {
	dir := t.TempDir()
	const pending = "journal left by an interrupted update"
	if err := writeStage(dir, map[string][]byte{
		manifestName: []byte(`{"version":3,"components":["rest"],"example":"order"}`),
		addPlanPath:  []byte(pending),
	}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := Update(testPins, &bytes.Buffer{}, true); err == nil || !strings.Contains(err.Error(), "transaction needs recovery") {
		t.Fatalf("preview with pending update = %v", err)
	}
	if got, err := os.ReadFile(addPlanPath); err != nil || string(got) != pending {
		t.Fatalf("pending journal after preview = %q, %v", got, err)
	}
	for _, name := range []string{lockName + "/guard", lockName + "/.gitignore"} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Errorf("preview created %s: %v", name, err)
		}
	}
}

// Updating an example project must leave every file of the example in place,
// whatever the CLI default is.
func TestUpdateKeepsExampleProject(t *testing.T) {
	dir := t.TempDir()
	names := []string{"rest", "grpc", "consumer", "worker"}
	files, err := render(sourcePaths(names, exampleOrder, DatabaseMySQL), names, "example.com/legacy", exampleOrder, DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	exampleManifest := []byte(`{"version":3,"components":["rest","grpc","consumer","worker"],"example":"order"}`)
	files[manifestName] = exampleManifest
	files["go.mod"] = []byte("module example.com/legacy\n\ngo 1.27.4\n")
	for _, name := range []string{configProto, configBindings} {
		if _, ok := files[name]; ok {
			continue
		}
		data, err := readBase(name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	var orderFiles []string
	for name, content := range files {
		if isExamplePath(name) || bytes.Contains(bytes.ToLower(content), []byte("order")) {
			orderFiles = append(orderFiles, name)
		}
	}
	if !slices.Contains(orderFiles, "internal/biz/order.go") {
		t.Fatalf("fixture is not a order project: %v", orderFiles)
	}
	if err := writeStage(dir, files); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out bytes.Buffer
	if err := Update(testPins, &out, false); err != nil {
		t.Fatalf("update = %q, %v", &out, err)
	}
	t.Logf("checked %d order files after %q", len(orderFiles), strings.TrimSpace(out.String()))
	// go.mod and go.sum are dependency pins the update may extend; they are not order sources.
	for _, name := range orderFiles {
		if name == "go.mod" || name == "go.sum" {
			continue
		}
		if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, files[name]) {
			t.Errorf("update removed or changed order file %s: %v", name, err)
		}
	}
	if got, err := os.ReadFile(manifestName); err != nil || !bytes.Equal(got, exampleManifest) {
		t.Errorf("update rewrote the manifest: %q, %v", got, err)
	}
}
