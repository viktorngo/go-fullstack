package project

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// skeletonGuides are the guides a none project hands to people and agents for
// the first resource, relative to the project root.
var skeletonGuides = []string{
	"README.md",
	".claude/agent-harness/references/add-a-resource.md",
	".claude/agent-harness/instructions/project.md",
}

// newDocumentedSkeleton generates a none project with every backend component
// and the React frontend, so every path the guides may name can exist.
func newDocumentedSkeleton(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "documented")
	names := []string{"frontend-react"}
	if err := newProject(testPins, dir, "example.com/documented", append(names, skeletonComponents...), exampleNone); err != nil {
		t.Fatal(err)
	}
	return dir
}

var backtickSpan = regexp.MustCompile("`([^`\n]+)`")

// pathLike reports whether a backtick span names a file or directory, as
// opposed to a command, identifier, flag or placeholder.
func pathLike(span string) bool {
	// URL paths (`/v1/`), media types and proto import paths are not files
	// in the repository.
	if strings.ContainsAny(span, " <>*{}()=\"'$:,") || strings.HasPrefix(span, "-") || strings.HasPrefix(span, "/") ||
		strings.HasPrefix(span, "application/") || strings.HasPrefix(span, "google/") {
		return false
	}
	if strings.Contains(span, "/") {
		first := strings.SplitN(span, "/", 2)[0]
		return !strings.Contains(first, ".") || strings.HasPrefix(first, ".")
	}
	switch path.Ext(span) {
	case ".md", ".yaml", ".yml", ".go", ".proto", ".json", ".hcl", ".lock", ".sum", ".mod", ".mjs", ".ts":
		return true
	}
	return span == "Dockerfile" || span == "Makefile"
}

// createdByUser are paths the guides tell the reader to create, so they are
// absent from a fresh project on purpose. `make frontend` builds web/dist.
var createdByUser = []string{
	"buf.api.yaml", "buf.gen.yaml", "buf.lock", "openapi.yaml", "atlas.sum",
	"error_reason.proto", "internal/data/ent/generate.go", "internal/data/ent/schema",
	"web/src/api/generated/", "web/dist", "compose.override.yaml",
	"docs/specs", "docs/plans",
}

// TestSkeletonGuidePathsExist checks that every repository path the none
// README and add-a-resource.md write in backticks exists in a generated none
// project, unless the guide asks the reader to create it.
func TestSkeletonGuidePathsExist(t *testing.T) {
	if testing.Short() {
		t.Skip("generates a project with make config")
	}
	dir := newDocumentedSkeleton(t)
	for _, guide := range skeletonGuides {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(guide)))
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, match := range backtickSpan.FindAllStringSubmatch(string(content), -1) {
			span := match[1]
			if !pathLike(span) || slices.Contains(createdByUser, span) {
				continue
			}
			candidates := []string{span}
			if guide != "README.md" {
				// Harness guides also name files next to themselves.
				candidates = append(candidates, path.Join(path.Dir(guide), span))
			}
			found := false
			for _, candidate := range candidates {
				if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(strings.TrimSuffix(candidate, "/")))); err == nil {
					found = true
				}
			}
			if !found {
				t.Errorf("%s names `%s`, which a none project does not have", guide, span)
			}
			checked++
		}
		t.Logf("%s: checked %d paths", guide, checked)
	}
}

// fencedAfter returns the content of the first fenced block that follows a
// line naming file in backticks, with the fence indentation removed.
func fencedAfter(t *testing.T, doc, file string) string {
	t.Helper()
	lines := strings.Split(doc, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "`"+file+"`" && trimmed != "`"+file+"`:" {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			fence := strings.TrimSpace(lines[j])
			if fence == "" {
				continue
			}
			if !strings.HasPrefix(fence, "```") {
				break
			}
			indent := lines[j][:len(lines[j])-len(strings.TrimLeft(lines[j], " "))]
			var body []string
			for _, l := range lines[j+1:] {
				if strings.TrimSpace(l) == "```" {
					return strings.Join(body, "\n") + "\n"
				}
				body = append(body, strings.TrimPrefix(l, indent))
			}
		}
	}
	t.Fatalf("no fenced block after `%s`", file)
	return ""
}

