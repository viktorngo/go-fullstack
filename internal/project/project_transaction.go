package project

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

const (
	pendingAdd  = lockName + "/pending"
	cleanedAdd  = lockName + "/cleanup"
	addPlanPath = pendingAdd + "/plan.json"
)

var errProjectLocked = fmt.Errorf("project is locked by %s", lockName)

// The OS releases the lock after a crash. Keep the lock inode in place so
// concurrent commands always contend for the same lock.
func lockProject(root *os.Root) (*os.File, error) {
	if err := root.Mkdir(lockName, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := root.Lstat(lockName)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s must be a directory", lockName)
	}
	lock, err := root.OpenFile(lockName+"/guard", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryProjectLock(lock); err != nil {
		lock.Close()
		return nil, err
	}
	// Older generated projects do not ignore this directory at the root.
	ignore, err := root.OpenFile(lockName+"/.gitignore", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err == nil {
		_, writeErr := ignore.WriteString("*\n")
		err = errors.Join(writeErr, ignore.Close())
	} else if errors.Is(err, fs.ErrExist) {
		err = nil
	}
	if err != nil {
		lock.Close()
		return nil, err
	}
	if err := recoverAdd(root); err != nil {
		lock.Close()
		return nil, fmt.Errorf("recover project add: %w", err)
	}
	return lock, nil
}

// A preview can lock an existing guard, but must never create one or recover a transaction.
func lockProjectPreview(root *os.Root) (*os.File, error) {
	info, err := root.Lstat(lockName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s must be a directory", lockName)
	}
	guard := lockName + "/guard"
	info, err = root.Lstat(guard)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file", guard)
	}
	lock, err := root.Open(guard)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if lock != nil {
		if err := tryProjectLock(lock); err != nil {
			lock.Close()
			return nil, err
		}
	}
	if err := checkPreviewJournal(root); err != nil {
		if lock != nil {
			lock.Close()
		}
		return nil, err
	}
	return lock, nil
}

func checkPreviewJournal(root *os.Root) error {
	pending, err := inspectProjectJournal(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if pending {
		return fmt.Errorf("cannot preview while %s exists: a project transaction needs recovery", pendingAdd)
	}
	return nil
}

type projectAdd struct {
	Changes []projectChange
	Dirs    []string
}

type projectChange struct {
	Name    string
	Replace bool
	Sum     [sha256.Size]byte
}

func stagedChange(index int, suffix string) string {
	return fmt.Sprintf("%s/%d.%s", pendingAdd, index, suffix)
}

func applyAdd(root *os.Root, files map[string][]byte, updates []rewrite) error {
	plan, err := stageAdd(root, files, updates)
	if err != nil {
		return errors.Join(err, recoverAdd(root))
	}
	for _, dir := range plan.Dirs {
		if err := root.Mkdir(dir, 0755); err != nil {
			return errors.Join(err, recoverAdd(root))
		}
	}
	for index, change := range plan.Changes {
		if err := publishChange(root, index, change); err != nil {
			return errors.Join(err, recoverAdd(root))
		}
	}
	return finishAdd(root)
}

func stageAdd(root *os.Root, files map[string][]byte, updates []rewrite) (projectAdd, error) {
	var plan projectAdd
	dirs := make(map[string]bool)
	if err := root.Mkdir(pendingAdd, 0700); err != nil {
		return plan, err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := checkAddPath(root, name, dirs); err != nil {
			return plan, err
		}
		data := files[name]
		if err := root.WriteFile(stagedChange(len(plan.Changes), "next"), data, 0644); err != nil {
			return plan, err
		}
		plan.Changes = append(plan.Changes, projectChange{Name: name, Sum: sha256.Sum256(data)})
	}
	for _, update := range updates {
		index := len(plan.Changes)
		mode := fs.FileMode(0644)
		replace := update.old != nil
		if replace {
			info, err := checkRewrite(root, update.name, update.old)
			if err != nil {
				return plan, err
			}
			mode = info.Mode().Perm()
			backup := stagedChange(index, "before")
			if err := root.WriteFile(backup, update.old, mode); err != nil {
				return plan, err
			}
			if err := root.Chmod(backup, mode); err != nil {
				return plan, err
			}
		} else if err := checkNewRewrite(root, update.name); err != nil {
			return plan, err
		}
		next := stagedChange(index, "next")
		if err := root.WriteFile(next, update.next, mode); err != nil {
			return plan, err
		}
		if replace {
			if err := root.Chmod(next, mode); err != nil {
				return plan, err
			}
		}
		plan.Changes = append(plan.Changes, projectChange{update.name, replace, sha256.Sum256(update.next)})
	}
	plan.Dirs = slices.Sorted(maps.Keys(dirs))
	data, err := json.Marshal(plan)
	if err != nil {
		return plan, err
	}
	if err := root.WriteFile(addPlanPath+".tmp", data, 0600); err != nil {
		return plan, err
	}
	return plan, root.Rename(addPlanPath+".tmp", addPlanPath)
}

func checkAddPath(root *os.Root, name string, dirs map[string]bool) error {
	if _, err := root.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("cannot add component: %s already exists", name)
	}
	for dir := filepath.Dir(name); dir != "." && !dirs[dir]; dir = filepath.Dir(dir) {
		info, err := root.Stat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			dirs[dir] = true
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("cannot add component: %s must be a directory", dir)
		}
		break
	}
	return nil
}

