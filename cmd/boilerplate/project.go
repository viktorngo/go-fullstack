package main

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
)

const (
	manifestName = ".boilerplate.json"
	lockName     = ".boilerplate.lock"
)

type manifest struct {
	Version    int      `json:"version"`
	Components []string `json:"components"`
}

func marshalManifest(names []string) ([]byte, error) {
	data, err := json.MarshalIndent(manifest{Version: 1, Components: names}, "", "  ")
	return append(data, '\n'), err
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
	if state.Version != 1 {
		return state, nil, fmt.Errorf("unsupported %s version %d", manifestName, state.Version)
	}
	names, err := parseNames(state.Components)
	if err != nil || len(names) != len(state.Components) {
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

func newProject(directory, module string, names []string) error {
	defaultMode := slices.IndexFunc(names, isRuntimeComponent)
	if defaultMode < 0 {
		return errors.New("select at least one runtime component")
	}
	pinned, sums, err := pinnedMod()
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
	files, err := render(append(slices.Clone(base), sourcePaths(names)...), names, module)
	if err != nil {
		return err
	}
	compose, err := renderCompose(names)
	if err != nil {
		return err
	}
	files[composeFile], files[generatedComposeFile] = []byte(composeEntry), compose
	state, err := marshalManifest(names)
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

func populateProject(directory string, files map[string][]byte, state []byte) error {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Mkdir(lockName, 0700); err != nil {
		return err
	}
	defer root.RemoveAll(lockName)
	return applyAdd(root, files, []rewrite{{name: manifestName, next: state}})
}

func addComponents(root *os.Root, requested []string) ([]string, error) {
	if err := root.Mkdir(lockName, 0700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("project is locked by %s", lockName)
		}
		return nil, err
	}
	defer root.RemoveAll(lockName)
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
	names, err := parseNames(append(state.Components, added...))
	if err != nil {
		return nil, err
	}

	oldMod, err := root.ReadFile("go.mod")
	if err != nil {
		return nil, err
	}
	mod, err := modfile.Parse("go.mod", oldMod, nil)
	if err != nil {
		return nil, err
	}
	if mod.Module == nil {
		return nil, errors.New("go.mod has no module declaration")
	}
	if err := validateModule(mod.Module.Mod.Path); err != nil {
		return nil, err
	}
	previous := sourcePaths(state.Components)
	paths := slices.DeleteFunc(sourcePaths(names), func(name string) bool {
		return slices.Contains(previous, name)
	})
	if slices.ContainsFunc(added, isFrontendComponent) {
		// Keep shared frontend files that the project already owns.
		paths = slices.DeleteFunc(paths, func(name string) bool { return slices.Contains(frontendShared, name) })
		for _, name := range frontendShared {
			if _, err := root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
				paths = append(paths, name)
			} else if err != nil {
				return nil, err
			}
		}
	}
	files, err := render(paths, added, mod.Module.Mod.Path)
	if err != nil {
		return nil, err
	}

	var updates []rewrite
	if slices.ContainsFunc(added, isRuntimeComponent) {
		// Ent and the injectors use the project's module. Restore template
		// pins if tidy removed dependencies before adding a runtime.
		updates, err = dependencies(root, mod, oldMod)
		if err != nil {
			return nil, err
		}
		composeUpdates, err := updateCompose(root, files, names)
		if err != nil {
			return nil, err
		}
		updates = append(updates, composeUpdates...)
	}
	newManifest, err := marshalManifest(names)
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

func dependencies(root *os.Root, mod *modfile.File, oldMod []byte) ([]rewrite, error) {
	template, templateSums, err := pinnedMod()
	if err != nil {
		return nil, err
	}
	existing := make(map[string]bool, len(mod.Require))
	for _, req := range mod.Require {
		existing[req.Mod.Path] = true
	}
	var updates []rewrite
	for _, req := range template.Require {
		if !existing[req.Mod.Path] {
			mod.AddNewRequire(req.Mod.Path, req.Mod.Version, req.Indirect)
		}
	}
	mod.SortBlocks()
	next, err := mod.Format()
	if err != nil {
		return nil, err
	}
	if len(existing) != len(mod.Require) && !bytes.Equal(oldMod, next) {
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
		checksums[line] = true
	}
	if len(checksums) > previous {
		next := strings.Join(slices.Sorted(maps.Keys(checksums)), "\n") + "\n"
		updates = append(updates, rewrite{"go.sum", oldSums, []byte(next)})
	}
	return updates, nil
}

// applyAdd only creates new component files. The lock also holds backups of
// shared metadata until every write has succeeded.
func applyAdd(root *os.Root, files map[string][]byte, updates []rewrite) (err error) {
	names := slices.Sorted(maps.Keys(files))
	for _, name := range names {
		_, err := root.Lstat(name)
		if !errors.Is(err, fs.ErrNotExist) {
			if err != nil {
				return err
			}
			return fmt.Errorf("cannot add component: %s already exists", name)
		}
	}
	for _, file := range updates {
		info, err := root.Lstat(file.name)
		if file.old == nil && errors.Is(err, fs.ErrNotExist) {
			err = root.WriteFile(filepath.Join(lockName, file.name+".new"), file.next, 0644)
			if err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cannot update %s: expected a regular file", file.name)
		}
		current, err := root.ReadFile(file.name)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, file.old) {
			return fmt.Errorf("%s changed during generation, retry add", file.name)
		}
		if err := root.WriteFile(filepath.Join(lockName, file.name+".old"), file.old, info.Mode().Perm()); err != nil {
			return err
		}
		if err := root.WriteFile(filepath.Join(lockName, file.name+".new"), file.next, info.Mode().Perm()); err != nil {
			return err
		}
	}
	var added []string
	var dirs []string
	var updated []rewrite
	defer func() {
		if err == nil {
			return
		}
		for _, file := range slices.Backward(updated) {
			if file.old == nil {
				err = errors.Join(err, root.Remove(file.name))
			} else {
				err = errors.Join(err, root.Rename(filepath.Join(lockName, file.name+".old"), file.name))
			}
		}
		for _, name := range slices.Backward(added) {
			err = errors.Join(err, root.Remove(name))
		}
		for _, name := range slices.Backward(dirs) {
			err = errors.Join(err, root.Remove(name))
		}
	}()
	for _, name := range names {
		if err := mkdirParents(root, filepath.Dir(name), &dirs); err != nil {
			return err
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		added = append(added, name)
		_, writeErr := f.Write(files[name])
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return err
		}
	}
	for _, file := range updates {
		if err := root.Rename(filepath.Join(lockName, file.name+".new"), file.name); err != nil {
			return err
		}
		updated = append(updated, file)
	}
	return nil
}

func mkdirParents(root *os.Root, name string, created *[]string) error {
	if name == "." {
		return nil
	}
	if err := mkdirParents(root, filepath.Dir(name), created); err != nil {
		return err
	}
	err := root.Mkdir(name, 0755)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err == nil {
		*created = append(*created, name)
	}
	return err
}
