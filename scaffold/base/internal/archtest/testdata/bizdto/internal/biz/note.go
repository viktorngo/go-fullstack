package biz

import v1 "example.com/fixture/api/note/v1"

// Bad: biz builds a DTO instead of using only the error reason enum.
func NoteReply(id string) *v1.Note { return &v1.Note{Id: id} }
