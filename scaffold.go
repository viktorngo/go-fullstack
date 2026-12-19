package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	templateModule         = "github.com/viktorngo/go-fullstack"
	openAPIDir             = "internal/openapi"
	openAPIEmbedSource     = openAPIDir + "/openapi.go"
	skeletonDir            = "scaffold/skeleton/"
	skeletonAPIKeep        = skeletonDir + "api/.gitkeep"
	oauth2Component        = "oauth2"
	oauth2ServerFile       = "internal/server/oauth2.go"
	oauth2DisabledSource   = "scaffold/oauth2-disabled.go.tmpl"
	agentHarnessAlias      = "agent-harness"
	claudeHarnessComponent = "agent-harness-claude-code"
	codexHarnessComponent  = "agent-harness-codex"
	agentHarnessSource     = "scaffold/agent-harness"
	claudeCommitGate       = ".claude/agent-harness/scripts/commit-gate.sh"
	codexCommitGate        = ".codex/agent-harness/commit-gate.sh"
)

// todoOverlayDir holds the Todo example as an overlay on the root tree; see
// overlaySource and scaffold/examples/todo/README.md.
const todoOverlayDir = "scaffold/examples/todo"

// overlayFiles is the file system the Todo overlay is read from. It is the
// embedded template; tests swap it for a fake.
var overlayFiles fs.FS = templateFiles

type component struct {
	name, description string
	files             []string
}

var catalog = []component{
	{"rest", "REST API", []string{
		"scaffold/configs/rest.yaml", "internal/server/http.go", "internal/server/http_stream.go", "internal/server/http_test.go",
		swaggerFile, openAPIEmbedSource, "openapi-ts.config.mjs", "clients/typescript/config.ts",
	}},
	{"grpc", "gRPC API", []string{
		"scaffold/configs/grpc.yaml", "internal/server/grpc.go", "internal/server/grpc_test.go",
	}},
	{oauth2Component, "OAuth2 JWT authentication for REST or gRPC", []string{
		oauth2ServerFile, "internal/server/oauth2_test.go",
	}},
	{"consumer", "Kafka consumer and outbox relay", []string{
		"scaffold/configs/consumer.yaml", "internal/data/todo_outbox.go", "internal/data/todo_outbox_test.go",
		"internal/data/todo_outbox_mysql_test.go", "internal/service/todo_event.go", "internal/server/kafka.go",
		"internal/transport/kafka",
	}},
	{"worker", "Temporal worker", []string{
		"scaffold/configs/worker.yaml", "internal/service/todo_workflow.go", "internal/server/temporal.go", "internal/transport/temporal",
	}},
	{"cronjob", "One-shot scheduled job", []string{"internal/biz/maintenance.go"}},
	{"frontend", "Vanilla TypeScript SPA", frontendAppFiles("frontend")},
	{"frontend-react", "React SPA", frontendAppFiles("frontend-react")},
	{"frontend-vue", "Vue SPA", append(frontendAppFiles("frontend-vue"), "web/frontend-vue/vite.config.ts")},
	{claudeHarnessComponent, "Agent harness for Claude Code", []string{agentHarnessSource + "/.claude/agent-harness"}},
	{codexHarnessComponent, "Agent harness for Codex", []string{agentHarnessSource + "/.agents", agentHarnessSource + "/.codex"}},
}

func isRuntimeComponent(name string) bool {
	return name != oauth2Component && name != claudeHarnessComponent && name != codexHarnessComponent
}

func isAPIComponent(name string) bool {
	return name == "rest" || name == "grpc"
}

func validateComponentDependencies(names []string) error {
	if slices.Contains(names, oauth2Component) && !slices.ContainsFunc(names, isAPIComponent) {
		return fmt.Errorf("oauth2 requires the rest or grpc component")
	}
	return nil
}

var oauth2Modules = []string{
	"github.com/MicahParks/keyfunc/v3",
	"github.com/MicahParks/jwkset",
	"github.com/golang-jwt/jwt/v5",
}

func frontendAppFiles(name string) []string {
	dir := "web/" + name + "/"
	return []string{dir + "package.json", dir + "package-lock.json", dir + "index.html", dir + "tsconfig.json", dir + "src"}
}

