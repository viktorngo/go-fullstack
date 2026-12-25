package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

const (
	manifestName = ".boilerplate.json"
	lockName     = ".boilerplate.lock"
)

const (
	exampleNone  = "none"
	exampleOrder = "order"
	// defaultExample applies when no example is requested.
	defaultExample = exampleNone
)

type manifest struct {
	Version    int      `json:"version"`
	Components []string `json:"components"`
	// Example is "none" or "order". It is required: a manifest without it is invalid.
	Example string `json:"example,omitempty"`
}

// manifestVersion is 2 for example-free projects so a CLI that predates the
// example field refuses them instead of adding example files; example projects
// keep version 1.
func manifestVersion(example string) int {
	if example == exampleNone {
		return 2
	}
	return 1
}

func marshalManifest(names []string, example string) ([]byte, error) {
	data, err := json.MarshalIndent(manifest{Version: manifestVersion(example), Components: names, Example: example}, "", "  ")
	return append(data, '\n'), err
}

// validateExample checks an example name against the selected components.
// The empty name means the default.
func validateExample(example string, names []string) error {
	switch example {
	case "", exampleNone:
		return nil
	case exampleOrder:
		if slices.ContainsFunc(names, func(name string) bool {
			return isAPIComponent(name) || isFrontendComponent(name) || name == "consumer" || name == "worker"
		}) {
			return nil
		}
		return errors.New("example order requires at least one of the rest, grpc, consumer, worker or frontend components")
	}
	return unknownExampleError(example)
}

// unknownExampleError names the valid example values so a user who still
// passes a removed one (for example "todo") sees what to use instead.
func unknownExampleError(example string) error {
	return fmt.Errorf("unknown example %q (valid values: %s, %s)", example, exampleNone, exampleOrder)
}

func readManifest(root *os.Root) (manifest, []byte, error) {
	var state manifest
	content, err := root.ReadFile(manifestName)
	if err != nil {
		return state, nil, err
	}
	if err := json.Unmarshal(content, &state); err != nil {
		return state, nil, fmt.Errorf("invalid %s: %w", manifestName, err)
	}
	if state.Version != 1 && state.Version != 2 {
		return state, nil, fmt.Errorf("unsupported %s version %d", manifestName, state.Version)
	}
	switch state.Example {
	case exampleNone, exampleOrder:
	case "":
		return state, nil, fmt.Errorf("invalid %s: missing example (valid values: %s, %s)", manifestName, exampleNone, exampleOrder)
	default:
		return state, nil, fmt.Errorf("invalid example %q in %s (valid values: %s, %s)", state.Example, manifestName, exampleNone, exampleOrder)
	}
	recorded := state.Components
	if i := slices.Index(recorded, retiredCodexComponent); i >= 0 {
		// Older projects may record the Codex harness. Its files stay in the
		// project; the entry goes with the next manifest write.
		recorded = slices.Delete(slices.Clone(recorded), i, i+1)
	}
	names, err := ParseNames(recorded)
	if err != nil || len(names) != len(recorded) || validateComponentDependencies(names) != nil {
		return state, nil, fmt.Errorf("invalid components in %s", manifestName)
	}
	state.Components = names
	return state, content, nil
}

func openProject() (*os.Root, manifest, error) {
	directory, err := os.Getwd()
	if err != nil {
		return nil, manifest{}, err
	}
	for {
		root, err := os.OpenRoot(directory)
		if err != nil {
			return nil, manifest{}, err
		}
		state, _, err := readManifest(root)
		if err == nil {
			return root, state, nil
		}
		root.Close()
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, manifest{}, err
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return nil, manifest{}, errors.New("no generated project found in this directory or its parents")
		}
		directory = parent
	}
}

func requireAbsent(name string) error {
	_, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%s already exists", name)
}

func newProject(pins Pins, directory, module string, names []string, example string) error {
	if example == "" {
		example = defaultExample
	}
	if example != exampleNone && example != exampleOrder {
		return unknownExampleError(example)
	}
	if err := validateComponentDependencies(names); err != nil {
		return err
	}
	defaultMode := slices.IndexFunc(names, isRuntimeComponent)
	if defaultMode < 0 {
		return errors.New("select at least one runtime component")
	}
	pinned, sums, err := pinnedMod(pins, slices.Contains(names, oauth2Component))
	if err != nil {
		return err
	}
	if err := pinned.AddModuleStmt(module); err != nil {
		return err
	}
	goMod, err := pinned.Format()
	if err != nil {
		return err
	}
	files, err := render(append(slices.Clone(base), sourcePaths(names, example)...), names, module, example)
	if err != nil {
		return err
	}
	compose, err := renderComposeFor(names, true, example, module)
	if err != nil {
		return err
	}
	files[composeFile], files[generatedComposeFile] = []byte(composeEntry), compose
	state, err := marshalManifest(names, example)
	if err != nil {
		return err
	}
	files["go.mod"], files["go.sum"] = goMod, sums
	files["cmd/server/defaults.go"] = fmt.Appendf(nil, "package main\n\nconst (\n\tdefaultMode   = %q\n\tdefaultConfig = \"./configs\"\n)\n", names[defaultMode])

	dir, err := os.MkdirTemp(filepath.Dir(directory), ".boilerplate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := writeStage(dir, files); err != nil {
		return err
	}
	if err := generateProtos(dir, files, true, files["buf.api.yaml"] != nil); err != nil {
		return err
	}
	// Reserve the output directory after protobuf generation has succeeded.
	if err := os.Mkdir(directory, 0755); err != nil {
		return err
	}
	if err := populateProject(directory, files, state); err != nil {
		return errors.Join(err, os.Remove(directory))
	}
	return nil
}

