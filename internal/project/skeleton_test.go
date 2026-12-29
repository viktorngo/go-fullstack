package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/semver"
)

// allowExampleUnder is the only place a none project may mention the order
// example: the harness reference examples and the guides that point at them.
// Matching is by path prefix from the project root, so the same names
// elsewhere do not count.
var allowExampleUnder = []string{
	".claude/agent-harness/references/examples/",
	".claude/agent-harness/references/add-a-resource.md",
	".claude/agent-harness/references/pattern-map.md",
}

// npmIntegrity matches the checksum of a package in an npm lock file. It is
// random base64, so it can contain "todo" by chance.
var npmIntegrity = regexp.MustCompile(`"integrity": "sha\d+-[A-Za-z0-9+/=]+"`)

// mentionsTodo reports whether text names the removed Todo example.
func mentionsTodo(text string) bool {
	return strings.Contains(strings.ToLower(npmIntegrity.ReplaceAllString(text, "")), "todo")
}

func TestMentionsTodoSkipsOnlyChecksums(t *testing.T) {
	for text, want := range map[string]bool{
		`"integrity": "sha512-wtF8fVtodOhD/V=="`:                            false,
		`"node_modules/todo-sdk": {"integrity": "sha512-wtF8fVtodOhD/V=="}`: true,
		`"resolved": "https://registry.npmjs.org/todo/-/todo-1.tgz"`:        true,
		`"integrity": "sha512-AAAA==", "name": "Todo"`:                      true,
	} {
		if got := mentionsTodo(text); got != want {
			t.Errorf("mentionsTodo(%s) = %v, want %v", text, got, want)
		}
	}
}

// mentionsExample reports whether text names the example: the removed Todo
// example or the order example's domain (orderDomain).
func mentionsExample(text string) bool {
	return mentionsTodo(text) || orderDomain.MatchString(text)
}

var skeletonComponents = []string{"rest", "grpc", "consumer", "worker", "cronjob", "oauth2"}

func newSkeleton(t *testing.T) string {
	t.Helper()
	return newDatabaseSkeleton(t, DatabaseMySQL)
}

// newDatabaseSkeleton generates a none project with every backend component on
// database.
func newDatabaseSkeleton(t *testing.T, database string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "skeleton")
	if err := newProject(testPins, dir, "example.com/skeleton", skeletonComponents, "none", database); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSkeletonBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a generated project")
	}
	dir := newSkeleton(t)
	for _, args := range [][]string{{"mod", "tidy"}, {"build", "./..."}, {"vet", "./..."}} {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, output)
		}
	}
}

// TestOrderProjectTests: the tests that an Order project ships pass, the ones it
// shares with the skeleton included.
func TestOrderProjectTests(t *testing.T) {
	if testing.Short() {
		t.Skip("tests a generated project")
	}
	dir := filepath.Join(t.TempDir(), "order")
	if err := newProject(testPins, dir, "example.com/order", skeletonComponents, exampleOrder, ""); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go test: %v\n%s", err, output)
	}
}

var frontendNames = []string{"frontend-react", "frontend-vue", "frontend-vanilla"}

// newFrontendSkeleton generates a none project with the given SPA. It is kept apart from
// skeletonComponents so the Go build tests do not carry the web/ tree.
func newFrontendSkeleton(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "skeleton")
	if err := newProject(testPins, dir, "example.com/skeleton", []string{"rest", name}, "none", ""); err != nil {
		t.Fatal(err)
	}
	return dir
}

