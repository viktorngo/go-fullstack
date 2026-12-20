package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// exampleOrderComponents is the fixed component set of the materialized Order
// example project: every runtime component, so all overlay files the CLI renders
// (including the three SPAs) are built, tested and linted. The project
// keeps the template module so module rewriting is the identity.
var exampleOrderComponents = []string{"rest", "grpc", "consumer", "worker", "oauth2", "cronjob", "frontend", "frontend-react", "frontend-vue"}

// exampleOrderArgs returns the CLI arguments that create the Order project in dir.
func exampleOrderArgs(dir string) []string {
	return []string{
		"new", dir,
		"--module", templateModule,
		"--example", "order",
		"--components", strings.Join(exampleOrderComponents, ","),
	}
}

// materializeOrder generates the Order example project into dir by running the
// generator CLI from root (`go run . new ...`), so it takes the same path as a
// user's `go-fullstack new` (newProject in internal/project). dir must not
// exist yet and its parent must exist: newProject stages next to dir and then
// creates dir with os.Mkdir. The check here fails fast, before the CLI is
// built.
func materializeOrder(root, dir string, stdout io.Writer) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err == nil {
		return fmt.Errorf("materialize Order project: %s already exists", abs)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	cmd := exec.Command("go", append([]string{"run", "."}, exampleOrderArgs(abs)...)...)
	cmd.Dir = root
	cmd.Stdout, cmd.Stderr = stdout, stdout
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("materialize Order project: %w", err)
	}
	return nil
}

// runExampleOrder handles `example_order materialize <dir>`.
func runExampleOrder(root string, args []string, stdout io.Writer) int {
	if len(args) != 2 || args[0] != "materialize" {
		fmt.Fprintln(stdout, "usage: go run ./scripts example_order materialize <dir>")
		return 2
	}
	if err := materializeOrder(root, args[1], stdout); err != nil {
		fmt.Fprintln(stdout, err)
		return 1
	}
	return 0
}
