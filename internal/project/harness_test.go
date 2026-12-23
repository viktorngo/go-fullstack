package project

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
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

// writeHarness writes the kit as a project receives it into a directory whose
// name has a space, and returns that directory.
func writeHarness(t *testing.T) string {
	t.Helper()
	files, err := render(sourcePaths([]string{claudeHarnessComponent}, exampleNone), nil, "example.com/service", exampleNone)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "my project")
	if err := writeStage(dir, files); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestMergeHarnessSettings(t *testing.T) {
	const kit = `{"hooks":{"PostToolUse":[{"matcher":"Write|Edit","hooks":[{"type":"command","command":"kit-format"}]}],"SessionStart":[{"hooks":[{"type":"command","command":"kit-context"}]}]}}`
	for _, tc := range []struct{ name, existing, want string }{
		{"empty object", `{}`, kit},
		{"other keys", `{"permissions":{"allow":["Bash(a && b < c)"]},"env":{"A":"1"}}`,
			`{"permissions":{"allow":["Bash(a && b < c)"]},"env":{"A":"1"},` + kit[1:]},
		{"own hook", `{"hooks":{"PostToolUse":[{"hooks":[{"type":"command","command":"mine"}]}],"Stop":[]},"model":"x"}`,
			`{"hooks":{"PostToolUse":[{"hooks":[{"type":"command","command":"mine"}]},{"matcher":"Write|Edit","hooks":[{"type":"command","command":"kit-format"}]}],"Stop":[],"SessionStart":[{"hooks":[{"type":"command","command":"kit-context"}]}]},"model":"x"}`},
		{"partly installed", `{"hooks":{"SessionStart":[{"hooks":[{"command":"kit-context","type":"command"}]}]}}`,
			`{"hooks":{"SessionStart":[{"hooks":[{"command":"kit-context","type":"command"}]}],"PostToolUse":[{"matcher":"Write|Edit","hooks":[{"type":"command","command":"kit-format"}]}]}}`},
	} {
		got, err := mergeHarnessSettings([]byte(tc.existing), []byte(kit))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		// Compacting keeps key order, which users should not see change.
		var compact bytes.Buffer
		if err := json.Compact(&compact, got); err != nil {
			t.Errorf("%s: %v", tc.name, err)
		} else if compact.String() != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, compact.String(), tc.want)
		}
		again, err := mergeHarnessSettings(got, []byte(kit))
		if err != nil || !bytes.Equal(again, got) {
			t.Errorf("%s: second merge = %s, %v", tc.name, again, err)
		}
	}
	installed := "{ \"model\": \"x\",\t" + kit[1:]
	if got, err := mergeHarnessSettings([]byte(installed), []byte(kit)); err != nil || string(got) != installed {
		t.Errorf("installed settings changed: %s, %v", got, err)
	}
	for _, broken := range []string{``, `{`, `[]`, `null`, `{} {}`, `{"hooks":[]}`, `{"hooks":null}`, `{"hooks":{"PostToolUse":{}}}`, `{"hooks":{"PostToolUse":["x"]}}`} {
		if _, err := mergeHarnessSettings([]byte(broken), []byte(kit)); err == nil || !strings.Contains(err.Error(), harnessSettings) {
			t.Errorf("%q: error = %v, want one naming %s", broken, err, harnessSettings)
		}
	}
}

func TestAddHarnessMergesSettings(t *testing.T) {
	for _, tc := range []struct{ name, path, content, want string }{
		{"broken settings", harnessSettings, "{broken", harnessSettings},
		{"skill collision", ".claude/skills/project-debug/SKILL.md", "mine\n", "already exists"},
	} {
		root := newHarnessRoot(t, []string{"cronjob"}, map[string]string{tc.path: tc.content})
		if _, err := addComponents(testPins, root, []string{claudeHarnessComponent}); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: error = %v, want %q", tc.name, err, tc.want)
		}
		var names []string
		if err := fs.WalkDir(root.FS(), ".claude", func(name string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				names = append(names, name)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got, err := root.ReadFile(tc.path); err != nil || string(got) != tc.content || !reflect.DeepEqual(names, []string{tc.path}) {
			t.Fatalf("%s: %s = %q, %v; files = %v", tc.name, tc.path, got, err, names)
		}
	}

	root := newHarnessRoot(t, []string{"cronjob"}, map[string]string{harnessSettings: `{"permissions":{"deny":["Read(.env)"]}}`})
	if _, err := addComponents(testPins, root, []string{claudeHarnessComponent}); err != nil {
		t.Fatal(err)
	}
	got, err := root.ReadFile(harnessSettings)
	if err != nil || !strings.Contains(string(got), "Read(.env)") || !strings.Contains(string(got), "session-context.sh") {
		t.Fatalf("%s = %s, %v", harnessSettings, got, err)
	}
}

type harnessHook struct{ event, matcher, command string }

func harnessHooks(t *testing.T, dir string) []harnessHook {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, harnessSettings))
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Command string }
		}
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	var hooks []harnessHook
	for event, groups := range settings.Hooks {
		for _, group := range groups {
			for _, hook := range group.Hooks {
				hooks = append(hooks, harnessHook{event, group.Matcher, hook.Command})
			}
		}
	}
	return hooks
}

