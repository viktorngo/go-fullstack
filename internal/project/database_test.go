package project

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

func TestSelectDatabase(t *testing.T) {
	const blocks = "a\n  # @database mysql\n  m\n  # @end\n<!-- @database postgres none -->\npn\n<!-- @end -->\nz\n"
	for _, test := range []struct{ database, want string }{
		{DatabaseMySQL, "a\n  m\nz\n"},
		{DatabasePostgres, "a\npn\nz\n"},
		{DatabaseNone, "a\npn\nz\n"},
		{"", "a\npn\nz\n"},
	} {
		t.Run("database="+test.database, func(t *testing.T) {
			got, err := selectDatabase([]byte(blocks), test.database)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
	t.Run("no block", func(t *testing.T) {
		const content = "me@database.example\nno final newline"
		got, err := selectDatabase([]byte(content), DatabaseMySQL)
		if err != nil || string(got) != content {
			t.Errorf("got %q, %v; want the content unchanged", got, err)
		}
	})
	for name, content := range map[string]string{
		"not closed":       "# @database mysql\nm\n",
		"not opened":       "m\n# @end\n",
		"nested":           "# @database mysql\n# @database none\n# @end\n# @end\n",
		"unknown database": "# @database oracle\n# @end\n",
		"no database":      "# @database\n# @end\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := selectDatabase([]byte(content), DatabaseMySQL); err == nil {
				t.Errorf("got %q, want an error", got)
			}
		})
	}
}

// TestDatabaseBlocksParse checks the blocks of every shared template file, which
// render reads only for the components and the database a test picks.
func TestDatabaseBlocksParse(t *testing.T) {
	marked := 0
	err := fs.WalkDir(templateFiles, baseDir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(templateFiles, name)
		if err != nil {
			return err
		}
		if !bytes.Contains(content, []byte("@database")) && !bytes.Contains(content, []byte("@end")) {
			return nil
		}
		marked++
		for _, database := range []string{DatabaseMySQL, DatabasePostgres, DatabaseNone} {
			got, err := selectDatabase(content, database)
			if err != nil {
				t.Errorf("%s with %s: %v", name, database, err)
			}
			if bytes.Contains(got, []byte("@database")) || bytes.Contains(got, []byte("@end")) {
				t.Errorf("%s with %s keeps a marker", name, database)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if marked == 0 {
		t.Error("no file in " + baseDir + " has a database block")
	}
}

func TestResolveDatabase(t *testing.T) {
	const orderOnly = "example order supports only mysql"
	for _, tc := range []struct {
		name, example, database, want, wantErr string
	}{
		{"rest", exampleNone, "", DatabaseMySQL, ""},
		{"worker", exampleNone, DatabasePostgres, DatabasePostgres, ""},
		{"rest", exampleNone, DatabaseNone, DatabaseNone, ""},
		{"rest", exampleNone, "oracle", "", "valid values: mysql, postgres, none"},
		{"cronjob", exampleNone, "", "", ""},
		{"cronjob", exampleNone, DatabasePostgres, "", "--database needs rest, grpc, consumer or worker"},
		{"frontend-react", exampleOrder, "", DatabaseMySQL, ""},
		{"rest", exampleOrder, DatabasePostgres, "", orderOnly},
		{"rest", exampleOrder, DatabaseNone, "", orderOnly},
	} {
		got, err := resolveDatabase([]string{tc.name}, tc.example, tc.database)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("resolveDatabase(%s, %s, %q) error = %v, want %q", tc.name, tc.example, tc.database, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("resolveDatabase(%s, %s, %q) = %q, %v; want %q", tc.name, tc.example, tc.database, got, err, tc.want)
		}
	}
}

// TestManifestDatabase reads the manifests of v0.5.x, which name no database.
func TestManifestDatabase(t *testing.T) {
	for _, tc := range []struct{ manifest, want, wantErr string }{
		{`{"version":3,"components":["rest"],"example":"none"}`, DatabaseMySQL, ""},
		{`{"version":3,"components":["rest"],"example":"none","database":"postgres"}`, DatabasePostgres, ""},
		{`{"version":3,"components":["cronjob"],"example":"none"}`, "", ""},
		{`{"version":3,"components":["rest"],"example":"none","database":"oracle"}`, "", `unknown database "oracle"`},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, manifestName), []byte(tc.manifest), 0644); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		state, _, err := readManifest(root)
		root.Close()
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%s: error = %v, want %q", tc.manifest, err, tc.wantErr)
			}
			continue
		}
		if err != nil || state.Database != tc.want {
			t.Errorf("%s: database = %q, %v; want %q", tc.manifest, state.Database, err, tc.want)
		}
	}
}

