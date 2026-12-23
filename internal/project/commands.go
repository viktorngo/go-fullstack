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
}

// Catalog returns every component in display order.
func Catalog() []Component {
	return components(catalog)
}

func components(items []component) []Component {
	out := make([]Component, len(items))
	for i, item := range items {
		out[i] = Component{Name: item.name, Description: item.description}
	}
	return out
}

// Chooser asks the user to pick from items and returns the chosen names.
type Chooser func(items []Component) ([]string, error)

// New renders a project with the given components into directory, which must
// not exist.
func New(pins Pins, directory, module string, names []string, example string) error {
	return newProject(pins, directory, module, names, example)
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
// choose picks from the components not yet installed, after an interrupted
// add has been recovered.
func Add(pins Pins, out io.Writer, args []string, choose Chooser) error {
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
		available := slices.DeleteFunc(slices.Clone(catalog), func(c component) bool {
			return slices.Contains(current.Components, c.name)
		})
		if len(available) == 0 {
			fmt.Fprintln(out, "All components are installed.")
			return nil
		}
		requested, err = choose(components(available))
	}
	if err != nil {
		return err
	}
	added, err := addComponents(pins, root, requested)
	if err != nil {
		return err
	}
	if len(added) == 0 {
		fmt.Fprintln(out, "Requested components are already installed.")
	} else {
		fmt.Fprintf(out, "Added %s\n", strings.Join(added, ", "))
	}
	if slices.Contains(added, claudeHarnessComponent) && !importsHarness(root) {
		fmt.Fprintf(out, "%s was kept. Add this line to it: %s\n", harnessClaudeMD, harnessImport)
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

// ParseNames resolves comma-separated component names (and the agent-harness
// alias) into catalog order.
func ParseNames(args []string) ([]string, error) {
	selected := make(map[string]bool)
	for _, part := range args {
		for _, word := range strings.Split(part, ",") {
			name := strings.TrimSpace(word)
			if name == agentHarnessAlias {
				selected[claudeHarnessComponent] = true
				continue
			}
			if name == retiredCodexComponent {
				return nil, fmt.Errorf("component %q is no longer supported; use %q", name, claudeHarnessComponent)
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