func TestHarnessHooksRun(t *testing.T) {
	dir := writeHarness(t)
	workDir := filepath.Join(dir, "internal", "biz")
	if err := os.MkdirAll(workDir, 0755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(workDir, "a.go")
	if err := os.WriteFile(source, []byte("package biz\nvar  A=1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	payloads := map[string]map[string]any{
		"SessionStart":                    {"source": "startup"},
		"PostToolUse Write|Edit":          {"tool_name": "Write", "tool_input": map[string]any{"file_path": source}},
		"PostToolUse ^SubagentHandback$":  {"tool_name": "SubagentHandback", "agent_type": "project-reviewer", "agent_id": "a1", "tool_input": map[string]any{"message": "done"}},
		"SubagentStop ^project-reviewer$": {"agent_type": "project-reviewer", "agent_id": "a1", "last_assistant_message": "done"},
	}
	hooks := harnessHooks(t, dir)
	if len(hooks) != len(payloads) {
		t.Fatalf("hooks = %v, want %d", hooks, len(payloads))
	}
	for _, hook := range hooks {
		key := strings.TrimSpace(hook.event + " " + hook.matcher)
		payload := payloads[key]
		if payload == nil {
			t.Fatalf("unexpected hook %q", key)
		}
		payload["hook_event_name"], payload["cwd"] = hook.event, workDir
		input, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-c", hook.command)
		cmd.Dir, cmd.Stdin = workDir, bytes.NewReader(input)
		cmd.Env = append(os.Environ(), "CLAUDE_PROJECT_DIR="+dir)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil || !json.Valid(out) || stderr.Len() != 0 {
			t.Errorf("%s: %v, stdout %q, stderr %q", key, err, out, stderr.String())
		}
	}
	if got, err := os.ReadFile(source); err != nil || string(got) != "package biz\n\nvar A = 1\n" {
		t.Errorf("format-go left %q, %v", got, err)
	}
}

func TestHarnessLinks(t *testing.T) {
	dir := writeHarness(t)
	link := regexp.MustCompile(`\]\(([^)#]+)(?:#[^)]*)?\)`)
	field := func(text, name string) string {
		match := regexp.MustCompile(`(?m)^` + name + `: *(.+)$`).FindStringSubmatch(text)
		if match == nil {
			return ""
		}
		return strings.Trim(match[1], `"`)
	}
	files := os.DirFS(dir)
	if err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path.Ext(name) != ".md" {
			return err
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		text := string(data)
		for _, match := range link.FindAllStringSubmatch(text, -1) {
			if strings.Contains(match[1], "://") {
				continue
			}
			if _, err := fs.Stat(files, path.Join(path.Dir(name), match[1])); err != nil {
				t.Errorf("%s: broken link %s", name, match[1])
			}
		}
		for _, stale := range []string{"CLAUDE_PLUGIN_ROOT", "agent-harness:", "codex", "--plugin-dir"} {
			if strings.Contains(strings.ToLower(text), strings.ToLower(stale)) {
				t.Errorf("%s mentions %s", name, stale)
			}
		}
		want := ""
		if path.Base(name) == "SKILL.md" {
			want = path.Base(path.Dir(name))
		} else if path.Dir(name) == ".claude/agents" {
			want = strings.TrimSuffix(path.Base(name), ".md")
		}
		if want != "" && (field(text, "name") != want || field(text, "description") == "") {
			t.Errorf("%s: name = %q, description = %q", name, field(text, "name"), field(text, "description"))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".claude/skills/project-change/SKILL.md", ".claude/agents/project-reviewer.md"} {
		if _, err := fs.Stat(files, name); err != nil {
			t.Error(err)
		}
	}
}
