package store

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// What ended long ago (E-1057). Changes and tasks are resources of the
// cluster, which every program that watches them holds in memory. Once they
// ended a while ago and nothing there needs them, they live here.

// The kinds of a Past.
const (
	PastChange = "change"
	PastTask   = "task"
)

// Past is a resource that left the cluster: its JSON as it last was.
type Past struct {
	Kind, UID, Name, App string
	// Task is the task a change came from, Person the account id of whom a
	// task works for.
	Task, Person   string
	Created, Ended time.Time
	Object         json.RawMessage
}

// PastFilter picks from what left the cluster; its zero parts pick nothing out.
type PastFilter struct {
	Kind         string
	Name         string
	Task, Person string
	// Apps are the only apps to look at; nil for all.
	Apps []string
	// Since leaves out what ended before it, Before what was made at or
	// after it.
	Since, Before time.Time
	// Limit bounds the answer, but for what was made in the same second as
	// its last: who goes on before that second misses none.
	Limit int
}

// KeepPast writes ps, over what an earlier try wrote.
func (d *DB) KeepPast(ctx context.Context, ps []Past) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		for _, p := range ps {
			if _, err := tx.Exec(ctx, `insert into history (uid, kind, name, app, task, person, created_at, ended_at, object)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				on conflict (uid) do update set ended_at = excluded.ended_at, person = excluded.person, object = excluded.object`,
				p.UID, p.Kind, p.Name, p.App, p.Task, p.Person, p.Created, p.Ended, p.Object); err != nil {
				return err
			}
		}
		return nil
	})
}

// Past is what f picks, the newest first.
func (d *DB) Past(ctx context.Context, f PastFilter) ([]Past, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select kind, uid, name, app, task, person, created_at, ended_at, object from history
		where kind = $1 and ($2 = '' or name = $2) and ($3 = '' or task = $3) and ($4 = '' or person = $4)
			and ($5::text[] is null or app = any($5)) and ($6::timestamptz is null or ended_at >= $6) and ($7::timestamptz is null or created_at < $7)
		order by created_at desc fetch first $8 rows with ties`,
		f.Kind, f.Name, f.Task, f.Person, f.Apps, orNil(f.Since), orNil(f.Before), cmp.Or(f.Limit, math.MaxInt32))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p Past, err error) {
		err = r.Scan(&p.Kind, &p.UID, &p.Name, &p.App, &p.Task, &p.Person, &p.Created, &p.Ended, &p.Object)
		return p, err
	})
}

// How long the record of what ended stays, for all who read it no longer:
// a year of conversations and of what the models used, three years of
// changes, the round most auditors come in, and ten of the audit log, as
// long as a company keeps its books.
const (
	TalksKept   = 366 * 24 * time.Hour
	ChangesKept = 3 * 366 * 24 * time.Hour
	ActionsKept = 10 * 366 * 24 * time.Hour
)

// forgets are what goes when its time is over, a batch at a time: $1 is the
// time, $2 the batch. A conversation goes whole, and only from history or
// from a lost cell: one whose task the cluster has keeps every word.
var forgets = []struct {
	sql   string
	kept  time.Duration
	batch int
}{
	{`with old as (
			(select uid from history where kind = 'task' and ended_at < $1
				and uid not in (select h.uid from task_headers h, cell_identity c where h.cell = c.id) limit $2) union
			(select h.uid from task_headers h, cell_identity c where h.cell <> c.id and h.at < $1 limit $2)),
		a as (delete from task_items where task in (select uid from old)),
		b as (delete from task_steps where task in (select uid from old)),
		c as (delete from task_ratings where task in (select uid from old)),
		d as (delete from web_seen where task in (select uid from old)),
		e as (delete from history where uid in (select uid from old)),
		f as (delete from task_headers where uid in (select uid from old))
		select uid from old`, TalksKept, 50},
	{"delete from promises where id in (select id from promises where state <> 'open' and ended_at < $1 limit $2)", TalksKept, 1000},
	{"delete from model_usage where ctid in (select ctid from model_usage where at < $1 limit $2)", TalksKept, 5000},
	{"delete from gateway_usage where ctid in (select ctid from gateway_usage where at < $1 limit $2)", TalksKept, 5000},
	{"delete from history where uid in (select uid from history where kind = 'change' and ended_at < $1 limit $2)", ChangesKept, 500},
	// Which machines joined stays, a row each: whoever joined and is gone
	// has left (recordRuns).
	{`delete from actions where id in (select id from actions where started_at < $1
		and (key is null or not (starts_with(key, 'join/') or starts_with(key, 'leave/'))) limit $2)`, ActionsKept, 5000},
}

// Forget lets go of what is kept longer than its time; the API runs it every
// hour.
func (d *DB) Forget(ctx context.Context) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	for _, f := range forgets {
		for {
			tag, err := d.pool.Exec(ctx, f.sql, time.Now().Add(-f.kept), f.batch)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				break
			}
		}
	}
	return nil
}

// The same, in memory.

func (m *Memory) KeepPast(_ context.Context, ps []Past) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range ps {
		m.past = append(slices.DeleteFunc(m.past, func(x Past) bool { return x.UID == p.UID }), p)
	}
	return nil
}

func (m *Memory) Past(_ context.Context, f PastFilter) ([]Past, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.DeleteFunc(slices.Clone(m.past), func(p Past) bool {
		return p.Kind != f.Kind || f.Name != "" && p.Name != f.Name || f.Task != "" && p.Task != f.Task || f.Person != "" && p.Person != f.Person ||
			f.Apps != nil && !slices.Contains(f.Apps, p.App) || p.Ended.Before(f.Since) || !f.Before.IsZero() && !p.Created.Before(f.Before)
	})
	slices.SortStableFunc(out, func(a, b Past) int { return cmp.Or(b.Created.Compare(a.Created), cmp.Compare(a.UID, b.UID)) })
	if f.Limit > 0 && len(out) > f.Limit {
		n := f.Limit
		for n < len(out) && out[n].Created.Equal(out[f.Limit-1].Created) {
			n++
		}
		out = out[:n]
	}
	return out, nil
}
