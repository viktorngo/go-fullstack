package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

func TestAddPreservesProjectAndIsIdempotent(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend"})
	if err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		manifestName: string(state),
		"go.mod":     "module example.com/team/service\n\ngo 1.27.4\n\nrequire github.com/go-kratos/kratos/v3 v3.0.1\n",
		"README.md":  "Team documentation\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	added, err := addComponents(root, []string{"frontend", "cronjob"})
	if err != nil || !reflect.DeepEqual(added, []string{"cronjob"}) {
		t.Fatalf("add = %v, %v", added, err)
	}
	mode, err := root.ReadFile("cmd/server/cronjob_mode.go")
	if err != nil || !strings.Contains(string(mode), `"example.com/team/service/cmd/server/components/cronjob"`) {
		t.Fatalf("mode file = %s, %v", mode, err)
	}
	readme, err := root.ReadFile("README.md")
	if err != nil || string(readme) != "Team documentation\n" {
		t.Fatalf("README = %s, %v", readme, err)
	}
	compose, err := root.ReadFile(composeFile)
	if err != nil || string(compose) != composeEntry {
		t.Fatalf("compose entry = %q, %v", compose, err)
	}
	mod, err := root.ReadFile("go.mod")
	if err != nil || !strings.Contains(string(mod), "github.com/go-kratos/kratos/v3 v3.0.1") {
		t.Fatalf("go.mod = %s, %v", mod, err)
	}
	if _, err := modfile.Parse("go.mod", mod, nil); err != nil {
		t.Fatalf("patched go.mod is invalid: %v", err)
	}
	current, _, err := readManifest(root)
	if err != nil || !reflect.DeepEqual(current.Components, []string{"cronjob", "frontend"}) {
		t.Fatalf("components = %v, %v", current.Components, err)
	}
	if added, err := addComponents(root, []string{"cronjob"}); err != nil || len(added) != 0 {
		t.Fatalf("repeated add = %v, %v", added, err)
	}
}

func TestAddRejectsFileCollision(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend"})
	if err != nil {
		t.Fatal(err)
	}
	if err := root.MkdirAll("internal/biz", 0755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		manifestName:                  string(state),
		"go.mod":                      "module example.com/team/service\n\ngo 1.27.4\n",
		"internal/biz/maintenance.go": "package biz\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := addComponents(root, []string{"cronjob"}); err == nil || !strings.Contains(err.Error(), "internal/biz/maintenance.go already exists") {
		t.Fatalf("collision error = %v", err)
	}
	if _, err := root.Stat("cmd/server/cronjob_mode.go"); !os.IsNotExist(err) {
		t.Fatalf("unexpected component file, stat = %v", err)
	}
	_, current, err := readManifest(root)
	if err != nil || string(current) != string(state) {
		t.Fatalf("manifest = %s, %v", current, err)
	}
}

func TestAddAgentHarness(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"cronjob"})
	if err != nil {
		t.Fatal(err)
	}
	const config = ".codex/config.toml"
	original := map[string]string{
		manifestName: string(state),
		"go.mod":     "module example.com/service\n\ngo 1.27.4\n",
		"AGENTS.md":  "Project instructions\n",
		config:       "# Existing Codex config\n",
	}
	if err := root.Mkdir(".codex", 0755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range original {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	requested := []string{agentHarnessComponent}
	if _, err := addComponents(root, requested); err == nil || !strings.Contains(err.Error(), config+" already exists") {
		t.Fatalf("collision error = %v", err)
	}
	for name, expected := range original {
		if got, err := root.ReadFile(name); err != nil || string(got) != expected {
			t.Fatalf("%s after collision = %q, %v", name, got, err)
		}
	}
	if _, err := root.Stat(".agents"); !os.IsNotExist(err) {
		t.Fatalf(".agents after collision: %v", err)
	}
	if err := root.Remove(config); err != nil {
		t.Fatal(err)
	}

	if added, err := addComponents(root, requested); err != nil || !reflect.DeepEqual(added, requested) {
		t.Fatalf("add = %v, %v", added, err)
	}
	for _, name := range []string{
		".agents/skills/go-change/SKILL.md", config, ".codex/agents/go-reviewer.toml",
		".claude/go-harness/.claude-plugin/plugin.json",
		".agents/skills/frontend-change/SKILL.md",
		".claude/go-harness/skills/frontend-change/SKILL.md",
	} {
		if data, err := root.ReadFile(name); err != nil || len(data) == 0 {
			t.Fatalf("missing or empty %s: %v", name, err)
		}
	}
	for _, name := range []string{"go.mod", "AGENTS.md"} {
		if got, err := root.ReadFile(name); err != nil || string(got) != original[name] {
			t.Fatalf("%s after install = %q, %v", name, got, err)
		}
	}
	for _, name := range []string{"go.sum", composeFile, generatedComposeFile, "cmd/server/agent-harness_mode.go"} {
		if _, err := root.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s after install: %v", name, err)
		}
	}
	current, _, err := readManifest(root)
	if err != nil || !reflect.DeepEqual(current.Components, []string{"cronjob", agentHarnessComponent}) {
		t.Fatalf("components = %v, %v", current.Components, err)
	}
	if added, err := addComponents(root, requested); err != nil || len(added) != 0 {
		t.Fatalf("repeated add = %v, %v", added, err)
	}
}

func TestAddReactAndVueToExistingFrontend(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend"})
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"cmd/server", "clients/typescript/generated"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	customCompose := "# Compose configuration for this project\n" + composeEntry
	const workflowPath = ".github/workflows/frontend-contract.yml"
	const customWorkflow = "name: Team frontend contract\n"
	for name, contents := range map[string]string{
		manifestName:                            string(state),
		composeFile:                             customCompose,
		"go.mod":                                "module example.com/team/service\n\ngo 1.27.4\n",
		"cmd/server/frontend_mode.go":           "existing frontend mode",
		"clients/typescript/generated/index.ts": "existing TypeScript SDK",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"frontend-react", "frontend-vue"} {
		added, err := addComponents(root, []string{name})
		if err != nil || !reflect.DeepEqual(added, []string{name}) {
			t.Fatalf("add %s = %v, %v", name, added, err)
		}
		mode, err := root.ReadFile("cmd/server/" + strings.ReplaceAll(name, "-", "_") + "_mode.go")
		if err != nil || !strings.Contains(string(mode), `spa.Mode("web/`+name+`/dist"`) {
			t.Fatalf("mode file = %s, %v", mode, err)
		}
		if _, err := root.Stat("web/" + name + "/package-lock.json"); err != nil {
			t.Fatal(err)
		}
		if name == "frontend-react" {
			workflow, err := root.ReadFile(workflowPath)
			if err != nil || !strings.Contains(string(workflow), "make client-ts") {
				t.Fatalf("workflow = %q, %v", workflow, err)
			}
			if err := root.WriteFile(workflowPath, []byte(customWorkflow), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, want := range map[string]string{
		composeFile:                             customCompose,
		"cmd/server/frontend_mode.go":           "existing frontend mode",
		"clients/typescript/generated/index.ts": "existing TypeScript SDK",
		workflowPath:                            customWorkflow,
	} {
		file, err := root.ReadFile(name)
		if err != nil || string(file) != want {
			t.Fatalf("%s = %q, %v", name, file, err)
		}
	}
	generated, err := root.ReadFile(generatedComposeFile)
	if err != nil || !strings.Contains(string(generated), "target: frontend-react") || !strings.Contains(string(generated), "target: frontend-vue") {
		t.Fatalf("generated Compose = %q, %v", generated, err)
	}
}
