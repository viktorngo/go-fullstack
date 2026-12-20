// Package cli parses go-fullstack's command line and runs the interactive
// prompts; internal/project does the work.
package cli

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

	"golang.org/x/term"

	"github.com/viktorngo/go-fullstack/internal/project"
)

const usage = `go-fullstack project generator

Usage:
  go-fullstack new <directory> [--module <go-module>] [--components <names>] [--example order]
  go-fullstack list
  go-fullstack add [names...]
  go-fullstack update [--dry-run]

Runtime components: rest, grpc, consumer, worker, cronjob, frontend, frontend-react, frontend-vue
API options: oauth2 (requires rest or grpc)
Agent harness options: agent-harness-claude-code, agent-harness-codex (choose either or both)
The agent-harness alias selects both integrations.
Use comma-separated names in --components or run new/add for a checklist.`

// Run runs the go-fullstack command args (without the program name), reading
// answers from in and writing to out. pins are the go.mod and go.sum a
// generated project starts from.
func Run(pins project.Pins, args []string, in *os.File, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(out, usage)
		return nil
	}
	reader := bufio.NewReader(in)
	interactive := term.IsTerminal(int(in.Fd()))
	switch args[0] {
	case "new":
		if len(args) == 1 {
			return errors.New("usage: go-fullstack new <directory> [--module <go-module>] [--components <names>] [--example order]")
		}
		if args[1] == "--help" || args[1] == "-h" {
			fmt.Fprintln(out, usage)
			return nil
		}
		flags := flag.NewFlagSet("new", flag.ContinueOnError)
		flags.SetOutput(out)
		mod := flags.String("module", "", "new Go module path, for example example.com/my-service")
		selected := flags.String("components", "", "comma-separated list of components")
		example := flags.String("example", "", "example domain to include: order")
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
		if err := project.RequireAbsent(directory); err != nil {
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
		if err := project.ValidateModule(*mod); err != nil {
			return err
		}
		if *example != "" && *example != project.ExampleOrder {
			return fmt.Errorf("unknown example %q (valid value: %s)", *example, project.ExampleOrder)
		}
		var names []string
		if *selected == "" {
			names, err = choose(in, out, reader, project.Catalog(), interactive)
		} else {
			names, err = project.ParseNames([]string{*selected})
		}
		if err != nil {
			return err
		}
		if *example != "" {
			// Only an explicit example is checked; the default tolerates any components.
			if err := project.ValidateExample(*example, names); err != nil {
				return err
			}
		}
		if interactive {
			fmt.Fprintln(out, "Creating project and generating protobuf bindings...")
		}
		if err := project.New(pins, directory, *mod, names, *example); err != nil {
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
		return project.Update(pins, out, *dryRun)

	case "list":
		if len(args) != 1 {
			return errors.New("usage: go-fullstack list")
		}
		return project.List(out)

	case "add":
		return project.Add(pins, out, args[1:], func(items []project.Component) ([]string, error) {
			names, err := choose(in, out, reader, items, interactive)
			if err == nil && interactive {
				fmt.Fprintf(out, "Adding %s...\n", strings.Join(names, ", "))
			}
			return names, err
		})
	default:
		return fmt.Errorf("unknown command %q. Run go-fullstack --help", args[0])
	}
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

func choose(in *os.File, out io.Writer, reader *bufio.Reader, items []project.Component, interactive bool) ([]string, error) {
	if !interactive {
		fmt.Fprintln(out, "Available components:")
		for _, item := range items {
			fmt.Fprintf(out, "  %-25s %s\n", item.Name, item.Description)
		}
		fmt.Fprint(out, "Components (comma-separated): ")
		line, err := readLine(reader)
		if err != nil {
			return nil, err
		}
		names, err := project.ParseNames([]string{line})
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if !slices.ContainsFunc(items, func(item project.Component) bool { return item.Name == name }) {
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
			fmt.Fprintf(out, "\r\x1b[2K%s [%s] %-25s %s\r\n", cursor, mark, item.Name, item.Description)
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
					names = append(names, item.Name)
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
