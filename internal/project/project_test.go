package project

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"
)

// The mysql-outbox job exists only for the Todo example.
func TestRenderGitLabCI(t *testing.T) {
	files, err := render(base, []string{"cronjob"}, "example.com/service", exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	var pipeline map[string]struct {
		Script []string `yaml:"script"`
	}
	if err := yaml.Unmarshal(files[".gitlab-ci.yml"], &pipeline); err != nil {
		t.Fatal(err)
	}
	for _, job := range []string{"go-check", "arch-lint", "mysql-outbox", "frontend-check"} {
		if len(pipeline[job].Script) == 0 {
			t.Errorf("generated .gitlab-ci.yml has no script for %s", job)
		}
	}
}

func TestAddPreservesProjectAndIsIdempotent(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend"}, exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		manifestName:     string(state),
		"go.mod":         "module example.com/team/service\n\ngo 1.27.4\n\nrequire github.com/go-kratos/kratos/v3 v3.0.1\n",
		"README.md":      "Team documentation\n",
		".gitlab-ci.yml": "# Team pipeline\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	added, err := addComponents(testPins, root, []string{"frontend", "cronjob"})
	if err != nil || !reflect.DeepEqual(added, []string{"cronjob"}) {
		t.Fatalf("add = %v, %v", added, err)
	}
	mode, err := root.ReadFile("cmd/server/cronjob_mode.go")
	if err != nil || !strings.Contains(string(mode), `"example.com/team/service/cmd/server/components/cronjob"`) {
		t.Fatalf("mode file = %s, %v", mode, err)
	}
	for name, want := range map[string]string{
		"README.md":      "Team documentation\n",
		".gitlab-ci.yml": "# Team pipeline\n",
	} {
		file, err := root.ReadFile(name)
		if err != nil || string(file) != want {
			t.Fatalf("%s = %s, %v", name, file, err)
		}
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
	if added, err := addComponents(testPins, root, []string{"cronjob"}); err != nil || len(added) != 0 {
		t.Fatalf("repeated add = %v, %v", added, err)
	}
}

func TestAddAPIToOlderProjectInstallsDisabledAuthHook(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"rest"}, exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(manifestName, state, 0644); err != nil {
		t.Fatal(err)
	}
	oldMod := "module example.com/service\n\ngo 1.27.4\n\nrequire golang.org/x/time v0.3.0 // indirect\n"
	if err := root.WriteFile("go.mod", []byte(oldMod), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, []string{"grpc"}); err != nil {
		t.Fatal(err)
	}
	hook, active, err := existingOAuth2(root, []string{"rest", "grpc"})
	if hook == nil || active || err != nil {
		t.Fatalf("expected disabled auth hook, got active = %v, err = %v", active, err)
	}
	mod, err := root.ReadFile("go.mod")
	if err != nil || strings.Contains(string(mod), "github.com/MicahParks/keyfunc/v3") {
		t.Fatalf("go.mod pulled in an unselected OAuth2 dependency: %v", err)
	}
	compose, err := root.ReadFile(generatedComposeFile)
	if err != nil || bytes.Contains(compose, []byte("  migrate:")) {
		t.Fatalf("older scaffold should keep its startup migration: %v\n%s", err, compose)
	}
}

func TestAddOAuth2Component(t *testing.T) {
	for _, mode := range []string{"rest", "grpc"} {
		t.Run(mode, func(t *testing.T) {
			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			modes := []string{mode}
			files, err := render(sourcePaths(modes, exampleOrder), modes, "example.com/service", exampleOrder)
			if err != nil {
				t.Fatal(err)
			}
			files[manifestName], err = marshalManifest(modes, exampleOrder)
			if err != nil {
				t.Fatal(err)
			}
			files["go.mod"] = []byte("module example.com/service\n\ngo 1.27.4\n\nrequire golang.org/x/time v0.3.0 // indirect\n")
			apiSource := map[string]string{"rest": "http.go", "grpc": "grpc.go"}[mode]
			name := "internal/server/" + apiSource
			files[name] = append(files[name], []byte("\n// Project-specific API notes.\n")...)
			if err := writeStage(root.Name(), files); err != nil {
				t.Fatal(err)
			}
			if added, err := addComponents(testPins, root, []string{oauth2Component}); err != nil || !reflect.DeepEqual(added, []string{oauth2Component}) {
				t.Fatalf("add oauth2 = %v, %v", added, err)
			}
			if actual, err := root.ReadFile(name); err != nil || !bytes.Equal(actual, files[name]) {
				t.Fatalf("add oauth2 changed project source %s: %v", name, err)
			}
			if _, active, err := existingOAuth2(root, modes); !active || err != nil {
				t.Fatalf("OAuth2 middleware active = %v, err = %v", active, err)
			}
			mod, err := root.ReadFile("go.mod")
			if err != nil || !bytes.Contains(mod, []byte("golang.org/x/time v0.15.0")) {
				t.Fatalf("missing JWT middleware's minimum x/time version: %v", err)
			}
			state, _, err := readManifest(root)
			if err != nil || !reflect.DeepEqual(state.Components, []string{mode, oauth2Component}) {
				t.Fatalf("installed components = %v, %v", state.Components, err)
			}
			if added, err := addComponents(testPins, root, []string{oauth2Component}); err != nil || len(added) != 0 {
				t.Fatalf("repeat add oauth2 = %v, %v", added, err)
			}
		})
	}
}

func TestOAuth2RequiresAPI(t *testing.T) {
	directory := t.TempDir() + "/service"
	if err := newProject(testPins, directory, "example.com/service", []string{oauth2Component}, exampleOrder); err == nil || !strings.Contains(err.Error(), "requires the rest or grpc") {
		t.Fatalf("new oauth2 without API = %v", err)
	}
	if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new oauth2 without API created project: %v", err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"cronjob"}, exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(manifestName, state, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, []string{oauth2Component}); err == nil || !strings.Contains(err.Error(), "requires the rest or grpc") {
		t.Fatalf("add oauth2 without API = %v", err)
	}
	if actual, err := root.ReadFile(manifestName); err != nil || !bytes.Equal(actual, state) {
		t.Fatalf("add oauth2 without API changed project manifest: %v", err)
	}
}

