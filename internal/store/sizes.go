package store

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// DatabaseSize is the size of an app's database when it was read (E-534).
type DatabaseSize struct {
	App   string
	Bytes int64
	At    time.Time
}

// SizesKeep is how long the sizes are kept: a month and its edges.
const SizesKeep = 35 * 24 * time.Hour

// RecordDatabaseSizes keeps each size as its app's sample of the UTC day,
// replacing an earlier one of the day, and drops the days before SizesKeep.
func (d *DB) RecordDatabaseSizes(ctx context.Context, sizes []DatabaseSize) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	b := &pgx.Batch{}
	for _, s := range sizes {
		at := s.At.UTC()
		b.Queue(`insert into database_sizes (day, app, bytes, at) values ($1, $2, $3, $4)
			on conflict (day, app) do update set bytes = excluded.bytes, at = excluded.at`,
			at.Truncate(24*time.Hour), s.App, s.Bytes, at)
	}
	b.Queue(`delete from database_sizes where day < $1`, time.Now().Add(-SizesKeep).UTC().Truncate(24*time.Hour))
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error { return tx.SendBatch(ctx, b).Close() })
}

// DatabaseSizes are the samples read from since on, by app, oldest first.
func (d *DB) DatabaseSizes(ctx context.Context, since time.Time) ([]DatabaseSize, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select app, bytes, at from database_sizes where at >= $1 order by app, at`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DatabaseSize, error) {
		var s DatabaseSize
		err := r.Scan(&s.App, &s.Bytes, &s.At)
		s.At = s.At.UTC()
		return s, err
	})
}

func (m *Memory) RecordDatabaseSizes(_ context.Context, sizes []DatabaseSize) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range sizes {
		s.At = s.At.UTC()
		day := s.At.Truncate(24 * time.Hour)
		m.sizes = slices.DeleteFunc(m.sizes, func(x DatabaseSize) bool { return x.App == s.App && x.At.Truncate(24*time.Hour).Equal(day) })
		m.sizes = append(m.sizes, s)
	}
	return nil
}

func (m *Memory) DatabaseSizes(_ context.Context, since time.Time) ([]DatabaseSize, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []DatabaseSize
	for _, s := range m.sizes {
		if !s.At.Before(since) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b DatabaseSize) int { return cmp.Or(cmp.Compare(a.App, b.App), a.At.Compare(b.At)) })
	return out, nil
}