// TestAddRejectsAnotherDatabase: a project keeps its database, also when the
// requested component is already installed and add would have nothing to do.
func TestAddRejectsAnotherDatabase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "service")
	if err := newProject(testPins, dir, "example.com/service", []string{"rest"}, exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	if manifest, err := os.ReadFile(filepath.Join(dir, manifestName)); err != nil || !bytes.Contains(manifest, []byte(`"database": "mysql"`)) {
		t.Fatalf("manifest = %s, %v; want database mysql", manifest, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	before := readTree(t, dir)
	for _, name := range []string{"rest", "grpc"} {
		added, err := addComponents(testPins, root, io.Discard, []string{name}, DatabasePostgres)
		if err == nil || !strings.Contains(err.Error(), "this project uses mysql") {
			t.Errorf("add %s: added %v, error = %v; want %q", name, added, err, "this project uses mysql")
		}
		if !reflect.DeepEqual(readTree(t, dir), before) {
			t.Errorf("add %s changed the project", name)
		}
	}
}

func TestNewRejectsDatabaseBeforeWriting(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "service")
	err := newProject(testPins, dir, "example.com/service", []string{"rest"}, exampleOrder, DatabasePostgres)
	if err == nil || !strings.Contains(err.Error(), "example order supports only mysql") {
		t.Errorf("error = %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("project directory: %v, want it absent", err)
	}
	if left, err := os.ReadDir(parent); err != nil || len(left) != 0 {
		t.Errorf("left %v, %v", left, err)
	}
}

// databaseFiles are the shared files whose content depends on the database.
var databaseFiles = []string{"Makefile", "README.md", "deploy/kubernetes/README.md", "deploy/kubernetes/config.yaml"}

// addFirstDatabase creates a project with only a cronjob, lets edit change it,
// adds REST with database, and returns the files before and after and what add
// printed.
func addFirstDatabase(t *testing.T, database string, edit func(dir string)) (before, after map[string][]byte, out string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "service")
	if err := newProject(testPins, dir, "example.com/service", []string{"cronjob"}, exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(dir)
	}
	before = readTree(t, dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var printed bytes.Buffer
	if _, err := addComponents(testPins, root, &printed, []string{"rest"}, database); err != nil {
		t.Fatal(err)
	}
	state, _, err := readManifest(root)
	if err != nil || state.Database != database {
		t.Fatalf("manifest database = %q, %v; want %q", state.Database, err, database)
	}
	return before, readTree(t, dir), printed.String()
}

// TestFirstDatabaseUpdatesPristineFiles: the first component with a data layer
// gives the shared files of the project the parts of its database.
func TestFirstDatabaseUpdatesPristineFiles(t *testing.T) {
	for _, database := range []string{DatabaseMySQL, DatabasePostgres} {
		t.Run(database, func(t *testing.T) {
			names := []string{"rest", "cronjob"}
			want, err := render(base, names, "example.com/service", exampleNone, database)
			if err != nil {
				t.Fatal(err)
			}
			before, after, out := addFirstDatabase(t, database, nil)
			for _, name := range databaseFiles {
				if bytes.Equal(before[name], want[name]) {
					t.Errorf("%s does not depend on the database", name)
				}
				if database == DatabasePostgres && bytes.Contains(bytes.ToLower(after[name]), []byte("mysql")) {
					t.Errorf("%s mentions mysql", name)
				}
				if !bytes.Equal(after[name], want[name]) {
					t.Errorf("%s differs from a project created with %s", name, database)
				}
			}
			if out != "" {
				t.Errorf("printed %q", out)
			}
		})
	}
}

func TestFirstDatabaseKeepsEditedFiles(t *testing.T) {
	for _, database := range []string{DatabaseMySQL, DatabasePostgres} {
		t.Run(database, func(t *testing.T) {
			edited := []string{"Makefile", "README.md"}
			before, after, out := addFirstDatabase(t, database, func(dir string) {
				for _, name := range edited {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(readFile(t, dir, name)+"# mine\n"), 0644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Remove(filepath.Join(dir, "deploy/kubernetes/config.yaml")); err != nil {
					t.Fatal(err)
				}
			})
			for _, name := range edited {
				if !bytes.Equal(after[name], before[name]) {
					t.Errorf("add changed the edited %s", name)
				}
			}
			if !bytes.Equal(after[".gitlab-ci.yml"], before[".gitlab-ci.yml"]) {
				t.Error("add changed the database-independent .gitlab-ci.yml")
			}
			if bytes.Equal(after["deploy/kubernetes/README.md"], before["deploy/kubernetes/README.md"]) {
				t.Error("add did not update the pristine deploy/kubernetes/README.md")
			}
			if _, ok := after["deploy/kubernetes/config.yaml"]; ok {
				t.Error("add restored a deleted file")
			}
			if want := "Kept your changes in Makefile, README.md. Add the database parts by hand; see docs/cli.md in go-fullstack.\n"; out != want {
				t.Errorf("printed %q, want %q", out, want)
			}
		})
	}
}

// harnessExamples is the MySQL example code the harness of every project shows.
const harnessExamples = ".claude/agent-harness/references/examples/"

// databaseTraces are the words that name a database in a project.
var databaseTraces = map[string]*regexp.Regexp{
	DatabaseMySQL:    regexp.MustCompile(`(?i)mysql`),
	DatabasePostgres: regexp.MustCompile(`(?i)postgres|pgx`),
	// What only a project with a database has.
	DatabaseNone: regexp.MustCompile(`KRATOS_DATABASE|ATLAS_DATABASE|DATABASE_TEST_DSN|test-db|database-test|InTx`),
}

// TestDatabaseLeavesNoTrace: a project mentions no database it does not use.
func TestDatabaseLeavesNoTrace(t *testing.T) {
	for database, absent := range map[string][]string{
		DatabaseMySQL:    {DatabasePostgres},
		DatabasePostgres: {DatabaseMySQL},
		DatabaseNone:     {DatabaseMySQL, DatabasePostgres, DatabaseNone},
	} {
		t.Run(database, func(t *testing.T) {
			for name, content := range readTree(t, newDatabaseSkeleton(t, database)) {
				if strings.HasPrefix(name, harnessExamples) {
					continue
				}
				for _, other := range absent {
					// The harness is the same in every project: it says what to
					// run when there are database tests.
					if other == DatabaseNone && strings.HasPrefix(name, ".claude/") {
						continue
					}
					if databaseTraces[other].MatchString(name) {
						t.Errorf("a %s project has the file %s", database, name)
					}
					if found := databaseTraces[other].Find(content); found != nil {
						t.Errorf("%s of a %s project mentions %s", name, database, found)
					}
				}
			}
		})
	}
}

// databaseModule matches the modules a project requires for its database.
var databaseModule = regexp.MustCompile(`^(ariga\.io/atlas|entgo\.io/ent|github\.com/(XSAM/otelsql|go-sql-driver/mysql|jackc/.*))$`)

// directDatabaseModules returns the databaseModule modules go.mod in dir
// requires directly.
func directDatabaseModules(t *testing.T, dir string) []string {
	t.Helper()
	mod, err := modfile.Parse("go.mod", []byte(readFile(t, dir, "go.mod")), nil)
	if err != nil {
		t.Fatal(err)
	}
	var direct []string
	for _, req := range mod.Require {
		if !req.Indirect && databaseModule.MatchString(req.Mod.Path) {
			direct = append(direct, req.Mod.Path)
		}
	}
	slices.Sort(direct)
	return direct
}

// TestDatabaseModulesSurviveTidy: go.mod is complete as generated and lists the
// modules of the database that go mod tidy would list.
func TestDatabaseModulesSurviveTidy(t *testing.T) {
	if testing.Short() {
		t.Skip("builds generated projects")
	}
	for database, want := range map[string][]string{
		DatabaseMySQL:    {"ariga.io/atlas", "entgo.io/ent", "github.com/XSAM/otelsql", "github.com/go-sql-driver/mysql"},
		DatabasePostgres: {"ariga.io/atlas", "entgo.io/ent", "github.com/XSAM/otelsql", "github.com/jackc/pgx/v5"},
		DatabaseNone:     nil,
	} {
		t.Run(database, func(t *testing.T) {
			dir := newDatabaseSkeleton(t, database)
			goRun := func(args ...string) {
				t.Helper()
				cmd := exec.Command("go", args...)
				cmd.Dir = dir
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, output)
				}
			}
			goRun("vet", "-mod=readonly", "./...")
			if got := directDatabaseModules(t, dir); !slices.Equal(got, want) {
				t.Errorf("go.mod requires %v, want %v", got, want)
			}
			goRun("mod", "tidy")
			if got := directDatabaseModules(t, dir); !slices.Equal(got, want) {
				t.Errorf("go.mod requires %v after go mod tidy, want %v", got, want)
			}
		})
	}
}

// TestAddKeepsDatabase: add without a database uses the one of the project.
func TestAddKeepsDatabase(t *testing.T) {
	for database, absent := range map[string][]string{
		DatabasePostgres: {"github.com/go-sql-driver/mysql"},
		DatabaseNone:     {"github.com/go-sql-driver/mysql", "github.com/jackc/", "ariga.io/", "entgo.io/", "github.com/XSAM/otelsql"},
	} {
		t.Run(database, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "service")
			if err := newProject(testPins, dir, "example.com/service", []string{"rest"}, exampleNone, database); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if _, err := addComponents(testPins, root, io.Discard, []string{"worker"}, ""); err != nil {
				t.Fatal(err)
			}
			state, _, err := readManifest(root)
			if err != nil || state.Database != database {
				t.Errorf("manifest database = %q, %v; want %q", state.Database, err, database)
			}
			want, err := renderComposeFor([]string{"rest", "worker"}, database != DatabaseNone, exampleNone, "example.com/service", database)
			if err != nil {
				t.Fatal(err)
			}
			if got := readFile(t, dir, generatedComposeFile); got != string(want) {
				t.Errorf("Compose differs from a project created with %s:\n%s", database, got)
			}
			for _, module := range absent {
				if strings.Contains(readFile(t, dir, "go.mod"), module) {
					t.Errorf("go.mod requires %s", module)
				}
			}
			if _, err := root.Stat("atlas.hcl"); errors.Is(err, fs.ErrNotExist) != (database == DatabaseNone) {
				t.Errorf("atlas.hcl of a %s project: %v", database, err)
			}
			if testing.Short() {
				return
			}
			cmd := exec.Command("go", "vet", "-mod=readonly", "./...")
			cmd.Dir = dir
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("go vet: %v\n%s", err, output)
			}
		})
	}
}