// frontendCore is installed with every SPA; frontendTodo only adds the Todo
// example: its adapter, styles, generated SDK and contract workflow.
var frontendCore = []string{
	"cmd/server/components/spa", "internal/server/spa.go", "internal/server/spa_test.go", "web/tsconfig.json",
	"web/.lint/package.json", "web/.lint/package-lock.json", "web/.lint/eslint.config.mjs", "web/.lint/eslint.test.mjs",
}

var frontendTodo = []string{
	"web/todo.css", "web/todos.ts", "web/list-page.ts", "clients/typescript/config.ts", "clients/typescript/generated",
	"web/.lint/pagination.test.mjs", ".github/workflows/frontend-contract.yml",
}

// frontendFiles returns the shared frontend files for an example.
func frontendFiles(example string) []string {
	if example == exampleNone {
		return frontendCore
	}
	return slices.Concat(frontendCore, frontendTodo)
}

func isFrontendComponent(name string) bool {
	return name == "frontend" || strings.HasPrefix(name, "frontend-")
}

var base = []string{
	".gitignore", ".dockerignore", "LICENSE", "scaffold/README.md", "scaffold/Dockerfile", "scaffold/Makefile",
	"scaffold/.gitlab-ci.yml", "scaffold/.go-arch-lint.yml", "scaffold/internal/archtest",
	"scaffold/configs/config.yaml", "scaffold/buf.yaml", "buf.gen.config.yaml",
	"cmd/server/main.go", "cmd/server/telemetry.go", "cmd/server/components/components.go",
	"internal/conf/conf.proto", "internal/server/health.go", "internal/server/health_test.go",
}

var todoMigrationFiles = []string{"atlas.hcl", "cmd/server/migrate.go", "deploy/migrations"}

var todo = []string{
	"buf.lock", "scaffold/buf.api.yaml", "buf.gen.yaml", "api/todo/v1/todo.proto", "api/todo/v1/error_reason.proto",
	"scaffold/configs/todo.yaml", "internal/biz/todo.go", "internal/biz/todo_event.go", "internal/biz/todo_event_test.go",
	"internal/data/data.go", "internal/data/todo.go", "internal/data/todo_event.go", "internal/data/outbox_metrics.go",
	"internal/data/ent", "internal/data/todo_test.go", "internal/observability/operation.go",
	"internal/service/todo.go", "internal/service/todo_test.go",
}

// skeletonVariants maps a generated path to its Todo-free replacement under
// scaffold/skeleton/. render applies it only for example "none".
var skeletonVariants = skeletonVariantMap(
	"cmd/server/components/rest/app.go", "cmd/server/components/rest/wire.go", "cmd/server/components/rest/wire_gen.go",
	"cmd/server/components/grpc/app.go", "cmd/server/components/grpc/wire.go", "cmd/server/components/grpc/wire_gen.go",
	"cmd/server/components/consumer/app.go", "cmd/server/components/consumer/wire.go", "cmd/server/components/consumer/wire_gen.go",
	"cmd/server/components/worker/app.go", "cmd/server/components/worker/wire.go", "cmd/server/components/worker/wire_gen.go",
	"internal/biz/biz.go", "internal/conf/conf.proto",
	"internal/data/data.go", "internal/data/providers.go",
	"internal/observability/operation.go", "internal/openapi/openapi.go",
	"internal/server/grpc.go", "internal/server/http.go", "internal/server/http_test.go", "internal/server/kafka.go",
	"internal/server/oauth2.go", "internal/server/oauth2_test.go", "internal/server/temporal.go",
	"internal/service/service.go", "internal/transport/kafka/metrics.go",
	"openapi-ts.config.mjs",
	"internal/server/spa.go", "internal/server/spa_test.go",
	"web/.lint/package.json", "web/.lint/package-lock.json", "web/.lint/eslint.config.mjs", "web/.lint/eslint.test.mjs",
	"web/frontend/package.json", "web/frontend/package-lock.json", "web/frontend/index.html", "web/frontend/src/main.ts",
	"web/frontend-react/package.json", "web/frontend-react/package-lock.json", "web/frontend-react/index.html", "web/frontend-react/src/main.tsx",
	"web/frontend-vue/package.json", "web/frontend-vue/package-lock.json", "web/frontend-vue/index.html",
	"web/frontend-vue/src/App.vue", "web/frontend-vue/src/main.ts",
)

