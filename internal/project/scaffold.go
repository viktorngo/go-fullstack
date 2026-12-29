package project

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	templateModule       = "github.com/viktorngo/go-fullstack"
	openAPIDir           = "internal/openapi"
	openAPIEmbedSource   = openAPIDir + "/openapi.go"
	oauth2Component      = "oauth2"
	oauth2ServerFile     = "internal/server/oauth2.go"
	oauth2ConfigFile     = "configs/oauth2.yaml"
	oauth2DisabledSource = "oauth2-disabled.go"
	agentHarnessSource   = "scaffold/agent-harness"
)

// harnessPaths are the agent harness's files, read from agentHarnessSource and
// copied as they are. Every new project gets them; add and update leave them to
// the project.
var harnessPaths = []string{"CLAUDE.md", ".claude"}

// baseDir holds the example-free project skeleton. A file there sits at its
// logical path (the path a project receives it at, before render's special
// renames); Go files carry a ".tmpl" suffix so the CLI module does not compile
// them. See layerFiles.
const baseDir = "scaffold/base"

// frontendDir holds one directory per SPA framework, laid out like web/ in a
// project; see frontendLayers.
const frontendDir = "scaffold/frontend"

// exampleOverlayDir holds the example as an overlay on baseDir; see
// overlaySource and scaffold/examples/order/README.md.
const exampleOverlayDir = "scaffold/examples/order"

// overlayFiles is the file system the example overlay is read from. It is the
// embedded template; tests swap it for a fake.
var overlayFiles fs.FS = templateFiles

type component struct {
	name, description string
	files             []string
}

var catalog = []component{
	{"rest", "REST API", []string{
		"configs/rest.yaml", oauth2ConfigFile, "deploy/kubernetes/rest.yaml", "internal/server/http.go", "internal/server/http_stream.go", "internal/server/http_test.go", "internal/server/json_codec.go", "internal/server/json_codec_test.go",
		"internal/server/http_error_test.go", "internal/server/validation.go", "internal/server/validation_test.go",
		swaggerFile, openAPIEmbedSource,
	}},
	{"grpc", "gRPC API", []string{
		"configs/grpc.yaml", oauth2ConfigFile, "deploy/kubernetes/grpc.yaml", "internal/server/grpc.go", "internal/server/grpc_test.go", "internal/server/validation.go", "internal/server/validation_test.go",
	}},
	{oauth2Component, "OAuth2 JWT authentication for REST or gRPC", []string{
		oauth2ServerFile, "internal/server/oauth2_test.go", "deploy/kubernetes/oauth2.yaml",
	}},
	{"consumer", "Kafka consumer and outbox relay", []string{
		"configs/consumer.yaml", "deploy/kubernetes/consumer.yaml", "internal/data/order_outbox.go", "internal/data/order_outbox_test.go",
		"internal/data/order_outbox_mysql_test.go", "internal/service/order_event.go",
		"internal/service/order_event_test.go", "internal/server/kafka.go", "internal/transport/kafka",
	}},
	{"worker", "Temporal worker", []string{
		"configs/worker.yaml", "deploy/kubernetes/worker.yaml", "internal/service/order_workflow.go",
		"internal/service/order_workflow_test.go", "internal/server/temporal.go", "internal/transport/temporal",
	}},
	{"cronjob", "One-shot scheduled job", []string{
		"internal/biz/maintenance.go", "internal/biz/order_recovery.go", "internal/biz/order_recovery_test.go", "internal/service/order_cronjob.go", "internal/service/order_cronjob_test.go",
		"configs/order_cronjob.yaml", "deploy/kubernetes/cronjob.yaml",
	}},
	{"frontend-react", "React SPA", nil},
	{"frontend-vue", "Vue SPA", nil},
	{"frontend-vanilla", "Vanilla TypeScript SPA", nil},
}

func isRuntimeComponent(name string) bool {
	return name != oauth2Component
}

func isAPIComponent(name string) bool {
	return name == "rest" || name == "grpc"
}

func validateComponentDependencies(names []string) error {
	if slices.Contains(names, oauth2Component) && !slices.ContainsFunc(names, isAPIComponent) {
		return fmt.Errorf("oauth2 requires the rest or grpc component")
	}
	var frontends []string
	for _, name := range names {
		if isFrontendComponent(name) && !slices.Contains(frontends, name) {
			frontends = append(frontends, name)
		}
	}
	if len(frontends) > 1 {
		return fmt.Errorf("a project has one frontend; choose one of %s", strings.Join(frontends, ", "))
	}
	return nil
}

