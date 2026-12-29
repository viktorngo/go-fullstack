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

// noFrontend is the menu entry that adds no frontend.
const noFrontend = "none"

const usage = `go-fullstack project generator

Usage:
  go-fullstack new <directory> [--module <go-module>] [--components <names>] [--database mysql|postgres|none] [--example order]
  go-fullstack list
  go-fullstack add [names...] [--database mysql|postgres|none]
  go-fullstack update [--dry-run]

Runtime components: rest, grpc, consumer, worker, cronjob
Frontends (at most one): frontend-react, frontend-vue, frontend-vanilla
API options: oauth2 (requires rest or grpc)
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
	// Only a menu asks for the database, so a script that pipes the component
	// names needs no second line.
	chooseDatabase := func() (database string, err error) {
		if interactive {
			err = withRawTerminal(in, func() error {
				database, err = selectDatabase(reader, out)
				return err
			})
		}
		return database, err
	}
	switch args[0] {
	case "new":
		if len(args) == 1 {
			return errors.New("usage: go-fullstack new <directory> [--module <go-module>] [--components <names>] [--database mysql|postgres|none] [--example order]")
		}
		if args[1] == "--help" || args[1] == "-h" {
			fmt.Fprintln(out, usage)
			return nil
		}
		flags := flag.NewFlagSet("new", flag.ContinueOnError)
		flags.SetOutput(out)
		mod := flags.String("module", "", "new Go module path, for example example.com/my-service")
		selected := flags.String("components", "", "comma-separated list of components")
		database := flags.String("database", "", "database: mysql (default), postgres or none")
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
		if err := project.ValidateDatabase(*database); err != nil {
			return err
		}
		var names []string
		if *selected == "" {
			names, err = choose(in, out, reader, project.Catalog(), interactive)
			if err == nil {
				*database, err = databaseForNew(names, *example, *database, chooseDatabase)
			}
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
		if err := project.New(pins, directory, *mod, names, *example, *database); err != nil {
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
		names, database, err := parseAddArgs(args[1:])
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(out, usage)
			return nil
		}
		if err != nil {
			return err
		}
		return project.Add(pins, out, names, database, func(items []project.Component) ([]string, error) {
			return choose(in, out, reader, items, interactive)
		}, chooseDatabase)
	default:
		return fmt.Errorf("unknown command %q. Run go-fullstack --help", args[0])
	}
}

// parseAddArgs splits the arguments of add into component names and the value of
// --database, which may stand before, between or after the names.
func parseAddArgs(args []string) (names []string, database string, err error) {
	flags := flag.NewFlagSet("add", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&database, "database", "", "database: mysql (default), postgres or none")
	for {
		// Parse stops at the first name.
		if err := flags.Parse(args); err != nil {
			return nil, "", err
		}
		if flags.NArg() == 0 {
			return names, database, nil
		}
		names = append(names, flags.Arg(0))
		args = flags.Args()[1:]
	}
}

// databaseForNew returns the database of a new project whose components were
// picked from the list. choose picks it when names need one and neither
// --database nor the example settles it.
func databaseForNew(names []string, example, database string, choose project.DatabaseChooser) (string, error) {
	if database != "" || example != "" || !project.NeedsDatabase(names) {
		return database, nil
	}
	return choose()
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
		return project.ParseNames([]string{line})
	}

	var names []string
	err := withRawTerminal(in, func() (err error) {
		names, err = selectComponents(reader, out, items)
		return err
	})
	return names, err
}

// withRawTerminal runs a menu while the terminal in passes on every key.
func withRawTerminal(in *os.File, run func() error) error {
	fd := int(in.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer term.Restore(fd, state)
	return run()
}

// selectDatabase runs the database menu on a raw terminal, after the one of the
// components.
func selectDatabase(keys *bufio.Reader, out io.Writer) (string, error) {
	fmt.Fprint(out, "\r\n")
	names, err := menu(keys, out, "Select a database with ↑/↓, Enter to confirm.", []project.Component{
		{Name: project.DatabaseMySQL, Description: "MySQL"},
		{Name: project.DatabasePostgres, Description: "PostgreSQL"},
		{Name: project.DatabaseNone, Description: "No database"},
	}, false, true)
	if err != nil {
		return "", err
	}
	return names[0], nil
}

// selectComponents runs the menu on a raw terminal: the components first
// (space to toggle), then at most one frontend. A step with nothing to offer is
// skipped.
func selectComponents(keys *bufio.Reader, out io.Writer, items []project.Component) ([]string, error) {
	var others, frontends []project.Component
	for _, item := range items {
		if item.Frontend {
			frontends = append(frontends, item)
		} else {
			others = append(others, item)
		}
	}
	var names []string
	var err error
	if len(others) > 0 {
		// With frontends still to come, this step may be left empty.
		names, err = menu(keys, out, "Select components with ↑/↓, Space to toggle, Enter to confirm.", others, true, len(frontends) == 0)
		if err != nil || len(frontends) == 0 {
			return names, err
		}
		fmt.Fprint(out, "\r\n")
	}
	// "none" is offered only when the project gets something without it.
	if len(names) > 0 {
		frontends = slices.Insert(frontends, 0, project.Component{Name: noFrontend})
	}
	frontend, err := menu(keys, out, "Select a frontend with ↑/↓, Enter to confirm.", frontends, false, true)
	if err != nil {
		return nil, err
	}
	if frontend[0] != noFrontend {
		names = append(names, frontend[0])
	}
	return names, nil
}

// menu draws items under title and reads keys until Enter. With multi it
// returns the toggled names, and required ignores Enter while none is toggled;
// without multi it returns the name under the cursor.
func menu(keys *bufio.Reader, out io.Writer, title string, items []project.Component, multi, required bool) ([]string, error) {
	fmt.Fprintf(out, "%s\r\n", title)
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
			// Both forms put the description in the same column.
			line := fmt.Sprintf("%s %-29s %s", cursor, item.Name, item.Description)
			if multi {
				line = fmt.Sprintf("%s [%s] %-25s %s", cursor, mark, item.Name, item.Description)
			}
			fmt.Fprintf(out, "\r\x1b[2K%s\r\n", strings.TrimRight(line, " "))
		}

		key, err := keys.ReadByte()
		if err != nil {
			return nil, err
		}
		switch key {
		case 3, 4:
			return nil, errors.New("selection canceled")
		case ' ':
			selected[position] = !selected[position]
		case '\r', '\n':
			if !multi {
				return []string{items[position].Name}, nil
			}
			var names []string
			for i, item := range items {
				if selected[i] {
					names = append(names, item.Name)
				}
			}
			if len(names) > 0 || !required {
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
			prefix, err := keys.ReadByte()
			if err != nil {
				return nil, err
			}
			if prefix != '[' && prefix != 'O' {
				continue
			}
			direction, err := keys.ReadByte()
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