// exampleMentions lists the paths under dir whose name or content mentions
// the example (mentionsExample), outside allowExampleUnder.
func exampleMentions(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, name)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if rel == ".git" || strings.HasPrefix(rel, ".boilerplate.lock") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		for _, allowed := range allowExampleUnder {
			if strings.HasPrefix(rel, allowed) {
				return nil
			}
		}
		if mentionsExample(rel) {
			found = append(found, rel+" (name)")
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		content, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if mentionsExample(string(content)) {
			found = append(found, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// TestSkeletonHasNoExample scans the whole generated tree, web/ included
// (names, contents and lock files), for the backend components and for every
// SPA.
func TestSkeletonHasNoExample(t *testing.T) {
	dirs := map[string]string{"backend": newSkeleton(t)}
	for _, name := range frontendNames {
		dirs[name] = newFrontendSkeleton(t, name)
	}
	for name, dir := range dirs {
		if found := exampleMentions(t, dir); len(found) > 0 {
			t.Errorf("%s skeleton still mentions the example:\n%s", name, strings.Join(found, "\n"))
		}
	}
}

// TestGeneratedProjectLicense checks that a project gets the MIT notice of the
// template code, in step with the root LICENSE, but no LICENSE of its own: its
// owner chooses that.
func TestGeneratedProjectLicense(t *testing.T) {
	license, err := os.ReadFile(repoPath("LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []string{exampleNone, exampleOrder} {
		files, err := render(base, []string{"rest"}, "example.com/service", example, DatabaseMySQL)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := files["LICENSE"]; ok {
			t.Errorf("example %s: the project gets a LICENSE", example)
		}
		if !strings.Contains(string(files["THIRD_PARTY_NOTICES.md"]), strings.TrimSpace(string(license))) {
			t.Errorf("example %s: THIRD_PARTY_NOTICES.md does not hold the root LICENSE text", example)
		}
	}
}

// rootTreeDirs are the directories that make up the example-free skeleton and
// must not mention the example's domain.
var rootTreeDirs = []string{baseDir, databaseDir, frontendDir}

// rootTodoExempt lists the tracked files under rootTreeDirs allowed to mention
// todo. The only one is a template: baseDir/compose.yaml, the Compose model
// written with the placeholder "todo", which renderComposeFor never copies
// verbatim (it picks services and renames the placeholder: to the module
// prefix for example none, to order for example order;
// TestSkeletonComposeAndCI and TestComposeOrderPrefix check the result).
// Never add Go code or another template source here.
var rootTodoExempt = []string{
	baseDir + "/compose.yaml",
}

// orderDomain matches the Order example's domain vocabulary: the capitalised
// word and identifiers built on it, the plural, order_, order- and order.
// names (order.events). The plain English word "order" (as in "offset order")
// does not match.
var orderDomain = regexp.MustCompile(`\bOrders?\b|\bOrder[A-Z]\w*|\bORDER_|\borders\b|\border[._-]\w+|/orders?\b|(?i:inventory)`)

// rootTreeMentions scans the tracked files (git ls-files) of rootTreeDirs
// rather than a generated project, so a file added to baseDir fails even when
// no component selects it or the embed list misses it. It returns the files
// that match and the exempt files that do not.
func rootTreeMentions(t *testing.T, mentions func(string) bool, exempt []string) (found, staleExempt []string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	cmd := exec.Command(git, append([]string{"ls-files", "-z", "--"}, rootTreeDirs...)...)
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		t.Skipf("not a git checkout: %v", err)
	}
	for _, name := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if name == "" {
			continue
		}
		content, err := os.ReadFile(repoPath(name))
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted in the working tree, not yet staged
		}
		if err != nil {
			t.Fatal(err)
		}
		hit := mentions(name) || mentions(string(content))
		switch isExempt := slices.Contains(exempt, name); {
		case hit && !isExempt:
			found = append(found, name)
		case !hit && isExempt:
			staleExempt = append(staleExempt, name)
		}
	}
	return found, staleExempt
}

// TestRootTreeHasNoTodo keeps the removed Todo example out of the
// example-free skeleton.
func TestRootTreeHasNoTodo(t *testing.T) {
	found, staleExempt := rootTreeMentions(t, mentionsTodo, rootTodoExempt)
	if len(found) > 0 {
		t.Errorf("skeleton files mention todo:\n%s", strings.Join(found, "\n"))
	}
	if len(staleExempt) > 0 {
		t.Errorf("rootTodoExempt lists files that no longer mention todo; drop them:\n%s", strings.Join(staleExempt, "\n"))
	}
}

// TestRootTreeHasNoOrder is the same guard for the Order example: baseDir is
// the example-free skeleton, and every Order file lives under exampleOverlayDir.
func TestRootTreeHasNoOrder(t *testing.T) {
	found, _ := rootTreeMentions(t, orderDomain.MatchString, nil)
	if len(found) > 0 {
		t.Errorf("skeleton files mention order; move them to %s:\n%s", exampleOverlayDir, strings.Join(found, "\n"))
	}
}

// TestOrderDomainPattern pins what the Order guard flags and what it lets
// through, so it cannot silently go blind or start flagging English.
func TestOrderDomainPattern(t *testing.T) {
	for text, want := range map[string]bool{
		"OrderService": true, "Order": true, "api/order/v1": true, "/v1/orders/create": true,
		"order_id": true, "ORDER_HTTP_PORT": true, "InventoryItem": true, "orders": true,
		"order.events": true, "order.events.dlq": true, "in order. Then": false,
		"offset order": false, "checklist order.": false, "recorder": false, "border": false,
		"Preorder": false, "reorder": false, "ordering": false,
	} {
		if got := orderDomain.MatchString(text); got != want {
			t.Errorf("orderDomain.MatchString(%q) = %v, want %v", text, got, want)
		}
	}
}

// TestExampleExemptionIsLimitedToHarnessExamples proves the scan exempts only
// the harness examples and guides: an example mention anywhere else, including
// look-alike paths and other harness files, is still reported.
func TestExampleExemptionIsLimitedToHarnessExamples(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("an OrderService mention"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{
		".claude/agent-harness/references/examples/order/internal/biz/order.go.txt",
		".claude/agent-harness/references/add-a-resource.md",
		".claude/agent-harness/references/pattern-map.md",
	} {
		write(rel)
	}
	if found := exampleMentions(t, dir); len(found) != 0 {
		t.Fatalf("exempt paths were reported: %v", found)
	}
	for _, rel := range []string{
		".claude/agent-harness/references/kratos-ddd.md",
		".claude/skills/project-change/SKILL.md",
		".claude/agent-harness/references/testing.md",
		".claude/skills/write-plan/SKILL.md",
		"internal/references/examples/notes.md",
		"docs/references/add-a-resource.md",
		".claude/agent-harness/references/other/add-a-resource.md",
	} {
		sub := t.TempDir()
		path := filepath.Join(sub, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("an OrderService mention"), 0o644); err != nil {
			t.Fatal(err)
		}
		if found := exampleMentions(t, sub); len(found) != 1 {
			t.Errorf("%s: want exactly one mention reported, got %v", rel, found)
		}
	}
}

// TestHarnessExamplesShipInEveryProject proves the none skeleton receives the
// order reference examples (they live in the harness of every project).
func TestHarnessExamplesShipInEveryProject(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "p")
	if err := newProject(testPins, dir, "example.com/skeleton", skeletonComponents, "none", ""); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		".claude/agent-harness/references/examples/order/internal/biz/order.go.txt",
		".claude/agent-harness/references/add-a-resource.md",
		".claude/agent-harness/references/pattern-map.md",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("none project is missing %s: %v", rel, err)
		}
	}
}