var oauth2Modules = []string{
	"github.com/MicahParks/keyfunc/v3",
	"github.com/MicahParks/jwkset",
	"github.com/golang-jwt/jwt/v5",
}

// databaseModules returns the modules of the template that a project on database
// does not use.
func databaseModules(database string) []string {
	mysql := []string{"github.com/go-sql-driver/mysql", "filippo.io/edwards25519"}
	postgres := []string{"github.com/jackc/pgx/v5", "github.com/jackc/pgpassfile", "github.com/jackc/pgservicefile", "github.com/jackc/puddle/v2"}
	switch database {
	case DatabaseMySQL:
		return postgres
	case DatabasePostgres:
		return mysql
	}
	return slices.Concat(mysql, postgres, []string{"ariga.io/atlas", "entgo.io/ent", "github.com/XSAM/otelsql", "github.com/go-kratos/aip-go/ents"})
}

// frontendServer is the Go side of every SPA: the server that serves its build.
var frontendServer = []string{"cmd/server/components/spa", "internal/server/spa.go", "internal/server/spa_test.go", "deploy/kubernetes/frontend.yaml"}

// frontendLayers returns the directories the SPA in web/ is read from, in
// increasing priority. The first holds what every framework shares.
func frontendLayers(framework, example string) []string {
	layers := []string{baseDir + "/web"}
	if framework != "" {
		layers = append(layers, frontendDir+"/"+framework)
	}
	if example == exampleOrder {
		layers = append(layers, exampleOverlayDir+"/web")
		if framework != "" {
			layers = append(layers, exampleOverlayDir+"/frontend/"+framework)
		}
	}
	return layers
}

// frontendFiles returns the files of the SPA in web/. The files that need the
// REST API as well are in sourcePaths.
func frontendFiles(framework, example string) []string {
	files := []string{
		"web/package.json", "web/package-lock.json", "web/index.html", "web/vite.config.ts", "web/tsconfig.json",
		"web/eslint.config.mjs",
	}
	if example != exampleNone {
		return append(files, "web/src")
	}
	files = append(files, "web/src/main.test.ts")
	switch framework {
	case "react":
		return append(files, "web/src/main.tsx")
	case "vue":
		return append(files, "web/src/main.ts", "web/src/App.vue")
	default:
		return append(files, "web/src/main.ts")
	}
}

func isFrontendComponent(name string) bool {
	return strings.HasPrefix(name, "frontend-")
}

// frameworkOf returns the framework of the frontend component in names, or "".
func frameworkOf(names []string) string {
	return strings.TrimPrefix(frontendOf(names), "frontend-")
}

// frontendOf returns the frontend component in names, or "".
func frontendOf(names []string) string {
	if i := slices.IndexFunc(names, isFrontendComponent); i >= 0 {
		return names[i]
	}
	return ""
}

// processName is what a runtime component runs as: its server mode, Compose
// service and image target. Every SPA runs as "frontend".
func processName(component string) string {
	if isFrontendComponent(component) {
		return "frontend"
	}
	return component
}

// checkFrontendConflict fails when requested has a frontend other than the
// installed one.
func checkFrontendConflict(installed, requested []string) error {
	current := frontendOf(installed)
	if current == "" {
		return nil
	}
	for _, name := range requested {
		if isFrontendComponent(name) && name != current {
			return fmt.Errorf("%s is already installed and a project has one frontend; %s cannot be added", current, name)
		}
	}
	return nil
}

var base = []string{
	".gitignore", ".dockerignore", "THIRD_PARTY_NOTICES.md", "README.md", "Dockerfile", "Makefile",
	".gitlab-ci.yml", ".go-arch-lint.yml", "internal/archtest",
	"configs/config.yaml", "buf.yaml", "buf.gen.config.yaml",
	"cmd/server/main.go", "cmd/server/main_test.go", "cmd/server/config_test.go", "cmd/server/telemetry.go", "cmd/server/telemetry_test.go", "cmd/server/components/components.go",
	"internal/conf/conf.proto", "internal/server/health.go", "internal/server/health_test.go",
	"deploy/kubernetes/README.md", "deploy/kubernetes/config.yaml", "deploy/observability/alerts.yaml", "deploy/observability/dashboard.json",
}