// TestAddDatabaseWithoutMigrationStage: a project whose Dockerfile cannot build
// the migrate job gets no migration files, and its tests still compile.
func TestAddDatabaseWithoutMigrationStage(t *testing.T) {
	for _, database := range []string{DatabaseMySQL, DatabasePostgres} {
		t.Run(database, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "service")
			if err := newProject(testPins, dir, "example.com/service", []string{"cronjob"}, exampleNone, ""); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			dockerfile := strings.ReplaceAll(readFile(t, dir, "Dockerfile"), "FROM runtime AS migration", "FROM runtime AS migrate")
			if err := root.WriteFile("Dockerfile", []byte(dockerfile), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := addComponents(testPins, root, io.Discard, []string{"rest"}, database); err != nil {
				t.Fatal(err)
			}
			if _, err := root.Stat("internal/data/migrations_test.go"); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("migrations_test.go: %v, want none", err)
			}
			if testing.Short() {
				return
			}
			cmd := exec.Command("go", "vet", "-mod=readonly", "./...")
			cmd.Dir = dir
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("go vet: %v\n%s", err, output)
			}
		})
	}
}

// TestNoneFiles: a project without a database has no file that serves one.
func TestNoneFiles(t *testing.T) {
	dir := newDatabaseSkeleton(t, DatabaseNone)
	for _, name := range []string{
		"atlas.hcl", "configs/database.yaml", "cmd/server/migrate.go", "deploy/migrations", "deploy/kubernetes/migration",
		"internal/biz/transaction.go",
		"internal/data/driver.go", "internal/data/driver_test.go",
		"internal/data/database.go", "internal/data/database_test.go",
		"internal/data/transaction.go", "internal/data/transaction_test.go",
		"internal/data/migrations_test.go", "internal/data/migrations_mysql_test.go", "internal/data/migrations_postgres_test.go",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %v, want no such file", name, err)
		}
	}
	for _, name := range []string{"internal/data/data.go", "internal/data/providers.go", "internal/data/temporal.go", "internal/data/clients_test.go"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Error(err)
		}
	}
}