func runIn(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, output)
	}
	return string(output)
}

func TestSkeletonMakeAPIWithoutProto(t *testing.T) {
	dir := newSkeleton(t)
	if _, err := os.Stat(filepath.Join(dir, "api", ".gitkeep")); err != nil {
		t.Fatalf("api/.gitkeep is missing: %v", err)
	}
	runIn(t, dir, "make", "api")
}

// TestSkeletonMakeAll proves the empty ent-free skeleton survives the
// regeneration entry point a user runs after any change.
func TestSkeletonMakeAll(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go mod tidy and go generate in a generated project")
	}
	dir := newSkeleton(t)
	runIn(t, dir, "make", "all")
	if _, err := os.Stat(filepath.Join(dir, "internal", "data", "ent")); err == nil {
		t.Fatal("skeleton must not ship internal/data/ent")
	}
}

func TestSkeletonComposeAndCI(t *testing.T) {
	dir := newSkeleton(t)
	for _, name := range []string{"compose.yaml", "compose.boilerplate.yaml", ".gitlab-ci.yml", "README.md", "Dockerfile", "Makefile"} {
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(content)), "todo") {
			t.Errorf("%s still mentions todo", name)
		}
	}
	ci, _ := os.ReadFile(filepath.Join(dir, ".gitlab-ci.yml"))
	if orderDomain.Match(ci) {
		t.Error(".gitlab-ci.yml still mentions the order example")
	}
	compose, _ := os.ReadFile(filepath.Join(dir, "compose.boilerplate.yaml"))
	for _, unwanted := range []string{"order.events", "TODO_"} {
		if strings.Contains(string(compose), unwanted) {
			t.Errorf("compose.boilerplate.yaml contains %q", unwanted)
		}
	}
	if !strings.Contains(string(compose), "  migrate:") {
		t.Error("compose.boilerplate.yaml has no migrate job")
	}
	if !strings.Contains(string(compose), "${SKELETON_HTTP_PORT:-8000}") {
		t.Error("compose.boilerplate.yaml does not name variables after the module")
	}
	dockerfile, _ := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	if !strings.Contains(string(dockerfile), "FROM runtime AS migration") {
		t.Error("Dockerfile has no migration stage for the migrate job")
	}
}

// TestSkeletonShippedConfigTest checks that every project carries the test that
// loads its real configs/, and that the test rejects a value the process would
// panic on at startup.
func TestSkeletonShippedConfigTest(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test in a generated project")
	}
	for _, tc := range []struct {
		example string
		names   []string
	}{
		{exampleNone, skeletonComponents},
		{exampleNone, []string{"frontend-vanilla"}},
		{exampleOrder, []string{"rest", "worker"}},
	} {
		t.Run(tc.example+" "+strings.Join(tc.names, ","), func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "skeleton")
			if err := newProject(testPins, dir, "example.com/skeleton", tc.names, tc.example, ""); err != nil {
				t.Fatal(err)
			}
			run := func() (string, error) {
				cmd := exec.Command("go", "test", "-count=1", "-v", "-run", "^TestLoadShippedConfig$", "./cmd/server")
				cmd.Dir = dir
				output, err := cmd.CombinedOutput()
				return string(output), err
			}
			if output, err := run(); err != nil || !strings.Contains(output, "--- PASS: TestLoadShippedConfig") {
				t.Fatalf("shipped configs: %v\n%s", err, output)
			}
			// protojson reads durations in seconds only.
			bad := []byte("server:\n  stop_timeout: 24h\n")
			if err := os.WriteFile(filepath.Join(dir, "configs", "config.yaml"), bad, 0644); err != nil {
				t.Fatal(err)
			}
			if output, err := run(); err == nil || !strings.Contains(output, "--- FAIL: TestLoadShippedConfig") {
				t.Fatalf("the test accepted stop_timeout: 24h: %v\n%s", err, output)
			}
		})
	}
}

