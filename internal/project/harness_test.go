package project

import (
	"bytes"
	"encoding/json"
	"io"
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

const (
	harnessSettings  = ".claude/settings.json"
	claudeCommitGate = ".claude/agent-harness/scripts/commit-gate.sh"
	// harnessImport is the line that loads the kit's instructions.
	harnessImport = "@.claude/agent-harness/instructions/project.md"
)

func TestEveryNewProjectHasHarness(t *testing.T) {
	want, err := layerFiles(templateFiles, agentHarnessSource, ".claude", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, names := range [][]string{{"rest"}, {"rest", "grpc", "consumer"}} {
			dir := filepath.Join(t.TempDir(), "service")
			if err := newProject(testPins, dir, "example.com/service", names, example, ""); err != nil {
				t.Fatal(err)
			}
			tree := readTree(t, dir)
			for name := range want {
				if _, ok := tree[name]; !ok {
					t.Errorf("%s %v: missing %s", example, names, name)
				}
			}
			if _, ok := tree["CLAUDE.md"]; !ok {
				t.Errorf("%s %v: missing CLAUDE.md", example, names)
			}
			state, err := os.ReadFile(filepath.Join(dir, manifestName))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(state), "harness") || !strings.Contains(string(state), `"version": 3`) {
				t.Errorf("manifest:\n%s", state)
			}
		}
	}
}

