package project

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
)

// The databases a project can use.
const (
	DatabaseMySQL    = "mysql"
	DatabasePostgres = "postgres"
	DatabaseNone     = "none"
)

// databaseDir holds one directory per database, each a layer on baseDir with
// the files only that database has; see sourceFiles.
const databaseDir = "scaffold/database"

// databases lists the valid values of --database, the default first.
var databases = []string{DatabaseMySQL, DatabasePostgres, DatabaseNone}

// NeedsDatabase reports whether a project with these components has a data
// layer, and so a database to choose.
func NeedsDatabase(names []string) bool {
	return slices.ContainsFunc(names, usesDatabase)
}

// resolveDatabase returns the database of a project with these components and
// example. The empty database means none was asked for; the result is empty
// while no component needs one.
func resolveDatabase(names []string, example, database string) (string, error) {
	if database != "" && !slices.Contains(databases, database) {
		return "", fmt.Errorf("unknown database %q (valid values: %s)", database, strings.Join(databases, ", "))
	}
	if example == exampleOrder {
		if database != "" && database != DatabaseMySQL {
			return "", fmt.Errorf("example order supports only mysql, not database %s", database)
		}
		return DatabaseMySQL, nil
	}
	if !NeedsDatabase(names) {
		if database != "" {
			return "", errors.New("--database needs rest, grpc, consumer or worker")
		}
		return "", nil
	}
	return cmp.Or(database, databases[0]), nil
}

// resolveAddedDatabase returns the database of the project in state once it has
// the components names. A project keeps the database it has.
func resolveAddedDatabase(state manifest, names []string, database string) (string, error) {
	database, err := resolveDatabase(names, state.Example, cmp.Or(database, state.Database))
	if err != nil {
		return "", err
	}
	if state.Database != "" && database != state.Database {
		return "", fmt.Errorf("this project uses %s; its database cannot be changed to %s", state.Database, database)
	}
	return database, checkSupported(database)
}

// checkSupported rejects the databases that have no layer yet.
func checkSupported(database string) error {
	if database == DatabasePostgres || database == DatabaseNone {
		return fmt.Errorf("database %s is not supported yet", database)
	}
	return nil
}

// databaseRewrites gives the files of a skeleton with the components names,
// created before it needed a database, their parts for database. It returns the
// updates of the files that are still as generated and the names of the ones the
// user changed, which it leaves alone. A deleted file stays deleted.
func databaseRewrites(root *os.Root, names []string, module, database string) (updates []rewrite, kept []string, err error) {
	paths := slices.Concat(base, sourcePaths(names, exampleNone, ""))
	without, err := render(paths, names, module, exampleNone, "")
	if err != nil {
		return nil, nil, err
	}
	with, err := render(paths, names, module, exampleNone, database)
	if err != nil {
		return nil, nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(without)) {
		next, ok := with[name]
		if !ok || bytes.Equal(without[name], next) {
			continue
		}
		old, err := root.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		switch {
		case bytes.Equal(old, next):
		case bytes.Equal(old, without[name]):
			updates = append(updates, rewrite{name: name, old: old, next: next})
		default:
			kept = append(kept, name)
		}
	}
	return updates, kept, nil
}

// databaseMarker matches a line that opens or closes a database block in a
// shared template file: "# @database mysql postgres" and "# @end", or the same
// inside an HTML comment.
var databaseMarker = regexp.MustCompile(`^\s*(?:#|<!--) @(database|end)\b([^>]*?)\s*(?:-->)?\s*$`)

// selectDatabase keeps the blocks of content that name database, drops the
// others, and drops every marker line. Lines outside a block stay. Blocks do not
// nest. An empty database, which a project has before it needs one, reads as none.
func selectDatabase(content []byte, database string) ([]byte, error) {
	if database == "" {
		database = DatabaseNone
	}
	var result bytes.Buffer
	opened, keep, number := 0, true, 0
	for line := range bytes.Lines(content) {
		number++
		marker := databaseMarker.FindSubmatch(line)
		if marker == nil {
			if keep {
				result.Write(line)
			}
			continue
		}
		names := strings.Fields(string(marker[2]))
		if string(marker[1]) == "end" {
			if opened == 0 {
				return nil, fmt.Errorf("line %d: @end closes no database block", number)
			}
			opened, keep = 0, true
			continue
		}
		if opened != 0 {
			return nil, fmt.Errorf("line %d: database block inside the one of line %d", number, opened)
		}
		if len(names) == 0 {
			return nil, fmt.Errorf("line %d: @database names no database", number)
		}
		for _, name := range names {
			if !slices.Contains(databases, name) {
				return nil, fmt.Errorf("line %d: unknown database %q", number, name)
			}
		}
		opened, keep = number, slices.Contains(names, database)
	}
	if opened != 0 {
		return nil, fmt.Errorf("line %d: database block is not closed", opened)
	}
	return result.Bytes(), nil
}