// skeletonVariantMap maps each generated path to <path>.tmpl under
// scaffold/skeleton/. The suffix keeps the variants out of the template's own
// Go build.
func skeletonVariantMap(targets ...string) map[string]string {
	variants := make(map[string]string, len(targets))
	for _, target := range targets {
		variants[target] = skeletonDir + target + ".tmpl"
	}
	return variants
}

// skeletonFiles are the shared infrastructure files that example "none" keeps
// when a runtime component needs storage, observability or the server wiring.
var skeletonFiles = []string{
	"internal/biz/biz.go", "internal/data/data.go", "internal/data/providers.go", "internal/data/temporal.go",
	skeletonAPIKeep,
	"internal/observability/operation.go", "internal/service/service.go",
}

// isTodoPath reports whether a template path belongs to the Todo example.
func isTodoPath(name string) bool {
	return strings.Contains(strings.ToLower(name), "todo")
}

func sourcePaths(names []string, example string) []string {
	withTodo := example != exampleNone
	var files []string
	hasTodo, hasTemporal, hasFrontend := false, false, false
	for _, item := range catalog {
		if !slices.Contains(names, item.name) {
			continue
		}
		if withTodo {
			files = append(files, item.files...)
		} else {
			files = append(files, slices.DeleteFunc(slices.Clone(item.files), isTodoPath)...)
		}
		if !isRuntimeComponent(item.name) {
			continue
		}
		if isFrontendComponent(item.name) {
			hasFrontend = true
			continue
		}
		files = append(files, "cmd/server/components/"+item.name)
		switch item.name {
		case "consumer", "worker":
			hasTemporal = true
			hasTodo = true
		case "rest", "grpc":
			hasTodo = true
		}
	}
	if hasTodo && withTodo {
		files = append(files, todo...)
		files = append(files, todoMigrationFiles...)
	}
	if slices.ContainsFunc(names, isAPIComponent) && !slices.Contains(names, oauth2Component) {
		files = append(files, oauth2DisabledSource)
	}
	if hasTodo && !withTodo {
		files = append(files, skeletonFiles...)
	}
	if hasTemporal && withTodo {
		files = append(files, "internal/data/temporal.go", "internal/data/todo_reminder.go")
	}
	if hasFrontend {
		files = append(files, frontendFiles(example)...)
	}
	return files
}

// sourceFiles reads the template files of one logical source path (a file or a
// directory), keyed by their path in the template. For example "todo" it then
// merges overlaySource on top.
func sourceFiles(source, example string) (map[string][]byte, error) {
	files := make(map[string][]byte)
	rootErr := fs.WalkDir(templateFiles, source, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := templateFiles.ReadFile(name)
		files[name] = content
		return err
	})
	if rootErr != nil && !errors.Is(rootErr, fs.ErrNotExist) {
		return nil, rootErr
	}
	if example == exampleTodo {
		overlay, err := overlaySource(source)
		if err != nil {
			return nil, err
		}
		maps.Copy(files, overlay)
	}
	if rootErr != nil && len(files) == 0 {
		// Neither the root tree nor the overlay has this source.
		return nil, rootErr
	}
	return files, nil
}