func TestEnvPrefix(t *testing.T) {
	for module, want := range map[string]string{
		"example.com/skeleton": "SKELETON", "example.com/my-service.v2": "MY_SERVICE_V2", "example.com/2fa": "_2FA",
	} {
		if got := envPrefix(module); got != want {
			t.Errorf("envPrefix(%q) = %q, want %q", module, got, want)
		}
	}
}

const configProbe = `package conf_test

import (
	"encoding/json"
	"testing"

	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/file"
	"google.golang.org/protobuf/encoding/protojson"

	"%s/internal/conf"
)

// TestConfigsMatchProto loads the generated configs the way cmd/server does and
// rejects any key that conf.proto does not declare.
func TestConfigsMatchProto(t *testing.T) {
	c := config.New(config.WithSource(file.NewSource("../../configs")))
	if err := c.Load(); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := c.Scan(&raw); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	var bc conf.Bootstrap
	if err := protojson.Unmarshal(data, &bc); err != nil {
		t.Fatalf("configs do not match conf.proto: %%v", err)
	}
	if bc.GetServer().GetKafka().GetGroup() == "" || bc.GetServer().GetTemporal().GetTaskQueue() == "" {
		t.Fatalf("expected consumer group and task queue defaults, got %%v", &bc)
	}
}
`