func populateProject(directory string, files map[string][]byte, state []byte) (err error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	lock, err := lockProject(root)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, lock.Close())
		if err != nil {
			_, pendingErr := root.Lstat(pendingAdd)
			_, manifestErr := root.Lstat(manifestName)
			if errors.Is(pendingErr, fs.ErrNotExist) && errors.Is(manifestErr, fs.ErrNotExist) {
				err = errors.Join(err, root.RemoveAll(lockName))
			}
		}
	}()
	return applyAdd(root, files, []rewrite{{name: manifestName, next: state}})
}

func addComponents(pins Pins, root *os.Root, requested []string) ([]string, error) {
	lock, err := lockProject(root)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	state, oldManifest, err := readManifest(root)
	if err != nil {
		return nil, err
	}
	added := slices.DeleteFunc(slices.Clone(requested), func(name string) bool {
		return slices.Contains(state.Components, name)
	})
	if len(added) == 0 {
		return nil, nil
	}
	names, err := ParseNames(append(state.Components, added...))
	if err != nil {
		return nil, err
	}
	if err := validateComponentDependencies(names); err != nil {
		return nil, err
	}

	mod, oldMod, err := readProjectMod(root)
	if err != nil {
		return nil, err
	}
	previous := sourcePaths(state.Components, state.Example)
	paths := slices.DeleteFunc(sourcePaths(names, state.Example), func(name string) bool {
		return slices.Contains(previous, name)
	})
	withMigrations := false
	if state.Example != exampleNone && slices.ContainsFunc(names, func(name string) bool { return exampleUsesDatabase(name, state.Example) }) {
		mainSource, err := root.ReadFile("cmd/server/main.go")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		// Older scaffolds rely on Ent at startup and cannot run the new command.
		withMigrations = bytes.Contains(mainSource, []byte("var migrationCommand "))
		if !withMigrations {
			paths = slices.DeleteFunc(paths, func(name string) bool {
				return slices.Contains(exampleMigrationFiles, name)
			})
		}
	}
	if state.Example == exampleNone && slices.ContainsFunc(names, usesDatabase) {
		withMigrations, err = canMigrate(root, paths)
		if err != nil {
			return nil, err
		}
		if !withMigrations {
			paths = slices.DeleteFunc(paths, func(name string) bool {
				return slices.Contains(noneMigrationFiles, name)
			})
		}
	}
	addsAPI := slices.ContainsFunc(added, isAPIComponent)
	addsOAuth2 := slices.Contains(added, oauth2Component)
	authSource, hasExistingOAuth2, err := existingOAuth2(root, state.Components)
	if err != nil {
		return nil, err
	}
	withOAuth2 := hasExistingOAuth2 || slices.Contains(names, oauth2Component)
	if addsAPI && authSource == nil && !withOAuth2 && !slices.Contains(paths, oauth2DisabledSource) {
		// A pre-OAuth2 project may never have received the shared API provider.
		paths = append(paths, oauth2DisabledSource)
	}
	if addsAPI && authSource == nil && slices.Contains(state.Components, oauth2Component) {
		return nil, fmt.Errorf("installed oauth2 component is missing %s", oauth2ServerFile)
	}
	if slices.ContainsFunc(added, isFrontendComponent) {
		// Keep shared frontend files that the project already owns.
		shared := frontendFiles(state.Example)
		paths = slices.DeleteFunc(paths, func(name string) bool { return slices.Contains(shared, name) })
		for _, name := range shared {
			if _, err := root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
				paths = append(paths, name)
			} else if err != nil {
				return nil, err
			}
		}
	}
	files, err := render(paths, added, mod.Module.Mod.Path, state.Example)
	if err != nil {
		return nil, err
	}
	if config := files["configs/order.yaml"]; config != nil && !withMigrations {
		files["configs/order.yaml"] = bytes.Replace(config, []byte("auto_migrate: false"), []byte("auto_migrate: true"), 1)
	}

	var updates []rewrite
	if addsOAuth2 {
		updates, err = installOAuth2(root, files, state.Components, authSource, hasExistingOAuth2)
		if err != nil {
			return nil, err
		}
	}
	if slices.Contains(added, claudeHarnessComponent) {
		harnessUpdates, err := installHarness(root, files)
		if err != nil {
			return nil, err
		}
		updates = append(updates, harnessUpdates...)
	}
	addsRuntime := slices.ContainsFunc(added, isRuntimeComponent)
	if addsRuntime || addsOAuth2 {
		// Ent and the injectors use the project's module. Restore template
		// pins if tidy removed dependencies before adding a runtime.
		var minimumPins []string
		if addsOAuth2 || (addsAPI && withOAuth2) {
			minimumPins = append(slices.Clone(oauth2Modules), "golang.org/x/time")
		}
		var selectedModules []string
		if !addsRuntime {
			selectedModules = minimumPins
		}
		depUpdates, err := dependencies(pins, root, mod, oldMod, withOAuth2, minimumPins, selectedModules...)
		if err != nil {
			return nil, err
		}
		updates = append(updates, depUpdates...)
		composeNames := names
		if withOAuth2 && !slices.Contains(names, oauth2Component) {
			// Keep Compose settings for projects that already received bundled OAuth2.
			composeNames = append(slices.Clone(names), oauth2Component)
		}
		composeUpdates, err := updateCompose(root, files, composeNames, withMigrations, state.Example, mod.Module.Mod.Path)
		if err != nil {
			return nil, err
		}
		updates = append(updates, composeUpdates...)
	}
	newManifest, err := marshalManifest(names, state.Example)
	if err != nil {
		return nil, err
	}
	updates = append(updates, rewrite{name: manifestName, old: oldManifest, next: newManifest})
	if files["buf.api.yaml"] != nil {
		dir, err := os.MkdirTemp("", "boilerplate-proto-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		if err := writeStage(dir, files); err != nil {
			return nil, err
		}
		if err := generateProtos(dir, files, false, true); err != nil {
			return nil, err
		}
	}
	if err := applyAdd(root, files, updates); err != nil {
		return nil, err
	}
	return added, nil
}

