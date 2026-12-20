package project

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/viktorngo/go-fullstack/scaffold"
)

// scaffoldPrefix is where package scaffold sits in the repository.
const scaffoldPrefix = "scaffold/"

// templateFiles serves scaffold.Files at its repository paths
// (scaffold/base/..., scaffold/examples/order/..., scaffold/agent-harness/...),
// so baseDir, exampleOverlayDir and agentHarnessSource name the same directory in
// the embedded files and in a checkout.
var templateFiles = repoFS{scaffold.Files}

type repoFS struct{ files fs.ReadFileFS }

func (r repoFS) Open(name string) (fs.File, error) {
	rel, err := r.rel("open", name)
	if err != nil {
		return nil, err
	}
	file, err := r.files.Open(rel)
	return file, repoPathError(err)
}

func (r repoFS) ReadFile(name string) ([]byte, error) {
	rel, err := r.rel("open", name)
	if err != nil {
		return nil, err
	}
	data, err := r.files.ReadFile(rel)
	return data, repoPathError(err)
}

func (repoFS) rel(op, name string) (string, error) {
	rel, ok := strings.CutPrefix(name, scaffoldPrefix)
	if !ok || !fs.ValidPath(name) {
		return "", &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	return rel, nil
}

// repoPathError reports a path error at the repository path the caller used.
func repoPathError(err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return &fs.PathError{Op: pathErr.Op, Path: scaffoldPrefix + pathErr.Path, Err: pathErr.Err}
	}
	return err
}
