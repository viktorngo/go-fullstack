package data

import "example.com/fixture/internal/data/ent"

// Data holds the shared storage client.
type Data struct{ db *ent.Client }

// Bad: an exported method leaks the persistent object.
func (d *Data) Note(id string) *ent.Note { return nil }