// overlaySource returns the Todo overlay files for one logical source path,
// keyed by the template path they replace or add (as if they lived in the
// root tree), so render treats them exactly like root files.
//
// The logical path of source is its generated path before render's special
// renames: "scaffold/" is dropped, so "scaffold/configs/todo.yaml" maps to
// todoOverlayDir+"/configs/todo.yaml". The overlay holds either that file, a
// directory of that name, or the file with a ".tmpl" suffix, which is
// stripped from the target name (x.go.tmpl -> x.go). Only selected sources
// are passed in, so component gating carries over to the overlay. The agent
// harness, the disabled OAuth2 stub and the none-only api/.gitkeep never take
// an overlay. todoOverlayDir+"/README.md" documents the overlay and is never
// rendered; a project README override is README.md.tmpl.
func overlaySource(source string) (map[string][]byte, error) {
	if strings.HasPrefix(source, agentHarnessSource) || source == oauth2DisabledSource || source == skeletonAPIKeep {
		return nil, nil
	}
	logical := strings.TrimPrefix(source, "scaffold/")
	files := make(map[string][]byte)
	add := func(name string) error {
		rel := strings.TrimPrefix(name, todoOverlayDir+"/")
		if rel == "README.md" {
			return nil
		}
		target := source + strings.TrimPrefix(strings.TrimSuffix(rel, ".tmpl"), logical)
		if _, dup := files[target]; dup {
			return fmt.Errorf("overlay %s: both %s and %s.tmpl exist", todoOverlayDir, strings.TrimSuffix(rel, ".tmpl"), strings.TrimSuffix(rel, ".tmpl"))
		}
		content, err := fs.ReadFile(overlayFiles, name)
		files[target] = content
		return err
	}
	for _, candidate := range []string{todoOverlayDir + "/" + logical, todoOverlayDir + "/" + logical + ".tmpl"} {
		err := fs.WalkDir(overlayFiles, candidate, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			if name != candidate && !strings.HasPrefix(name, todoOverlayDir+"/"+logical+"/") {
				return nil
			}
			return add(name)
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return files, nil
}

func render(files []string, names []string, module, example string) (map[string][]byte, error) {
	result := make(map[string][]byte)
	for _, source := range files {
		contents, err := sourceFiles(source, example)
		if err != nil {
			return nil, err
		}
		for _, name := range slices.Sorted(maps.Keys(contents)) {
			content := contents[name]
			if target, ok := strings.CutPrefix(name, agentHarnessSource+"/"); ok {
				result[target] = content
				continue
			}
			target := strings.TrimPrefix(name, "scaffold/")
			if name == skeletonAPIKeep {
				result["api/.gitkeep"] = content
				continue
			}
			if name == oauth2DisabledSource {
				target = oauth2ServerFile
			}
			if variant, ok := skeletonVariants[target]; ok && example == exampleNone && name != oauth2DisabledSource {
				content, err = templateFiles.ReadFile(variant)
				if err != nil {
					return nil, err
				}
			}
			// Root files are the Todo-free skeleton and name the service with
			// tokens; Todo overlay files carry none.
			content = bytes.ReplaceAll(content, []byte(`"{{SERVICE_NAME}}"`), []byte(strconv.Quote(path.Base(module))))
			content = bytes.ReplaceAll(content, []byte("{{SERVICE_NAME}}"), []byte(path.Base(module)))
			content = bytes.ReplaceAll(content, []byte("{{ENV_PREFIX}}"), []byte(envPrefix(module)))
			switch {
			// Keep the OpenAPI files at the generated project's root for compatibility.
			case name == openAPIEmbedSource:
				target = openAPIEmbed
				content = bytes.Replace(content, []byte("package openapi"), []byte("package boilerplate"), 1)
			case target == "buf.gen.yaml":
				content = bytes.Replace(content, []byte("out: "+openAPIDir+"\n"), []byte("out: .\n"), 1)
			case target == "openapi-ts.config.mjs", target == ".github/workflows/frontend-contract.yml":
				content = bytes.ReplaceAll(content, []byte(openAPIDir+"/openapi.yaml"), []byte("openapi.yaml"))
			case target == "README.md":
				content = bytes.ReplaceAll(content, []byte("{{MODULE}}"), []byte(module))
			case target == "cmd/server/telemetry.go":
				content = bytes.ReplaceAll(content, []byte(`"todo-service"`), []byte(strconv.Quote(path.Base(module))))
			case strings.HasSuffix(target, ".go"), strings.HasSuffix(target, ".proto"):
				if target == swaggerFile {
					content = bytes.Replace(content, []byte(strconv.Quote(templateModule+"/"+openAPIDir)), []byte("openapi "+strconv.Quote(templateModule)), 1)
				}
				content = bytes.ReplaceAll(content, []byte(templateModule+"/"), []byte(module+"/"))
				content = bytes.ReplaceAll(content, []byte(strconv.Quote(templateModule)), []byte(strconv.Quote(module)))
			}
			result[target] = content
		}
	}
	if slices.Contains(names, codexHarnessComponent) {
		// Reuse the gate shipped with the standalone plugin in both bundles.
		gate, err := templateFiles.ReadFile(agentHarnessSource + "/" + claudeCommitGate)
		if err != nil {
			return nil, err
		}
		result[codexCommitGate] = gate
	}

	for _, name := range names {
		if !isRuntimeComponent(name) {
			continue
		}
		if isFrontendComponent(name) {
			file := fmt.Sprintf(`package main

import "%s/cmd/server/components/spa"

func init() {
	modes[%q] = spa.Mode(%q, newApp)
}
`, module, name, "web/"+name+"/dist")
			target := "cmd/server/" + strings.ReplaceAll(name, "-", "_") + "_mode.go"
			result[target] = []byte(file)
			continue
		}
		file := fmt.Sprintf(`package main

import (
	"log/slog"

	component "%s/cmd/server/components/%s"
	"%s/internal/conf"
	"github.com/go-kratos/kratos/v3"
)

func init() {
	modes[%q] = func(c *conf.Server, d *conf.Data, logger *slog.Logger) (*kratos.App, func(), error) {
		return component.Build(c, d, logger, newApp)
	}
}
`, module, name, module, name)
		result["cmd/server/"+name+"_mode.go"] = []byte(file)
	}
	return result, nil
}

// generateProtos regenerates descriptors from the renamed sources in a private
// directory. It never executes the generated project's own Makefile.
func generateProtos(dir string, files map[string][]byte, config, api bool) error {
	// A project without proto sources has no API code to generate.
	api = api && hasProtos(filepath.Join(dir, "api"))
	if !config && !api {
		return nil
	}
	if _, present := files["Makefile"]; !present {
		data, err := templateFiles.ReadFile("scaffold/Makefile")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "Makefile"), data, 0644); err != nil {
			return err
		}
	}
	args := []string{}
	var generated []string
	if config {
		args = append(args, "config")
		generated = append(generated, "internal/conf/conf.pb.go")
	}
	if api {
		args = append(args, "api")
	}
	cmd := exec.Command("make", args...)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("generate protobufs (GNU Make, Buf and Go required): %w\n%s", err, output)
	}
	if api {
		// Collect every generated Go stub next to the proto sources.
		err := filepath.WalkDir(filepath.Join(dir, "api"), func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".pb.go") {
				return err
			}
			rel, err := filepath.Rel(dir, name)
			generated = append(generated, filepath.ToSlash(rel))
			return err
		})
		if err != nil {
			return err
		}
		generated = append(generated, "openapi.yaml")
	}
	for _, name := range generated {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		files[name] = data
	}
	return nil
}

