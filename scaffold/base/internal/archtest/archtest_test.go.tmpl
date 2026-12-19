// Package archtest enforces the layering rules that go-arch-lint cannot
// express: which API symbols biz may use, the shape of repo constructors, how
// a context flows, what data exports, ProviderSet declarations and standard
// library storage imports. go-arch-lint (.go-arch-lint.yml) owns the import
// graph between components and third-party vendors.
//
// Every check takes a project root, so the same function runs on the real
// tree and on the bad fixtures under testdata/, which prove that the check
// can fail. A layer without Go files is scanned as zero files and logged.
package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureModule is the module path the fixtures under testdata/ import.
const fixtureModule = "example.com/fixture"

// project is a module tree to check.
type project struct {
	root, module string
}

// report is the result of a check: how many files it scanned, one message
// per violation, and notes such as per-layer file counts.
type report struct {
	scanned           int
	violations, notes []string
}

type check func(project) report

func (r report) log(t *testing.T) {
	t.Helper()
	t.Logf("scanned %d files", r.scanned)
	for _, note := range r.notes {
		t.Log(note)
	}
}

// currentProject finds the enclosing module by walking up to go.mod.
func currentProject(t *testing.T) project {
	t.Helper()
	dir, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for {
		content, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			for line := range strings.Lines(string(content)) {
				if module, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
					return project{root: dir, module: strings.Trim(strings.TrimSpace(module), `"`)}
				}
			}
			t.Fatalf("%s/go.mod declares no module", dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the archtest package")
		}
		dir = parent
	}
}

// run applies fn to the real tree, which must be clean, to the good fixture,
// which must be clean, and to testdata/<bad>, which must report a violation.
func run(t *testing.T, fn check, bad string) {
	t.Helper()
	real := currentProject(t)
	t.Logf("project %s at %s", real.module, real.root)
	r := fn(real)
	r.log(t)
	for _, violation := range r.violations {
		t.Error(violation)
	}
	t.Run("good fixture", func(t *testing.T) {
		r := fn(project{root: filepath.Join("testdata", "good"), module: fixtureModule})
		r.log(t)
		if r.scanned == 0 {
			t.Fatal("testdata/good has no files to scan")
		}
		for _, violation := range r.violations {
			t.Errorf("false positive: %s", violation)
		}
	})
	t.Run("bad fixture", func(t *testing.T) {
		r := fn(project{root: filepath.Join("testdata", bad), module: fixtureModule})
		r.log(t)
		if r.scanned == 0 {
			t.Fatalf("testdata/%s has no files to scan", bad)
		}
		if len(r.violations) == 0 {
			t.Fatalf("the check passed on testdata/%s, which breaks the rule", bad)
		}
		for _, violation := range r.violations {
			t.Logf("caught: %s", violation)
		}
	})
}

func TestBizImportsAPIOnlyForErrorReasons(t *testing.T) {
	run(t, checkBizAPIUse, "bizdto")
}

func TestRepoConstructorsReturnBizInterface(t *testing.T) {
	run(t, checkRepoConstructors, "repostruct")
}

func TestNoBackgroundContext(t *testing.T) {
	run(t, checkContextFlow, "background")
}

func TestDataExportsNoEntTypes(t *testing.T) {
	run(t, checkDataExports, "dataent")
}

func TestEachLayerHasProviderSet(t *testing.T) {
	run(t, checkProviderSets, "providerset")
}

func TestBizDoesNotImportDatabaseSQL(t *testing.T) {
	run(t, checkBizStorageImports, "databasesql")
}
