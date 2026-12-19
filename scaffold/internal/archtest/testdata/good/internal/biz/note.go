package biz

import (
	"context"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/google/wire"

	v1 "example.com/fixture/api/note/v1"
)

// ProviderSet is biz providers.
var ProviderSet = wire.NewSet(NewNoteUsecase)

// ErrNoteNotFound uses the API error reason enum, the only API symbol biz may use.
var ErrNoteNotFound = errors.NotFound(v1.ErrorReason_NOTE_NOT_FOUND.String(), "note not found")

// Note is the domain object.
type Note struct{ ID string }

// NoteRepo is the inversion seam implemented by data.
type NoteRepo interface {
	Get(ctx context.Context, id string) (*Note, error)
}

// NoteUsecase passes the incoming context down to the repo.
type NoteUsecase struct{ repo NoteRepo }

func NewNoteUsecase(repo NoteRepo) *NoteUsecase { return &NoteUsecase{repo: repo} }

func (uc *NoteUsecase) Get(ctx context.Context, id string) (*Note, error) {
	return uc.repo.Get(ctx, id)
}