// TestAddAsksForDatabase: add asks for the database once, when the chosen
// components are the first ones that need it.
func TestAddAsksForDatabase(t *testing.T) {
	for _, tc := range []struct {
		name             string
		installed        []string
		chosen, database string
		want             string
		asked            int
	}{
		{"first", []string{"cronjob"}, "rest", "", DatabasePostgres, 1},
		{"flag", []string{"cronjob"}, "rest", DatabaseNone, DatabaseNone, 0},
		{"not needed", []string{"cronjob"}, "frontend-vue", "", "", 0},
		{"recorded", []string{"rest"}, "worker", "", DatabaseMySQL, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "service")
			if err := newProject(testPins, dir, "example.com/service", tc.installed, exampleNone, ""); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			asked := 0
			err := Add(testPins, io.Discard, nil, tc.database, func([]Component) ([]string, error) {
				return []string{tc.chosen}, nil
			}, func() (string, error) {
				asked++
				return DatabasePostgres, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			state, _, err := readManifest(root)
			if err != nil || state.Database != tc.want || asked != tc.asked {
				t.Errorf("database %q, asked %d times, %v; want %q, %d", state.Database, asked, err, tc.want, tc.asked)
			}
			if !slices.Contains(state.Components, tc.chosen) {
				t.Errorf("components = %v", state.Components)
			}
		})
	}
}

// TestAddCanceledAtDatabase: leaving the database question changes nothing.
func TestAddCanceledAtDatabase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "service")
	if err := newProject(testPins, dir, "example.com/service", []string{"cronjob"}, exampleNone, ""); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	before := readTree(t, dir)
	canceled := errors.New("selection canceled")
	err := Add(testPins, io.Discard, nil, "", func([]Component) ([]string, error) {
		return []string{"rest"}, nil
	}, func() (string, error) { return "", canceled })
	if !errors.Is(err, canceled) {
		t.Fatalf("add: %v, want %v", err, canceled)
	}
	if !reflect.DeepEqual(readTree(t, dir), before) {
		t.Error("add changed the project")
	}
}
