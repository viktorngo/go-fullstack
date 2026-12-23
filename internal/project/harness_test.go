package project

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// newHarnessRoot returns a minimal project directory, set as the working
// directory, that the harness can be added to.
func newHarnessRoot(t *testing.T, components []string, extra map[string]string) *os.Root {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	state, err := marshalManifest(components, exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		manifestName: string(state),
		"go.mod":     "module example.com/service\n\ngo 1.27.4\n",
	}
	for name, content := range extra {
		files[name] = content
	}
	for name, content := range files {
		if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := root.WriteFile(name, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRetiredCodexComponent(t *testing.T) {
	for _, tc := range []struct{ recorded, want []string }{
		{[]string{"rest", "agent-harness-codex"}, []string{"rest"}},
		{[]string{"rest", "agent-harness"}, []string{"rest", claudeHarnessComponent}},
		{[]string{"rest", claudeHarnessComponent, "agent-harness-codex"}, []string{"rest", claudeHarnessComponent}},
		{[]string{"rest", "rest"}, nil},
		{[]string{"rest", "agent-harness-codex", "agent-harness-codex"}, nil},
		{[]string{"rest", "agent-harness-other"}, nil},
	} {
		root := newHarnessRoot(t, tc.recorded, nil)
		state, _, err := readManifest(root)
		if tc.want == nil {
			if err == nil || !strings.Contains(err.Error(), "invalid components") {
				t.Errorf("%v: error = %v, want invalid components", tc.recorded, err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(state.Components, tc.want) {
			t.Errorf("%v: components = %v, %v, want %v", tc.recorded, state.Components, err, tc.want)
		}
	}
}

func TestAddRetiredCodexComponent(t *testing.T) {
	const config = ".codex/config.toml"
	root := newHarnessRoot(t, []string{"cronjob", "agent-harness-codex"}, map[string]string{config: "# mine\n"})
	var out bytes.Buffer
	err := Add(testPins, &out, []string{"agent-harness-codex"}, nil)
	const want = `component "agent-harness-codex" is no longer supported; use "agent-harness-claude-code"`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %s", err, want)
	}
	if err := Add(testPins, &out, []string{agentHarnessAlias}, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := root.ReadFile(config); err != nil || string(got) != "# mine\n" {
		t.Fatalf("%s = %q, %v", config, got, err)
	}
	if got, err := root.ReadFile(manifestName); err != nil || strings.Contains(string(got), "codex") {
		t.Fatalf("manifest = %s, %v", got, err)
	}
}

func TestAddAgentHarness(t *testing.T) {
	const collision = ".claude/agent-harness/instructions/principles.md"
	original := map[string]string{"AGENTS.md": "Project instructions\n", collision: "mine\n"}
	root := newHarnessRoot(t, []string{"cronjob"}, original)
	requested, err := ParseNames([]string{agentHarnessAlias})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, requested); err == nil || !strings.Contains(err.Error(), collision+" already exists") {
		t.Fatalf("collision error = %v", err)
	}
	for name, want := range original {
		if got, err := root.ReadFile(name); err != nil || string(got) != want {
			t.Fatalf("%s after collision = %q, %v", name, got, err)
		}
	}
	if _, err := root.Stat(claudeCommitGate); !os.IsNotExist(err) {
		t.Fatalf("%s after collision: %v", claudeCommitGate, err)
	}
	if err := root.Remove(collision); err != nil {
		t.Fatal(err)
	}

	if added, err := addComponents(testPins, root, requested); err != nil || !reflect.DeepEqual(added, []string{claudeHarnessComponent}) {
		t.Fatalf("add = %v, %v", added, err)
	}
	if gate, err := root.ReadFile(claudeCommitGate); err != nil || len(gate) == 0 {
		t.Fatalf("missing or empty %s: %v", claudeCommitGate, err)
	}
	if got, err := root.ReadFile("AGENTS.md"); err != nil || string(got) != original["AGENTS.md"] {
		t.Fatalf("AGENTS.md after install = %q, %v", got, err)
	}
	for _, name := range []string{"go.sum", composeFile, generatedComposeFile, "cmd/server/agent-harness_mode.go"} {
		if _, err := root.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s after install: %v", name, err)
		}
	}
	current, _, err := readManifest(root)
	if err != nil || !reflect.DeepEqual(current.Components, []string{"cronjob", claudeHarnessComponent}) {
		t.Fatalf("components = %v, %v", current.Components, err)
	}
	if added, err := addComponents(testPins, root, requested); err != nil || len(added) != 0 {
		t.Fatalf("repeated add = %v, %v", added, err)
	}
}
