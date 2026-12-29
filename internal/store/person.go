package store

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// ForgetPerson deletes what is kept about the account id for them alone:
// what agents noted about them, the knowledge nobody else reads, what they
// thought of answers and what agents promised them. What they shared with
// others stays.
func (d *DB) ForgetPerson(ctx context.Context, id string) error {
	if id == "" { // what is nobody's
		return nil
	}
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		for _, q := range []string{
			"delete from notes where scope_kind = 'person' and scope_name = $1",
			"delete from context_entries where owner_id = $1 and external_id = '' and cardinality(readers) = 0",
			"delete from task_ratings where person_id = $1",
			"delete from promises where person_id = $1",
			"delete from notice_browsers where person_id = $1",
			"delete from heard where person_id = $1",
			"delete from figures where person_id = $1",
		} {
			if _, err := tx.Exec(ctx, q, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (m *Memory) ForgetPerson(_ context.Context, id string) error {
	if id == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notes = slices.DeleteFunc(m.notes, func(n Note) bool { return n.Scope == PersonScope(id) })
	m.entries = slices.DeleteFunc(m.entries, func(e ContextEntry) bool {
		return e.OwnerID == id && e.ExternalID == "" && len(e.Readers) == 0
	})
	m.ratings = slices.DeleteFunc(m.ratings, func(r Rating) bool { return r.PersonID == id })
	m.promises = slices.DeleteFunc(m.promises, func(p Promise) bool { return p.PersonID == id })
	m.browsers = slices.DeleteFunc(m.browsers, func(b NoticeBrowser) bool { return b.PersonID == id })
	delete(m.heard, id)
	m.figures = slices.DeleteFunc(m.figures, func(f memFigure) bool { return f.Person == id })
	return nil
}