// TestSkeletonGuideBufFiles keeps the Buf files the guides ask the reader to
// copy identical to the ones an order project ships.
func TestSkeletonGuideBufFiles(t *testing.T) {
	files, err := render([]string{"buf.gen.yaml", "buf.api.yaml", "buf.lock"}, []string{"rest", "grpc"}, "example.com/documented", exampleOrder)
	if err != nil {
		t.Fatal(err)
	}
	bufFiles := map[string][]byte{}
	for _, name := range []string{"buf.gen.yaml", "buf.api.yaml", "buf.lock"} {
		if len(files[name]) == 0 {
			t.Fatalf("render produced no %s", name)
		}
		bufFiles[name] = files[name]
	}
	readme, err := os.ReadFile(filepath.Join(repoPath(baseDir), "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	guides := map[string]string{"README.md": string(readme)}
	for _, guide := range []string{".claude/agent-harness/references/add-a-resource.md"} {
		content, err := os.ReadFile(filepath.Join(repoPath(agentHarnessSource), filepath.FromSlash(guide)))
		if err != nil {
			t.Fatal(err)
		}
		guides[guide] = string(content)
	}
	for guide, doc := range guides {
		if doc == "" {
			t.Fatalf("%s is empty", guide)
		}
		for name, want := range bufFiles {
			if got := fencedAfter(t, doc, name); got != string(want) {
				t.Errorf("%s: `%s` block differs from the shipped file\n--- guide\n%s--- shipped\n%s", guide, name, got, want)
			}
		}
		if got := fencedAfter(t, doc, "openapi.go"); !strings.Contains(got, "//go:embed openapi.yaml\nvar OpenAPI string\n") {
			t.Errorf("%s: openapi.go block does not embed openapi.yaml:\n%s", guide, got)
		}
	}
}

// writeFirstProto adds a first API to a skeleton project: the Buf files and
// openapi.go from its README, and one proto.
func writeFirstProto(t *testing.T, dir string) {
	t.Helper()
	readme := readFile(t, dir, "README.md")
	files := map[string]string{"api/greeter/v1/greeter.proto": `syntax = "proto3";

package greeter.v1;

import "google/api/annotations.proto";

option go_package = "example.com/skeleton/api/greeter/v1;v1";

service GreeterService {
  rpc SayHello(SayHelloRequest) returns (SayHelloReply) {
    option (google.api.http) = {get: "/v1/hello"};
  }
}

message SayHelloRequest {}

message SayHelloReply {
  string message = 1;
}
`}
	for _, name := range []string{"buf.api.yaml", "buf.gen.yaml", "buf.lock", "openapi.go"} {
		files[name] = fencedAfter(t, readme, name)
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSkeletonGuideFirstProto follows the guide in a none project: add a
// proto and the Buf files from the README, run make api, swap openapi.go for
// the embed, and check the build serves the generated document.
func TestSkeletonGuideFirstProto(t *testing.T) {
	if testing.Short() {
		t.Skip("runs buf and go build in a generated project")
	}
	dir := newSkeleton(t)
	writeFirstProto(t, dir)
	runIn(t, dir, "make", "api")
	for _, rel := range []string{"api/greeter/v1/greeter.pb.go", "api/greeter/v1/greeter_grpc.pb.go", "api/greeter/v1/greeter_http.pb.go", "openapi.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("make api did not write %s: %v", rel, err)
		}
	}
	runIn(t, dir, "go", "build", "./...")
	check := "package boilerplate\n\nimport (\n\t\"strings\"\n\t\"testing\"\n)\n\nfunc TestEmbedded(t *testing.T) {\n\tif !strings.Contains(OpenAPI, \"/v1/hello\") {\n\t\tt.Fatal(OpenAPI)\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "openapi_embed_test.go"), []byte(check), 0644); err != nil {
		t.Fatal(err)
	}
	runIn(t, dir, "go", "test", "-count=1", "-run", "TestEmbedded", ".")
}

// TestDocsUseCurrentFrontendLayout keeps the maintainer and project guides free
// of paths and variables of the layout with one web/ directory per framework.
func TestDocsUseCurrentFrontendLayout(t *testing.T) {
	stale := []string{"web/frontend", "web/.lint", "clients/typescript", "FRONTEND_ORDER_API", "FRONTEND_TODO_API"}
	// The dormant demos still describe the removed Todo example.
	const dormant = "\n### Dormant demo entry points\n"
	for _, guide := range []string{
		"README.md",
		"docs/cli.md",
		"AGENTS.md",
		"scaffold/base/README.md",
		"scaffold/examples/order/README.md",
		"scaffold/examples/order/README.md.tmpl",
	} {
		content, err := os.ReadFile(repoPath(guide))
		if err != nil {
			t.Fatal(err)
		}
		doc := string(content)
		if guide == "README.md" {
			before, section, found := strings.Cut(doc, dormant)
			_, after, next := strings.Cut(section, "\n## ")
			if !found || !next {
				t.Fatalf("%s: section %q not found before another one", guide, strings.TrimSpace(dormant))
			}
			doc = before + "\n## " + after
		}
		for _, name := range stale {
			if strings.Contains(doc, name) {
				t.Errorf("%s still names %s", guide, name)
			}
		}
	}
}

// TestDocsExplainFrontendDevelopment keeps the commands that run and develop the
// frontend in the guides.
func TestDocsExplainFrontendDevelopment(t *testing.T) {
	for guide, wants := range map[string][]string{
		"README.md":   {"npm run dev"},
		"docs/cli.md": {"npm run dev"},
		"scaffold/base/README.md": {
			"make frontend", "go run ./cmd/server frontend", "npm run dev", "| `frontend` |", "8086",
		},
		"scaffold/examples/order/README.md.tmpl":                              {"npm run dev"},
		agentHarnessSource + "/.claude/agent-harness/instructions/project.md": {"npm run dev"},
	} {
		content, err := os.ReadFile(repoPath(guide))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(content), want) {
				t.Errorf("%s does not mention %q", guide, want)
			}
		}
	}
}

