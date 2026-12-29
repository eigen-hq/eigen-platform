package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestMemoryFigures(t *testing.T) { testFigures(t, &Memory{}) }
func TestDBFigures(t *testing.T)     { testFigures(t, testDB(t)) }

// Figures are their person's alone, and their files go with them.
func testFigures(t *testing.T, s interface {
	PutFigure(ctx context.Context, f Figure) error
	ChangeFigure(ctx context.Context, id string, change func(f *Figure) error) error
	Figures(ctx context.Context, person string) ([]Figure, error)
	FiguresInMaking(ctx context.Context) ([]Figure, error)
	DeleteFigure(ctx context.Context, person, id string) error
	PutFigureFile(ctx context.Context, figure, name, mediaType string, data []byte, room int64) error
	FigureFile(ctx context.Context, person, figure, name string) (FigureFile, []byte, error)
	DeleteFigureFile(ctx context.Context, figure, name string) error
}) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	no := func(err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	}
	must(s.PutFigure(ctx, Figure{ID: "a", Person: "lea", Doc: json.RawMessage(`{"n": 1}`), Making: true}))
	must(s.PutFigure(ctx, Figure{ID: "b", Person: "jo", Doc: json.RawMessage(`{}`)}))
	must(s.PutFigureFile(ctx, "a", "base", "image/png", []byte("one"), 10))
	must(s.PutFigureFile(ctx, "a", "base", "image/webp", []byte("another"), 10)) // in place of the first
	no(s.PutFigureFile(ctx, "b", "base", "image/png", []byte("four"), 10), ErrNoRoom)
	no(s.PutFigureFile(ctx, "gone", "base", "image/png", []byte("x"), 10), ErrNoFigure)
	if f, data, err := s.FigureFile(ctx, "lea", "a", "base"); err != nil || f.MediaType != "image/webp" || f.Size != 7 || !bytes.Equal(data, []byte("another")) {
		t.Fatalf("file: %+v %q %v", f, data, err)
	}
	_, _, err := s.FigureFile(ctx, "jo", "a", "base")
	no(err, ErrNoFigure)
	if all, err := s.FiguresInMaking(ctx); err != nil || len(all) != 1 || all[0].ID != "a" || all[0].Person != "lea" || all[0].At.IsZero() {
		t.Fatalf("in making: %+v %v", all, err)
	}
	must(s.ChangeFigure(ctx, "a", func(f *Figure) error { f.Doc, f.Making = json.RawMessage(`{"n": 2}`), false; return nil }))
	no(s.ChangeFigure(ctx, "gone", func(*Figure) error { return nil }), ErrNoFigure)
	if all, err := s.Figures(ctx, "lea"); err != nil || len(all) != 1 || all[0].Making || !bytes.Contains(all[0].Doc, []byte("2")) {
		t.Fatalf("changed: %+v %v", all, err)
	}
	no(s.DeleteFigure(ctx, "jo", "a"), ErrNoFigure)
	must(s.DeleteFigure(ctx, "lea", "a"))
	_, _, err = s.FigureFile(ctx, "lea", "a", "base")
	no(err, ErrNoFigure)
	must(s.PutFigureFile(ctx, "b", "base", "image/png", []byte("room again"), 10))
	must(s.DeleteFigureFile(ctx, "b", "base"))
}
