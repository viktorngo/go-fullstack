package project

import (
	"bytes"
	"io/fs"
	"testing"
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
