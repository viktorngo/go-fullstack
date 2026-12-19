package data

// Data holds the shared storage client.
type Data struct{}

type NoteRepo struct{ data *Data }

// Bad: returns the concrete type instead of biz.NoteRepo.
func NewNoteRepo(d *Data) *NoteRepo { return &NoteRepo{data: d} }
