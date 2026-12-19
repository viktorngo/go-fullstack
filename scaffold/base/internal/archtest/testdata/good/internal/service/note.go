package service

import (
	"context"

	"github.com/google/wire"

	v1 "example.com/fixture/api/note/v1"
	"example.com/fixture/internal/biz"
)

// ProviderSet is service providers.
var ProviderSet = wire.NewSet(NewNoteService)

type NoteService struct{ uc *biz.NoteUsecase }

func NewNoteService(uc *biz.NoteUsecase) *NoteService { return &NoteService{uc: uc} }

func (s *NoteService) GetNote(ctx context.Context, req *v1.GetNoteRequest) (*v1.Note, error) {
	note, err := s.uc.Get(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &v1.Note{Id: note.ID}, nil
}
