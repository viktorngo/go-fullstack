package main

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var allowTodoUnder = []string{"references/examples/", "references/add-a-resource.md"}

var skeletonComponents = []string{"rest", "grpc", "consumer", "worker", "cronjob", "oauth2"}

func newSkeleton(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "skeleton")
	if err := newProject(dir, "example.com/skeleton", skeletonComponents, "none"); err != nil {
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

// TestSkeletonHasNoTodo scans cmd/, internal/ and api/ only; web/ is covered
// by the frontend skeleton work.
func TestSkeletonHasNoTodo(t *testing.T) {
	dir := newSkeleton(t)
	var found []string
	for _, top := range []string{"cmd", "internal", "api"} {
		err := filepath.WalkDir(filepath.Join(dir, top), func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			rel, _ := filepath.Rel(dir, name)
			rel = filepath.ToSlash(rel)
			for _, allowed := range allowTodoUnder {
				if strings.Contains(rel, allowed) {
					return nil
				}
			}
			if strings.Contains(strings.ToLower(rel), "todo") {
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
			if strings.Contains(strings.ToLower(string(content)), "todo") {
				found = append(found, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(found) > 0 {
		t.Fatalf("generated project still mentions todo:\n%s", strings.Join(found, "\n"))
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
			// The SPA stages of the Dockerfile are covered by the frontend skeleton work.
			if name == "Dockerfile" && !strings.Contains(strings.ReplaceAll(string(content), "FRONTEND_TODO_API", ""), "todo") {
				continue
			}
			t.Errorf("%s still mentions todo", name)
		}
	}
	ci, _ := os.ReadFile(filepath.Join(dir, ".gitlab-ci.yml"))
	if strings.Contains(string(ci), "mysql-outbox") {
		t.Error(".gitlab-ci.yml still has the mysql-outbox job")
	}
	compose, _ := os.ReadFile(filepath.Join(dir, "compose.boilerplate.yaml"))
	for _, unwanted := range []string{"migrate:", "kafka-topics", "TODO_"} {
		if strings.Contains(string(compose), unwanted) {
			t.Errorf("compose.boilerplate.yaml contains %q", unwanted)
		}
	}
	if !strings.Contains(string(compose), "${SKELETON_HTTP_PORT:-8000}") {
		t.Error("compose.boilerplate.yaml does not name variables after the module")
	}
	dockerfile, _ := os.ReadFile(filepath.Join(dir, "Dockerfile"))
	for _, missing := range []string{"atlas.hcl", "deploy/migrations", "web/todo.css"} {
		if strings.Contains(string(dockerfile), missing) {
			t.Errorf("Dockerfile references %s, which the skeleton does not have", missing)
		}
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