// hasProtos reports whether dir contains at least one .proto file.
func hasProtos(dir string) bool {
	found := false
	filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(name, ".proto") {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// envPrefix names the environment variables of an example "none" project after
// its module: upper case, with every character Compose rejects replaced by "_".
func envPrefix(module string) string {
	name := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, strings.ToUpper(path.Base(module)))
	if name[0] >= '0' && name[0] <= '9' {
		name = "_" + name
	}
	return name
}

func writeStage(dir string, files map[string][]byte) error {
	for _, name := range slices.Sorted(maps.Keys(files)) {
		target := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(target, files[name], 0644); err != nil {
			return err
		}
	}
	return nil
}

func pinnedMod(withOAuth2 bool) (*modfile.File, []byte, error) {
	content, err := templateFiles.ReadFile("go.mod")
	if err != nil {
		return nil, nil, err
	}
	mod, err := modfile.Parse("template/go.mod", content, nil)
	if err != nil {
		return nil, nil, err
	}
	if err := mod.DropRequire("golang.org/x/term"); err != nil {
		return nil, nil, err
	}
	if !withOAuth2 {
		for _, name := range oauth2Modules {
			if err := mod.DropRequire(name); err != nil {
				return nil, nil, err
			}
		}
	}
	mod.Cleanup()
	for _, req := range mod.Require {
		if req.Mod.Path == "golang.org/x/sys" {
			req.Indirect = true
		}
	}
	mod.SetRequireSeparateIndirect(mod.Require)
	mod.Cleanup()
	sum, err := templateFiles.ReadFile("go.sum")
	if err == nil && !withOAuth2 {
		var filtered bytes.Buffer
		for line := range bytes.SplitAfterSeq(sum, []byte("\n")) {
			name, _, _ := bytes.Cut(line, []byte(" "))
			if !slices.Contains(oauth2Modules, string(name)) {
				filtered.Write(line)
			}
		}
		sum = filtered.Bytes()
	}
	return mod, sum, err
}