var (
	envTableRow = regexp.MustCompile("(?m)^\\| `([A-Z0-9_]+)` \\| ([^|]*) \\|")
	envRead     = regexp.MustCompile(`os\.Getenv\("([A-Z0-9_]+)"\)`)
)

// TestReadmeListsEveryVariable checks that the environment variable table of a
// generated README names every variable that configs/ and the code read, with
// the default configs/ gives it, and no other.
func TestReadmeListsEveryVariable(t *testing.T) {
	for _, example := range []string{exampleNone, exampleOrder} {
		t.Run(example, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "documented")
			names := append([]string{"frontend-react"}, skeletonComponents...)
			if err := newProject(testPins, dir, "example.com/documented", names, example); err != nil {
				t.Fatal(err)
			}
			want := make(map[string]string)
			for name, content := range readTree(t, dir) {
				switch {
				case path.Dir(name) == "configs":
					for _, match := range envPlaceholder.FindAllSubmatch(content, -1) {
						fallback := "none"
						if len(match[2]) > 0 {
							fallback = "`" + string(match[2]) + "`"
						}
						variable := "KRATOS_" + string(match[1])
						if other, ok := want[variable]; ok && other != "" && other != fallback {
							t.Errorf("%s gives %s the default %s, another config file gives %s", name, variable, fallback, other)
						}
						want[variable] = fallback
					}
				case path.Ext(name) == ".go" && !strings.HasSuffix(name, "_test.go"):
					for _, match := range envRead.FindAllSubmatch(content, -1) {
						if variable := string(match[1]); want[variable] == "" {
							want[variable] = "" // its default is in the code
						}
					}
				}
			}
			readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
			if err != nil {
				t.Fatal(err)
			}
			_, section, ok := strings.Cut(string(readme), "\n### Environment variables\n")
			if !ok {
				t.Fatal("README.md has no section Environment variables")
			}
			section, _, _ = strings.Cut(section, "\n#")
			listed := make(map[string]string)
			for _, row := range envTableRow.FindAllStringSubmatch(section, -1) {
				if _, ok := listed[row[1]]; ok {
					t.Errorf("README.md lists %s twice", row[1])
				}
				listed[row[1]] = row[2]
			}
			for variable, fallback := range want {
				if got, ok := listed[variable]; !ok {
					t.Errorf("README.md does not list %s", variable)
				} else if fallback != "" && got != fallback {
					t.Errorf("README.md gives %s the default %s, configs/ gives %s", variable, got, fallback)
				}
			}
			for variable := range listed {
				// The OpenTelemetry SDK reads its own variables.
				if _, ok := want[variable]; !ok && !strings.HasPrefix(variable, "OTEL_") {
					t.Errorf("README.md lists %s, which nothing reads", variable)
				}
			}
		})
	}
}
