package service

import (
	"context"

	"example.com/fixture/internal/biz"
)

type NoteService struct{ uc *biz.NoteUsecase }

// Bad: a fresh root context drops the caller's deadline and trace.
func (s *NoteService) GetNote(ctx context.Context, id string) (*biz.Note, error) {
	return s.uc.Get(context.Background(), id)
}
