package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/viktorngo/go-fullstack"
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
		data, err := boilerplate.Files.ReadFile(name)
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
		})
	}
}
