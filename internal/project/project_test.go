package project

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"
)

func TestRenderGitLabCI(t *testing.T) {
	for _, example := range []string{exampleNone, exampleOrder} {
		t.Run(example, func(t *testing.T) {
			files, err := render(base, []string{"cronjob"}, "example.com/service", example, DatabaseMySQL)
			if err != nil {
				t.Fatal(err)
			}
			var sections map[string]yaml.Node
			if err := yaml.Unmarshal(files[".gitlab-ci.yml"], &sections); err != nil {
				t.Fatal(err)
			}
			type job struct {
				Script    []string          `yaml:"script"`
				Variables map[string]string `yaml:"variables"`
			}
			pipeline := map[string]job{}
			for name, section := range sections {
				if section.Kind != yaml.MappingNode { // stages
					continue
				}
				var j job
				if err := section.Decode(&j); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				pipeline[name] = j
			}
			for _, job := range []string{"go-check", "arch-lint", "vuln-check", "database-test", "frontend-check", "image"} {
				if len(pipeline[job].Script) == 0 {
					t.Errorf("generated .gitlab-ci.yml has no script for %s", job)
				}
			}
			if pipeline["database-test"].Variables["DATABASE_TEST_DSN"] == "" {
				t.Error("database-test does not set DATABASE_TEST_DSN, so its tests would skip")
			}
			// The outbox tests read a variable of their own.
			outboxDSN := pipeline["database-test"].Variables["ORDER_OUTBOX_TEST_MYSQL_DSN"]
			if got, want := outboxDSN != "", example == exampleOrder; got != want {
				t.Errorf("database-test sets ORDER_OUTBOX_TEST_MYSQL_DSN = %v, want %v", got, want)
			}
			if script := strings.Join(pipeline["frontend-check"].Script, "\n"); !strings.Contains(script, "npm --prefix web test") {
				t.Error("frontend-check does not run the frontend's tests")
			}
			goCheck := strings.Join(pipeline["go-check"].Script, "\n")
			for _, command := range []string{"go vet ./...", "go test -race ./..."} {
				if !strings.Contains(goCheck, command) {
					t.Errorf("go-check does not run %q", command)
				}
			}
			if script := strings.Join(pipeline["image"].Script, "\n"); !strings.Contains(script, "--build-arg VERSION=") {
				t.Error("image does not set the version of the binary")
			}
			for _, name := range []string{".gitignore", ".dockerignore"} {
				if !regexp.MustCompile(`(?m)^(\*\*/)?\.env$`).Match(files[name]) {
					t.Errorf("%s does not exclude .env", name)
				}
			}
		})
	}
}

func TestAddPreservesProjectAndIsIdempotent(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend-vanilla"}, exampleOrder, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		manifestName:     string(state),
		"go.mod":         "module example.com/team/service\n\ngo 1.27.4\n\nrequire github.com/go-kratos/kratos/v3 v3.0.1\n",
		"README.md":      "Team documentation\n",
		".gitlab-ci.yml": "# Team pipeline\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	added, err := addComponents(testPins, root, io.Discard, []string{"frontend-vanilla", "cronjob"}, "")
	if err != nil || !reflect.DeepEqual(added, []string{"cronjob"}) {
		t.Fatalf("add = %v, %v", added, err)
	}
	mode, err := root.ReadFile("cmd/server/cronjob_mode.go")
	if err != nil || !strings.Contains(string(mode), `"example.com/team/service/cmd/server/components/cronjob"`) {
		t.Fatalf("mode file = %s, %v", mode, err)
	}
	for name, want := range map[string]string{
		"README.md":      "Team documentation\n",
		".gitlab-ci.yml": "# Team pipeline\n",
	} {
		file, err := root.ReadFile(name)
		if err != nil || string(file) != want {
			t.Fatalf("%s = %s, %v", name, file, err)
		}
	}
	compose, err := root.ReadFile(composeFile)
	if err != nil || string(compose) != composeEntry {
		t.Fatalf("compose entry = %q, %v", compose, err)
	}
	mod, err := root.ReadFile("go.mod")
	if err != nil || !strings.Contains(string(mod), "github.com/go-kratos/kratos/v3 v3.0.1") {
		t.Fatalf("go.mod = %s, %v", mod, err)
	}
	if _, err := modfile.Parse("go.mod", mod, nil); err != nil {
		t.Fatalf("patched go.mod is invalid: %v", err)
	}
	current, _, err := readManifest(root)
	if err != nil || !reflect.DeepEqual(current.Components, []string{"cronjob", "frontend-vanilla"}) {
		t.Fatalf("components = %v, %v", current.Components, err)
	}
	if added, err := addComponents(testPins, root, io.Discard, []string{"cronjob"}, ""); err != nil || len(added) != 0 {
		t.Fatalf("repeated add = %v, %v", added, err)
	}
}

func TestAddAPIToOlderProjectInstallsDisabledAuthHook(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"rest"}, exampleOrder, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(manifestName, state, 0644); err != nil {
		t.Fatal(err)
	}
	oldMod := "module example.com/service\n\ngo 1.27.4\n\nrequire golang.org/x/time v0.3.0 // indirect\n"
	if err := root.WriteFile("go.mod", []byte(oldMod), 0644); err != nil {
		t.Fatal(err)
	}
	bindings, err := readBase(configBindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeStage(root.Name(), map[string][]byte{configBindings: bindings}); err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{"grpc"}, ""); err != nil {
		t.Fatal(err)
	}
	hook, active, err := existingOAuth2(root, []string{"rest", "grpc"})
	if hook == nil || active || err != nil {
		t.Fatalf("expected disabled auth hook, got active = %v, err = %v", active, err)
	}
	mod, err := root.ReadFile("go.mod")
	if err != nil || strings.Contains(string(mod), "github.com/MicahParks/keyfunc/v3") {
		t.Fatalf("go.mod pulled in an unselected OAuth2 dependency: %v", err)
	}
	compose, err := root.ReadFile(generatedComposeFile)
	if err != nil || bytes.Contains(compose, []byte("  migrate:")) {
		t.Fatalf("older scaffold should keep its startup migration: %v\n%s", err, compose)
	}
}

func TestAddOAuth2Component(t *testing.T) {
	for _, mode := range []string{"rest", "grpc"} {
		t.Run(mode, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			modes := []string{mode}
			files, err := render(sourcePaths(modes, exampleOrder, DatabaseMySQL), modes, "example.com/service", exampleOrder, DatabaseMySQL)
			if err != nil {
				t.Fatal(err)
			}
			files[manifestName], err = marshalManifest(modes, exampleOrder, "")
			if err != nil {
				t.Fatal(err)
			}
			files["go.mod"] = []byte("module example.com/service\n\ngo 1.27.4\n\nrequire golang.org/x/time v0.3.0 // indirect\n")
			files[configBindings], err = readBase(configBindings)
			if err != nil {
				t.Fatal(err)
			}
			apiSource := map[string]string{"rest": "http.go", "grpc": "grpc.go"}[mode]
			name := "internal/server/" + apiSource
			files[name] = append(files[name], []byte("\n// Project-specific API notes.\n")...)
			if err := writeStage(root.Name(), files); err != nil {
				t.Fatal(err)
			}
			if added, err := addComponents(testPins, root, io.Discard, []string{oauth2Component}, ""); err != nil || !reflect.DeepEqual(added, []string{oauth2Component}) {
				t.Fatalf("add oauth2 = %v, %v", added, err)
			}
			if actual, err := root.ReadFile(name); err != nil || !bytes.Equal(actual, files[name]) {
				t.Fatalf("add oauth2 changed project source %s: %v", name, err)
			}
			if _, active, err := existingOAuth2(root, modes); !active || err != nil {
				t.Fatalf("OAuth2 middleware active = %v, err = %v", active, err)
			}
			mod, err := root.ReadFile("go.mod")
			if err != nil || !bytes.Contains(mod, []byte("golang.org/x/time v0.15.0")) {
				t.Fatalf("missing JWT middleware's minimum x/time version: %v", err)
			}
			state, _, err := readManifest(root)
			if err != nil || !reflect.DeepEqual(state.Components, []string{mode, oauth2Component}) {
				t.Fatalf("installed components = %v, %v", state.Components, err)
			}
			if added, err := addComponents(testPins, root, io.Discard, []string{oauth2Component}, ""); err != nil || len(added) != 0 {
				t.Fatalf("repeat add oauth2 = %v, %v", added, err)
			}
		})
	}
}

