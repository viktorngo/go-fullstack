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

// TestHarnessHooksRun covers a session that started at the project root and moved
// into a subdirectory. Claude Code loads no hooks when it starts in one.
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

func TestHarnessClaudeMD(t *testing.T) {
	created, err := os.ReadFile(filepath.Join(writeHarness(t), "CLAUDE.md"))
	if err != nil || !strings.Contains(string(created), "\n"+harnessImport+"\n") {
		t.Fatalf("CLAUDE.md = %q, %v", created, err)
	}
	// The import and the hooks load only when Claude starts from the project root.
	if !strings.Contains(string(created), "read that file now") || !strings.Contains(string(created), "from the project root") {
		t.Errorf("CLAUDE.md does not cover a session started in a subdirectory: %q", created)
	}

	const notice = "CLAUDE.md was kept. Add this line to it: " + harnessImport + "\n"
	for _, tc := range []struct {
		name, content string
		notice        bool
	}{
		{"none", "", false},
		{"own", "# Mine\n", true},
		{"mentioned in prose", "Do not add " + harnessImport + " here.\n", true},
		{"already imported", "# Mine\r\n" + harnessImport + "\r\n", false},
	} {
		extra := map[string]string{}
		want := string(created)
		if tc.content != "" {
			extra["CLAUDE.md"], want = tc.content, tc.content
		}
		root := newHarnessRoot(t, []string{"cronjob"}, extra)
		var out bytes.Buffer
		if err := Add(testPins, &out, []string{agentHarnessAlias}, nil); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got, err := root.ReadFile("CLAUDE.md"); err != nil || string(got) != want {
			t.Errorf("%s: CLAUDE.md = %q, %v", tc.name, got, err)
		}
		if strings.Contains(out.String(), notice) != tc.notice {
			t.Errorf("%s: output = %q, want notice %t", tc.name, out.String(), tc.notice)
		}
	}
}

