package project

import (
	"bytes"
	"fmt"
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
