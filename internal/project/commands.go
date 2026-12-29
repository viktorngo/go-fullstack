package project

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"golang.org/x/mod/module"
)

// ExampleOrder is the example domain `new --example` accepts.
const ExampleOrder = exampleOrder

// Component is a catalog entry as the CLI shows it.
type Component struct {
	Name, Description string
	// Frontend marks the SPAs, of which a project has at most one.
	Frontend bool
}

// Catalog returns every component in display order.
func Catalog() []Component {
	return components(catalog)
}

func components(items []component) []Component {
	out := make([]Component, len(items))
	for i, item := range items {
		out[i] = Component{Name: item.name, Description: item.description, Frontend: isFrontendComponent(item.name)}
	}
	return out
}

// Chooser asks the user to pick from items and returns the chosen names.
type Chooser func(items []Component) ([]string, error)

// DatabaseChooser asks the user for the database of a project. The empty answer
// means the default.
type DatabaseChooser func() (string, error)

// New renders a project with the given components into directory, which must
// not exist. The empty example and database mean the defaults.
func New(pins Pins, directory, module string, names []string, example, database string) error {
	return newProject(pins, directory, module, names, example, database)
}

// RequireAbsent fails when name exists.
func RequireAbsent(name string) error {
	return requireAbsent(name)
}

// ValidateExample checks that names support example.
func ValidateExample(example string, names []string) error {
	return validateExample(example, names)
}

// List prints the catalog of the project in the working directory or its
// parents, marking installed components.
func List(out io.Writer) error {
	root, current, err := openProject()
	if err != nil {
		return err
	}
	defer root.Close()
	for _, item := range catalog {
		mark := " "
		if slices.Contains(current.Components, item.name) {
			mark = "x"
		}
		fmt.Fprintf(out, "[%s] %-25s %s\n", mark, item.name, item.description)
	}
	return nil
}

// Add installs components into the project in the working directory or its
// parents. args are component names as ParseNames accepts them; with none,
// choose picks from the components that can still be added, after an
// interrupted add has been recovered. The empty database means none was asked
// for: chooseDatabase then picks one when choose picked the first components
// that need it.
func Add(pins Pins, out io.Writer, args []string, database string, choose Chooser, chooseDatabase DatabaseChooser) error {
	if err := ValidateDatabase(database); err != nil {
		return err
	}
	root, _, err := openProject()
	if err != nil {
		return err
	}
	defer root.Close()
	var requested []string
	if len(args) > 0 {
		requested, err = ParseNames(args)
	} else {
		// Recover before deciding which components are still available.
		lock, lockErr := lockProject(root)
		if lockErr != nil {
			return lockErr
		}
		current, _, readErr := readManifest(root)
		if err := errors.Join(readErr, lock.Close()); err != nil {
			return err
		}
		if NeedsDatabase(current.Components) {
			if _, err := resolveAddedDatabase(current, current.Components, database); err != nil {
				return err
			}
		}
		hasFrontend := frontendOf(current.Components) != ""
		available := slices.DeleteFunc(slices.Clone(catalog), func(c component) bool {
			return slices.Contains(current.Components, c.name) || hasFrontend && isFrontendComponent(c.name)
		})
		if len(available) == 0 {
			fmt.Fprintln(out, "All components are installed.")
			return nil
		}
		requested, err = choose(components(available))
		if err == nil {
			err = checkChosen(current.Components, requested)
		}
		if err == nil && database == "" && current.Database == "" && current.Example == exampleNone && NeedsDatabase(requested) {
			database, err = chooseDatabase()
		}
		if err == nil {
			fmt.Fprintf(out, "Adding %s...\n", strings.Join(requested, ", "))
		}
	}
	if err != nil {
		return err
	}
	added, err := addComponents(pins, root, out, requested, database)
	if err != nil {
		return err
	}
	if len(added) == 0 {
		fmt.Fprintln(out, "Requested components are already installed.")
	} else {
		fmt.Fprintf(out, "Added %s\n", strings.Join(added, ", "))
	}
	return nil
}

// checkChosen rejects names from a Chooser that cannot be added. Names given
// on the command line that are already installed are a no-op instead.
func checkChosen(installed, chosen []string) error {
	if err := checkFrontendConflict(installed, chosen); err != nil {
		return err
	}
	for _, name := range chosen {
		if slices.Contains(installed, name) {
			return fmt.Errorf("%s is already installed", name)
		}
	}
	return nil
}

// Update applies template updates to the project in the working directory or
// its parents. With dryRun it prints the plan and writes nothing.
func Update(pins Pins, out io.Writer, dryRun bool) error {
	root, _, err := openProject()
	if err != nil {
		return err
	}
	defer root.Close()
	plan, err := updateProject(pins, root, dryRun)
	if err != nil {
		return err
	}
	if dryRun {
		return printUpdatePlan(out, plan)
	}
	if plan.empty() {
		fmt.Fprintln(out, "Project is up to date.")
	} else {
		fmt.Fprintln(out, "Updated rest with Swagger UI. It is disabled by default.")
	}
	return nil
}

// ValidateModule checks that name is a valid Go module path.
func ValidateModule(name string) error {
	if err := module.CheckImportPath(name); err != nil {
		return err
	}
	if _, _, ok := module.SplitPathVersion(name); !ok {
		return fmt.Errorf("invalid Go module major version in %q", name)
	}
	return nil
}

// ParseNames resolves comma-separated component names into catalog order.
func ParseNames(args []string) ([]string, error) {
	selected := make(map[string]bool)
	for _, part := range args {
		for _, word := range strings.Split(part, ",") {
			name := strings.TrimSpace(word)
			// The harness was a component before every project received it.
			if name == "agent-harness" || name == "agent-harness-claude-code" {
				return nil, fmt.Errorf("the agent harness is part of every new project; remove %q from the component list", name)
			}
			if !slices.ContainsFunc(catalog, func(item component) bool { return item.name == name }) {
				if name == "frontend" {
					return nil, fmt.Errorf("unknown component %q; choose %s", name, frontendChoices())
				}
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

// frontendChoices lists the frontend components as "a, b or c".
func frontendChoices() string {
	var names []string
	for _, item := range catalog {
		if isFrontendComponent(item.name) {
			names = append(names, item.name)
		}
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}
