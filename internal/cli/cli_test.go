package cli

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
		if !strings.Contains(out.String(), "--database mysql|postgres|none") {
			t.Errorf("%v: help does not name --database: %q", args, out.String())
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
		{[]string{"new", filepath.Join(t.TempDir(), "x"), "--module", "example.com/x", "--components", "rest", "--database", "oracle"}, `unknown database "oracle"`},
		{[]string{"new", filepath.Join(t.TempDir(), "x"), "--module", "example.com/x", "--components", "rest", "--example", "order", "--database", "postgres"}, "example order supports only mysql"},
		{[]string{"new", filepath.Join(t.TempDir(), "x"), "--module", "example.com/x", "--components", "cronjob", "--database", "postgres"}, "--database needs rest, grpc, consumer or worker"},
	} {
		if err := Run(project.Pins{}, tc.args, os.Stdin, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v; want %q", tc.args, err, tc.want)
		}
	}
}

// TestAddMenuOffersOnlyMissingComponents runs `add` without names on a
// non-terminal: the menu lists only the components that can still be added and
// refuses the others.
func TestAddMenuOffersOnlyMissingComponents(t *testing.T) {
	for _, tc := range []struct {
		input, want string
	}{
		{"rest\n", "rest is already installed"},
		{"frontend-vue\n", "frontend-react is already installed and a project has one frontend; frontend-vue cannot be added"},
	} {
		t.Run(strings.TrimSpace(tc.input), func(t *testing.T) {
			dir := t.TempDir()
			manifest := []byte(`{"version":3,"components":["rest","frontend-react"],"example":"none"}` + "\n")
			if err := os.WriteFile(filepath.Join(dir, ".boilerplate.json"), manifest, 0644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			input, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer input.Close()
			_, writeErr := writer.WriteString(tc.input)
			if err := errors.Join(writeErr, writer.Close()); err != nil {
				t.Fatal(err)
			}
			var menu bytes.Buffer
			if err := Run(project.Pins{}, []string{"add"}, input, &menu); err == nil || err.Error() != tc.want {
				t.Fatalf("add menu: %v; want %q", err, tc.want)
			}
			if !strings.Contains(menu.String(), "  cronjob ") || strings.Contains(menu.String(), "  frontend-") {
				t.Fatalf("add menu offered:\n%s", &menu)
			}
		})
	}
}

func TestSelectComponents(t *testing.T) {
	rest := project.Component{Name: "rest"}
	grpc := project.Component{Name: "grpc"}
	react := project.Component{Name: "frontend-react", Frontend: true}
	vue := project.Component{Name: "frontend-vue", Frontend: true}
	all := []project.Component{rest, grpc, react, vue}
	for name, test := range map[string]struct {
		items []project.Component
		keys  string
		want  []string
		err   string
	}{
		"component and frontend":    {all, " \rj\r", []string{"rest", "frontend-react"}, ""},
		"component without a UI":    {all, " \r\r", []string{"rest"}, ""},
		"frontend only":             {all, "\rj\r", []string{"frontend-vue"}, ""},
		"arrow keys":                {all, "\x1b[B \r\x1b[B\x1b[B\r", []string{"grpc", "frontend-vue"}, ""},
		"frontend installed":        {[]project.Component{rest, grpc}, "\r \r", []string{"rest"}, ""},
		"only frontend missing":     {[]project.Component{react, vue}, "\r", []string{"frontend-react"}, ""},
		"cancel in the first step":  {all, " \x03", nil, "selection canceled"},
		"cancel in the second step": {all, " \r\x03", nil, "selection canceled"},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := selectComponents(bufio.NewReader(strings.NewReader(test.keys)), &out, test.items)
			if (err == nil) != (test.err == "") || (err != nil && err.Error() != test.err) {
				t.Fatalf("error %v, want %q", err, test.err)
			}
			if !slices.Equal(got, test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}

func TestSelectComponentsText(t *testing.T) {
	const (
		first  = "Select components with ↑/↓, Space to toggle, Enter to confirm."
		second = "Select a frontend with ↑/↓, Enter to confirm."
	)
	items := []project.Component{{Name: "rest"}, {Name: "frontend-react", Frontend: true}}
	output := func(keys string) (string, string) {
		t.Helper()
		var out bytes.Buffer
		if _, err := selectComponents(bufio.NewReader(strings.NewReader(keys)), &out, items); err != nil {
			t.Fatal(err)
		}
		before, after, found := strings.Cut(out.String(), second)
		if !strings.HasPrefix(before, first) || !found {
			t.Fatalf("titles missing:\n%q", out.String())
		}
		return before, after
	}
	before, after := output(" \r\r")
	if strings.Contains(before, "frontend-") {
		t.Errorf("first step offers a frontend:\n%q", before)
	}
	if !strings.Contains(after, "> none\r\n") {
		t.Errorf("no none line:\n%q", after)
	}
	if before, after = output("\r\r"); strings.Contains(before+after, "none") {
		t.Errorf("none offered with nothing selected:\n%q", after)
	}
}
