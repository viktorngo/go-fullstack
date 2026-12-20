// Command harness_examples renders the Order reference examples shipped in the
// agent harness from the example overlay (scaffold/examples/order, the files an
// `--example order` project is generated from), and checks they have not drifted.
//
//	go run ./scripts harness_examples          # regenerate
//	go run ./scripts harness_examples --check  # exit 1 on drift
//
// The same command also materializes the Order example project (see
// example_order.go):
//
//	go run ./scripts example_order materialize <dir>
//
// The scripts directory belongs to the template repository only: it is not in
// the embed list of scaffold/embed.go, so generated projects never receive it.
package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	templateModule = "github.com/viktorngo/go-fullstack"
	exampleModule  = "example.com/your-module"
	exampleDir     = "examples/order"
)

// harnessReferenceDirs are the references/ directories of the two harness
// roots (Claude Code and Codex); both receive identical examples.
var harnessReferenceDirs = []string{
	"scaffold/agent-harness/.claude/agent-harness/references",
	"scaffold/agent-harness/.agents/references",
}

// exampleSourcePath is where name lives in the template: the example overlay,
// with Go files stored as <name>.tmpl.
func exampleSourcePath(root, name string) string {
	p := filepath.Join(root, "scaffold", "examples", "order", filepath.FromSlash(name))
	if strings.HasSuffix(name, ".go") {
		p += ".tmpl"
	}
	return p
}

// exampleSources is an explicit list; never glob, so adding an Order file to
// the examples is a deliberate act. references/pattern-map.md points at these
// files by what a user asks for.
func exampleSources() []string {
	return []string{
		"api/order/v1/order.proto",
		"api/order/v1/inventory.proto",
		"api/order/v1/order_event.proto",
		"api/order/v1/error_reason.proto",
		"internal/biz/order.go",
		"internal/biz/order_test.go",
		"internal/biz/order_event.go",
		"internal/biz/inventory.go",
		"internal/biz/inventory_test.go",
		"internal/data/order.go",
		"internal/data/order_test.go",
		"internal/data/inventory.go",
		"internal/data/inventory_test.go",
		"internal/data/transaction.go",
		"internal/data/order_event.go",
		"internal/data/order_outbox.go",
		"internal/data/order_outbox_test.go",
		"internal/data/order_workflow.go",
		"internal/data/order_workflow_test.go",
		"internal/service/order.go",
		"internal/service/order_test.go",
		"internal/service/inventory.go",
		"internal/service/caller.go",
		"internal/service/order_event.go",
		"internal/service/order_event_test.go",
		"internal/service/order_workflow.go",
		"internal/service/order_workflow_test.go",
		"internal/service/order_cronjob.go",
		"internal/server/caller.go",
		"internal/server/oauth2.go",
		"internal/server/grpc.go",
		"internal/server/http.go",
		"internal/server/kafka.go",
		"internal/server/temporal.go",
	}
}

// renderExample maps a source path and content to the example target (relative
// to the examples/order directory) and its content.
func renderExample(name string, content []byte) (string, []byte) {
	target := name
	if strings.HasSuffix(name, ".go") {
		target += ".txt"
	}
	return target, bytes.ReplaceAll(content, []byte(templateModule), []byte(exampleModule))
}

// checkSourcesExist fails when a listed source is missing under root.
func checkSourcesExist(root string) error {
	for _, name := range exampleSources() {
		if _, err := os.Stat(exampleSourcePath(root, name)); err != nil {
			return fmt.Errorf("example source %s: %w", name, err)
		}
	}
	return nil
}

// render returns the expected examples as a map of target -> content.
func render(root string) (map[string][]byte, error) {
	if err := checkSourcesExist(root); err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, name := range exampleSources() {
		content, err := os.ReadFile(exampleSourcePath(root, name))
		if err != nil {
			return nil, err
		}
		target, rendered := renderExample(name, content)
		out[target] = rendered
	}
	return out, nil
}

func generate(root string, stdout io.Writer) error {
	want, err := render(root)
	if err != nil {
		return err
	}
	for _, ref := range harnessReferenceDirs {
		dir := filepath.Join(root, ref, exampleDir)
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		for target, content := range want {
			path := filepath.Join(dir, target)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, content, 0o644); err != nil {
				return err
			}
		}
		fmt.Fprintf(stdout, "wrote %d examples to %s\n", len(want), filepath.ToSlash(filepath.Join(ref, exampleDir)))
	}
	return nil
}

// drift lists every example file that is missing, stale or unexpected.
func drift(root string) ([]string, error) {
	want, err := render(root)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, ref := range harnessReferenceDirs {
		dir := filepath.Join(root, ref, exampleDir)
		have := map[string]bool{}
		walkErr := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if entry.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(dir, path)
			rel = filepath.ToSlash(rel)
			have[rel] = true
			label := filepath.ToSlash(filepath.Join(ref, exampleDir, rel))
			expected, ok := want[rel]
			if !ok {
				problems = append(problems, label+" (unexpected file)")
				return nil
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !bytes.Equal(content, expected) {
				problems = append(problems, label+" (differs from source)")
			}
			return nil
		})
		if walkErr != nil {
			return nil, walkErr
		}
		for target := range want {
			if !have[target] {
				problems = append(problems, filepath.ToSlash(filepath.Join(ref, exampleDir, target))+" (missing)")
			}
		}
	}
	slices.Sort(problems)
	return problems, nil
}

var referencePathRE = regexp.MustCompile("`(examples/[^`\\s]+)`")

// missingReferences returns the `examples/...` paths in md that do not exist
// relative to refDir.
func missingReferences(md []byte, refDir string) []string {
	var missing []string
	for _, match := range referencePathRE.FindAllSubmatch(md, -1) {
		path := string(match[1])
		if _, err := os.Stat(filepath.Join(refDir, path)); err != nil {
			missing = append(missing, path)
		}
	}
	return missing
}

// run executes the command against root and returns the exit code.
func run(root string, args []string, stdout io.Writer) int {
	if len(args) > 0 && args[0] == "example_order" {
		return runExampleOrder(root, args[1:], stdout)
	}
	if len(args) == 0 || args[0] != "harness_examples" {
		fmt.Fprintln(stdout, "usage: go run ./scripts harness_examples [--check]")
		fmt.Fprintln(stdout, "       go run ./scripts example_order materialize <dir>")
		return 2
	}
	check := false
	for _, arg := range args[1:] {
		if arg != "--check" {
			fmt.Fprintf(stdout, "unknown argument %q\n", arg)
			return 2
		}
		check = true
	}
	if check {
		problems, err := drift(root)
		if err != nil {
			fmt.Fprintln(stdout, err)
			return 1
		}
		if len(problems) > 0 {
			fmt.Fprintln(stdout, "harness examples drifted from the Order source; run `make harness-examples`:")
			for _, problem := range problems {
				fmt.Fprintln(stdout, "  "+problem)
			}
			return 1
		}
		return 0
	}
	if err := generate(root, stdout); err != nil {
		fmt.Fprintln(stdout, err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(".", os.Args[1:], os.Stdout))
}
