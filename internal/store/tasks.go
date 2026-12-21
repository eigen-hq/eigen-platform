package store

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// The headers of tasks (E-537). A Task is a resource and goes with its
// cluster, its transcript lives here: the database keeps each task as the
// API last saw it, with the cell (cluster) it ran in. A cell's database
// restored into a new cell brings the conversations whose Task went with
// the lost cell; they show read-only, and nothing runs them again.

// Header is a task's resource as kept: its JSON, without managed fields.
type Header struct {
	UID, Name string
	Task      json.RawMessage
}

// KeepTasks writes the headers of cell's tasks that changed and deletes
// those of cell's tasks no longer there: a task deleted here goes. The
// headers of other cells stay. live are the UIDs of every task of cell.
func (d *DB) KeepTasks(ctx context.Context, cell string, changed []Header, live []string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		for _, h := range changed {
			if _, err := tx.Exec(ctx, `insert into task_headers (uid, name, cell, task) values ($1, $2, $3, $4)
				on conflict (uid) do update set name = excluded.name, task = excluded.task, at = now()`, h.UID, h.Name, cell, h.Task); err != nil {
				return err
			}
		}
		// The pages an agent may read go with its task (E-620).
		if _, err := tx.Exec(ctx, `delete from web_seen where task in
			(select uid from task_headers where cell = $1 and not (uid = any($2)))`, cell, live); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "delete from task_headers where cell = $1 and not (uid = any($2))", cell, live)
		return err
	})
}

// TasksBefore are the headers kept by cells other than cell, newest first:
// the conversations a restore brought.
func (d *DB) TasksBefore(ctx context.Context, cell string) ([]Header, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select uid, name, task from task_headers where cell <> $1
		order by task->'metadata'->>'creationTimestamp' desc, uid`, cell)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Header, error) {
		var h Header
		err := r.Scan(&h.UID, &h.Name, &h.Task)
		return h, err
	})
}

// AdoptCell makes the database cell's. A database another cell kept was
// restored here (E-537): the actions it holds as running ended with that
// cell, so they are closed as failed, and restored is true.
func (d *DB) AdoptCell(ctx context.Context, cell string) (restored bool, err error) {
	if err := d.migrate(ctx); err != nil {
		return false, err
	}
	err = pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(5, 0)"); err != nil {
			return err
		}
		var was string
		err := tx.QueryRow(ctx, "select id from cell_identity").Scan(&was)
		switch {
		case err == pgx.ErrNoRows:
			_, err = tx.Exec(ctx, "insert into cell_identity (id) values ($1)", cell)
			return err
		case err != nil:
			return err
		case was == cell:
			return nil
		}
		restored = true
		// What the lost cell's pods shared (E-620) speaks of that cell.
		if _, err := tx.Exec(ctx, "delete from shared_state"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update actions set outcome = 'failed', ended_at = now(),
			detail = detail || case when detail = '' then '' else '; ' end || 'ended with the cell it ran in, which was lost'
			where outcome = ''`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "update cell_identity set id = $1", cell)
		return err
	})
	return restored, err
}

// The same, in memory.

type memHeader struct {
	Header
	cell string
	at   time.Time
}

func (m *Memory) KeepTasks(_ context.Context, cell string, changed []Header, live []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, h := range changed {
		m.headers = slices.DeleteFunc(m.headers, func(x memHeader) bool { return x.UID == h.UID })
		m.headers = append(m.headers, memHeader{Header: h, cell: cell, at: time.Now()})
	}
	m.headers = slices.DeleteFunc(m.headers, func(x memHeader) bool { return x.cell == cell && !slices.Contains(live, x.UID) })
	return nil
}

func (m *Memory) TasksBefore(_ context.Context, cell string) ([]Header, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Header
	for i := len(m.headers) - 1; i >= 0; i-- {
		if m.headers[i].cell != cell {
			out = append(out, m.headers[i].Header)
		}
	}
	return out, nil
}

// SetCell has the headers in memory come from cell, as a restore of
// another cell's database brings them: for tests.
func (m *Memory) SetCell(cell string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.headers {
		m.headers[i].cell = cell
	}
}

func (m *Memory) AdoptCell(_ context.Context, cell string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	was := m.cell
	m.cell = cell
	if was == "" || was == cell {
		return false, nil
	}
	for i := range m.actions {
		if m.actions[i].Outcome == "" {
			end := time.Now().UTC()
			m.actions[i].Outcome, m.actions[i].EndedAt = Failed, &end
		}
	}
	return true, nil
}
