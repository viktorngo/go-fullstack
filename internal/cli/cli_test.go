package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/viktorngo/go-fullstack/internal/project"
)

func TestRunHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"new", "-h"}} {
		var out bytes.Buffer
		if err := Run(project.Pins{}, args, os.Stdin, &out); err != nil || !strings.HasPrefix(out.String(), "go-fullstack project generator\n") {
			t.Errorf("%v: %q, %v", args, out.String(), err)
		}
	}
}

func TestRunRejectsBadArguments(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"bogus"}, `unknown command "bogus"`},
		{[]string{"list", "extra"}, "usage: go-fullstack list"},
		{[]string{"update", "extra"}, "usage: go-fullstack update [--dry-run]"},
		{[]string{"new"}, "usage: go-fullstack new <directory>"},
		{[]string{"new", filepath.Join(t.TempDir(), "x"), "--module", "example.com/x", "--example", "nope"}, `unknown example "nope"`},
		// The removed Todo example is rejected and the message names the valid value.
		{[]string{"new", filepath.Join(t.TempDir(), "x"), "--module", "example.com/x", "--example", "todo"}, `unknown example "todo" (valid value: order)`},
		{[]string{"new", filepath.Join(t.TempDir(), "x"), "--module", "example.com/x", "--components", "nope"}, `unknown component "nope"`},
	} {
		if err := Run(project.Pins{}, tc.args, os.Stdin, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v; want %q", tc.args, err, tc.want)
		}
	}
}

// TestAddMenuOffersOnlyMissingComponents runs `add` without names on a
// non-terminal: the menu lists the components not yet installed and refuses an
// installed one.
func TestAddMenuOffersOnlyMissingComponents(t *testing.T) {
	dir := t.TempDir()
	manifest := []byte(`{"version":1,"components":["frontend"],"example":"order"}` + "\n")
	if err := os.WriteFile(filepath.Join(dir, ".boilerplate.json"), manifest, 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	input, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	_, writeErr := writer.WriteString("frontend\n")
	if err := errors.Join(writeErr, writer.Close()); err != nil {
		t.Fatal(err)
	}
	var menu bytes.Buffer
	if err := Run(project.Pins{}, []string{"add"}, input, &menu); err == nil || !strings.Contains(err.Error(), "frontend is already installed") {
		t.Fatalf("add menu: %v", err)
	}
	if !strings.Contains(menu.String(), "  cronjob ") || strings.Contains(menu.String(), "  frontend ") {
		t.Fatalf("add menu offered:\n%s", &menu)
	}
}
