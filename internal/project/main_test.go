package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// repoRoot is the repository checkout the tests run in: the nearest directory
// above the package that holds go.mod. Tests read scaffold/ sources there by
// their repository paths (baseDir, exampleOverlayDir, agentHarnessSource).
var repoRoot string

// testPins are the repository's go.mod and go.sum, the pins the root main.go
// embeds and passes to the CLI.
var testPins Pins

func TestMain(m *testing.M) {
	if err := loadRepo(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func loadRepo() error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return errors.New("no go.mod above the test directory")
		}
		dir = parent
	}
	repoRoot = dir
	if testPins.GoMod, err = os.ReadFile(filepath.Join(dir, "go.mod")); err != nil {
		return err
	}
	testPins.GoSum, err = os.ReadFile(filepath.Join(dir, "go.sum"))
	return err
}

// repoPath returns the absolute path of a slash-separated repository path.
func repoPath(name string) string {
	return filepath.Join(repoRoot, filepath.FromSlash(name))
}
