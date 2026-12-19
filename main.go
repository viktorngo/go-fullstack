// Command go-fullstack creates and extends projects from the Kratos template.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/module"
	"golang.org/x/term"
)

const usage = `go-fullstack project generator

Usage:
  go-fullstack new <directory> [--module <go-module>] [--components <names>] [--example todo]
  go-fullstack list
  go-fullstack add [names...]
  go-fullstack update [--dry-run]

Runtime components: rest, grpc, consumer, worker, cronjob, frontend, frontend-react, frontend-vue
API options: oauth2 (requires rest or grpc)
Agent harness options: agent-harness-claude-code, agent-harness-codex (choose either or both)
The agent-harness alias selects both integrations.
Use comma-separated names in --components or run new/add for a checklist.`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "go-fullstack: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, in *os.File, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(out, usage)
		return nil
	}
	reader := bufio.NewReader(in)
	interactive := term.IsTerminal(int(in.Fd()))
	switch args[0] {
	case "new":
		if len(args) == 1 {
			return errors.New("usage: go-fullstack new <directory> [--module <go-module>] [--components <names>] [--example todo]")
		}
		if args[1] == "--help" || args[1] == "-h" {
			fmt.Fprintln(out, usage)
			return nil
		}
		flags := flag.NewFlagSet("new", flag.ContinueOnError)
		flags.SetOutput(out)
		mod := flags.String("module", "", "new Go module path, for example example.com/my-service")
		selected := flags.String("components", "", "comma-separated list of components")
		example := flags.String("example", "", "example domain to include: todo")
		if err := flags.Parse(args[2:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
		}
		directory, err := filepath.Abs(args[1])
		if err != nil {
			return err
		}
		if err := requireAbsent(directory); err != nil {
			return err
		}
		if *mod == "" {
			suggested := "example.com/" + filepath.Base(directory)
			fmt.Fprintf(out, "Go module [%s]: ", suggested)
			answer, err := readLine(reader)
			if err != nil {
				return err
			}
			*mod = strings.TrimSpace(answer)
			if *mod == "" {
				*mod = suggested
			}
		}
		if err := validateModule(*mod); err != nil {
			return err
		}
		if *example != "" && *example != exampleTodo {
			return fmt.Errorf("unknown example %q", *example)
		}
		var names []string
		if *selected == "" {
			names, err = choose(in, out, reader, catalog, interactive)
		} else {
			names, err = parseNames([]string{*selected})
		}
		if err != nil {
			return err
		}
		if *example != "" {
			// Only an explicit example is checked; the default tolerates any components.
			if err := validateExample(*example, names); err != nil {
				return err
			}
		}
		if interactive {
			fmt.Fprintln(out, "Creating project and generating protobuf bindings...")
		}
		if err := newProject(directory, *mod, names, *example); err != nil {
			return err
		}
		fmt.Fprintf(out, "Created %s with %s\n", directory, strings.Join(names, ", "))
		return nil

	case "update":
		flags := flag.NewFlagSet("update", flag.ContinueOnError)
		flags.SetOutput(out)
		flags.Usage = func() {
			fmt.Fprintln(out, "Usage: go-fullstack update [--dry-run]")
			flags.PrintDefaults()
		}
		dryRun := flags.Bool("dry-run", false, "list planned file changes and report conflicts without writing to the project")
		if err := flags.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if flags.NArg() != 0 {
			return errors.New("usage: go-fullstack update [--dry-run]")
		}
		root, _, err := openProject()
		if err != nil {
			return err
		}
		defer root.Close()
		plan, err := updateProject(root, *dryRun)
		if err != nil {
			return err
		}
		if *dryRun {
			return printUpdatePlan(out, plan)
		}
		if plan.empty() {
			fmt.Fprintln(out, "Project is up to date.")
		} else {
			fmt.Fprintln(out, "Updated rest with Swagger UI. It is disabled by default.")
		}
		return nil

	case "list", "add":
		if args[0] == "list" && len(args) != 1 {
			return errors.New("usage: go-fullstack list")
		}
		root, current, err := openProject()
		if err != nil {
			return err
		}
		defer root.Close()
		if args[0] == "list" {
			for _, item := range catalog {
				mark := " "
				if slices.Contains(current.Components, item.name) {
					mark = "x"
				}
				fmt.Fprintf(out, "[%s] %-25s %s\n", mark, item.name, item.description)
			}
			return nil
		}
		var requested []string
		if len(args) > 1 {
			requested, err = parseNames(args[1:])
		} else {
			// Recover before deciding which components are still available.
			lock, lockErr := lockProject(root)
			if lockErr != nil {
				return lockErr
			}
			current, _, err = readManifest(root)
			if err := errors.Join(err, lock.Close()); err != nil {
				return err
			}
			available := slices.DeleteFunc(slices.Clone(catalog), func(c component) bool {
				return slices.Contains(current.Components, c.name)
			})
			if len(available) == 0 {
				fmt.Fprintln(out, "All components are installed.")
				return nil
			}
			requested, err = choose(in, out, reader, available, interactive)
		}
		if err != nil {
			return err
		}
		if interactive && len(args) == 1 {
			fmt.Fprintf(out, "Adding %s...\n", strings.Join(requested, ", "))
		}
		added, err := addComponents(root, requested)
		if err != nil {
			return err
		}
		if len(added) == 0 {
			fmt.Fprintln(out, "Requested components are already installed.")
		} else {
			fmt.Fprintf(out, "Added %s\n", strings.Join(added, ", "))
		}
		return nil
	default:
		return fmt.Errorf("unknown command %q. Run go-fullstack --help", args[0])
	}
}

