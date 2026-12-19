package main

import (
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