func TestSessionContext(t *testing.T) {
	tools := []string{"bash", "cat", "dirname", "jq", "grep", "sed", "head", "sort", "cut"}
	full := toolPath(t, append(tools, "git")...)
	if err := os.Symlink("/bin/echo", filepath.Join(full, "gopls")); err != nil {
		t.Fatal(err)
	}
	const (
		manifest = `{"components":["rest","worker","agent-harness-claude-code"],"example":"none"}`
		plan     = "docs/plans/2026-01-02-billing.md"
		install  = "commit-gate.sh install"
	)
	for _, tc := range []struct {
		name         string
		files        map[string]string
		git          bool
		path         string
		want, absent []string
	}{
		{"components and open plan", map[string]string{
			manifestName:                    manifest,
			plan:                            "# Billing\n\n**Status:** Approved 2026-01-02\n\n- [x] one\n- [ ] two\n- [ ] three\n",
			"docs/plans/2026-01-01-done.md": "Status: Approved 2026-01-01\n\n- [x] one\n",
			".git/hooks/pre-commit":         "#!/bin/bash\n# Agent Harness Kit pre-commit hook and staged-review workflow.\n",
		}, true, full, []string{"Installed components: rest, worker.", plan, "Status: Approved 2026-01-02", "2 open"}, []string{"done.md", install, "gopls", "Git"}},
		{"gate missing", map[string]string{manifestName: manifest}, true, full, []string{install}, []string{"docs/plans", "gopls"}},
		{"gate called from another hook", map[string]string{manifestName: manifest, ".git/hooks/pre-commit": "#!/bin/sh\nbash .claude/agent-harness/scripts/commit-gate.sh guard\n"}, true, full, nil, []string{install}},
		{"foreign hook", map[string]string{manifestName: manifest, ".git/hooks/pre-commit": "#!/bin/sh\n"}, true, full, []string{install}, nil},
		{"outside Git", map[string]string{manifestName: manifest}, false, full, []string{"not a Git repository"}, []string{install}},
		{"no Git and no gopls", map[string]string{manifestName: manifest}, false, toolPath(t, tools...), []string{"Git is not installed", "gopls is not on PATH"}, []string{install}},
		{"no manifest", nil, false, full, []string{"go-fullstack list"}, nil},
		{"broken manifest", map[string]string{manifestName: "{"}, false, full, []string{"go-fullstack list"}, nil},
		{"plan without status", map[string]string{manifestName: manifest, plan: "- [ ] one\n"}, false, full, []string{plan, "no Status line"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeHarness(t)
			env := append(os.Environ(), "PATH="+tc.path, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
			if tc.git {
				cmd := exec.Command("git", "init", "-q", dir)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
			}
			for name, content := range tc.files {
				file := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(content), 0755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(filepath.Join(tc.path, "bash"), filepath.Join(dir, ".claude/agent-harness/hooks/session-context.sh"))
			cmd.Dir, cmd.Env, cmd.Stdin = t.TempDir(), env, strings.NewReader(`{"hook_event_name":"SessionStart","source":"startup"}`)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			var reply struct {
				HookSpecificOutput struct{ HookEventName, AdditionalContext string }
			}
			if err != nil || stderr.Len() != 0 || json.Unmarshal(out, &reply) != nil || reply.HookSpecificOutput.HookEventName != "SessionStart" {
				t.Fatalf("%v, stdout %q, stderr %q", err, out, stderr.String())
			}
			context := reply.HookSpecificOutput.AdditionalContext
			if words := len(strings.Fields(context)); words > 150 {
				t.Errorf("context has %d words", words)
			}
			for _, want := range tc.want {
				if !strings.Contains(context, want) {
					t.Errorf("missing %q in:\n%s", want, context)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(context, absent) {
					t.Errorf("unexpected %q in:\n%s", absent, context)
				}
			}
		})
	}
}

// harnessWordLimits keeps the texts Claude loads in every session short.
var harnessWordLimits = map[string]int{
	"CLAUDE.md": 60,
	".claude/agent-harness/instructions/project.md":    700,
	".claude/agent-harness/instructions/principles.md": 250,
}

func TestHarnessWordLimits(t *testing.T) {
	dir := writeHarness(t)
	for name, limit := range harnessWordLimits {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Error(err)
		} else if words := len(strings.Fields(string(data))); words > limit {
			t.Errorf("%s has %d words, limit %d", name, words, limit)
		}
	}
}

// TestHarnessWorkflowSkills checks the path a feature takes through the kit and
// that every step and agent leads to the project's structure references.
func TestHarnessWorkflowSkills(t *testing.T) {
	dir := writeHarness(t)
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Error(err)
		}
		return string(data)
	}
	entries, err := os.ReadDir(filepath.Join(dir, ".claude/skills"))
	if err != nil {
		t.Fatal(err)
	}
	var skills []string
	for _, entry := range entries {
		skills = append(skills, entry.Name())
	}
	if want := []string{"brainstorm", "frontend-change", "implement-plan", "project-change", "project-debug", "project-review", "project-verify", "write-plan", "write-spec"}; !reflect.DeepEqual(skills, want) {
		t.Errorf("skills = %v, want %v", skills, want)
	}
	for _, retired := range []string{"instructions/workflow.md", "references/feature-execution.md"} {
		if _, err := os.Stat(filepath.Join(dir, ".claude/agent-harness", retired)); !os.IsNotExist(err) {
			t.Errorf("%s still exists", retired)
		}
	}

	for skill, next := range map[string]string{
		"brainstorm": "write-spec", "write-spec": "write-plan", "write-plan": "implement-plan", "implement-plan": "project-verify",
	} {
		text := read(".claude/skills/" + skill + "/SKILL.md")
		if link := "](../" + next + "/SKILL.md)"; !strings.Contains(text, link) {
			t.Errorf("%s does not lead to %s", skill, next)
		}
		if words := len(strings.Fields(text)); words > 600 {
			t.Errorf("%s has %d words, limit 600", skill, words)
		}
	}
	for _, name := range []string{
		"skills/write-spec/SKILL.md", "skills/write-plan/SKILL.md", "skills/implement-plan/SKILL.md",
		"agents/project-explorer.md", "agents/project-implementer.md", "agents/project-reviewer.md",
	} {
		text := read(".claude/" + name)
		for _, reference := range []string{"kratos-ddd.md", "pattern-map.md", "add-a-resource.md"} {
			if !strings.Contains(text, "agent-harness/references/"+reference+")") {
				t.Errorf("%s does not link %s", name, reference)
			}
		}
	}

	// The architecture lint and the Order consumer allow this import.
	if rules := read(".claude/agent-harness/instructions/project.md"); !strings.Contains(rules, "| `service` | nothing | DTO ↔ DO | `api`, `biz`, `internal/transport`") {
		t.Error("project.md does not let service import internal/transport")
	}
	if text := read(".claude/skills/implement-plan/SKILL.md"); !strings.Contains(text, "Final check") {
		t.Error("implement-plan does not say when to tick the plan's Final check")
	}

	spec := read(".claude/skills/write-spec/spec-template.md")
	for _, row := range []string{"| `api/` |", "| `internal/biz` |", "| `internal/data` |", "| `internal/service` |", "| `internal/server`, `cmd/server/components` |", "| `web/` |"} {
		if !strings.Contains(spec, "\n"+row) {
			t.Errorf("spec template lacks the row %s", row)
		}
	}
	for name, text := range map[string]string{"spec": spec, "plan": read(".claude/skills/write-plan/plan-template.md")} {
		if !strings.Contains(text, "\nStatus: Draft\n") {
			t.Errorf("%s template does not start as a draft", name)
		}
	}
}

