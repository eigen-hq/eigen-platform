package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Figure is a figure of a person's own for their assistant (E-1720): what it
// is stands in Doc, which only the API reads; its files lie beside it.
type Figure struct {
	ID string
	// Person is the account's id.
	Person string
	Doc    json.RawMessage
	// Making: the API still has work with it.
	Making bool
	At     time.Time
}

// FigureFile is a file of a figure, without its data.
type FigureFile struct {
	Name, MediaType string
	Size            int64
}

// ErrNoFigure is a figure or a file of one the store does not hold (any more).
var ErrNoFigure = errors.New("no such figure")

// PutFigure keeps f, new or as it is now.
func (d *DB) PutFigure(ctx context.Context, f Figure) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into figures (id, person_id, doc, making) values ($1, $2, $3, $4)
		on conflict (id) do update set doc = excluded.doc, making = excluded.making`, f.ID, f.Person, f.Doc, f.Making)
	return err
}

// ChangeFigure lets change have a figure's Doc and Making while nobody else
// changes them; ErrNoFigure once it is gone.
func (d *DB) ChangeFigure(ctx context.Context, id string, change func(f *Figure) error) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		f := Figure{ID: id}
		err := tx.QueryRow(ctx, "select person_id, doc, making, at from figures where id = $1 for update", id).Scan(&f.Person, &f.Doc, &f.Making, &f.At)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoFigure
		}
		if err != nil {
			return err
		}
		if err := change(&f); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "update figures set doc = $2, making = $3 where id = $1", id, f.Doc, f.Making)
		return err
	})
}

// Figures are the figures of person, the newest first.
func (d *DB) Figures(ctx context.Context, person string) ([]Figure, error) {
	return d.figures(ctx, "where person_id = $1", person)
}

// FiguresInMaking are the figures of everybody that are not done yet.
func (d *DB) FiguresInMaking(ctx context.Context) ([]Figure, error) {
	return d.figures(ctx, "where making")
}

func (d *DB) figures(ctx context.Context, where string, args ...any) ([]Figure, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select id, person_id, doc, making, at from figures "+where+" order by at desc, id", args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Figure])
}

// DeleteFigure lets go of a figure of person with its files.
func (d *DB) DeleteFigure(ctx context.Context, person, id string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	tag, err := d.pool.Exec(ctx, "delete from figures where id = $1 and person_id = $2", id, person)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrNoFigure
	}
	return err
}

// PutFigureFile keeps a file of a figure, in place of one of its name, while
// all figures stay within room bytes.
func (d *DB) PutFigureFile(ctx context.Context, figure, name, mediaType string, data []byte, room int64) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(4, 0)"); err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRow(ctx, "select coalesce(sum(size), 0)::bigint from figure_files where not (figure = $1 and name = $2)", figure, name).Scan(&used); err != nil {
			return err
		}
		if used+int64(len(data)) > room {
			return ErrNoRoom
		}
		tag, err := tx.Exec(ctx, `insert into figure_files (figure, name, media_type, size, data) select id, $2, $3, $4, $5 from figures where id = $1
			on conflict (figure, name) do update set media_type = excluded.media_type, size = excluded.size, data = excluded.data`,
			figure, name, mediaType, len(data), data)
		if err == nil && tag.RowsAffected() == 0 {
			err = ErrNoFigure
		}
		return err
	})
}

// FigureFile is a file of a figure of person with its data.
func (d *DB) FigureFile(ctx context.Context, person, figure, name string) (FigureFile, []byte, error) {
	if err := d.migrate(ctx); err != nil {
		return FigureFile{}, nil, err
	}
	f, data := FigureFile{Name: name}, []byte(nil)
	err := d.pool.QueryRow(ctx, `select media_type, size, data from figure_files join figures on figures.id = figure
		where person_id = $1 and figure = $2 and name = $3`, person, figure, name).Scan(&f.MediaType, &f.Size, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNoFigure
	}
	return f, data, err
}

// DeleteFigureFile lets go of a file of a figure.
func (d *DB) DeleteFigureFile(ctx context.Context, figure, name string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, "delete from figure_files where figure = $1 and name = $2", figure, name)
	return err
}

type memFigure struct {
	Figure
	files map[string]memFigureFile
}

type memFigureFile struct {
	FigureFile
	data []byte
}

func (m *Memory) figure(id string) *memFigure {
	if i := slices.IndexFunc(m.figures, func(f memFigure) bool { return f.ID == id }); i >= 0 {
		return &m.figures[i]
	}
	return nil
}

func (m *Memory) PutFigure(_ context.Context, f Figure) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f.Doc = slices.Clone(f.Doc)
	if have := m.figure(f.ID); have != nil {
		have.Doc, have.Making = f.Doc, f.Making
		return nil
	}
	f.At = time.Now()
	m.figures = slices.Insert(m.figures, 0, memFigure{f, map[string]memFigureFile{}})
	return nil
}

func (m *Memory) ChangeFigure(_ context.Context, id string, change func(f *Figure) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	have := m.figure(id)
	if have == nil {
		return ErrNoFigure
	}
	f := have.Figure
	if err := change(&f); err != nil {
		return err
	}
	have.Doc, have.Making = f.Doc, f.Making
	return nil
}

func (m *Memory) Figures(_ context.Context, person string) ([]Figure, error) {
	return m.someFigures(func(f memFigure) bool { return f.Person == person }), nil
}

func (m *Memory) FiguresInMaking(context.Context) ([]Figure, error) {
	return m.someFigures(func(f memFigure) bool { return f.Making }), nil
}

func (m *Memory) someFigures(is func(memFigure) bool) []Figure {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Figure{}
	for _, f := range m.figures {
		if is(f) {
			out = append(out, f.Figure)
		}
	}
	return out
}

func (m *Memory) DeleteFigure(_ context.Context, person, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if f := m.figure(id); f == nil || f.Person != person {
		return ErrNoFigure
	}
	m.figures = slices.DeleteFunc(m.figures, func(f memFigure) bool { return f.ID == id })
	return nil
}

func (m *Memory) PutFigureFile(_ context.Context, figure, name, mediaType string, data []byte, room int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.figure(figure)
	if f == nil {
		return ErrNoFigure
	}
	used := int64(len(data))
	for _, o := range m.figures {
		for n, x := range o.files {
			if o.ID != figure || n != name {
				used += x.Size
			}
		}
	}
	if used > room {
		return ErrNoRoom
	}
	f.files[name] = memFigureFile{FigureFile{name, mediaType, int64(len(data))}, slices.Clone(data)}
	return nil
}

func (m *Memory) FigureFile(_ context.Context, person, figure, name string) (FigureFile, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if f := m.figure(figure); f != nil && f.Person == person {
		if x, ok := f.files[name]; ok {
			return x.FigureFile, x.data, nil
		}
	}
	return FigureFile{}, nil, ErrNoFigure
}

func (m *Memory) DeleteFigureFile(_ context.Context, figure, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if f := m.figure(figure); f != nil {
		delete(f.files, name)
	}
	return nil
}