func TestOAuth2RequiresAPI(t *testing.T) {
	directory := t.TempDir() + "/service"
	if err := newProject(testPins, directory, "example.com/service", []string{oauth2Component}, exampleOrder, ""); err == nil || !strings.Contains(err.Error(), "requires the rest or grpc") {
		t.Fatalf("new oauth2 without API = %v", err)
	}
	if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new oauth2 without API created project: %v", err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"cronjob"}, exampleOrder, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(manifestName, state, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{oauth2Component}, ""); err == nil || !strings.Contains(err.Error(), "requires the rest or grpc") {
		t.Fatalf("add oauth2 without API = %v", err)
	}
	if actual, err := root.ReadFile(manifestName); err != nil || !bytes.Equal(actual, state) {
		t.Fatalf("add oauth2 without API changed project manifest: %v", err)
	}
}

// TestOAuth2RejectsInjectorWithoutAuthorizer covers a project whose injector
// lacks the OAuth2 authorizer, as one generated before OAuth2 was bundled
// does: add oauth2 refuses, names the file, and changes nothing.
func TestOAuth2RejectsInjectorWithoutAuthorizer(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	names := []string{"rest"}
	files, err := render(sourcePaths(names, exampleOrder, DatabaseMySQL), names, "example.com/service", exampleOrder, DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	files[manifestName], err = marshalManifest(names, exampleOrder, "")
	if err != nil {
		t.Fatal(err)
	}
	files["go.mod"] = []byte("module example.com/service\n\ngo 1.27.4\n")
	files[configBindings], err = readBase(configBindings)
	if err != nil {
		t.Fatal(err)
	}
	name := "cmd/server/components/rest/wire.go"
	files[name] = bytes.ReplaceAll(files[name], []byte("server.NewOAuth2Authorizer,"), []byte("// Project-specific providers."))
	if err := writeStage(root.Name(), files); err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{oauth2Component}, ""); err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "regenerate the project") {
		t.Fatalf("add oauth2 over an injector without the authorizer = %v", err)
	}
	for _, name := range []string{manifestName, oauth2ServerFile, name, "go.mod"} {
		if actual, err := root.ReadFile(name); err != nil || !bytes.Equal(actual, files[name]) {
			t.Errorf("add oauth2 with conflicting hooks changed %s: %v", name, err)
		}
	}
}

// TestAddRefusesOlderAPIConfig covers a project generated by v0.3.0 or
// earlier, whose code reads OAuth2 and Swagger settings straight from the
// environment: a new API or oauth2 file would not compile there, so add refuses,
// names what is missing, and changes nothing.
func TestAddRefusesOlderAPIConfig(t *testing.T) {
	const newConstructor = "func NewOAuth2Authorizer(c *conf.Server)"
	for name, tc := range map[string]struct {
		add, file, old, now, want string
	}{
		"API without OAuth2 settings":    {"grpc", configBindings, "", "func (x *Server_OAuth2) GetEnabled() string", "server.oauth2"},
		"oauth2 without OAuth2 settings": {oauth2Component, configBindings, "", "func (x *Server_OAuth2) GetEnabled() string", "server.oauth2"},
		"boolean Swagger setting":        {"rest", configBindings, "func (x *Server_HTTP) GetSwaggerEnabled() bool", "func (x *Server_HTTP) GetSwaggerEnabled() string", "swagger_enabled"},
		"authorizer without config":      {"grpc", oauth2ServerFile, "func NewOAuth2Authorizer()", newConstructor, oauth2ServerFile},
	} {
		t.Run(name, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			installed := []string{"rest"}
			if tc.add == "rest" {
				installed = []string{"grpc"}
			}
			files, err := render(sourcePaths(installed, exampleOrder, DatabaseMySQL), installed, "example.com/service", exampleOrder, DatabaseMySQL)
			if err != nil {
				t.Fatal(err)
			}
			files[manifestName], err = marshalManifest(installed, exampleOrder, "")
			if err != nil {
				t.Fatal(err)
			}
			files["go.mod"] = []byte("module example.com/service\n\ngo 1.27.4\n")
			files[configBindings], err = readBase(configBindings)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(files[tc.file], []byte(tc.now)) {
				t.Fatalf("%s does not contain %q", tc.file, tc.now)
			}
			files[tc.file] = bytes.ReplaceAll(files[tc.file], []byte(tc.now), []byte(tc.old))
			if err := writeStage(root.Name(), files); err != nil {
				t.Fatal(err)
			}
			before := readTree(t, root.Name())
			if _, err := addComponents(testPins, root, io.Discard, []string{tc.add}, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("add %s = %v, want an error that names %s", tc.add, err, tc.want)
			}
			for name, source := range before {
				if got, err := root.ReadFile(name); err != nil || !bytes.Equal(got, source) {
					t.Errorf("a refused add changed %s: %v", name, err)
				}
			}
		})
	}
}

func TestAddRejectsFileCollision(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend-vanilla"}, exampleOrder, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := root.MkdirAll("internal/service", 0755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		manifestName:                        string(state),
		"go.mod":                            "module example.com/team/service\n\ngo 1.27.4\n",
		"internal/service/order_cronjob.go": "package service\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := addComponents(testPins, root, io.Discard, []string{"cronjob"}, ""); err == nil || !strings.Contains(err.Error(), "internal/service/order_cronjob.go already exists") {
		t.Fatalf("collision error = %v", err)
	}
	if _, err := root.Stat("cmd/server/cronjob_mode.go"); !os.IsNotExist(err) {
		t.Fatalf("unexpected component file, stat = %v", err)
	}
	_, current, err := readManifest(root)
	if err != nil || string(current) != string(state) {
		t.Fatalf("manifest = %s, %v", current, err)
	}
}