func validateModule(name string) error {
	if err := module.CheckImportPath(name); err != nil {
		return err
	}
	if _, _, ok := module.SplitPathVersion(name); !ok {
		return fmt.Errorf("invalid Go module major version in %q", name)
	}
	return nil
}

func parseNames(args []string) ([]string, error) {
	selected := make(map[string]bool)
	for _, part := range args {
		for _, word := range strings.Split(part, ",") {
			name := strings.TrimSpace(word)
			if name == agentHarnessAlias {
				selected[claudeHarnessComponent] = true
				selected[codexHarnessComponent] = true
				continue
			}
			if !slices.ContainsFunc(catalog, func(item component) bool { return item.name == name }) {
				return nil, fmt.Errorf("unknown component %q", name)
			}
			selected[name] = true
		}
	}
	var names []string
	for _, item := range catalog {
		if selected[item.name] {
			names = append(names, item.name)
		}
	}
	if len(names) == 0 {
		return nil, errors.New("select at least one component")
	}
	return names, nil
}

func readLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if errors.Is(err, io.EOF) && line != "" {
		return line, nil
	}
	if errors.Is(err, io.EOF) {
		return "", errors.New("input ended before a selection was made")
	}
	return line, err
}

func choose(in *os.File, out io.Writer, reader *bufio.Reader, items []component, interactive bool) ([]string, error) {
	if !interactive {
		fmt.Fprintln(out, "Available components:")
		for _, item := range items {
			fmt.Fprintf(out, "  %-25s %s\n", item.name, item.description)
		}
		fmt.Fprint(out, "Components (comma-separated): ")
		line, err := readLine(reader)
		if err != nil {
			return nil, err
		}
		names, err := parseNames([]string{line})
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if !slices.ContainsFunc(items, func(item component) bool { return item.name == name }) {
				return nil, fmt.Errorf("%s is already installed", name)
			}
		}
		return names, nil
	}

	fd := int(in.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	defer term.Restore(fd, state)
	fmt.Fprint(out, "Select components with ↑/↓, Space to toggle, Enter to confirm.\r\n")
	position := 0
	selected := make([]bool, len(items))
	for first := true; ; first = false {
		if !first {
			fmt.Fprintf(out, "\x1b[%dA", len(items))
		}
		for i, item := range items {
			cursor, mark := " ", " "
			if i == position {
				cursor = ">"
			}
			if selected[i] {
				mark = "x"
			}
			fmt.Fprintf(out, "\r\x1b[2K%s [%s] %-25s %s\r\n", cursor, mark, item.name, item.description)
		}

		key, err := reader.ReadByte()
		if err != nil {
			return nil, err
		}
		switch key {
		case 3, 4:
			return nil, errors.New("selection canceled")
		case ' ':
			selected[position] = !selected[position]
		case '\r', '\n':
			var names []string
			for i, item := range items {
				if selected[i] {
					names = append(names, item.name)
				}
			}
			if len(names) > 0 {
				return names, nil
			}
		case 'k', 'j':
			if key == 'k' && position > 0 {
				position--
			}
			if key == 'j' && position+1 < len(items) {
				position++
			}
		case 27:
			prefix, err := reader.ReadByte()
			if err != nil {
				return nil, err
			}
			if prefix != '[' && prefix != 'O' {
				continue
			}
			direction, err := reader.ReadByte()
			if err != nil {
				return nil, err
			}
			if direction == 'A' && position > 0 {
				position--
			}
			if direction == 'B' && position+1 < len(items) {
				position++
			}
		}
	}
}