type rewrite struct {
	name      string
	old, next []byte
}

func readProjectMod(root *os.Root) (*modfile.File, []byte, error) {
	old, err := root.ReadFile("go.mod")
	if err != nil {
		return nil, nil, err
	}
	mod, err := modfile.Parse("go.mod", old, nil)
	if err != nil {
		return nil, nil, err
	}
	if mod.Module == nil {
		return nil, nil, errors.New("go.mod has no module declaration")
	}
	if err := ValidateModule(mod.Module.Mod.Path); err != nil {
		return nil, nil, err
	}
	return mod, old, nil
}

func dependencies(pins Pins, root *os.Root, mod *modfile.File, oldMod []byte, withOAuth2 bool, minimumPins []string, modules ...string) ([]rewrite, error) {
	template, templateSums, err := pinnedMod(pins, withOAuth2)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]string, len(mod.Require))
	for _, req := range mod.Require {
		existing[req.Mod.Path] = req.Mod.Version
	}
	var updates []rewrite
	changed := false
	for _, req := range template.Require {
		path := req.Mod.Path
		if len(modules) != 0 && !slices.Contains(modules, path) {
			continue
		}
		version, present := existing[path]
		if !present {
			mod.AddNewRequire(path, req.Mod.Version, req.Indirect)
			changed = true
		} else if slices.Contains(minimumPins, path) && semver.Compare(version, req.Mod.Version) < 0 {
			if err := mod.AddRequire(path, req.Mod.Version); err != nil {
				return nil, err
			}
			changed = true
		}
	}
	mod.SortBlocks()
	next, err := mod.Format()
	if err != nil {
		return nil, err
	}
	if changed && !bytes.Equal(oldMod, next) {
		updates = append(updates, rewrite{"go.mod", oldMod, next})
	}
	oldSums, err := root.ReadFile("go.sum")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	checksums := make(map[string]bool)
	for _, line := range strings.FieldsFunc(string(oldSums), func(r rune) bool { return r == '\n' }) {
		checksums[line] = true
	}
	previous := len(checksums)
	for _, line := range strings.FieldsFunc(string(templateSums), func(r rune) bool { return r == '\n' }) {
		name, _, _ := strings.Cut(line, " ")
		if len(modules) == 0 || slices.Contains(modules, name) {
			checksums[line] = true
		}
	}
	if len(checksums) > previous {
		next := strings.Join(slices.Sorted(maps.Keys(checksums)), "\n") + "\n"
		updates = append(updates, rewrite{"go.sum", oldSums, []byte(next)})
	}
	return updates, nil
}

// canMigrate reports whether a project without an example can build and run
// the Compose migrate job once paths are added. Skeletons created before it
// shipped migrations have no migration stage in their Dockerfile.
func canMigrate(root *os.Root, paths []string) (bool, error) {
	dockerfile, err := root.ReadFile("Dockerfile")
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !bytes.Contains(dockerfile, []byte("FROM runtime AS migration")) {
		return false, nil
	}
	for _, name := range []string{"atlas.hcl", "cmd/server/migrate.go", "deploy/migrations/.gitkeep"} {
		if slices.Contains(paths, name) {
			continue
		}
		// The placeholder may be gone once the project has migrations.
		if _, err := root.Stat(strings.TrimSuffix(name, "/.gitkeep")); errors.Is(err, fs.ErrNotExist) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	return true, nil
}