// migrationFiles returns the Atlas config, the migrate command, the migrations
// and their tests of a project with a database mode. The example has its own
// SQL; without it .gitkeep keeps the empty directory in Git, so that the
// migration image builds before the first migration exists.
func migrationFiles(example, database string) []string {
	files := []string{"atlas.hcl", "cmd/server/migrate.go", "internal/data/migrations_test.go", "internal/data/migrations_" + database + "_test.go", "deploy/kubernetes/migration/job.yaml"}
	if example == exampleNone {
		return append(files, "deploy/migrations/.gitkeep")
	}
	return append(files, "deploy/migrations", "internal/data/migrations_schema_test.go")
}

var exampleFiles = append([]string{
	"buf.lock", "buf.api.yaml", "buf.gen.yaml",
	"api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto",
	"api/order/v1/order_event.proto",
	"configs/order.yaml", "deploy/observability/outbox-alerts.yaml", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go",
	"internal/biz/order_event.go", "internal/biz/payment.go", "internal/biz/payment_test.go",
	"internal/data/data.go", "internal/data/database.go", "internal/data/database_test.go", "internal/data/driver.go", "internal/data/driver_test.go", "internal/data/clients_test.go", "internal/data/outbox_metrics.go",
	"internal/data/ent", "internal/data/transaction.go", "internal/data/order.go",
	"internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go",
	"internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go",
	"internal/data/payment.go", "internal/data/payment_test.go",
	"internal/security",
	callerFile, "internal/service/order.go", "internal/service/order_test.go",
	"internal/service/inventory.go", "internal/service/inventory_test.go",
	// The example's ProviderSets, and the Temporal client the order
	// workflow signaler of every API mode needs.
	"internal/biz/biz.go", "internal/biz/transaction.go", "internal/data/providers.go", "internal/data/temporal.go", "internal/service/service.go",
}, observabilityFiles...)

// exampleAPIFiles are the example files of the API modes: the caller middleware
// needs OAuth2Authorizer, which only an API mode has.
var exampleAPIFiles = []string{"internal/server/caller.go", "internal/server/caller_test.go"}

// callerFile is the authenticated caller handlers read from the context. The
// example's copy, which every mode with its services needs, is in exampleFiles.
const callerFile = "internal/service/caller.go"

// exampleOAuth2Test is the order API fixture of the OAuth2 scope tests.
const exampleOAuth2Test = "internal/server/order_test.go"

// observabilityFiles measure the operations of every mode; example "none"
// also gives them to a project whose only mode is the cronjob.
var observabilityFiles = []string{
	"internal/observability/job.go", "internal/observability/job_test.go",
	"internal/observability/operation.go", "internal/observability/operation_test.go",
	"internal/observability/public_error.go", "internal/observability/public_error_test.go",
}

// noneSharedFiles are the shared infrastructure files that example "none" keeps
// when a runtime component needs storage, observability or the server wiring.
// baseDir holds their example-free form; example "order" takes data.go and
// operation.go from the overlay and its own ProviderSets from exampleFiles.
var noneSharedFiles = append([]string{
	"internal/biz/biz.go", "internal/data/data.go", "internal/data/clients_test.go", "internal/data/providers.go", "internal/data/temporal.go",
	"api/.gitkeep",
	"internal/security", "internal/service/service.go",
}, observabilityFiles...)

// databaseSharedFiles are the files that example "none" keeps besides noneSharedFiles
// and migrationFiles when the project has a database.
var databaseSharedFiles = []string{
	"configs/database.yaml", "internal/biz/transaction.go",
	"internal/data/database.go", "internal/data/database_test.go",
	"internal/data/driver.go", "internal/data/driver_test.go",
	"internal/data/transaction.go", "internal/data/transaction_test.go",
}

// apiTests are the API tests that need more than one component: the OAuth2
// scope tables need oauth2 and the transport they guard, and the trace test
// needs grpc. baseDir holds fake-service versions that example "none" receives;
// the order overlay replaces them with the Order scope table and a trace test
// that runs CreateOrder over gRPC into the outbox.
func apiTests(names []string) []string {
	var files []string
	if slices.Contains(names, "grpc") {
		files = append(files, "cmd/server/grpc_trace_test.go")
	}
	if slices.Contains(names, oauth2Component) {
		if slices.Contains(names, "grpc") {
			files = append(files, "internal/server/oauth2_grpc_test.go")
		}
		if slices.Contains(names, "rest") {
			files = append(files, "internal/server/oauth2_http_test.go")
		}
	}
	return files
}

