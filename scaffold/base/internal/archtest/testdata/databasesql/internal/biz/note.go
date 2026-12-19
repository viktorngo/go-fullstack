package biz

import "database/sql"

// Bad: biz speaks the storage client.
type NoteRow struct{ Title sql.NullString }
