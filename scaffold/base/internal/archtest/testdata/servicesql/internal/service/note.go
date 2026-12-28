package service

import "database/sql"

// Bad: service reads storage without going through biz.
type NoteService struct{ db *sql.DB }