// isExamplePath reports whether a template path belongs to the order example,
// so example "none" drops it from a component's file list. No skeleton path
// contains the word.
func isExamplePath(name string) bool {
	return strings.Contains(strings.ToLower(name), "order")
}

// skeletonOnlyFiles are component files that only example "none" uses: the
// order example's cronjob runs its own job and never builds the skeleton's
// placeholder usecase.
var skeletonOnlyFiles = []string{"internal/biz/maintenance.go"}

func isSkeletonOnlyPath(name string) bool {
	return slices.Contains(skeletonOnlyFiles, name)
}

func sourcePaths(names []string, example, database string) []string {
	withExample := example != exampleNone
	var files []string
	needsExample := false
	for _, item := range catalog {
		if !slices.Contains(names, item.name) {
			continue
		}
		if withExample {
			files = append(files, slices.DeleteFunc(slices.Clone(item.files), isSkeletonOnlyPath)...)
		} else {
			files = append(files, slices.DeleteFunc(slices.Clone(item.files), isExamplePath)...)
		}
		if !isRuntimeComponent(item.name) {
			continue
		}
		if isFrontendComponent(item.name) {
			continue
		}
		files = append(files, "cmd/server/components/"+item.name)
		switch item.name {
		case "consumer", "worker", "rest", "grpc":
			needsExample = true
		case "cronjob":
			// The example's job expires stale orders, so it needs the order
			// data layer; the skeleton's placeholder job is only measured.
			if withExample {
				needsExample = true
			} else {
				files = append(files, observabilityFiles...)
			}
		}
	}
	if needsExample && withExample {
		files = append(files, exampleFiles...)
		files = append(files, migrationFiles(example, database)...)
	}
	files = append(files, apiTests(names)...)
	hasAPI, hasOAuth2 := slices.ContainsFunc(names, isAPIComponent), slices.Contains(names, oauth2Component)
	if hasAPI && !hasOAuth2 {
		files = append(files, oauth2DisabledSource)
	}
	if hasAPI && withExample {
		files = append(files, exampleAPIFiles...)
		if hasOAuth2 {
			files = append(files, exampleOAuth2Test)
		}
	}
	if hasAPI && !withExample {
		// oauth2.go sets the caller; handlers may read it before OAuth2 is added.
		files = append(files, callerFile)
	}
	if needsExample && !withExample {
		files = append(files, noneSharedFiles...)
		if database != DatabaseNone {
			files = append(files, databaseSharedFiles...)
			files = append(files, migrationFiles(example, database)...)
		}
	}
	if framework := frameworkOf(names); framework != "" {
		files = append(files, frontendServer...)
		files = append(files, frontendFiles(framework, example)...)
		if withExample {
			files = append(files, ".github/workflows/frontend-contract.yml")
		}
		if slices.Contains(names, "rest") {
			// "make client-ts" reads it.
			files = append(files, "web/openapi-ts.config.mjs")
			// The SDK it generates imports config.ts; the example has it in web/src.
			if !withExample {
				files = append(files, "web/src/api/config.ts")
			}
		}
	}
	return files
}

// sourceFiles reads the template files of one logical source path (a file or a
// directory), keyed by their logical path. The harnessPaths are read from
// agentHarnessSource and web/ from frontendLayers; every other source comes from
// baseDir with the layer of the database merged on top. For example "order"
// overlaySource is merged last.
func sourceFiles(source, framework, example, database string) (map[string][]byte, error) {
	if slices.Contains(harnessPaths, source) {
		return layerFiles(templateFiles, agentHarnessSource, source, false)
	}
	if strings.HasPrefix(source, "web/") {
		return webFiles(source, framework, example)
	}
	files, err := layerFiles(templateFiles, baseDir, source, false)
	if err != nil {
		return nil, err
	}
	if database != "" {
		layer, err := layerFiles(templateFiles, databaseDir+"/"+database, source, false)
		if err != nil {
			return nil, err
		}
		maps.Copy(files, layer)
	}
	if example == exampleOrder {
		overlay, err := overlaySource(source)
		if err != nil {
			return nil, err
		}
		maps.Copy(files, overlay)
	}
	if len(files) == 0 {
		// No layer has this source.
		return nil, &fs.PathError{Op: "open", Path: baseDir + "/" + source, Err: fs.ErrNotExist}
	}
	return files, nil
}

