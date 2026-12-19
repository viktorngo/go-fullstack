package main

import (
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
)

// exampleTodoComponents is the fixed component set of the materialized Todo
// project. It keeps the template module so module rewriting is the identity.
var exampleTodoComponents = []string{"rest", "grpc", "consumer", "worker", "oauth2", "cronjob", "frontend-react"}

// exampleTodoArgs returns the CLI arguments that create the Todo project in dir.
func exampleTodoArgs(dir string) []string {
	return []string{
		"new", dir,
		"--module", templateModule,
		"--example", "todo",
		"--components", strings.Join(exampleTodoComponents, ","),
	}
}

// materializeTodo generates the Todo example project into dir by running the
// generator CLI from root (`go run . new ...`), so it takes the same path as a
// user's `go-fullstack new` (newProject). dir must not exist yet.
func materializeTodo(root, dir string, stdout io.Writer) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cmd := exec.Command("go", append([]string{"run", "."}, exampleTodoArgs(abs)...)...)
	cmd.Dir = root
	cmd.Stdout, cmd.Stderr = stdout, stdout
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("materialize Todo project: %w", err)
	}
	return nil
}

// runExampleTodo handles `example_todo materialize <dir>`.
func runExampleTodo(root string, args []string, stdout io.Writer) int {
	if len(args) != 2 || args[0] != "materialize" {
		fmt.Fprintln(stdout, "usage: go run ./scripts example_todo materialize <dir>")
		return 2
	}
	if err := materializeTodo(root, args[1], stdout); err != nil {
		fmt.Fprintln(stdout, err)
		return 1
	}
	return 0
}
