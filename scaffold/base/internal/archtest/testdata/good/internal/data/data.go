package data

import (
	"context"

	"github.com/google/wire"

	"example.com/fixture/internal/biz"
	"example.com/fixture/internal/data/ent"
)

// ProviderSet is data providers.
var ProviderSet = wire.NewSet(NewData, NewNoteRepo)

// Data holds the shared storage client.
type Data struct{ db *ent.Client }

// NewData runs at startup, before any request context exists.
func NewData() (*Data, error) {
	db := ent.NewClient()
	if err := db.Schema.Create(context.Background()); err != nil {
		return nil, err
	}
	return &Data{db: db}, nil
}

type noteRepo struct{ data *Data }

// NewNoteRepo returns the biz interface, never the concrete type.
func NewNoteRepo(d *Data) biz.NoteRepo { return &noteRepo{data: d} }

func (r *noteRepo) Get(ctx context.Context, id string) (*biz.Note, error) {
	po, err := r.data.db.Note.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return toBiz(po), nil
}

// toBiz is unexported, so it may take the ent type.
func toBiz(po *ent.Note) *biz.Note { return &biz.Note{ID: po.ID} }

// noteRow stays inside data, so its exported methods may return the ent type.
type noteRow struct{ po *ent.Note }

func (r noteRow) Unwrap() *ent.Note { return r.po }
