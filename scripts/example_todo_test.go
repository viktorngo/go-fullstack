package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestExampleTodoArgs(t *testing.T) {
	got := strings.Join(exampleTodoArgs("/tmp/p"), " ")
	want := "new /tmp/p --module github.com/viktorngo/go-fullstack --example todo --components rest,grpc,consumer,worker,oauth2,cronjob,frontend,frontend-react,frontend-vue"
	if got != want {
		t.Fatalf("args = %q\nwant  %q", got, want)
	}
}

func TestExampleTodoUsage(t *testing.T) {
	for _, args := range [][]string{{"example_todo"}, {"example_todo", "materialize"}, {"example_todo", "other", "x"}} {
		var out bytes.Buffer
		if code := run(".", args, &out); code != 2 || !strings.Contains(out.String(), "example_todo materialize <dir>") {
			t.Errorf("%v: code %d, output %q", args, code, out.String())
		}
	}
}

// TestExampleTodoRefusesExistingDir checks the target is rejected before the
// CLI runs, matching newProject, which never writes into an existing directory.
func TestExampleTodoRefusesExistingDir(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if code := run(repoRoot(t), []string{"example_todo", "materialize", dir}, &out); code != 1 || !strings.Contains(out.String(), "already exists") {
		t.Fatalf("code %d, output %q", code, out.String())
	}
}

// TestExampleTodoMaterialize generates the project through the CLI (buf and
// make required), so it is skipped with -short.
func TestExampleTodoMaterialize(t *testing.T) {
	if testing.Short() {
		t.Skip("generates a project")
	}
	dir := filepath.Join(t.TempDir(), "todo")
	var out bytes.Buffer
	if code := run(repoRoot(t), []string{"example_todo", "materialize", dir}, &out); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out.String())
	}
	manifest, err := os.ReadFile(filepath.Join(dir, ".boilerplate.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(slices.Clone(exampleTodoComponents), `"example": "todo"`) {
		if !bytes.Contains(manifest, []byte(name)) {
			t.Errorf("manifest lacks %s:\n%s", name, manifest)
		}
	}
	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(mod, []byte("module github.com/viktorngo/go-fullstack\n")) {
		t.Fatalf("go.mod module:\n%s", mod[:min(len(mod), 80)])
	}
}