func TestAddRecoversInterruptedWrites(t *testing.T) {
	const childRoot = "BOILERPLATE_ADD_CRASH_TEST_ROOT"
	const created = "internal/biz/maintenance.go"
	const originalMod = "module example.com/crash-recovery\n\ngo 1.27.4\n"
	if dir := os.Getenv(childRoot); dir != "" {
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		lock, err := lockProject(root)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		_, oldManifest, err := readManifest(root)
		if err != nil {
			t.Fatal(err)
		}
		nextManifest, err := marshalManifest([]string{"frontend-vanilla", "cronjob"}, exampleOrder, "")
		if err != nil {
			t.Fatal(err)
		}
		plan, err := stageAdd(root, map[string][]byte{
			created: []byte("package biz\n"), "unpublished/fixture.txt": []byte("staged only"),
		}, []rewrite{
			{name: "go.mod", old: []byte(originalMod), next: []byte(originalMod + "\n// Temporary")},
			{name: "go.sum", next: []byte("temporary checksums")},
			{name: manifestName, old: oldManifest, next: nextManifest},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range plan.Dirs {
			if err := root.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
		}
		for index, change := range plan.Changes {
			if change.Name != "unpublished/fixture.txt" {
				if err := publishChange(root, index, change); err != nil {
					t.Fatal(err)
				}
			}
		}
		os.Stdout.WriteString("ready to interrupt\n")
		time.Sleep(time.Minute)
		t.Fatal("parent did not interrupt the transaction")
	}

	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	before, err := marshalManifest([]string{"frontend-vanilla"}, exampleOrder, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{manifestName: before, "go.mod": []byte(originalMod), "README.md": []byte("local documentation")} {
		if err := root.WriteFile(name, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAddRecoversInterruptedWrites$")
	child.Env = append(os.Environ(), childRoot+"="+dir)
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if child.ProcessState == nil {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	}()
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "ready to interrupt\n" {
		t.Fatalf("child reported %q, %v", line, err)
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{"cronjob"}, ""); !errors.Is(err, errProjectLocked) {
		t.Fatalf("second add while the lock is held: %v", err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err == nil {
		t.Fatal("child exited without being interrupted")
	}
	// The interactive menu must recover before it decides what to offer.
	t.Chdir(dir)
	errChosen := errors.New("menu closed")
	var offered []string
	err = Add(testPins, &bytes.Buffer{}, nil, "", func(items []Component) ([]string, error) {
		for _, item := range items {
			offered = append(offered, item.Name)
		}
		return nil, errChosen
	}, nil)

	if !errors.Is(err, errChosen) {
		t.Fatalf("add menu after interruption: %v", err)
	}
	if !slices.Contains(offered, "cronjob") || slices.ContainsFunc(offered, isFrontendComponent) {
		t.Fatalf("add menu after interruption offered %v; want the interrupted cronjob and no frontend", offered)
	}
	for name, want := range map[string][]byte{manifestName: before, "go.mod": []byte(originalMod), "README.md": []byte("local documentation")} {
		if got, err := root.ReadFile(name); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("recovered %s = %q, %v; want %q", name, got, err, want)
		}
	}
	for _, name := range []string{created, "go.sum", "internal", "unpublished", pendingAdd} {
		if _, err := root.Lstat(name); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after recovery: %v", name, err)
		}
	}
	if added, err := addComponents(testPins, root, io.Discard, []string{"cronjob"}, ""); err != nil || !reflect.DeepEqual(added, []string{"cronjob"}) {
		t.Fatalf("retry after recovery = %v, %v", added, err)
	}
}

func TestAddRecoveryPreservesLocalEdits(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := lockProject(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()

	const file = "fixture.go"
	generated := []byte("package fixture\n")
	plan, err := stageAdd(root, map[string][]byte{file: generated}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := publishChange(root, 0, plan.Changes[0]); err != nil {
		t.Fatal(err)
	}
	edited := []byte("package fixture\n// project edit\n")
	if err := root.WriteFile(file, edited, 0644); err != nil {
		t.Fatal(err)
	}
	if err := recoverAdd(root); err == nil || !strings.Contains(err.Error(), file+" was edited") {
		t.Fatalf("recover edited file = %v", err)
	}
	if data, err := root.ReadFile(file); err != nil || !bytes.Equal(data, edited) {
		t.Fatalf("recover changed the edit: %q, %v", data, err)
	}
	if err := root.WriteFile(file, generated, 0644); err != nil {
		t.Fatal(err)
	}
	if err := recoverAdd(root); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Lstat(file); !os.IsNotExist(err) {
		t.Fatalf("interrupted file after resolving edit: %v", err)
	}
}

func TestSourcePathsOrderMatchesLegacy(t *testing.T) {
	// The frameworks differ in the layers web/ is read from, not in its paths.
	orderFrontend := []string{
		"cmd/server/components/spa", "internal/server/spa.go", "internal/server/spa_test.go", "deploy/kubernetes/frontend.yaml",
		"web/package.json", "web/package-lock.json", "web/index.html", "web/vite.config.ts", "web/tsconfig.json", "web/src",
		"web/eslint.config.mjs",
		".github/workflows/frontend-contract.yml",
	}
	cases := []struct {
		names []string
		want  []string
	}{
		{[]string{"rest"}, []string{"configs/rest.yaml", "configs/oauth2.yaml", "deploy/kubernetes/rest.yaml", "internal/server/http.go", "internal/server/http_stream.go", "internal/server/http_test.go", "internal/server/json_codec.go", "internal/server/json_codec_test.go", "internal/server/http_error_test.go", "internal/server/validation.go", "internal/server/validation_test.go", "internal/server/swagger.go", "internal/openapi/openapi.go", "cmd/server/components/rest", "buf.lock", "buf.api.yaml", "buf.gen.yaml", "api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto", "api/order/v1/order_event.proto", "configs/order.yaml", "deploy/observability/outbox-alerts.yaml", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go", "internal/biz/order_event.go", "internal/biz/payment.go", "internal/biz/payment_test.go", "internal/data/data.go", "internal/data/database.go", "internal/data/database_test.go", "internal/data/driver.go", "internal/data/driver_test.go", "internal/data/outbox_metrics.go", "internal/data/ent", "internal/data/transaction.go", "internal/data/order.go", "internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go", "internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go", "internal/data/payment.go", "internal/data/payment_test.go", "internal/security", "internal/data/clients_test.go", "internal/observability/job.go", "internal/observability/job_test.go", "internal/observability/operation.go", "internal/observability/operation_test.go", "internal/observability/public_error.go", "internal/observability/public_error_test.go", "atlas.hcl", "cmd/server/migrate.go", "internal/data/migrations_test.go", "internal/data/migrations_mysql_test.go", "deploy/kubernetes/migration/job.yaml", "internal/data/migrations_schema_test.go", "deploy/migrations", "oauth2-disabled.go", "internal/data/temporal.go", "internal/service/caller.go", "internal/service/order.go", "internal/service/order_test.go", "internal/service/inventory.go", "internal/service/inventory_test.go", "internal/biz/biz.go", "internal/biz/transaction.go", "internal/data/providers.go", "internal/service/service.go", "internal/server/caller.go", "internal/server/caller_test.go"}},
		// The API tests that span components (apiTests), the example's
		// ProviderSets and the order API files are the additions to the
		// legacy lists.
		{[]string{"grpc"}, []string{"configs/grpc.yaml", "configs/oauth2.yaml", "deploy/kubernetes/grpc.yaml", "internal/server/grpc.go", "internal/server/grpc_test.go", "internal/server/validation.go", "internal/server/validation_test.go", "cmd/server/components/grpc", "cmd/server/grpc_trace_test.go", "buf.lock", "buf.api.yaml", "buf.gen.yaml", "api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto", "api/order/v1/order_event.proto", "configs/order.yaml", "deploy/observability/outbox-alerts.yaml", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go", "internal/biz/order_event.go", "internal/biz/payment.go", "internal/biz/payment_test.go", "internal/data/data.go", "internal/data/database.go", "internal/data/database_test.go", "internal/data/driver.go", "internal/data/driver_test.go", "internal/data/outbox_metrics.go", "internal/data/ent", "internal/data/transaction.go", "internal/data/order.go", "internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go", "internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go", "internal/data/payment.go", "internal/data/payment_test.go", "internal/security", "internal/data/clients_test.go", "internal/observability/job.go", "internal/observability/job_test.go", "internal/observability/operation.go", "internal/observability/operation_test.go", "internal/observability/public_error.go", "internal/observability/public_error_test.go", "atlas.hcl", "cmd/server/migrate.go", "internal/data/migrations_test.go", "internal/data/migrations_mysql_test.go", "deploy/kubernetes/migration/job.yaml", "internal/data/migrations_schema_test.go", "deploy/migrations", "oauth2-disabled.go", "internal/data/temporal.go", "internal/service/caller.go", "internal/service/order.go", "internal/service/order_test.go", "internal/service/inventory.go", "internal/service/inventory_test.go", "internal/biz/biz.go", "internal/biz/transaction.go", "internal/data/providers.go", "internal/service/service.go", "internal/server/caller.go", "internal/server/caller_test.go"}},
		{[]string{"rest", "consumer", "worker"}, []string{"configs/rest.yaml", "configs/oauth2.yaml", "deploy/kubernetes/rest.yaml", "internal/server/http.go", "internal/server/http_stream.go", "internal/server/http_test.go", "internal/server/json_codec.go", "internal/server/json_codec_test.go", "internal/server/http_error_test.go", "internal/server/validation.go", "internal/server/validation_test.go", "internal/server/swagger.go", "internal/openapi/openapi.go", "cmd/server/components/rest", "configs/consumer.yaml", "deploy/kubernetes/consumer.yaml", "internal/data/order_outbox.go", "internal/data/order_outbox_test.go", "internal/data/order_outbox_mysql_test.go", "internal/service/order_event.go", "internal/service/order_event_test.go", "internal/server/kafka.go", "internal/transport/kafka", "cmd/server/components/consumer", "configs/worker.yaml", "deploy/kubernetes/worker.yaml", "internal/service/order_workflow.go", "internal/service/order_workflow_test.go", "internal/server/temporal.go", "internal/transport/temporal", "cmd/server/components/worker", "buf.lock", "buf.api.yaml", "buf.gen.yaml", "api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto", "api/order/v1/order_event.proto", "configs/order.yaml", "deploy/observability/outbox-alerts.yaml", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go", "internal/biz/order_event.go", "internal/biz/payment.go", "internal/biz/payment_test.go", "internal/data/data.go", "internal/data/database.go", "internal/data/database_test.go", "internal/data/driver.go", "internal/data/driver_test.go", "internal/data/outbox_metrics.go", "internal/data/ent", "internal/data/transaction.go", "internal/data/order.go", "internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go", "internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go", "internal/data/payment.go", "internal/data/payment_test.go", "internal/security", "internal/data/clients_test.go", "internal/observability/job.go", "internal/observability/job_test.go", "internal/observability/operation.go", "internal/observability/operation_test.go", "internal/observability/public_error.go", "internal/observability/public_error_test.go", "internal/service/caller.go", "internal/service/order.go", "internal/service/order_test.go", "internal/service/inventory.go", "internal/service/inventory_test.go", "internal/biz/biz.go", "internal/biz/transaction.go", "internal/data/providers.go", "internal/service/service.go", "internal/server/caller.go", "internal/server/caller_test.go", "atlas.hcl", "cmd/server/migrate.go", "internal/data/migrations_test.go", "internal/data/migrations_mysql_test.go", "deploy/kubernetes/migration/job.yaml", "internal/data/migrations_schema_test.go", "deploy/migrations", "oauth2-disabled.go", "internal/data/temporal.go"}},
		{[]string{"frontend-react"}, orderFrontend},
		{[]string{"frontend-vue"}, orderFrontend},
		{[]string{"frontend-vanilla"}, orderFrontend},
		{[]string{"rest", "oauth2"}, []string{"configs/rest.yaml", "configs/oauth2.yaml", "deploy/kubernetes/rest.yaml", "internal/server/http.go", "internal/server/http_stream.go", "internal/server/http_test.go", "internal/server/json_codec.go", "internal/server/json_codec_test.go", "internal/server/http_error_test.go", "internal/server/validation.go", "internal/server/validation_test.go", "internal/server/swagger.go", "internal/openapi/openapi.go", "cmd/server/components/rest", "internal/server/oauth2.go", "internal/server/oauth2_test.go", "deploy/kubernetes/oauth2.yaml", "internal/server/oauth2_http_test.go", "buf.lock", "buf.api.yaml", "buf.gen.yaml", "api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto", "api/order/v1/order_event.proto", "configs/order.yaml", "deploy/observability/outbox-alerts.yaml", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go", "internal/biz/order_event.go", "internal/biz/payment.go", "internal/biz/payment_test.go", "internal/data/data.go", "internal/data/database.go", "internal/data/database_test.go", "internal/data/driver.go", "internal/data/driver_test.go", "internal/data/outbox_metrics.go", "internal/data/ent", "internal/data/transaction.go", "internal/data/order.go", "internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go", "internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go", "internal/data/payment.go", "internal/data/payment_test.go", "internal/security", "internal/data/clients_test.go", "internal/observability/job.go", "internal/observability/job_test.go", "internal/observability/operation.go", "internal/observability/operation_test.go", "internal/observability/public_error.go", "internal/observability/public_error_test.go", "atlas.hcl", "cmd/server/migrate.go", "internal/data/migrations_test.go", "internal/data/migrations_mysql_test.go", "deploy/kubernetes/migration/job.yaml", "internal/data/migrations_schema_test.go", "deploy/migrations", "internal/data/temporal.go", "internal/service/caller.go", "internal/service/order.go", "internal/service/order_test.go", "internal/service/inventory.go", "internal/service/inventory_test.go", "internal/biz/biz.go", "internal/biz/transaction.go", "internal/data/providers.go", "internal/service/service.go", "internal/server/caller.go", "internal/server/caller_test.go", "internal/server/order_test.go"}},
	}
	for _, tc := range cases {
		got, want := slices.Clone(sourcePaths(tc.names, exampleOrder, DatabaseMySQL)), slices.Clone(tc.want)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("sourcePaths(%q, order) = %q, want %q", tc.names, got, want)
		}
	}
}

// TestSourcePathsCronjobByExample checks the order example's cronjob brings
// the order data layer its recovery job needs, while for example none it adds
// nothing and keeps the shared files another component brings.
func TestSourcePathsCronjobByExample(t *testing.T) {
	order := sourcePaths([]string{"cronjob"}, exampleOrder, DatabaseMySQL)
	for _, want := range []string{"internal/biz/order_recovery.go", "internal/service/order_cronjob.go", "configs/order_cronjob.yaml", "internal/data/order.go", "internal/data/temporal.go", "deploy/migrations"} {
		if !slices.Contains(order, want) {
			t.Errorf("sourcePaths([cronjob], order) lacks %s", want)
		}
	}
	none := sourcePaths([]string{"rest", "cronjob"}, exampleNone, DatabaseMySQL)
	for _, want := range noneSharedFiles {
		if !slices.Contains(none, want) {
			t.Errorf("sourcePaths([rest cronjob], none) lacks shared file %s", want)
		}
	}
}

func TestSourcePathsNoneOmitsOrder(t *testing.T) {
	for _, names := range [][]string{{"rest"}, {"grpc"}, {"rest", "consumer", "worker"}, {"rest", "oauth2"}, {"cronjob"}, {"frontend-vanilla"}, {"frontend-react"}, {"frontend-vue"}} {
		for _, name := range sourcePaths(names, "none", DatabaseMySQL) {
			for _, prefix := range []string{"api/order", "internal/biz/order", "internal/data/ent"} {
				// The empty ent configuration is part of the skeleton.
				if strings.HasPrefix(name, prefix) && !slices.Contains(noneSharedFiles, name) {
					t.Errorf("%q with example none contains %s", names, name)
				}
			}
			if isExamplePath(name) {
				t.Errorf("%q with example none contains %s", names, name)
			}
		}
	}
}

// TestSourcePathsNoneShipsMigrations checks that every skeleton with a
// database mode can apply migrations, and that the others carry none of it.
func TestSourcePathsNoneShipsMigrations(t *testing.T) {
	for _, tc := range []struct {
		names []string
		want  bool
	}{
		{[]string{"rest"}, true}, {[]string{"grpc"}, true}, {[]string{"consumer"}, true}, {[]string{"worker"}, true},
		{[]string{"cronjob"}, false}, {[]string{"frontend-vanilla"}, false},
	} {
		paths := sourcePaths(tc.names, exampleNone, DatabaseMySQL)
		for _, name := range []string{"atlas.hcl", "cmd/server/migrate.go", "deploy/migrations/.gitkeep", "internal/data/migrations_test.go"} {
			if got := slices.Contains(paths, name); got != tc.want {
				t.Errorf("sourcePaths(%q, none) contains %s = %v, want %v", tc.names, name, got, tc.want)
			}
		}
	}
}

// TestAddMigrationsToNoneProject checks that add wires the migrate job only
// into a project that can build and run it.
func TestAddMigrationsToNoneProject(t *testing.T) {
	const stage = "FROM runtime AS migration\n"
	for _, tc := range []struct {
		name       string
		components []string
		files      map[string]string
		wantJob    bool
		wantFiles  bool
	}{
		{"first database mode", []string{"frontend-vanilla"}, map[string]string{"Dockerfile": stage}, true, true},
		{"second database mode", []string{"rest"}, map[string]string{
			"Dockerfile": stage, "atlas.hcl": "", "cmd/server/migrate.go": "package main\n", "deploy/migrations/.gitkeep": "",
		}, true, false},
		// Projects created before the skeleton shipped migrations.
		{"no migration stage", []string{"frontend-vanilla"}, map[string]string{"Dockerfile": "FROM scratch\n"}, false, false},
		{"stage without the command", []string{"rest"}, map[string]string{"Dockerfile": stage, "atlas.hcl": ""}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			state, err := marshalManifest(tc.components, exampleNone, "")
			if err != nil {
				t.Fatal(err)
			}
			bindings, err := readBase(configBindings)
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{manifestName: string(state), "go.mod": "module example.com/service\n\ngo 1.27.4\n", configBindings: string(bindings)}
			maps.Copy(files, tc.files)
			for name, content := range files {
				if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
					t.Fatal(err)
				}
				if err := root.WriteFile(name, []byte(content), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := addComponents(testPins, root, io.Discard, []string{"grpc"}, ""); err != nil {
				t.Fatal(err)
			}
			compose, err := root.ReadFile(generatedComposeFile)
			if err != nil {
				t.Fatal(err)
			}
			if got := bytes.Contains(compose, []byte("  migrate:")); got != tc.wantJob {
				t.Errorf("Compose has a migrate job = %v, want %v", got, tc.wantJob)
			}
			_, err = root.Stat("internal/data/migrations_test.go")
			if got := err == nil; got != tc.wantFiles {
				t.Errorf("add delivered the migration files = %v, want %v", got, tc.wantFiles)
			}
		})
	}
}

// TestIsExamplePath pins which template paths example "none" drops from a
// component's file list: the order example's files, never a skeleton file.
func TestIsExamplePath(t *testing.T) {
	for name, want := range map[string]bool{
		"api/order/v1/order.proto":           true,
		"api/order/v1/inventory.proto":       true,
		"internal/data/order_outbox.go":      true,
		"internal/service/order_event.go":    true,
		"internal/service/order_workflow.go": true,
		"internal/service/OrderWorkflow.go":  true,
		"internal/server/kafka.go":           false,
		"internal/transport/kafka":           false,
		"configs/consumer.yaml":              false,
	} {
		if got := isExamplePath(name); got != want {
			t.Errorf("isExamplePath(%q) = %v, want %v", name, got, want)
		}
	}
	// Every catalog file that is not an example path is a skeleton file:
	// baseDir or the database layer must hold it, so example "none" can render it.
	for _, item := range catalog {
		for _, name := range item.files {
			if isExamplePath(name) {
				continue
			}
			files, err := layerFiles(templateFiles, baseDir, name, false)
			if err == nil && len(files) == 0 {
				files, err = layerFiles(templateFiles, path.Join(databaseDir, DatabaseMySQL), name, false)
			}
			if err != nil || len(files) == 0 {
				t.Errorf("catalog file %s of %s is not an example path but neither baseDir nor the MySQL layer has it: %v", name, item.name, err)
			}
		}
	}
}

func TestValidateExample(t *testing.T) {
	if err := validateExample("", []string{"rest"}); err != nil {
		t.Errorf("empty example = %v", err)
	}
	if err := validateExample("none", []string{"cronjob"}); err != nil {
		t.Errorf("none example = %v", err)
	}
	if err := validateExample("order", []string{"rest"}); err != nil {
		t.Errorf("order with rest = %v", err)
	}
	if err := validateExample("order", []string{"cronjob"}); err == nil || !strings.Contains(err.Error(), "component") {
		t.Errorf("order with cronjob = %v", err)
	}
	if err := validateExample("x", []string{"rest"}); err == nil || !strings.Contains(err.Error(), `unknown example "x"`) {
		t.Errorf("unknown example = %v", err)
	}
	// The removed Todo example is rejected with the list of valid values.
	if err := validateExample("todo", []string{"rest"}); err == nil || !strings.Contains(err.Error(), `unknown example "todo"`) || !strings.Contains(err.Error(), "none, order") {
		t.Errorf("todo example = %v", err)
	}
}

func TestAddKeepsNoneProjectExampleFree(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "service")
	if err := newProject(testPins, directory, "example.com/service", []string{"rest"}, "none", ""); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, _, err := readManifest(root)
	if err != nil || state.Example != "none" || state.Version != 3 {
		t.Fatalf("manifest = %+v, %v", state, err)
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{"consumer"}, ""); err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && isExamplePath(name) && !underHarnessExamples(name) {
			t.Errorf("none project contains %s", name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{"frontend-vanilla"}, ""); err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && isExamplePath(name) && !underHarnessExamples(name) {
			t.Errorf("none project contains %s after add frontend-vanilla", name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// add and update keep the manifest version.
	before, err := root.ReadFile(manifestName)
	if err != nil {
		t.Fatal(err)
	}
	if state, _, err := readManifest(root); err != nil || state.Version != 3 {
		t.Fatalf("manifest after add = %s, %v", before, err)
	}
	t.Chdir(directory)
	var out bytes.Buffer
	if err := Update(testPins, &out, false); err != nil {
		t.Fatalf("update = %q, %v", &out, err)
	}
	if after, err := root.ReadFile(manifestName); err != nil || !bytes.Equal(after, before) {
		t.Fatalf("update rewrote the manifest: %s, %v", after, err)
	}
	if state, _, err := readManifest(root); err != nil || state.Example != "none" {
		t.Fatalf("manifest after add = %+v, %v", state, err)
	}
}

// TestAddKeepsExampleProjectFiles adds a component to an order project whose
// example file was customised: add must leave the file and the manifest alone.
func TestAddKeepsExampleProjectFiles(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for name, contents := range map[string]string{
		manifestName: "{\n  \"version\": 3,\n  \"components\": [\"rest\"],\n  \"example\": \"order\"\n}\n",
		"go.mod":     "module example.com/service\n\ngo 1.27.4\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := root.MkdirAll("internal/biz", 0755); err != nil {
		t.Fatal(err)
	}
	const custom = "package biz // customised\n"
	if err := root.WriteFile("internal/biz/order.go", []byte(custom), 0644); err != nil {
		t.Fatal(err)
	}
	state, _, err := readManifest(root)
	if err != nil || state.Example != "order" {
		t.Fatalf("manifest = %+v, %v", state, err)
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{"cronjob"}, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := root.ReadFile("internal/biz/order.go"); err != nil || string(got) != custom {
		t.Fatalf("order.go = %q, %v", got, err)
	}
	if state, _, err := readManifest(root); err != nil || state.Version != 3 || state.Example != "order" {
		t.Fatalf("manifest after add = %+v, %v", state, err)
	}
}

// TestOldManifestRejected checks that every command on an existing project
// refuses a manifest of an older CLI version and says which version to use.
func TestOldManifestRejected(t *testing.T) {
	const older = ".boilerplate.json was created by an older go-fullstack version; use go-fullstack v0.2.0 for this project"
	for contents, want := range map[string]string{
		`{"version":1,"components":["rest"],"example":"order"}`: older,
		`{"version":2,"components":["rest"],"example":"none"}`:  older,
		`{"version":4,"components":["rest"],"example":"none"}`:  "unsupported",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, manifestName), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		for command, run := range map[string]func() error{
			"add":    func() error { return Add(testPins, &bytes.Buffer{}, []string{"grpc"}, "", nil, nil) },
			"list":   func() error { return List(&bytes.Buffer{}) },
			"update": func() error { return Update(testPins, &bytes.Buffer{}, false) },
		} {
			if err := run(); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s %s: error = %v, want %q", command, contents, err, want)
			}
		}
	}
}

func TestManifestVersion(t *testing.T) {
	for _, example := range []string{exampleOrder, exampleNone} {
		data, err := marshalManifest([]string{"rest"}, example, "")
		if err != nil {
			t.Fatal(err)
		}
		var state manifest
		if err := json.Unmarshal(data, &state); err != nil || state.Version != 3 {
			t.Errorf("%s manifest = %s, %v; want version 3", example, data, err)
		}
	}
	for contents, want := range map[string]string{
		`{"version":3,"components":["rest"],"example":"order"}`: "order",
		`{"version":3,"components":["rest"],"example":"none"}`:  "none",
		// The example key is required and "todo" no longer exists.
		`{"version":3,"components":["rest"]}`:                  "missing example",
		`{"version":3,"components":["rest"],"example":"todo"}`: `invalid example "todo"`,
		`{"version":0,"components":["rest"],"example":"none"}`: "unsupported",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, manifestName), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		state, _, err := readManifest(root)
		root.Close()
		switch {
		case want == "none" || want == "order":
			if err != nil || state.Example != want {
				t.Errorf("%s: state = %+v, %v; want example %s", contents, state, err, want)
			}
		case err == nil || !strings.Contains(err.Error(), want):
			t.Errorf("%s: err = %v, want it to contain %q", contents, err, want)
		}
	}
}

// underHarnessExamples reports whether name is one of the harness's reference
// examples, which every project has (allowExampleUnder).
func underHarnessExamples(name string) bool {
	return slices.ContainsFunc(allowExampleUnder, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
}

// readTree reads every file of a project except the manifest, keyed by its
// slash path.
func readTree(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil || rel == manifestName {
			return err
		}
		files[filepath.ToSlash(rel)], err = os.ReadFile(name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestAddOnOrderProjectMatchesNew adds components to an order project and
// expects the same tree an order project created with them has: add must take
// the order forms from the overlay, not the example-free base files.
func TestAddOnOrderProjectMatchesNew(t *testing.T) {
	temp := t.TempDir()
	added, created := filepath.Join(temp, "added"), filepath.Join(temp, "created")
	if err := newProject(testPins, added, "example.com/service", []string{"rest", "oauth2"}, exampleOrder, ""); err != nil {
		t.Fatal(err)
	}
	if err := newProject(testPins, created, "example.com/service", []string{"rest", "oauth2", "grpc", "consumer", "worker"}, exampleOrder, ""); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(added)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := addComponents(testPins, root, io.Discard, []string{"grpc", "consumer", "worker"}, ""); err != nil {
		t.Fatal(err)
	}
	got, want := readTree(t, added), readTree(t, created)
	for name, content := range want {
		if !bytes.Equal(got[name], content) {
			t.Errorf("%s differs between add and new", name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("add wrote %s, which new does not", name)
		}
	}
	// The overlay's Order wiring and its cross-component tests must be what
	// add installed.
	if !bytes.Contains(got["internal/server/kafka.go"], []byte("orderEvents.HandleOrderEvent")) {
		t.Error("add installed the example-free kafka.go in an order project")
	}
	if !bytes.Contains(got["internal/server/oauth2_grpc_test.go"], []byte("WatchOrder")) {
		t.Error("add did not install the Order gRPC OAuth2 test when grpc joined oauth2")
	}
}

func TestOneFrontendPerProject(t *testing.T) {
	const installed = "frontend-react is already installed and a project has one frontend; frontend-vue cannot be added"
	parse := func(names string) []string {
		t.Helper()
		parsed, err := ParseNames([]string{names})
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	dir := filepath.Join(t.TempDir(), "two")
	err := newProject(testPins, dir, "example.com/two", parse("rest,frontend-react,frontend-vue"), exampleNone, "")
	if want := "a project has one frontend; choose one of frontend-react, frontend-vue"; err == nil || err.Error() != want {
		t.Fatalf("new with two frontends: %v; want %q", err, want)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new with two frontends created %s: %v", dir, err)
	}

	dir = filepath.Join(t.TempDir(), "one")
	if err := newProject(testPins, dir, "example.com/one", parse("frontend-react,frontend-react"), exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, _, err := readManifest(root)
	if err != nil || !slices.Equal(state.Components, []string{"frontend-react"}) {
		t.Fatalf("manifest = %v, %v; want one frontend-react", state.Components, err)
	}

	t.Chdir(dir)
	// readTree leaves the manifest out, so compare it separately.
	before, beforeManifest := readTree(t, dir), readFile(t, dir, manifestName)
	for _, tc := range []struct {
		name, add, want string
	}{
		{"other frontend", "frontend-vue", installed},
		{"installed frontend", "frontend-react", ""},
	} {
		err := Add(testPins, io.Discard, []string{tc.add}, "", nil, nil)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || err.Error() != tc.want) {
			t.Errorf("%s: add %s: %v; want %q", tc.name, tc.add, err, tc.want)
		}
		if !reflect.DeepEqual(readTree(t, dir), before) || readFile(t, dir, manifestName) != beforeManifest {
			t.Errorf("%s: add %s changed the project", tc.name, tc.add)
		}
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{"frontend-vue"}, ""); err == nil || err.Error() != installed {
		t.Errorf("addComponents: %v; want %q", err, installed)
	}

	// Two frontends asked of a project that has none.
	bare := filepath.Join(t.TempDir(), "bare")
	if err := newProject(testPins, bare, "example.com/bare", []string{"rest"}, exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	t.Chdir(bare)
	before, beforeManifest = readTree(t, bare), readFile(t, bare, manifestName)
	err = Add(testPins, io.Discard, []string{"frontend-react,frontend-vue"}, "", nil, nil)
	if want := "a project has one frontend; choose one of frontend-react, frontend-vue"; err == nil || err.Error() != want {
		t.Errorf("add two frontends: %v; want %q", err, want)
	}
	if !reflect.DeepEqual(readTree(t, bare), before) || readFile(t, bare, manifestName) != beforeManifest {
		t.Error("add two frontends changed the project")
	}
	t.Chdir(dir)

	_, err = ParseNames([]string{"frontend"})
	if want := `unknown component "frontend"; choose frontend-react, frontend-vue or frontend-vanilla`; err == nil || err.Error() != want {
		t.Errorf("ParseNames(frontend): %v; want %q", err, want)
	}

	manifest := []byte(`{"version":3,"components":["frontend-react","frontend-vue"],"example":"none"}` + "\n")
	if err := os.WriteFile(manifestName, manifest, 0644); err != nil {
		t.Fatal(err)
	}
	for name, run := range map[string]func() error{
		"list": func() error { return List(io.Discard) },
		"add":  func() error { return Add(testPins, io.Discard, []string{"cronjob"}, "", nil, nil) },
	} {
		if err := run(); err == nil || !strings.Contains(err.Error(), "frontend-react, frontend-vue") {
			t.Errorf("%s with two frontends in the manifest: %v", name, err)
		}
	}
}

// TestAddFrontendRefusesUserFiles checks that adding a frontend never replaces
// or silently keeps a file the user already has at one of its paths.
func TestAddFrontendRefusesUserFiles(t *testing.T) {
	for _, tc := range []struct{ example, file string }{
		{exampleNone, "web/package.json"},
		{exampleNone, "internal/server/spa.go"},
		{exampleOrder, ".github/workflows/frontend-contract.yml"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "service")
			if err := newProject(testPins, dir, "example.com/service", []string{"rest"}, tc.example, ""); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, filepath.FromSlash(tc.file))
			if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("{}"), 0644); err != nil {
				t.Fatal(err)
			}
			before, manifest := readTree(t, dir), readFile(t, dir, manifestName)
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if _, err := addComponents(testPins, root, io.Discard, []string{"frontend-react"}, ""); err == nil || !strings.Contains(err.Error(), tc.file) {
				t.Errorf("add frontend-react: %v; want an error naming %s", err, tc.file)
			}
			if !reflect.DeepEqual(readTree(t, dir), before) || readFile(t, dir, manifestName) != manifest {
				t.Error("the refused add changed the project")
			}
		})
	}
}

// TestAddFrontendToRESTProject checks that a frontend added to a REST project
// gives the application a project created with both has.
func TestAddFrontendToRESTProject(t *testing.T) {
	for _, example := range []string{exampleNone, exampleOrder} {
		t.Run(example, func(t *testing.T) {
			temp := t.TempDir()
			added, created := filepath.Join(temp, "added"), filepath.Join(temp, "created")
			if err := newProject(testPins, added, "example.com/service", []string{"rest"}, example, ""); err != nil {
				t.Fatal(err)
			}
			if err := newProject(testPins, created, "example.com/service", []string{"rest", "frontend-react"}, example, ""); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(added)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if names, err := addComponents(testPins, root, io.Discard, []string{"frontend-react"}, ""); err != nil || !slices.Equal(names, []string{"frontend-react"}) {
				t.Fatalf("add frontend-react = %v, %v", names, err)
			}
			got, want := readTree(t, added), readTree(t, created)
			for _, name := range slices.Sorted(maps.Keys(want)) {
				if !bytes.Equal(got[name], want[name]) {
					t.Errorf("%s differs from a project created with the frontend", name)
				}
			}
			for name := range got {
				if _, ok := want[name]; !ok {
					t.Errorf("add left %s, which a created project does not have", name)
				}
			}
			if readFile(t, added, manifestName) != readFile(t, created, manifestName) {
				t.Error("the manifest differs from a project created with the frontend")
			}
			if _, ok := got["web/package.json"]; !ok {
				t.Error("no web/package.json")
			}
		})
	}
}

// TestAddRESTToFrontendProject checks that REST brings the SDK settings a none
// project without it leaves out.
func TestAddRESTToFrontendProject(t *testing.T) {
	const config = "web/src/api/config.ts"
	temp := t.TempDir()
	added, created := filepath.Join(temp, "added"), filepath.Join(temp, "created")
	if err := newProject(testPins, added, "example.com/service", []string{"frontend-react"}, exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	if err := newProject(testPins, created, "example.com/service", []string{"rest", "frontend-react"}, exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := readTree(t, added)[config]; ok {
		t.Errorf("%s exists without the REST API", config)
	}
	root, err := os.OpenRoot(added)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := addComponents(testPins, root, io.Discard, []string{"rest"}, ""); err != nil {
		t.Fatal(err)
	}
	got, want := readTree(t, added), readTree(t, created)
	if len(want[config]) == 0 || !bytes.Equal(got[config], want[config]) {
		t.Errorf("%s = %q, want %q", config, got[config], want[config])
	}
}

// TestFrontendProcessName checks that every SPA runs as the process
// "frontend": its mode, mode file, Compose service, port and API variables.
func TestFrontendProcessName(t *testing.T) {
	for _, example := range []string{exampleNone, exampleOrder} {
		prefix := "SERVICE"
		if example == exampleOrder {
			prefix = "ORDER"
		}
		for _, framework := range frontendNames {
			for _, names := range [][]string{{framework}, {"rest", framework}} {
				t.Run(example+" "+strings.Join(names, ","), func(t *testing.T) {
					dir := filepath.Join(t.TempDir(), "service")
					if err := newProject(testPins, dir, "example.com/acme/service", names, example, ""); err != nil {
						t.Fatal(err)
					}
					if mode := readFile(t, dir, "cmd/server/frontend_mode.go"); !strings.Contains(mode, `modes["frontend"] = spa.Mode("web/dist", newApp)`) {
						t.Errorf("frontend_mode.go does not serve web/dist as mode frontend:\n%s", mode)
					}
					if old, err := filepath.Glob(filepath.Join(dir, "cmd", "server", "frontend_*_mode.go")); err != nil || len(old) != 0 {
						t.Errorf("framework mode files %v, %v; want none", old, err)
					}
					wantDefault := processName(names[0])
					if defaults := readFile(t, dir, "cmd/server/defaults.go"); !strings.Contains(defaults, `defaultMode   = "`+wantDefault+`"`) {
						t.Errorf("default mode is not %s:\n%s", wantDefault, defaults)
					}

					compose := readFile(t, dir, generatedComposeFile)
					var model composeModel
					if err := yaml.Unmarshal([]byte(compose), &model); err != nil {
						t.Fatal(err)
					}
					service := model.Services["frontend"]
					if service == nil {
						t.Fatalf("no frontend service:\n%s", compose)
					}
					if want := []any{"127.0.0.1:${" + prefix + "_FRONTEND_PORT:-3000}:3000"}; !reflect.DeepEqual(service["ports"], want) {
						t.Errorf("ports = %v, want %v", service["ports"], want)
					}
					if want := []any{"frontend"}; !reflect.DeepEqual(service["command"], want) {
						t.Errorf("command = %v, want %v", service["command"], want)
					}
					env, _ := service["environment"].(map[string]any)
					deps, _ := service["depends_on"].(map[string]any)
					if len(names) > 1 {
						if env["FRONTEND_API"] != "http://rest:8000" || deps["rest"] == nil {
							t.Errorf("environment = %v, depends_on = %v", env, deps)
						}
					} else if env["FRONTEND_API"] != "${FRONTEND_API:-http://host.docker.internal:8000}" || service["extra_hosts"] == nil {
						t.Errorf("standalone environment = %v, extra_hosts = %v", env, service["extra_hosts"])
					}
					for line := range strings.SplitSeq(compose, "\n") {
						for _, banned := range append(slices.Clone(frontendNames), "FRONTEND_TODO_API", "FRONTEND_ORDER_API") {
							if strings.Contains(line, banned) {
								t.Errorf("compose line mentions %s: %s", banned, line)
							}
						}
					}
					if spa := readFile(t, dir, "internal/server/spa.go"); !strings.Contains(spa, `os.Getenv("FRONTEND_API")`) {
						t.Error("spa.go does not read FRONTEND_API")
					}
				})
			}
		}
	}
}

// TestRestAndFrontendInEitherOrder checks that REST and a frontend give the same
// project whichever is added first. Only the default mode differs: add keeps the
// one the project has.
func TestRestAndFrontendInEitherOrder(t *testing.T) {
	const defaults = "cmd/server/defaults.go"
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, frontend := range frontendNames {
			t.Run(example+" "+frontend, func(t *testing.T) {
				create := func(names ...string) string {
					t.Helper()
					dir := filepath.Join(t.TempDir(), "service")
					if err := newProject(testPins, dir, "example.com/service", names, example, ""); err != nil {
						t.Fatal(err)
					}
					return dir
				}
				want := readTree(t, create("rest", frontend))
				for _, order := range [][2]string{{"rest", frontend}, {frontend, "rest"}} {
					dir := create(order[0])
					root, err := os.OpenRoot(dir)
					if err != nil {
						t.Fatal(err)
					}
					defer root.Close()
					if _, err := addComponents(testPins, root, io.Discard, []string{order[1]}, ""); err != nil {
						t.Fatal(err)
					}
					got := readTree(t, dir)
					for _, name := range slices.Sorted(maps.Keys(want)) {
						if name != defaults && !bytes.Equal(got[name], want[name]) {
							t.Errorf("%s then add %s: %s differs from a project created with both", order[0], order[1], name)
						}
					}
					for _, name := range slices.Sorted(maps.Keys(got)) {
						if _, ok := want[name]; !ok {
							t.Errorf("%s then add %s: %s is not in a project created with both", order[0], order[1], name)
						}
					}
				}
			})
		}
	}
}

// TestAddRestKeepsUserAPIConfig checks that adding REST to an order frontend,
// which already has the SDK settings, leaves the user's edit of them alone.
func TestAddRestKeepsUserAPIConfig(t *testing.T) {
	const config = "web/src/api/config.ts"
	dir := filepath.Join(t.TempDir(), "service")
	if err := newProject(testPins, dir, "example.com/service", []string{"frontend-react"}, exampleOrder, ""); err != nil {
		t.Fatal(err)
	}
	edited := readFile(t, dir, config) + "// mine\n"
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(config)), []byte(edited), 0644); err != nil {
		t.Fatal(err)
	}
	before := readTree(t, dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := addComponents(testPins, root, io.Discard, []string{"rest"}, ""); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, dir, config); got != edited {
		t.Errorf("add rest changed %s:\n%s", config, got)
	}
	var added []string
	for name, content := range readTree(t, dir) {
		if !strings.HasPrefix(name, "web/") {
			continue
		}
		if old, ok := before[name]; !ok {
			added = append(added, name)
		} else if !bytes.Equal(old, content) {
			t.Errorf("add rest changed %s", name)
		}
	}
	if want := []string{"web/openapi-ts.config.mjs"}; !slices.Equal(added, want) {
		t.Errorf("add rest wrote %q under web/, want %q", added, want)
	}
}

// TestClientTSOnlyWithRestAndFrontend checks that "make client-ts" and its
// config exist only where there is a REST API and a frontend to take the SDK.
func TestClientTSOnlyWithRestAndFrontend(t *testing.T) {
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, names := range [][]string{{"rest"}, {"frontend-react"}, {"rest", "frontend-react"}} {
			t.Run(example+" "+strings.Join(names, ","), func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), "service")
				if err := newProject(testPins, dir, "example.com/service", names, example, ""); err != nil {
					t.Fatal(err)
				}
				want := len(names) == 2
				_, err := os.Stat(filepath.Join(dir, "web", "openapi-ts.config.mjs"))
				if got := err == nil; got != want {
					t.Errorf("web/openapi-ts.config.mjs exists = %v, want %v", got, want)
				}
				for _, old := range []string{"clients", "openapi-ts.config.mjs"} {
					if _, err := os.Stat(filepath.Join(dir, old)); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("%s exists at the project root (%v)", old, err)
					}
				}
				cmd := exec.Command("make", "-n", "client-ts")
				cmd.Dir = dir
				output, err := cmd.CombinedOutput()
				if want && (err != nil || !strings.Contains(string(output), "cd web && npx --no-install openapi-ts")) {
					t.Errorf("make -n client-ts: %v\n%s", err, output)
				}
				if !want && (err == nil || !strings.Contains(string(output), "No rule to make target")) {
					t.Errorf("make -n client-ts: %v; want no such target\n%s", err, output)
				}
			})
		}
	}
}

// TestMakeTestDBUsesCompose checks that a project with storage tests runs
// them on the database of its own Compose file, and that the recipe prints no
// password.
func TestMakeTestDBUsesCompose(t *testing.T) {
	for _, project := range []struct{ example, database string }{
		{exampleNone, DatabaseMySQL},
		{exampleNone, DatabasePostgres},
		{exampleOrder, DatabaseMySQL},
	} {
		example, database := project.example, project.database
		for _, names := range [][]string{{"rest"}, {"frontend-react"}} {
			if names[0] != "rest" {
				database = "" // no component uses one
			}
			t.Run(strings.Join([]string{example, project.database, names[0]}, " "), func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), "service")
				if err := newProject(testPins, dir, "example.com/service", names, example, database); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("make", "-n", "test-db")
				cmd.Dir = dir
				output, err := cmd.CombinedOutput()
				if names[0] != "rest" {
					if err == nil || !strings.Contains(string(output), "No rule to make target") {
						t.Errorf("make -n test-db: %v; want no such target\n%s", err, output)
					}
					return
				}
				if err != nil {
					t.Fatalf("make -n test-db: %v\n%s", err, output)
				}
				wants := []string{"DATABASE_TEST_DSN=", "go test -count=1 ./internal/data/..."}
				if database == DatabasePostgres {
					wants = append(wants, "docker compose up -d --wait postgres", "docker compose port postgres 5432")
				} else {
					wants = append(wants, "docker compose up -d --wait mysql", "docker compose port mysql 3306")
				}
				if example == exampleOrder {
					wants = append(wants, "ORDER_OUTBOX_TEST_MYSQL_DSN=")
				}
				for _, want := range wants {
					if !strings.Contains(string(output), want) {
						t.Errorf("make -n test-db lacks %q:\n%s", want, output)
					}
				}
				makefile, err := os.ReadFile(filepath.Join(dir, "Makefile"))
				if err != nil {
					t.Fatal(err)
				}
				for line := range strings.Lines(string(makefile)) {
					if strings.Contains(line, "MYSQL_ROOT_PASSWORD") && strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, "\t@") {
						t.Errorf("make echoes the line that reads the password: %s", line)
					}
				}
			})
		}
	}
}
