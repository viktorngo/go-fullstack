package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRenderExample(t *testing.T) {
	in := []byte("package biz\n\nimport \"github.com/viktorngo/go-fullstack/api/order/v1\"\n")
	target, out := renderExample("internal/biz/order.go", in)
	if target != "internal/biz/order.go.txt" {
		t.Fatalf("target = %q", target)
	}
	if bytes.Contains(out, []byte("github.com/viktorngo/go-fullstack")) || !bytes.Contains(out, []byte("example.com/your-module/api/order/v1")) {
		t.Fatalf("module not replaced:\n%s", out)
	}
	target, _ = renderExample("api/order/v1/order.proto", []byte("syntax = \"proto3\";"))
	if target != "api/order/v1/order.proto" {
		t.Fatalf("proto must keep its name, got %q", target)
	}
}

// repoRoot is the template repo root, one level above scripts/.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	content, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExampleSourcesExist(t *testing.T) {
	root := repoRoot(t)
	sources := exampleSources()
	if len(sources) == 0 {
		t.Fatal("no example sources")
	}
	for _, name := range sources {
		if _, err := os.Stat(exampleSourcePath(root, name)); err != nil {
			t.Errorf("listed source %s: %v", name, err)
		}
	}
	if err := checkSourcesExist(t.TempDir()); err == nil {
		t.Error("checkSourcesExist must fail when a listed source is missing")
	}
}

func TestExamplesNotDrifted(t *testing.T) {
	real := repoRoot(t)
	var out bytes.Buffer
	if code := run(real, []string{"harness_examples", "--check"}, &out); code != 0 {
		t.Fatalf("real tree drifted (exit %d):\n%s", code, out.String())
	}

	// Work on a copy so the real tree is never mutated.
	tmp := t.TempDir()
	for _, name := range exampleSources() {
		copyFile(t, exampleSourcePath(real, name), exampleSourcePath(tmp, name))
	}
	out.Reset()
	if code := run(tmp, []string{"harness_examples"}, &out); code != 0 {
		t.Fatalf("generate exit %d:\n%s", code, out.String())
	}
	out.Reset()
	if code := run(tmp, []string{"harness_examples", "--check"}, &out); code != 0 {
		t.Fatalf("fresh copy must be clean, exit %d:\n%s", code, out.String())
	}

	biz := exampleSourcePath(tmp, "internal/biz/order.go")
	content, err := os.ReadFile(biz)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(biz, append(content, []byte("// drift\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run(tmp, []string{"harness_examples", "--check"}, &out); code != 1 {
		t.Fatalf("drift must exit 1, got %d:\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "internal/biz/order.go.txt") {
		t.Fatalf("drift output must name the file:\n%s", out.String())
	}
}

var referencePath = regexp.MustCompile("`(examples/[^`\\s]+)`")

func TestExampleReferencesResolve(t *testing.T) {
	root := repoRoot(t)
	var first []byte
	for _, dir := range harnessReferenceDirs {
		md, err := os.ReadFile(filepath.Join(root, dir, "add-a-resource.md"))
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = md
		} else if !bytes.Equal(first, md) {
			t.Error("add-a-resource.md differs between harness roots")
		}
		if missing := missingReferences(md, filepath.Join(root, dir)); len(missing) > 0 {
			t.Errorf("%s: unresolved references %v", dir, missing)
		}
		if len(referencePath.FindAll(md, -1)) == 0 {
			t.Errorf("%s: no example references found", dir)
		}
	}
	// Anti-vacuous: a bad reference is reported.
	bad := missingReferences([]byte("see `examples/order/nope.go.txt`"), t.TempDir())
	if len(bad) != 1 {
		t.Fatalf("missing reference not detected: %v", bad)
	}
}

// TestPatternMapReferencesResolve checks that every example file the pattern
// map points at exists in both harness roots, that the two copies agree, and
// that add-a-resource.md links to it.
func TestPatternMapReferencesResolve(t *testing.T) {
	root := repoRoot(t)
	var first []byte
	for _, dir := range harnessReferenceDirs {
		md, err := os.ReadFile(filepath.Join(root, dir, "pattern-map.md"))
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = md
		} else if !bytes.Equal(first, md) {
			t.Error("pattern-map.md differs between harness roots")
		}
		refs := referencePath.FindAllSubmatch(md, -1)
		if len(refs) == 0 {
			t.Errorf("%s: pattern-map.md maps no example file", dir)
		}
		if missing := missingReferences(md, filepath.Join(root, dir)); len(missing) > 0 {
			t.Errorf("%s: pattern-map.md points at missing files %v", dir, missing)
		}
		for _, want := range []string{"bidirectional stream", "WatchOrder", "server-streaming"} {
			if !bytes.Contains(md, []byte(want)) {
				t.Errorf("%s: pattern-map.md must mention %q", dir, want)
			}
		}
		guide, err := os.ReadFile(filepath.Join(root, dir, "add-a-resource.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(guide, []byte("(pattern-map.md)")) {
			t.Errorf("%s: add-a-resource.md must link pattern-map.md", dir)
		}
	}
}