// TestHarnessChecksImagesAndStack keeps the checks that "go test ./..." cannot
// replace in every text an agent follows before it reports a change as done: a
// project can pass its tests while its images do not build or its processes
// panic on the shipped configs.
func TestHarnessChecksImagesAndStack(t *testing.T) {
	dir := writeHarness(t)
	for name, wants := range map[string][]string{
		"skills/project-verify/SKILL.md":              {"gofmt -l", "docker compose build", "docker compose up"},
		"skills/frontend-change/SKILL.md":             {"docker compose build"},
		"skills/write-plan/plan-template.md":          {"docker compose build", "docker compose up"},
		"agent-harness/references/testing.md":         {"docker compose build", "docker compose up", "TestLoadShippedConfig"},
		"agent-harness/references/review-criteria.md": {"`Dockerfile`", "`configs/`", "KAFKA_TOPICS"},
		"agent-harness/references/add-a-resource.md":  {"docker compose build", "KAFKA_TOPICS"},
	} {
		text, err := os.ReadFile(filepath.Join(dir, ".claude", filepath.FromSlash(name)))
		if err != nil {
			t.Error(err)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(string(text), want) {
				t.Errorf("%s does not mention %q", name, want)
			}
		}
	}
}

// TestHarnessDefaultsToShadcn keeps shadcn the UI library an agent picks when
// the user names none, in the skill for frontend work and in the steps that
// decide a feature's design before it.
func TestHarnessDefaultsToShadcn(t *testing.T) {
	dir := writeHarness(t)
	for name, wants := range map[string][]string{
		"skills/frontend-change/SKILL.md":    {"names no UI library, build UI with shadcn", "](../../agent-harness/references/shadcn.md)"},
		"skills/brainstorm/SKILL.md":         {"](../../agent-harness/references/shadcn.md)"},
		"skills/write-spec/spec-template.md": {"UI library: shadcn"},
		"agent-harness/references/shadcn.md": {"components.json", "shadcn@", "shadcn-vue@", "@tailwindcss/vite", "docker compose build"},
	} {
		text, err := os.ReadFile(filepath.Join(dir, ".claude", filepath.FromSlash(name)))
		if err != nil {
			t.Error(err)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(string(text), want) {
				t.Errorf("%s does not mention %q", name, want)
			}
		}
	}
}

// TestUpgradeGuideNamesEveryRecordedKit covers the manifests of older versions,
// where any of these names makes "add agent-harness" report the kit as installed.
func TestUpgradeGuideNamesEveryRecordedKit(t *testing.T) {
	for _, example := range []string{exampleNone, exampleOrder} {
		readme := string(renderFor(t, []string{"rest"}, example)["README.md"])
		_, step, _ := strings.Cut(readme, "\n3. Remove ")
		step, _, _ = strings.Cut(step, "\n4. ")
		for _, component := range []string{"`agent-harness`", "`agent-harness-claude-code`", "`agent-harness-codex`"} {
			if !strings.Contains(step, component) {
				t.Errorf("example %q: step 3 does not name %s", example, component)
			}
		}
	}
}
