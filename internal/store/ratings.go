package store

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Rating is what a person thinks of one answer of an agent (E-771).
type Rating struct {
	// Task is the task's UID, Seq the answer's position in its transcript.
	Task string
	Seq  int
	// PersonID is the account's id, Person its name.
	PersonID, Person string
	Up               bool
	Comment          string
	// At is when it was given; the store sets it, Memory only when it is
	// zero.
	At time.Time
}

// Rate keeps r in place of the same person's earlier rating of the answer.
func (d *DB) Rate(ctx context.Context, r Rating) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into task_ratings (task, seq, person_id, person, up, comment) values ($1, $2, $3, $4, $5, $6)
		on conflict (task, seq, person_id) do update set person = excluded.person, up = excluded.up, comment = excluded.comment, at = now()`,
		r.Task, r.Seq, r.PersonID, r.Person, r.Up, r.Comment)
	return err
}

// Unrate takes a person's rating of an answer back; none is no error.
func (d *DB) Unrate(ctx context.Context, task string, seq int, personID string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, "delete from task_ratings where task = $1 and seq = $2 and person_id = $3", task, seq, personID)
	return err
}

// Ratings are the ratings of tasks (their UIDs), by task and position,
// oldest first; no tasks for those of every task.
func (d *DB) Ratings(ctx context.Context, tasks ...string) ([]Rating, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select task, seq, person_id, person, up, comment, at from task_ratings
		where cardinality($1::text[]) = 0 or task = any($1) order by task, seq, at`, append([]string{}, tasks...))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Rating])
}

func (m *Memory) Rate(ctx context.Context, r Rating) error {
	if err := m.Unrate(ctx, r.Task, r.Seq, r.PersonID); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.At.IsZero() {
		r.At = time.Now()
	}
	m.ratings = append(m.ratings, r)
	return nil
}

func (m *Memory) Unrate(_ context.Context, task string, seq int, personID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ratings = slices.DeleteFunc(m.ratings, func(r Rating) bool { return r.Task == task && r.Seq == seq && r.PersonID == personID })
	return nil
}

func (m *Memory) Ratings(_ context.Context, tasks ...string) ([]Rating, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Rating{}
	for _, r := range m.ratings {
		if len(tasks) == 0 || slices.Contains(tasks, r.Task) {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b Rating) int {
		return cmp.Or(cmp.Compare(a.Task, b.Task), cmp.Compare(a.Seq, b.Seq), a.At.Compare(b.At))
	})
	return out, nil
}