// webFiles reads one logical source path under web/ from the frontend layers. A
// file in a later layer replaces the one at the same path in an earlier layer.
func webFiles(source, framework, example string) (map[string][]byte, error) {
	files := make(map[string][]byte)
	for _, dir := range frontendLayers(framework, example) {
		fsys := fs.FS(templateFiles)
		if strings.HasPrefix(dir, exampleOverlayDir+"/") {
			fsys = overlayFiles
		}
		layer, err := layerFiles(fsys, dir, strings.TrimPrefix(source, "web/"), false)
		if err != nil {
			return nil, err
		}
		for name, content := range layer {
			files["web/"+name] = content
		}
	}
	if len(files) == 0 {
		return nil, &fs.PathError{Op: "open", Path: source, Err: fs.ErrNotExist}
	}
	return files, nil
}

// readBase returns the baseDir file at a logical path, as render reads it.
func readBase(logical string) ([]byte, error) {
	files, err := layerFiles(templateFiles, baseDir, logical, false)
	if err != nil {
		return nil, err
	}
	content, ok := files[logical]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: baseDir + "/" + logical, Err: fs.ErrNotExist}
	}
	return content, nil
}

// overlaySource returns the example overlay files for one logical source path,
// keyed by the logical path they replace or add, so render treats them exactly
// like baseDir files. Only selected sources are passed in, so component gating
// carries over to the overlay. The disabled OAuth2 stub never takes an overlay.
// exampleOverlayDir+"/README.md" documents the overlay and is never rendered; a
// project README override is README.md.tmpl.
func overlaySource(source string) (map[string][]byte, error) {
	if source == oauth2DisabledSource {
		return nil, nil
	}
	return layerFiles(overlayFiles, exampleOverlayDir, source, true)
}

