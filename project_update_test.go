package main

import (
	"bytes"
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
		manifestName:         []byte(`{"version":1,"components":["rest"]}`),
		"go.mod":             []byte("module example.com/custom\n\ngo 1.27.4\n\nrequire example.org/custom v1.2.3\n"),
		"README.md":          []byte("Custom project README\n"),
		"openapi.yaml":       []byte("openapi: 3.0.3\n"),
		"configs/rest.yaml":  []byte(settings),
		generatedComposeFile: []byte(compose),
		restHTTPFile:         []byte(beforeHTTP),
	}
	for _, name := range []string{configProto, configBindings} {
		data, err := templateFiles.ReadFile(name)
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
				if err := run([]string{"update", "--dry-run"}, os.Stdin, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), swaggerFile) {
					t.Fatalf("dry-run conflict = %v", err)
				}
				if _, err := root.Stat(lockName); !os.IsNotExist(err) {
					t.Fatalf("preview created or checked a lock path unexpectedly: %v", err)
				}
				if err := run([]string{"update"}, os.Stdin, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), swaggerFile) {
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
			if err := run([]string{"update", "--dry-run"}, os.Stdin, &out); err != nil || out.String() != expected {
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
			if err := run([]string{"update"}, os.Stdin, &out); err != nil || !strings.Contains(out.String(), "Updated rest") {
				t.Fatalf("update = %q, %v", &out, err)
			}
			for name, want := range map[string]string{
				restHTTPFile:         strings.Replace(beforeHTTP, "return srv", "return withSwaggerUI(srv, cfg.GetHttp())", 1),
				"configs/rest.yaml":  strings.Replace(settings, "  http:\n", "  http:\n    swagger_enabled: false\n", 1),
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
			if err := run([]string{"update"}, os.Stdin, &out); err != nil || !strings.Contains(out.String(), "up to date") {
				t.Fatalf("second update = %q, %v", &out, err)
			}
			out.Reset()
			if err := run([]string{"update", "--dry-run"}, os.Stdin, &out); err != nil || out.String() != "Dry run. No files would change.\n" {
				t.Fatalf("preview after update = %q, %v", &out, err)
			}
		})
	}
}

func TestSwaggerHookAfterLegacyOAuth2Install(t *testing.T) {
	source := []byte(`package server

func newHTTPServer(c *conf.Server) *HTTPServer {
	return newHTTPServerWithAuth(c, nil)
}

func newHTTPServerWithAuth(c *conf.Server, auth *OAuth2Authorizer) *HTTPServer {
	return buildHTTPServer(c, auth)
}
`)
	next, err := installSwaggerHook(source)
	if err != nil || !bytes.Contains(next, []byte("return withSwaggerUI(buildHTTPServer(c, auth), c.GetHttp())")) {
		t.Fatalf("Swagger hook did not reach the authenticated constructor: %s, %v", next, err)
	}
}

func TestUpdateDryRunPreservesPendingTransaction(t *testing.T) {
	dir := t.TempDir()
	const pending = "journal left by an interrupted update"
	if err := writeStage(dir, map[string][]byte{
		manifestName: []byte(`{"version":1,"components":["rest"]}`),
		addPlanPath:  []byte(pending),
	}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := run([]string{"update", "--dry-run"}, os.Stdin, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "transaction needs recovery") {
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

// A project generated before the example key existed is a Todo project.
// Updating it must leave every Todo file in place, whatever the CLI default is.
func TestUpdateKeepsLegacyTodoProject(t *testing.T) {
	dir := t.TempDir()
	names := []string{"rest", "grpc", "consumer", "worker"}
	files, err := render(sourcePaths(names, exampleTodo), names, "example.com/legacy", exampleTodo)
	if err != nil {
		t.Fatal(err)
	}
	legacyManifest := []byte(`{"version":1,"components":["rest","grpc","consumer","worker"]}`)
	files[manifestName] = legacyManifest
	files["go.mod"] = []byte("module example.com/legacy\n\ngo 1.27.4\n")
	for _, name := range []string{configProto, configBindings} {
		if _, ok := files[name]; ok {
			continue
		}
		data, err := templateFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	var todoFiles []string
	for name, content := range files {
		if isTodoPath(name) || bytes.Contains(bytes.ToLower(content), []byte("todo")) {
			todoFiles = append(todoFiles, name)
		}
	}
	if !slices.Contains(todoFiles, "internal/biz/todo.go") {
		t.Fatalf("fixture is not a Todo project: %v", todoFiles)
	}
	if err := writeStage(dir, files); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out bytes.Buffer
	if err := run([]string{"update"}, os.Stdin, &out); err != nil {
		t.Fatalf("update = %q, %v", &out, err)
	}
	t.Logf("checked %d Todo files after %q", len(todoFiles), strings.TrimSpace(out.String()))
	// go.mod and go.sum are dependency pins the update may extend; they are not Todo sources.
	for _, name := range todoFiles {
		if name == "go.mod" || name == "go.sum" {
			continue
		}
		if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, files[name]) {
			t.Errorf("update removed or changed Todo file %s: %v", name, err)
		}
	}
	if got, err := os.ReadFile(manifestName); err != nil || !bytes.Equal(got, legacyManifest) {
		t.Errorf("update rewrote the legacy manifest: %q, %v", got, err)
	}
}
