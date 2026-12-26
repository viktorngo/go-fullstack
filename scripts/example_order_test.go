package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestExampleOrderArgs(t *testing.T) {
	for _, frontend := range []string{exampleFrontends[0], "vue"} {
		got := strings.Join(exampleOrderArgs("/tmp/p", frontend), " ")
		want := "new /tmp/p --module github.com/viktorngo/go-fullstack --example order --components rest,grpc,consumer,worker,oauth2,cronjob,frontend-" + frontend
		if got != want {
			t.Errorf("args = %q\nwant  %q", got, want)
		}
	}
	if exampleFrontends[0] != "react" {
		t.Errorf("default frontend = %q, want react", exampleFrontends[0])
	}
}

func TestExampleOrderUsage(t *testing.T) {
	for _, args := range [][]string{{"example_order"}, {"example_order", "materialize"}, {"example_order", "other", "x"},
		{"example_order", "materialize", "x", "angular"}, {"example_order", "materialize", "x", "vue", "react"}} {
		var out bytes.Buffer
		if code := run(".", args, &out); code != 2 || !strings.Contains(out.String(), "example_order materialize <dir> [react|vue|vanilla]") {
			t.Errorf("%v: code %d, output %q", args, code, out.String())
		}
	}
}

// TestExampleOrderRefusesExistingDir checks the target is rejected before the
// CLI runs, matching newProject, which never writes into an existing directory.
func TestExampleOrderRefusesExistingDir(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if code := run(repoRoot(t), []string{"example_order", "materialize", dir}, &out); code != 1 || !strings.Contains(out.String(), "already exists") {
		t.Fatalf("code %d, output %q", code, out.String())
	}
}

// TestExampleOrderMaterialize generates the project through the CLI (buf and
// make required), so it is skipped with -short.
func TestExampleOrderMaterialize(t *testing.T) {
	if testing.Short() {
		t.Skip("generates a project")
	}
	dir := filepath.Join(t.TempDir(), "order")
	var out bytes.Buffer
	if code := run(repoRoot(t), []string{"example_order", "materialize", dir}, &out); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out.String())
	}
	manifest, err := os.ReadFile(filepath.Join(dir, ".boilerplate.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(slices.Clone(exampleOrderComponents), `"frontend-react"`, `"example": "order"`) {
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