// layerFiles reads the files of one logical source path from a template
// layer rooted at dir (such as baseDir), keyed by their path in the layer. The
// layer holds either that file, a directory of that name, or the file with a
// ".tmpl" suffix, which is stripped from the target name (x.go.tmpl -> x.go);
// keeping both x and x.tmpl is an error. A missing source yields no files.
// With skipReadme, dir+"/README.md" is layer documentation and never read.
func layerFiles(fsys fs.FS, dir, logical string, skipReadme bool) (map[string][]byte, error) {
	files := make(map[string][]byte)
	add := func(name string) error {
		rel := strings.TrimPrefix(name, dir+"/")
		if skipReadme && rel == "README.md" {
			return nil
		}
		plain := strings.TrimSuffix(rel, ".tmpl")
		if _, dup := files[plain]; dup {
			return fmt.Errorf("template layer %s: both %s and %s.tmpl exist", dir, plain, plain)
		}
		content, err := fs.ReadFile(fsys, name)
		files[plain] = content
		return err
	}
	for _, candidate := range []string{dir + "/" + logical, dir + "/" + logical + ".tmpl"} {
		err := fs.WalkDir(fsys, candidate, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			if name != candidate && !strings.HasPrefix(name, dir+"/"+logical+"/") {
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

func render(files, names []string, module, example, database string) (map[string][]byte, error) {
	result := make(map[string][]byte)
	for _, source := range files {
		contents, err := sourceFiles(source, frameworkOf(names), example, database)
		if err != nil {
			return nil, err
		}
		if slices.Contains(harnessPaths, source) {
			maps.Copy(result, contents)
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(contents)) {
			target := name
			if name == oauth2DisabledSource {
				target = oauth2ServerFile
			}
			content, err := selectDatabase(contents[name], database)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			// baseDir files are the example-free skeleton and name the service
			// with tokens; order overlay files carry none.
			content = bytes.ReplaceAll(content, []byte(`"{{SERVICE_NAME}}"`), []byte(strconv.Quote(path.Base(module))))
			content = bytes.ReplaceAll(content, []byte("{{SERVICE_NAME}}"), []byte(path.Base(module)))
			content = bytes.ReplaceAll(content, []byte("{{ENV_PREFIX}}"), []byte(envPrefix(module)))
			content = bytes.ReplaceAll(content, []byte("{{KUBE_NAME}}"), []byte(kubeName(module)))
			content = bytes.ReplaceAll(content, []byte("{{METRIC_PREFIX}}"), []byte(metricPrefix(example)))
			switch {
			// Keep the OpenAPI files at the generated project's root for compatibility.
			case name == openAPIEmbedSource:
				target = openAPIEmbed
				content = bytes.Replace(content, []byte("package openapi"), []byte("package boilerplate"), 1)
			case target == "buf.gen.yaml":
				content = bytes.Replace(content, []byte("out: "+openAPIDir+"\n"), []byte("out: .\n"), 1)
			case target == ".github/workflows/frontend-contract.yml":
				content = bytes.ReplaceAll(content, []byte(openAPIDir+"/openapi.yaml"), []byte("openapi.yaml"))
			case target == "README.md":
				content = bytes.ReplaceAll(content, []byte("{{MODULE}}"), []byte(module))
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
	for _, name := range names {
		if !isRuntimeComponent(name) {
			continue
		}
		if isFrontendComponent(name) {
			file := fmt.Sprintf(`package main

import "%s/cmd/server/components/spa"

func init() {
	modes[%q] = spa.Mode("web/dist", newApp)
}
`, module, processName(name))
			result["cmd/server/"+processName(name)+"_mode.go"] = []byte(file)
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
	if err := formatGo(result); err != nil {
		return nil, err
	}
	return result, nil
}

// formatGo gofmt-formats every rendered Go file. Rewriting the template
// module changes import paths, so the sorted import order of the template no
// longer holds for another module; formatting restores the order gofmt and
// Wire produce, so `make generate` in a new project rewrites nothing.
func formatGo(files map[string][]byte) error {
	for name, content := range files {
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		formatted, err := format.Source(content)
		if err != nil {
			return fmt.Errorf("format %s: %w", name, err)
		}
		files[name] = formatted
	}
	return nil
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
		data, err := readBase("Makefile")
		if err != nil {
			return err
		}
		if data, err = selectDatabase(data, DatabaseNone); err != nil {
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

var notKubeName = regexp.MustCompile("[^a-z0-9]+")

// kubeName names the Kubernetes objects and images of a project after its
// module: lower case letters, digits and single dashes, starting with a letter,
// and short enough for a component and a generated suffix.
func kubeName(module string) string {
	name := strings.Trim(notKubeName.ReplaceAllString(strings.ToLower(path.Base(module)), "-"), "-")
	if name == "" || name[0] <= '9' {
		name = strings.TrimSuffix("app-"+name, "-")
	}
	return strings.TrimRight(name[:min(len(name), 40)], "-")
}

// metricPrefix starts the Prometheus names of the metrics the project declares:
// the instruments of the order example are named order.*.
func metricPrefix(example string) string {
	if example == exampleNone {
		return ""
	}
	return example + "_"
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

// Pins are the go.mod and go.sum every generated project's dependencies start
// from: the CLI module's own, embedded by the root main.go (go:embed cannot
// reach the module root from here). internal/tools/tools.go keeps them
// complete for the code under scaffold/.
type Pins struct {
	GoMod, GoSum []byte
}

// pinnedMod returns the pins of a project: those of the template without the
// modules only the CLI, OAuth2 or another database needs.
func pinnedMod(pins Pins, withOAuth2 bool, database string) (*modfile.File, []byte, error) {
	mod, err := modfile.Parse("template/go.mod", pins.GoMod, nil)
	if err != nil {
		return nil, nil, err
	}
	if err := mod.DropRequire("golang.org/x/term"); err != nil {
		return nil, nil, err
	}
	unused := databaseModules(database)
	if !withOAuth2 {
		unused = append(unused, oauth2Modules...)
	}
	for _, name := range unused {
		if err := mod.DropRequire(name); err != nil {
			return nil, nil, err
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
	var sum bytes.Buffer
	for line := range bytes.SplitAfterSeq(pins.GoSum, []byte("\n")) {
		name, _, _ := bytes.Cut(line, []byte(" "))
		if !slices.Contains(unused, string(name)) {
			sum.Write(line)
		}
	}
	return mod, sum.Bytes(), nil
}