func TestOAuth2RejectsCustomizedLegacyWire(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	names := []string{"rest"}
	files, err := render(sourcePaths(names, exampleOrder), names, "example.com/service", exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	files[manifestName], err = marshalManifest(names, exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	files["go.mod"] = []byte("module example.com/service\n\ngo 1.27.4\n")
	name := "cmd/server/components/rest/wire.go"
	files[name] = bytes.ReplaceAll(files[name], []byte("server.NewOAuth2Authorizer,"), []byte("// Project-specific providers."))
	if err := writeStage(root.Name(), files); err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, []string{oauth2Component}); err == nil || !strings.Contains(err.Error(), name) {
		t.Fatalf("add oauth2 over custom injector = %v", err)
	}
	for _, name := range []string{manifestName, oauth2ServerFile, name, "go.mod"} {
		if actual, err := root.ReadFile(name); err != nil || !bytes.Equal(actual, files[name]) {
			t.Errorf("add oauth2 with conflicting hooks changed %s: %v", name, err)
		}
	}
}

func TestAddRejectsFileCollision(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend"}, exampleOrder)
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

	if _, err := addComponents(testPins, root, []string{"cronjob"}); err == nil || !strings.Contains(err.Error(), "internal/biz/maintenance.go already exists") {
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

func TestAddRecoversInterruptedWrites(t *testing.T) {
	const childRoot = "BOILERPLATE_ADD_CRASH_TEST_ROOT"
	const created = "internal/biz/maintenance.go"
	const originalMod = "module example.com/crash-recovery\n\ngo 1.27.4\n"
	if dir := os.Getenv(childRoot); dir != "" {
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		lock, err := lockProject(root)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		_, oldManifest, err := readManifest(root)
		if err != nil {
			t.Fatal(err)
		}
		nextManifest, err := marshalManifest([]string{"frontend", "cronjob"}, exampleOrder)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := stageAdd(root, map[string][]byte{
			created: []byte("package biz\n"), "unpublished/fixture.txt": []byte("staged only"),
		}, []rewrite{
			{name: "go.mod", old: []byte(originalMod), next: []byte(originalMod + "\n// Temporary")},
			{name: "go.sum", next: []byte("temporary checksums")},
			{name: manifestName, old: oldManifest, next: nextManifest},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range plan.Dirs {
			if err := root.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
		}
		for index, change := range plan.Changes {
			if change.Name != "unpublished/fixture.txt" {
				if err := publishChange(root, index, change); err != nil {
					t.Fatal(err)
				}
			}
		}
		os.Stdout.WriteString("ready to interrupt\n")
		time.Sleep(time.Minute)
		t.Fatal("parent did not interrupt the transaction")
	}

	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	before, err := marshalManifest([]string{"frontend"}, exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{manifestName: before, "go.mod": []byte(originalMod), "README.md": []byte("local documentation")} {
		if err := root.WriteFile(name, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAddRecoversInterruptedWrites$")
	child.Env = append(os.Environ(), childRoot+"="+dir)
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if child.ProcessState == nil {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	}()
	if line, err := bufio.NewReader(output).ReadString('\n'); err != nil || line != "ready to interrupt\n" {
		t.Fatalf("child reported %q, %v", line, err)
	}
	if _, err := addComponents(testPins, root, []string{"cronjob"}); !errors.Is(err, errProjectLocked) {
		t.Fatalf("second add while the lock is held: %v", err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err == nil {
		t.Fatal("child exited without being interrupted")
	}
	// The interactive menu must recover before it decides what to offer.
	t.Chdir(dir)
	errChosen := errors.New("menu closed")
	var offered []string
	err = Add(testPins, &bytes.Buffer{}, nil, func(items []Component) ([]string, error) {
		for _, item := range items {
			offered = append(offered, item.Name)
		}
		return nil, errChosen
	})
	if !errors.Is(err, errChosen) {
		t.Fatalf("add menu after interruption: %v", err)
	}
	if !slices.Contains(offered, "cronjob") || slices.Contains(offered, "frontend") {
		t.Fatalf("add menu after interruption offered %v; want the interrupted cronjob and not the installed frontend", offered)
	}
	for name, want := range map[string][]byte{manifestName: before, "go.mod": []byte(originalMod), "README.md": []byte("local documentation")} {
		if got, err := root.ReadFile(name); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("recovered %s = %q, %v; want %q", name, got, err, want)
		}
	}
	for _, name := range []string{created, "go.sum", "internal", "unpublished", pendingAdd} {
		if _, err := root.Lstat(name); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after recovery: %v", name, err)
		}
	}
	if added, err := addComponents(testPins, root, []string{"cronjob"}); err != nil || !reflect.DeepEqual(added, []string{"cronjob"}) {
		t.Fatalf("retry after recovery = %v, %v", added, err)
	}
}

func TestAddRecoveryPreservesLocalEdits(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := lockProject(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()

	const file = "fixture.go"
	generated := []byte("package fixture\n")
	plan, err := stageAdd(root, map[string][]byte{file: generated}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := publishChange(root, 0, plan.Changes[0]); err != nil {
		t.Fatal(err)
	}
	edited := []byte("package fixture\n// project edit\n")
	if err := root.WriteFile(file, edited, 0644); err != nil {
		t.Fatal(err)
	}
	if err := recoverAdd(root); err == nil || !strings.Contains(err.Error(), file+" was edited") {
		t.Fatalf("recover edited file = %v", err)
	}
	if data, err := root.ReadFile(file); err != nil || !bytes.Equal(data, edited) {
		t.Fatalf("recover changed the edit: %q, %v", data, err)
	}
	if err := root.WriteFile(file, generated, 0644); err != nil {
		t.Fatal(err)
	}
	if err := recoverAdd(root); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Lstat(file); !os.IsNotExist(err) {
		t.Fatalf("interrupted file after resolving edit: %v", err)
	}
}

func TestAddAgentHarness(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"cronjob"}, exampleOrder)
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
	requested, err := ParseNames([]string{agentHarnessAlias})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, requested); err == nil || !strings.Contains(err.Error(), config+" already exists") {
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

	if added, err := addComponents(testPins, root, requested); err != nil || !reflect.DeepEqual(added, requested) {
		t.Fatalf("add = %v, %v", added, err)
	}
	for _, name := range []string{
		config, ".codex/agent-harness/source-mcp.py",
		".claude/agent-harness/.claude-plugin/plugin.json",
	} {
		if data, err := root.ReadFile(name); err != nil || len(data) == 0 {
			t.Fatalf("missing or empty %s: %v", name, err)
		}
	}
	for _, skill := range []string{"project-design", "project-plan", "project-change", "project-debug", "project-review", "project-verify", "frontend-change"} {
		for _, dir := range []string{".agents", ".claude/agent-harness"} {
			name := dir + "/skills/" + skill + "/SKILL.md"
			if data, err := root.ReadFile(name); err != nil || !bytes.Contains(data, []byte("\nname: "+skill+"\n")) {
				t.Fatalf("%s does not declare skill %s: %v", name, skill, err)
			}
		}
	}
	for _, agent := range []string{"project-explorer", "project-implementer", "project-reviewer"} {
		for _, name := range []string{
			".agents/agents/" + agent + ".md",
			".claude/agent-harness/agents/" + agent + ".md",
			".codex/agents/" + agent + ".toml",
		} {
			if data, err := root.ReadFile(name); err != nil || len(data) == 0 {
				t.Fatalf("missing or empty %s: %v", name, err)
			}
		}
	}
	canonical, err := os.ReadFile(repoPath(agentHarnessSource + "/" + claudeCommitGate))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(repoPath(agentHarnessSource + "/" + codexCommitGate)); !os.IsNotExist(err) {
		t.Fatalf("a second commit gate source exists: %v", err)
	}
	for _, gate := range []string{claudeCommitGate, codexCommitGate} {
		generated, err := root.ReadFile(gate)
		if err != nil {
			t.Fatalf("read %s: %v", gate, err)
		}
		if !bytes.Equal(generated, canonical) {
			t.Fatalf("%s differs from the standalone plugin gate", gate)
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
	if err != nil || !reflect.DeepEqual(current.Components, []string{"cronjob", claudeHarnessComponent, codexHarnessComponent}) {
		t.Fatalf("components = %v, %v", current.Components, err)
	}
	legacy, err := marshalManifest([]string{"cronjob", agentHarnessAlias}, exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(manifestName, legacy, 0644); err != nil {
		t.Fatal(err)
	}
	if added, err := addComponents(testPins, root, requested); err != nil || len(added) != 0 {
		t.Fatalf("repeated add to legacy project = %v, %v", added, err)
	}
}

func TestAddAgentHarnessSeparately(t *testing.T) {
	for _, tc := range []struct {
		first, second         string
		firstGate, secondGate string
		absent                []string
	}{
		{claudeHarnessComponent, codexHarnessComponent, claudeCommitGate, codexCommitGate, []string{".agents", ".codex"}},
		{codexHarnessComponent, claudeHarnessComponent, codexCommitGate, claudeCommitGate, []string{".claude"}},
	} {
		t.Run(tc.first, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			state, err := marshalManifest([]string{"cronjob"}, exampleOrder)
			if err != nil {
				t.Fatal(err)
			}
			if err := root.WriteFile(manifestName, state, 0644); err != nil {
				t.Fatal(err)
			}
			if err := root.WriteFile("go.mod", []byte("module example.com/service\n\ngo 1.27.4\n"), 0644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := Add(testPins, &out, []string{tc.first}, nil); err != nil {
				t.Fatal(err)
			}
			if data, err := root.ReadFile(tc.firstGate); err != nil || len(data) == 0 {
				t.Fatalf("missing or empty %s: %v", tc.firstGate, err)
			}
			for _, name := range tc.absent {
				if _, err := root.Stat(name); !os.IsNotExist(err) {
					t.Fatalf("unexpected %s after adding %s: %v", name, tc.first, err)
				}
			}
			if err := Add(testPins, &out, []string{tc.second}, nil); err != nil {
				t.Fatal(err)
			}
			if data, err := root.ReadFile(tc.secondGate); err != nil || len(data) == 0 {
				t.Fatalf("missing or empty %s: %v", tc.secondGate, err)
			}
		})
	}
}

// frontend-contract.yml and the generated TypeScript SDK belong to the Todo example.
func TestAddReactAndVueToExistingFrontend(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, err := marshalManifest([]string{"frontend"}, exampleOrder)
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
		added, err := addComponents(testPins, root, []string{name})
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

func TestSourcePathsTodoMatchesLegacy(t *testing.T) {
	cases := []struct {
		names []string
		want  []string
	}{
		{[]string{"rest"}, []string{"configs/rest.yaml", "internal/server/http.go", "internal/server/http_stream.go", "internal/server/http_test.go", "internal/server/swagger.go", "internal/openapi/openapi.go", "openapi-ts.config.mjs", "clients/typescript/config.ts", "cmd/server/components/rest", "buf.lock", "buf.api.yaml", "buf.gen.yaml", "api/todo/v1/todo.proto", "api/todo/v1/error_reason.proto", "api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto", "api/order/v1/order_event.proto", "configs/todo.yaml", "internal/biz/todo.go", "internal/biz/todo_event.go", "internal/biz/todo_event_test.go", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go", "internal/biz/order_event.go", "internal/data/data.go", "internal/data/todo.go", "internal/data/todo_event.go", "internal/data/outbox_metrics.go", "internal/data/ent", "internal/data/todo_test.go", "internal/data/transaction.go", "internal/data/order.go", "internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go", "internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go", "internal/observability/operation.go", "internal/service/todo.go", "internal/service/todo_test.go", "atlas.hcl", "cmd/server/migrate.go", "deploy/migrations", "oauth2-disabled.go", "internal/data/temporal.go", "internal/service/caller.go", "internal/service/order.go", "internal/service/order_test.go", "internal/service/inventory.go", "internal/service/inventory_test.go", "internal/biz/biz.go", "internal/data/providers.go", "internal/service/service.go", "internal/server/caller.go", "internal/server/caller_test.go"}},
		// The API tests that span components (apiTests), the example's
		// ProviderSets and the order API files are the additions to the
		// legacy lists.
		{[]string{"grpc"}, []string{"configs/grpc.yaml", "internal/server/grpc.go", "internal/server/grpc_test.go", "cmd/server/components/grpc", "cmd/server/grpc_trace_test.go", "buf.lock", "buf.api.yaml", "buf.gen.yaml", "api/todo/v1/todo.proto", "api/todo/v1/error_reason.proto", "api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto", "api/order/v1/order_event.proto", "configs/todo.yaml", "internal/biz/todo.go", "internal/biz/todo_event.go", "internal/biz/todo_event_test.go", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go", "internal/biz/order_event.go", "internal/data/data.go", "internal/data/todo.go", "internal/data/todo_event.go", "internal/data/outbox_metrics.go", "internal/data/ent", "internal/data/todo_test.go", "internal/data/transaction.go", "internal/data/order.go", "internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go", "internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go", "internal/observability/operation.go", "internal/service/todo.go", "internal/service/todo_test.go", "atlas.hcl", "cmd/server/migrate.go", "deploy/migrations", "oauth2-disabled.go", "internal/data/temporal.go", "internal/service/caller.go", "internal/service/order.go", "internal/service/order_test.go", "internal/service/inventory.go", "internal/service/inventory_test.go", "internal/biz/biz.go", "internal/data/providers.go", "internal/service/service.go", "internal/server/caller.go", "internal/server/caller_test.go"}},
		{[]string{"rest", "consumer", "worker"}, []string{"configs/rest.yaml", "internal/server/http.go", "internal/server/http_stream.go", "internal/server/http_test.go", "internal/server/swagger.go", "internal/openapi/openapi.go", "openapi-ts.config.mjs", "clients/typescript/config.ts", "cmd/server/components/rest", "configs/consumer.yaml", "internal/data/todo_outbox.go", "internal/data/todo_outbox_test.go", "internal/data/todo_outbox_mysql_test.go", "internal/data/order_outbox.go", "internal/data/order_outbox_test.go", "internal/data/order_outbox_mysql_test.go", "internal/service/todo_event.go", "internal/service/order_event.go", "internal/service/order_event_test.go", "internal/server/kafka.go", "internal/transport/kafka", "cmd/server/components/consumer", "configs/worker.yaml", "internal/service/todo_workflow.go", "internal/service/order_workflow.go", "internal/service/order_workflow_test.go", "internal/server/temporal.go", "internal/transport/temporal", "cmd/server/components/worker", "buf.lock", "buf.api.yaml", "buf.gen.yaml", "api/todo/v1/todo.proto", "api/todo/v1/error_reason.proto", "api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto", "api/order/v1/order_event.proto", "configs/todo.yaml", "internal/biz/todo.go", "internal/biz/todo_event.go", "internal/biz/todo_event_test.go", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go", "internal/biz/order_event.go", "internal/data/data.go", "internal/data/todo.go", "internal/data/todo_event.go", "internal/data/outbox_metrics.go", "internal/data/ent", "internal/data/todo_test.go", "internal/data/transaction.go", "internal/data/order.go", "internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go", "internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go", "internal/observability/operation.go", "internal/service/todo.go", "internal/service/todo_test.go", "internal/service/caller.go", "internal/service/order.go", "internal/service/order_test.go", "internal/service/inventory.go", "internal/service/inventory_test.go", "internal/biz/biz.go", "internal/data/providers.go", "internal/service/service.go", "internal/server/caller.go", "internal/server/caller_test.go", "atlas.hcl", "cmd/server/migrate.go", "deploy/migrations", "oauth2-disabled.go", "internal/data/temporal.go", "internal/data/todo_reminder.go"}},
		{[]string{"frontend-react"}, []string{"web/frontend-react/package.json", "web/frontend-react/package-lock.json", "web/frontend-react/index.html", "web/frontend-react/tsconfig.json", "web/frontend-react/src", "cmd/server/components/spa", "internal/server/spa.go", "internal/server/spa_test.go", "web/todo.css", "web/todos.ts", "web/order.css", "web/orders.ts", "web/order-view.ts", "web/list-page.ts", "web/tsconfig.json", "clients/typescript/config.ts", "clients/typescript/generated", "web/.lint/package.json", "web/.lint/package-lock.json", "web/.lint/eslint.config.mjs", "web/.lint/eslint.test.mjs", "web/.lint/pagination.test.mjs", "web/.lint/order-view.test.mjs", ".github/workflows/frontend-contract.yml"}},
		{[]string{"rest", "oauth2"}, []string{"configs/rest.yaml", "internal/server/http.go", "internal/server/http_stream.go", "internal/server/http_test.go", "internal/server/swagger.go", "internal/openapi/openapi.go", "openapi-ts.config.mjs", "clients/typescript/config.ts", "cmd/server/components/rest", "internal/server/oauth2.go", "internal/server/oauth2_test.go", "internal/server/oauth2_http_test.go", "buf.lock", "buf.api.yaml", "buf.gen.yaml", "api/todo/v1/todo.proto", "api/todo/v1/error_reason.proto", "api/order/v1/order.proto", "api/order/v1/inventory.proto", "api/order/v1/error_reason.proto", "api/order/v1/order_event.proto", "configs/todo.yaml", "internal/biz/todo.go", "internal/biz/todo_event.go", "internal/biz/todo_event_test.go", "internal/biz/order.go", "internal/biz/order_test.go", "internal/biz/inventory.go", "internal/biz/inventory_test.go", "internal/biz/order_event.go", "internal/data/data.go", "internal/data/todo.go", "internal/data/todo_event.go", "internal/data/outbox_metrics.go", "internal/data/ent", "internal/data/todo_test.go", "internal/data/transaction.go", "internal/data/order.go", "internal/data/order_test.go", "internal/data/inventory.go", "internal/data/inventory_test.go", "internal/data/order_event.go", "internal/data/order_workflow.go", "internal/data/order_workflow_test.go", "internal/observability/operation.go", "internal/service/todo.go", "internal/service/todo_test.go", "atlas.hcl", "cmd/server/migrate.go", "deploy/migrations", "internal/data/temporal.go", "internal/service/caller.go", "internal/service/order.go", "internal/service/order_test.go", "internal/service/inventory.go", "internal/service/inventory_test.go", "internal/biz/biz.go", "internal/data/providers.go", "internal/service/service.go", "internal/server/caller.go", "internal/server/caller_test.go", "internal/server/order_test.go"}},
	}
	for _, tc := range cases {
		got, want := slices.Clone(sourcePaths(tc.names, exampleOrder)), slices.Clone(tc.want)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("sourcePaths(%q, order) = %q, want %q", tc.names, got, want)
		}
	}
}

// TestSourcePathsCronjobByExample checks the order example's cronjob brings
// the order data layer its expiry job needs, while for example none it adds
// nothing and keeps the shared files another component brings.
func TestSourcePathsCronjobByExample(t *testing.T) {
	order := sourcePaths([]string{"cronjob"}, exampleOrder)
	for _, want := range []string{"internal/service/order_cronjob.go", "configs/order_cronjob.yaml", "internal/data/order.go", "internal/data/temporal.go", "deploy/migrations"} {
		if !slices.Contains(order, want) {
			t.Errorf("sourcePaths([cronjob], order) lacks %s", want)
		}
	}
	none := sourcePaths([]string{"rest", "cronjob"}, exampleNone)
	for _, want := range noneSharedFiles {
		if !slices.Contains(none, want) {
			t.Errorf("sourcePaths([rest cronjob], none) lacks shared file %s", want)
		}
	}
}

func TestSourcePathsNoneOmitsTodo(t *testing.T) {
	for _, names := range [][]string{{"rest"}, {"grpc"}, {"rest", "consumer", "worker"}, {"rest", "oauth2"}, {"cronjob"}, {"frontend"}, {"frontend-react"}, {"frontend-vue"}} {
		for _, name := range sourcePaths(names, "none") {
			for _, prefix := range []string{"api/todo", "api/order", "internal/biz/todo", "internal/biz/order", "deploy/migrations", "internal/data/ent"} {
				// The empty ent configuration is part of the skeleton.
				if strings.HasPrefix(name, prefix) && !slices.Contains(noneSharedFiles, name) {
					t.Errorf("%q with example none contains %s", names, name)
				}
			}
			if name == "configs/todo.yaml" || isExamplePath(name) {
				t.Errorf("%q with example none contains %s", names, name)
			}
		}
	}
}

// TestIsExamplePath pins which template paths example "none" drops from a
// component's file list: the Todo files and the Order files that replace
// them, never a skeleton file.
func TestIsExamplePath(t *testing.T) {
	for name, want := range map[string]bool{
		"api/order/v1/order.proto":           true,
		"api/order/v1/inventory.proto":       true,
		"internal/data/order_outbox.go":      true,
		"internal/service/order_event.go":    true,
		"internal/service/order_workflow.go": true,
		"internal/data/todo_outbox.go":       true,
		"internal/service/TodoWorkflow.go":   true,
		"internal/server/kafka.go":           false,
		"internal/transport/kafka":           false,
		"configs/consumer.yaml":              false,
	} {
		if got := isExamplePath(name); got != want {
			t.Errorf("isExamplePath(%q) = %v, want %v", name, got, want)
		}
	}
	// Every catalog file that is not an example path is a skeleton file:
	// baseDir must hold it, so example "none" can render it.
	for _, item := range catalog {
		for _, name := range item.files {
			if isExamplePath(name) || strings.HasPrefix(name, agentHarnessSource) {
				continue
			}
			if files, err := layerFiles(templateFiles, baseDir, name, false); err != nil || len(files) == 0 {
				t.Errorf("catalog file %s of %s is not an example path but baseDir lacks it: %v", name, item.name, err)
			}
		}
	}
}

func TestValidateExample(t *testing.T) {
	if err := validateExample("", []string{"rest"}); err != nil {
		t.Errorf("empty example = %v", err)
	}
	if err := validateExample("none", []string{"cronjob"}); err != nil {
		t.Errorf("none example = %v", err)
	}
	if err := validateExample("order", []string{"rest"}); err != nil {
		t.Errorf("order with rest = %v", err)
	}
	if err := validateExample("order", []string{"cronjob"}); err == nil || !strings.Contains(err.Error(), "component") {
		t.Errorf("order with cronjob = %v", err)
	}
	if err := validateExample("x", []string{"rest"}); err == nil || !strings.Contains(err.Error(), `unknown example "x"`) {
		t.Errorf("unknown example = %v", err)
	}
	// The removed Todo example is rejected with the list of valid values.
	if err := validateExample("todo", []string{"rest"}); err == nil || !strings.Contains(err.Error(), `unknown example "todo"`) || !strings.Contains(err.Error(), "none, order") {
		t.Errorf("todo example = %v", err)
	}
}

func TestAddKeepsNoneProjectTodoFree(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "service")
	if err := newProject(testPins, directory, "example.com/service", []string{"rest"}, "none"); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	state, _, err := readManifest(root)
	if err != nil || state.Example != "none" || state.Version != 2 {
		t.Fatalf("manifest = %+v, %v", state, err)
	}
	if _, err := addComponents(testPins, root, []string{"consumer"}); err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && strings.Contains(strings.ToLower(name), "todo") {
			t.Errorf("none project contains %s", name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addComponents(testPins, root, []string{"frontend"}); err != nil {
		t.Fatal(err)
	}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && strings.Contains(strings.ToLower(name), "todo") {
			t.Errorf("none project contains %s after add frontend", name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// Version 2 keeps CLIs that predate the example field from rewriting the
	// project as Todo; add and update must not lower it.
	before, err := root.ReadFile(manifestName)
	if err != nil {
		t.Fatal(err)
	}
	if state, _, err := readManifest(root); err != nil || state.Version != 2 {
		t.Fatalf("manifest after add = %s, %v", before, err)
	}
	t.Chdir(directory)
	var out bytes.Buffer
	if err := Update(testPins, &out, false); err != nil {
		t.Fatalf("update = %q, %v", &out, err)
	}
	if after, err := root.ReadFile(manifestName); err != nil || !bytes.Equal(after, before) {
		t.Fatalf("update rewrote the manifest: %s, %v", after, err)
	}
	if state, _, err := readManifest(root); err != nil || state.Example != "none" {
		t.Fatalf("manifest after add = %+v, %v", state, err)
	}
}

// TestAddKeepsExampleProjectFiles adds a component to an order project whose
// example file was customised: add must leave the file and the manifest alone.
func TestAddKeepsExampleProjectFiles(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for name, contents := range map[string]string{
		manifestName: "{\n  \"version\": 1,\n  \"components\": [\"rest\"],\n  \"example\": \"order\"\n}\n",
		"go.mod":     "module example.com/service\n\ngo 1.27.4\n",
	} {
		if err := root.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := root.MkdirAll("internal/biz", 0755); err != nil {
		t.Fatal(err)
	}
	const custom = "package biz // customised\n"
	if err := root.WriteFile("internal/biz/todo.go", []byte(custom), 0644); err != nil {
		t.Fatal(err)
	}
	state, _, err := readManifest(root)
	if err != nil || state.Example != "order" {
		t.Fatalf("manifest = %+v, %v", state, err)
	}
	if _, err := addComponents(testPins, root, []string{"cronjob"}); err != nil {
		t.Fatal(err)
	}
	if got, err := root.ReadFile("internal/biz/todo.go"); err != nil || string(got) != custom {
		t.Fatalf("todo.go = %q, %v", got, err)
	}
	if state, _, err := readManifest(root); err != nil || state.Version != 1 || state.Example != "order" {
		t.Fatalf("manifest after add = %+v, %v", state, err)
	}
}

func TestManifestVersionByExample(t *testing.T) {
	for example, want := range map[string]int{exampleOrder: 1, exampleNone: 2} {
		data, err := marshalManifest([]string{"rest"}, example)
		if err != nil {
			t.Fatal(err)
		}
		var state manifest
		if err := json.Unmarshal(data, &state); err != nil || state.Version != want {
			t.Errorf("%s manifest = %s, %v; want version %d", example, data, err, want)
		}
	}
	for contents, want := range map[string]string{
		`{"version":1,"components":["rest"],"example":"order"}`: "order",
		`{"version":2,"components":["rest"],"example":"none"}`:  "none",
		// The example key is required and "todo" no longer exists.
		`{"version":1,"components":["rest"]}`:                  "missing example",
		`{"version":2,"components":["rest"]}`:                  "missing example",
		`{"version":1,"components":["rest"],"example":"todo"}`: `invalid example "todo"`,
		`{"version":3,"components":["rest"],"example":"none"}`: "unsupported",
		`{"version":0,"components":["rest"],"example":"none"}`: "unsupported",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, manifestName), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		state, _, err := readManifest(root)
		root.Close()
		switch {
		case want == "none" || want == "order":
			if err != nil || state.Example != want {
				t.Errorf("%s: state = %+v, %v; want example %s", contents, state, err, want)
			}
		case err == nil || !strings.Contains(err.Error(), want):
			t.Errorf("%s: err = %v, want it to contain %q", contents, err, want)
		}
	}
}

// TestAddOnTodoProjectMatchesNew adds components to a todo project and expects
// the same tree a todo project created with them has: add must take the Todo
// forms from the overlay, not the Todo-free base files.
func TestAddOnTodoProjectMatchesNew(t *testing.T) {
	temp := t.TempDir()
	added, created := filepath.Join(temp, "added"), filepath.Join(temp, "created")
	if err := newProject(testPins, added, "example.com/service", []string{"rest", "oauth2"}, exampleOrder); err != nil {
		t.Fatal(err)
	}
	if err := newProject(testPins, created, "example.com/service", []string{"rest", "oauth2", "grpc", "consumer", "worker"}, exampleOrder); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(added)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := addComponents(testPins, root, []string{"grpc", "consumer", "worker"}); err != nil {
		t.Fatal(err)
	}
	read := func(dir string) map[string][]byte {
		files := map[string][]byte{}
		err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			rel, err := filepath.Rel(dir, name)
			if err != nil || rel == manifestName {
				return err
			}
			files[filepath.ToSlash(rel)], err = os.ReadFile(name)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	got, want := read(added), read(created)
	for name, content := range want {
		if !bytes.Equal(got[name], content) {
			t.Errorf("%s differs between add and new", name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("add wrote %s, which new does not", name)
		}
	}
	// The overlay's Todo wiring and its cross-component tests must be what
	// add installed.
	if !bytes.Contains(got["internal/server/kafka.go"], []byte("todoEvents.HandleTodoEvent")) {
		t.Error("add installed the Todo-free kafka.go in a todo project")
	}
	if !bytes.Contains(got["internal/server/oauth2_grpc_test.go"], []byte("SyncTodos")) {
		t.Error("add did not install the Todo gRPC OAuth2 test when grpc joined oauth2")
	}
}