// TestAddLeavesHarnessAlone checks that add neither restores nor rewrites the
// kit's files, which belong to the project once it is created.
func TestAddLeavesHarnessAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "service")
	if err := newProject(testPins, dir, "example.com/service", []string{"rest"}, exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("CLAUDE.md", []byte("mine\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := root.Remove(".claude/settings.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, io.Discard, []string{"grpc"}, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := root.ReadFile("CLAUDE.md"); err != nil || string(got) != "mine\n" {
		t.Errorf("CLAUDE.md = %q, %v", got, err)
	}
	if _, err := root.Stat(".claude/settings.json"); !os.IsNotExist(err) {
		t.Errorf(".claude/settings.json: %v", err)
	}
}

func TestParseNamesRejectsHarness(t *testing.T) {
	for _, name := range []string{"agent-harness", "agent-harness-claude-code"} {
		want := `the agent harness is part of every new project; remove "` + name + `" from the component list`
		if _, err := ParseNames([]string{"rest," + name}); err == nil || err.Error() != want {
			t.Errorf("%s: error = %v, want %s", name, err, want)
		}
	}
}

// writeHarness writes the kit as a project receives it into a directory whose
// name has a space, and returns that directory.
func writeHarness(t *testing.T) string {
	t.Helper()
	files, err := render(harnessPaths, nil, "example.com/service", exampleNone, DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "my project")
	if err := writeStage(dir, files); err != nil {
		t.Fatal(err)
	}
	return dir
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

// TestHarnessPermissions checks that a project allows, without asking, exactly
// the read-only gopls queries that code-navigation.md tells an agent to run.
func TestHarnessPermissions(t *testing.T) {
	root := filepath.Join(repoRoot, agentHarnessSource)
	data, err := os.ReadFile(filepath.Join(root, harnessSettings))
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Permissions map[string][]string `json:"permissions"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"allow": {
		"Bash(gopls workspace_symbol:*)",
		"Bash(gopls definition:*)",
		"Bash(gopls references:*)",
		"Bash(gopls implementation:*)",
		"Bash(gopls call_hierarchy:*)",
	}}
	if !reflect.DeepEqual(settings.Permissions, want) {
		t.Errorf("permissions = %v, want %v", settings.Permissions, want)
	}
	guide, err := os.ReadFile(filepath.Join(root, ".claude/agent-harness/references/code-navigation.md"))
	if err != nil {
		t.Fatal(err)
	}
	var documented []string
	for _, match := range regexp.MustCompile("(?m)^\\|.*`gopls ([a-z_]+) ").FindAllStringSubmatch(string(guide), -1) {
		documented = append(documented, "Bash(gopls "+match[1]+":*)")
	}
	if !reflect.DeepEqual(documented, want["allow"]) {
		t.Errorf("code-navigation.md lists %v, want %v", documented, want["allow"])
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
}

func TestSessionContext(t *testing.T) {
	tools := []string{"bash", "cat", "dirname", "jq", "grep", "sed", "head", "sort", "cut"}
	full := toolPath(t, append(tools, "git")...)
	if err := os.Symlink("/bin/echo", filepath.Join(full, "gopls")); err != nil {
		t.Fatal(err)
	}
	const (
		manifest = `{"components":["rest","worker"],"example":"none"}`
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
		}, true, full, []string{"Installed components: rest, worker.", plan, "Status: Approved 2026-01-02", "2 open", "LSP tool", "`gopls references"}, []string{"done.md", install, "not on PATH", "Git"}},
		{"gate missing", map[string]string{manifestName: manifest}, true, full, []string{install}, []string{"docs/plans", "not on PATH"}},
		{"gate called from another hook", map[string]string{manifestName: manifest, ".git/hooks/pre-commit": "#!/bin/sh\nbash .claude/agent-harness/scripts/commit-gate.sh guard\n"}, true, full, nil, []string{install}},
		{"foreign hook", map[string]string{manifestName: manifest, ".git/hooks/pre-commit": "#!/bin/sh\n"}, true, full, []string{install}, nil},
		{"outside Git", map[string]string{manifestName: manifest}, false, full, []string{"not a Git repository"}, []string{install}},
		{"no Git and no gopls", map[string]string{manifestName: manifest}, false, toolPath(t, tools...), []string{"Git is not installed", "gopls is not on PATH"}, []string{install, "gopls references"}},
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

// TestGuidesUseComposeDatabase keeps an agent on the database that the project
// already has in Compose: every text that sends it to the storage tests names
// the target that uses that server, and no guide starts another one. The
// harness is the same for every database, so outside the Order examples it
// names none.
func TestGuidesUseComposeDatabase(t *testing.T) {
	separate := regexp.MustCompile(`docker run[^\n]*(mysql|postgres)`)
	for _, example := range []string{exampleNone, exampleOrder} {
		dir := filepath.Join(t.TempDir(), "service")
		if err := newProject(testPins, dir, "example.com/service", []string{"rest"}, example, ""); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{
			"README.md",
			".claude/agent-harness/instructions/project.md",
			".claude/agent-harness/references/testing.md",
			".claude/agent-harness/references/add-a-resource.md",
			".claude/agent-harness/references/review-criteria.md",
			".claude/agents/project-implementer.md",
			".claude/skills/project-verify/SKILL.md",
			".claude/skills/write-plan/plan-template.md",
		} {
			text, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
			if err != nil {
				t.Error(err)
				continue
			}
			if !strings.Contains(string(text), "make test-db") {
				t.Errorf("%s: %s does not mention make test-db", example, name)
			}
			if found := separate.Find(text); found != nil {
				t.Errorf("%s: %s starts a database besides the one in Compose: %s", example, name, found)
			}
		}
	}
	named := regexp.MustCompile(`(?i)mysql|postgres`)
	err := fs.WalkDir(templateFiles, agentHarnessSource, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.Contains(name, "/references/examples/") {
			return err
		}
		text, err := templateFiles.ReadFile(name)
		if err != nil {
			return err
		}
		if found := named.Find(text); found != nil {
			t.Errorf("%s names one database (%s); every project gets this file", name, found)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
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

// TestHarnessUsesOneFrontendLayout keeps the kit on the single Vite app in web/:
// no path of a per-app layout, and the frontend skill names the API directory
// and the commands of that app.
func TestHarnessUsesOneFrontendLayout(t *testing.T) {
	dir := writeHarness(t)
	files := os.DirFS(dir)
	if err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		for _, stale := range []string{"web/frontend", "web/.lint", "clients/typescript", "web/orders.ts", "list-page", "web/order-view"} {
			if strings.Contains(string(data), stale) {
				t.Errorf("%s mentions %s", name, stale)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	skill, err := fs.ReadFile(files, ".claude/skills/frontend-change/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"web/src/api", "make lint-frontend", "make client-ts"} {
		if !strings.Contains(string(skill), want) {
			t.Errorf("frontend-change does not mention %q", want)
		}
	}
}