func TestSkeletonConfigsParse(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a generated project")
	}
	dir := newSkeleton(t)
	for _, name := range []string{"consumer.yaml", "worker.yaml"} {
		content, err := os.ReadFile(filepath.Join(dir, "configs", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"todo", "reminder_delay"} {
			if bytes.Contains(bytes.ToLower(content), []byte(banned)) {
				t.Errorf("configs/%s contains %q", name, banned)
			}
		}
	}
	probe := []byte(strings.Replace(configProbe, "%s", "example.com/skeleton", 1))
	probe = bytes.ReplaceAll(probe, []byte("%%"), []byte("%"))
	if err := os.WriteFile(filepath.Join(dir, "internal", "conf", "probe_test.go"), probe, 0644); err != nil {
		t.Fatal(err)
	}
	runIn(t, dir, "go", "mod", "tidy")
	runIn(t, dir, "go", "test", "-count=1", "./internal/conf")
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestFrontendSkeleton(t *testing.T) {
	for _, name := range frontendNames {
		t.Run(name, func(t *testing.T) {
			dir := newFrontendSkeleton(t, name)
			if found := exampleMentions(t, dir); len(found) > 0 {
				t.Fatalf("project mentions the example:\n%s", strings.Join(found, "\n"))
			}
			for _, file := range []string{"web/package.json", "web/package-lock.json"} {
				if !strings.Contains(readFile(t, dir, file), `"name": "web"`) {
					t.Errorf("%s is not named web", file)
				}
			}
			err := filepath.WalkDir(filepath.Join(dir, "web", "src"), func(file string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				content, err := os.ReadFile(file)
				if err != nil {
					return err
				}
				banned := []string{"todos", "list-page", "clients/typescript"}
				if !strings.HasPrefix(file, filepath.Join(dir, "web", "src", "api")+string(filepath.Separator)) {
					banned = append(banned, "fetch(")
				}
				for _, word := range banned {
					if strings.Contains(string(content), word) {
						t.Errorf("%s mentions %q", file, word)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(readFile(t, dir, "web/index.html"), "skeleton") {
				t.Error("index.html does not show the project name")
			}
			for _, missing := range []string{"web/src/order.css", "web/src/lib", "web/src/pages", "web/src/api/orders.ts", "web/src/api/generated", ".github/workflows/frontend-contract.yml"} {
				if _, err := os.Stat(filepath.Join(dir, missing)); err == nil {
					t.Errorf("%s must not exist in a none project", missing)
				}
			}
			if strings.Contains(readFile(t, dir, "internal/server/spa.go"), "FRONTEND_TODO_API") {
				t.Error("spa.go still reads FRONTEND_TODO_API")
			}
			compose := readFile(t, dir, "compose.boilerplate.yaml")
			if strings.Contains(compose, "FRONTEND_TODO_API") || !strings.Contains(compose, "FRONTEND_API") {
				t.Errorf("compose.boilerplate.yaml has the wrong frontend API variable:\n%s", compose)
			}
			// Every path the Dockerfile copies for this SPA must exist.
			for _, line := range strings.Split(readFile(t, dir, "Dockerfile"), "\n") {
				if !strings.HasPrefix(line, "COPY ") || strings.Contains(line, "--from=") {
					continue
				}
				for _, field := range strings.Fields(line)[1:] {
					if !strings.HasPrefix(field, "web/") {
						continue
					}
					if _, err := os.Stat(filepath.Join(dir, field)); err != nil {
						t.Errorf("Dockerfile copies %s, which does not exist", field)
					}
				}
			}
			if testing.Short() {
				t.Skip("npm needs the network")
			}
			runIn(t, dir, "npm", "--prefix", "web", "ci", "--no-audit", "--no-fund")
			runIn(t, dir, "npm", "--prefix", "web", "test")
			runIn(t, dir, "npm", "--prefix", "web", "run", "build")
			if _, err := os.Stat(filepath.Join(dir, "web", "dist", "index.html")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestFrontendLocksArePatched checks that no framework's lock resolves a build,
// lint or SDK tool below its patched release on the same major version.
func TestFrontendLocksArePatched(t *testing.T) {
	patched := map[string]string{"cross-spawn": "v7.1.2", "js-yaml": "v4.3.3", "semver": "v7.8.6"}
	for _, name := range frontendNames {
		framework := strings.TrimPrefix(name, "frontend-")
		t.Run(framework, func(t *testing.T) {
			content, err := templateFiles.ReadFile(frontendDir + "/" + framework + "/package-lock.json")
			if err != nil {
				t.Fatal(err)
			}
			var lock struct {
				Packages map[string]struct{ Version string }
			}
			if err := json.Unmarshal(content, &lock); err != nil {
				t.Fatal(err)
			}
			found := map[string]bool{}
			for location, entry := range lock.Packages {
				_, dependency, _ := strings.CutLast(location, "node_modules/")
				floor, ok := patched[dependency]
				if !ok {
					continue
				}
				found[dependency] = true
				version := "v" + entry.Version
				if semver.Major(version) == semver.Major(floor) && semver.Compare(version, floor) < 0 {
					t.Errorf("%s is %s, want %s or later", location, entry.Version, floor[1:])
				}
			}
			if len(found) != len(patched) {
				t.Errorf("lock resolves only %v of %v", found, patched)
			}
		})
	}
}

// TestGoSkipsFrontendDependencies checks that the Go packages some npm
// dependencies ship are not part of a project's module, whether the frontend
// came with "new" or with "add".
func TestGoSkipsFrontendDependencies(t *testing.T) {
	check := func(t *testing.T, dir string) {
		t.Helper()
		const source = "web/node_modules/x/x.go"
		if err := os.MkdirAll(filepath.Join(dir, path.Dir(source)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, source), []byte("package x\n"), 0644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("go", "list", "-e", "./...")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOWORK=off")
		output, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list: %v", err)
		}
		if strings.Contains(string(output), "node_modules") {
			t.Errorf("go list includes web/node_modules:\n%s", output)
		}
		if got := strings.Count(readFile(t, dir, "go.mod"), "ignore ./web/node_modules"); got != 1 {
			t.Errorf("go.mod ignores web/node_modules %d times, want 1", got)
		}
	}
	for _, c := range []struct {
		name       string
		components []string
		add        string
	}{
		{"new with a frontend", []string{"rest", "frontend-react"}, ""},
		{"add a frontend", []string{"rest"}, "frontend-vue"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "service")
			if err := newProject(testPins, dir, "example.com/service", c.components, exampleNone, ""); err != nil {
				t.Fatal(err)
			}
			if c.add != "" {
				root, err := os.OpenRoot(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				if _, err := addComponents(testPins, root, io.Discard, []string{c.add}, ""); err != nil {
					t.Fatal(err)
				}
				if _, err := updateProject(testPins, root, false); err != nil {
					t.Fatal(err)
				}
			}
			check(t, dir)
		})
	}
}

// TestProjectHasOnlyItsFramework checks that web/ is one application: the
// chosen framework's, with nothing of the others.
func TestProjectHasOnlyItsFramework(t *testing.T) {
	packages := map[string]string{
		"react": "frontend-react", "react-dom": "frontend-react", "@vitejs/plugin-react": "frontend-react",
		"vue": "frontend-vue", "vue-tsc": "frontend-vue", "@vitejs/plugin-vue": "frontend-vue",
	}
	extensions := map[string]string{".tsx": "frontend-react", ".vue": "frontend-vue"}
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, name := range frontendNames {
			t.Run(example+" "+name, func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), "service")
				if err := newProject(testPins, dir, "example.com/service", []string{"rest", name}, example, ""); err != nil {
					t.Fatal(err)
				}
				var manifest struct {
					Name                          string
					Dependencies, DevDependencies map[string]string
				}
				if err := json.Unmarshal([]byte(readFile(t, dir, "web/package.json")), &manifest); err != nil {
					t.Fatal(err)
				}
				if manifest.Name != "web" {
					t.Errorf("web/package.json is named %q, want web", manifest.Name)
				}
				for dependency, owner := range packages {
					_, runtime := manifest.Dependencies[dependency]
					_, dev := manifest.DevDependencies[dependency]
					if got, want := runtime || dev, owner == name; got != want {
						t.Errorf("web/package.json has %s = %v, want %v", dependency, got, want)
					}
				}
				var tsconfig struct {
					CompilerOptions map[string]any
				}
				if err := json.Unmarshal([]byte(readFile(t, dir, "web/tsconfig.json")), &tsconfig); err != nil {
					t.Fatal(err)
				}
				if _, got := tsconfig.CompilerOptions["jsx"]; got != (name == "frontend-react") {
					t.Errorf("web/tsconfig.json sets jsx = %v", got)
				}
				found := map[string]bool{}
				for file := range readTree(t, dir) {
					if !strings.HasPrefix(file, "web/") {
						continue
					}
					if strings.HasPrefix(file, "web/frontend") {
						t.Errorf("%s is outside the single application", file)
					}
					if owner, ok := extensions[path.Ext(file)]; ok {
						found[path.Ext(file)] = true
						if owner != name {
							t.Errorf("%s belongs to %s", file, owner)
						}
					}
				}
				for extension, owner := range extensions {
					if owner == name && !found[extension] {
						t.Errorf("no %s file in web/", extension)
					}
				}
			})
		}
	}
}

// TestBackendOnlyProjectHasNoWeb checks that a project without a frontend has
// no web/, and that the Dockerfile every project shares stays the same: one
// frontend, and backend as the image a plain docker build makes.
func TestBackendOnlyProjectHasNoWeb(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "service")
	if err := newProject(testPins, dir, "example.com/service", []string{"rest", "grpc"}, exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "web")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a backend-only project has web/: %v", err)
	}
	var stages, frontend []string
	for _, match := range regexp.MustCompile(`(?m)^FROM \S+ AS (\S+)$`).FindAllStringSubmatch(readFile(t, dir, "Dockerfile"), -1) {
		stages = append(stages, match[1])
		if strings.Contains(match[1], "frontend") || strings.Contains(match[1], "spa") {
			frontend = append(frontend, match[1])
		}
	}
	if want := []string{"frontend-build", "frontend"}; !slices.Equal(frontend, want) {
		t.Errorf("frontend stages = %q, want %q", frontend, want)
	}
	if len(stages) == 0 || stages[len(stages)-1] != "backend" {
		t.Errorf("stages = %q, want backend last", stages)
	}
}

// devProxyProbe prints what the dev server proxies: whether it is one regular
// expression, the paths it matches, and the target.
const devProxyProbe = `
import { loadConfigFromFile } from 'vite';
const { config } = await loadConfigFromFile({ command: 'serve', mode: 'development' }, 'vite.config.ts');
const entries = Object.entries(config.server.proxy);
const [key, value] = entries[0];
const paths = ['/v1', '/v1/items', '/v1?x=1', '/v1foo', '/src/v1/'];
console.log(JSON.stringify({
  // Vite reads a key that starts with ^ as a regular expression.
  one: entries.length === 1 && key.startsWith('^'),
  matches: paths.filter((path) => new RegExp(key).test(path)),
  target: typeof value === 'string' ? value : value.target,
}));
`

// TestDevProxy checks that the Vite dev server sends the API paths, and only
// those, to the REST server or to FRONTEND_API.
func TestDevProxy(t *testing.T) {
	if testing.Short() {
		t.Skip("npm needs the network")
	}
	for _, name := range frontendNames {
		t.Run(name, func(t *testing.T) {
			web := filepath.Join(newFrontendSkeleton(t, name), "web")
			runIn(t, web, "npm", "ci", "--no-audit", "--no-fund")
			for api, target := range map[string]string{"": "http://127.0.0.1:8000", "http://127.0.0.1:9000": "http://127.0.0.1:9000"} {
				cmd := exec.Command("node", "--input-type=module", "--eval", devProxyProbe)
				cmd.Dir = web
				cmd.Env = append(os.Environ(), "FRONTEND_API="+api)
				output, err := cmd.Output()
				if err != nil {
					var stderr []byte
					var exit *exec.ExitError
					if errors.As(err, &exit) {
						stderr = exit.Stderr
					}
					t.Fatalf("load vite.config.ts: %v\n%s%s", err, output, stderr)
				}
				var got struct {
					One     bool
					Matches []string
					Target  string
				}
				if err := json.Unmarshal(output, &got); err != nil {
					t.Fatalf("%v\n%s", err, output)
				}
				if want := []string{"/v1", "/v1/items", "/v1?x=1"}; !got.One || !slices.Equal(got.Matches, want) || got.Target != target {
					t.Errorf("FRONTEND_API=%q: proxy = %+v, want one regular expression matching %q with target %s", api, got, want, target)
				}
			}
		})
	}
}

// TestClientTSGeneratesForNewProto adds a first API to a project of each
// framework and runs "make client-ts" before web/ is installed: the SDK is
// generated, and the app still builds and tests with it.
func TestClientTSGeneratesForNewProto(t *testing.T) {
	if testing.Short() {
		t.Skip("npm and buf need the network")
	}
	for _, name := range frontendNames {
		t.Run(name, func(t *testing.T) {
			dir := newFrontendSkeleton(t, name)
			writeFirstProto(t, dir)
			runIn(t, dir, "make", "client-ts")
			for _, file := range []string{"web/src/api/generated/sdk.gen.ts", "web/node_modules"} {
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
					t.Errorf("after make client-ts: %v", err)
				}
			}
			if sdk := readFile(t, dir, "web/src/api/generated/sdk.gen.ts"); !strings.Contains(sdk, "greeterServiceSayHello") {
				t.Errorf("sdk.gen.ts has no function for the new proto:\n%s", sdk)
			}
			runIn(t, dir, "npm", "--prefix", "web", "run", "build")
			runIn(t, dir, "npm", "--prefix", "web", "test")
		})
	}
}

// archLint is the pinned go-arch-lint the generated Makefile and CI run.
const archLint = "github.com/fe3dback/go-arch-lint@v1.19.3"

// archLintCheck runs the pinned go-arch-lint in dir.
func archLintCheck(t *testing.T, dir string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", "run", archLint, "check", "--output-color=false")
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// TestArchLintFailsOnBadImport proves .go-arch-lint.yml catches biz importing
// data in a generated project, and that the project is clean without it.
func TestArchLintFailsOnBadImport(t *testing.T) {
	if testing.Short() {
		t.Skip("go run downloads go-arch-lint")
	}
	dir := newSkeleton(t)
	bad := filepath.Join(dir, "internal", "biz", "arch_bad.go")
	if err := os.WriteFile(bad, []byte("package biz\n\nimport _ \"example.com/skeleton/internal/data\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	output, err := archLintCheck(t, dir)
	if err == nil || !strings.Contains(output, "shouldn't depend on example.com/skeleton/internal/data") {
		t.Fatalf("go-arch-lint accepted biz importing data: %v\n%s", err, output)
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	if output, err := archLintCheck(t, dir); err != nil {
		t.Fatalf("go-arch-lint rejected the generated project: %v\n%s", err, output)
	}

	// npm packages may ship Go files; eslint installs this one.
	dependency := filepath.Join(dir, "web", "node_modules", "flatted", "golang", "pkg", "flatted")
	if err := os.MkdirAll(dependency, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dependency, "flatted.go"), []byte("package flatted\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if output, err := archLintCheck(t, dir); err != nil {
		t.Fatalf("go-arch-lint checked node_modules: %v\n%s", err, output)
	}

	// A sub-package of internal/data belongs to the data component: it may
	// import biz but not service.
	sub := filepath.Join(dir, "internal", "data", "cache")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	subFile := filepath.Join(sub, "cache.go")
	if err := os.WriteFile(subFile, []byte("package cache\n\nimport _ \"example.com/skeleton/internal/biz\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if output, err := archLintCheck(t, dir); err != nil {
		t.Fatalf("go-arch-lint rejected a data sub-package importing biz: %v\n%s", err, output)
	}
	if err := os.WriteFile(subFile, []byte("package cache\n\nimport _ \"example.com/skeleton/internal/service\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	output, err = archLintCheck(t, dir)
	if err == nil || !strings.Contains(output, "Component data shouldn't depend on example.com/skeleton/internal/service") {
		t.Fatalf("go-arch-lint accepted a data sub-package importing service: %v\n%s", err, output)
	}
}

// TestArchLintLimitsVendors proves .go-arch-lint.yml keeps transports out of
// biz and storage and messaging clients out of both biz and service.
func TestArchLintLimitsVendors(t *testing.T) {
	if testing.Short() {
		t.Skip("go run downloads go-arch-lint")
	}
	dir := newSkeleton(t)
	refused := map[string][]string{
		"biz": {
			"github.com/go-kratos/kratos/v3/transport/http",
			"github.com/twmb/franz-go/pkg/kgo",
		},
		"service": {
			"entgo.io/ent/dialect/sql",
			"github.com/go-sql-driver/mysql",
			"github.com/jackc/pgx/v5/stdlib",
			"github.com/twmb/franz-go/pkg/kgo",
			"go.temporal.io/sdk/client",
		},
	}
	allowed := map[string][]string{
		"biz":     {"github.com/go-kratos/kratos/v3/errors", "go.einride.tech/aip/filtering"},
		"service": {"github.com/go-kratos/kratos/v3/transport", "go.temporal.io/sdk/workflow", "google.golang.org/protobuf/proto"},
	}
	for _, layer := range []string{"biz", "service"} {
		var src strings.Builder
		fmt.Fprintf(&src, "package %s\n\nimport (\n", layer)
		for _, path := range append(slices.Clone(refused[layer]), allowed[layer]...) {
			fmt.Fprintf(&src, "\t_ %q\n", path)
		}
		src.WriteString(")\n")
		if err := os.WriteFile(filepath.Join(dir, "internal", layer, "arch_vendors.go"), []byte(src.String()), 0644); err != nil {
			t.Fatal(err)
		}
	}
	output, _ := archLintCheck(t, dir)
	for _, layer := range []string{"biz", "service"} {
		notice := "Component " + layer + " shouldn't depend on "
		for _, path := range refused[layer] {
			if !strings.Contains(output, notice+path+" ") {
				t.Errorf("go-arch-lint let %s import %s", layer, path)
			}
		}
		for _, path := range allowed[layer] {
			if strings.Contains(output, notice+path+" ") {
				t.Errorf("go-arch-lint refused %s in %s", path, layer)
			}
		}
	}
	if t.Failed() {
		t.Log(output)
	}
}

// TestSkeletonArchtestFailsOnConcreteRepo proves the generated archtest
// rejects a repo constructor that returns its concrete type.
func TestSkeletonArchtestFailsOnConcreteRepo(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test in a generated project")
	}
	dir := newSkeleton(t)
	repo := "package data\n\ntype NoteRepo struct{ data *Data }\n\nfunc NewNoteRepo(d *Data) *NoteRepo { return &NoteRepo{data: d} }\n"
	if err := os.WriteFile(filepath.Join(dir, "internal", "data", "note.go"), []byte(repo), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-run", "TestRepoConstructorsReturnBizInterface", "./internal/archtest/")
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "NewNoteRepo") {
		t.Fatalf("archtest accepted a concrete repo: %v\n%s", err, output)
	}
}

// TestArchLintCleanOnGeneratedProjects runs both guards on example none and
// order projects, including ones with only some components.
func TestArchLintCleanOnGeneratedProjects(t *testing.T) {
	if testing.Short() {
		t.Skip("go run downloads go-arch-lint")
	}
	full := []string{"rest", "grpc", "consumer", "worker", "cronjob", "oauth2"}
	for _, tc := range []struct {
		name, example string
		names         []string
	}{
		{"none", exampleNone, full},
		{"order", exampleOrder, full},
		{"none-cronjob", exampleNone, []string{"cronjob"}},
		{"none-frontend", exampleNone, []string{"frontend-vanilla"}},
		{"order-rest", exampleOrder, []string{"rest"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "proj")
			if err := newProject(testPins, dir, "example.com/proj", tc.names, tc.example, ""); err != nil {
				t.Fatal(err)
			}
			if output, err := archLintCheck(t, dir); err != nil || !strings.Contains(output, "OK - No warnings found") {
				t.Fatalf("go-arch-lint: %v\n%s", err, output)
			}
			output := runIn(t, dir, "go", "test", "-count=1", "-v", "./internal/archtest/")
			if !strings.Contains(output, "scanned") {
				t.Errorf("archtest does not log the files it scanned:\n%s", output)
			}
		})
	}
}

// TestSkeletonWiresProviderSets keeps the none skeleton aligned with its
// README and CLAUDE.md step 4: each layer declares a ProviderSet and every
// injector pulls the sets in, so new constructors are wired in one place.
func TestSkeletonWiresProviderSets(t *testing.T) {
	dir := newSkeleton(t)
	for _, layer := range []string{"biz", "data", "service"} {
		entries, err := os.ReadDir(filepath.Join(dir, "internal", layer))
		if err != nil {
			t.Fatal(err)
		}
		declared := false
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") &&
				strings.Contains(readFile(t, dir, filepath.Join("internal", layer, e.Name())), "var ProviderSet = wire.NewSet(") {
				declared = true
			}
		}
		if !declared {
			t.Errorf("internal/%s declares no ProviderSet", layer)
		}
	}
	for _, c := range []string{"rest", "grpc", "consumer", "worker"} {
		wireGo := readFile(t, dir, filepath.Join("cmd", "server", "components", c, "wire.go"))
		for _, set := range []string{"data.ProviderSet", "biz.ProviderSet", "service.ProviderSet"} {
			if !strings.Contains(wireGo, set) {
				t.Errorf("%s/wire.go does not reference %s", c, set)
			}
		}
	}
}