func checkNewRewrite(root *os.Root, name string) error {
	_, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%s changed during generation, retry the command", name)
}

func checkRewrite(root *os.Root, name string, expected []byte) (fs.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("cannot update %s: expected a regular file", name)
	}
	current, err := root.ReadFile(name)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(current, expected) {
		return nil, fmt.Errorf("%s changed during generation, retry the command", name)
	}
	return info, nil
}

func publishChange(root *os.Root, index int, change projectChange) error {
	next := stagedChange(index, "next")
	if !change.Replace {
		return root.Link(next, change.Name)
	}
	previous, err := root.ReadFile(stagedChange(index, "before"))
	if err != nil {
		return err
	}
	if _, err := checkRewrite(root, change.Name, previous); err != nil {
		return err
	}
	link := stagedChange(index, "publish")
	if err := root.Link(next, link); err != nil {
		return err
	}
	return root.Rename(link, change.Name)
}

func inspectProjectJournal(root *os.Root) (bool, error) {
	entries, err := fs.ReadDir(root.FS(), lockName)
	if err != nil {
		return false, err
	}
	pending := false
	for _, entry := range entries {
		switch entry.Name() {
		case "pending":
			pending = true
		case ".gitignore", "guard", "cleanup":
		default:
			return false, fmt.Errorf("%s contains files from an older CLI; review its backups before removing the lock", lockName)
		}
	}
	return pending, nil
}

func recoverAdd(root *os.Root) error {
	if _, err := inspectProjectJournal(root); err != nil {
		return err
	}
	if err := root.RemoveAll(cleanedAdd); err != nil {
		return err
	}
	data, err := root.ReadFile(addPlanPath)
	if errors.Is(err, fs.ErrNotExist) {
		// Staging was interrupted before the plan could be published.
		return root.RemoveAll(pendingAdd)
	}
	if err != nil {
		return err
	}
	var plan projectAdd
	if err := json.Unmarshal(data, &plan); err != nil {
		return err
	}
	for index, change := range slices.Backward(plan.Changes) {
		if err := rollbackChange(root, index, change); err != nil {
			return err
		}
	}
	for _, dir := range slices.Backward(plan.Dirs) {
		entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			if err := root.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return finishAdd(root)
}

func rollbackChange(root *os.Root, index int, change projectChange) error {
	current, err := root.Lstat(change.Name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	staged, err := root.Lstat(stagedChange(index, "next"))
	if err != nil {
		return err
	}
	// A different inode belongs to the project or an editor, not this add.
	if !os.SameFile(current, staged) {
		return nil
	}
	data, err := root.ReadFile(change.Name)
	if err != nil {
		return err
	}
	if sha256.Sum256(data) != change.Sum {
		return fmt.Errorf("%s was edited after being added; resolve the edit before retrying", change.Name)
	}
	if change.Replace {
		return root.Rename(stagedChange(index, "before"), change.Name)
	}
	return root.Remove(change.Name)
}

func finishAdd(root *os.Root) error {
	// Rename before cleanup so interruption during deletion cannot expose a
	// committed or already rolled-back transaction as pending.
	if err := root.Rename(pendingAdd, cleanedAdd); err != nil {
		return err
	}
	return root.RemoveAll(cleanedAdd)
}
