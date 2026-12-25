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
	// Parents are the tasks one of which asked for it; nil for all.
	Parents []string
	// Apps are the only apps to look at; nil for all.
	Apps []string
	// Since leaves out what ended before it, Before what was made at or
	// after it.
	Since, Before time.Time
	// Limit bounds the answer, but for what was made in the same second as
	// its last: who goes on before that second misses none.
	Limit int
}

// Kept is what is written of a resource: which version of it, and since when.
type Kept struct {
	Version string
	At      time.Time
}

// KeepPast writes ps at the time at, over an earlier version of the same.
func (d *DB) KeepPast(ctx context.Context, ps []Past, at time.Time) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		for _, p := range ps {
			if _, err := tx.Exec(ctx, `insert into history (uid, kind, name, app, task, person, created_at, ended_at, kept_at, object)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
				on conflict (uid) do update set ended_at = excluded.ended_at, person = excluded.person, kept_at = excluded.kept_at, object = excluded.object`,
				p.UID, p.Kind, p.Name, p.App, p.Task, p.Person, p.Created, p.Ended, at, p.Object); err != nil {
				return err
			}
		}
		return nil
	})
}

// KeptPast is what is written of the resources with these UIDs, by UID.
func (d *DB) KeptPast(ctx context.Context, uids []string) (map[string]Kept, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select uid, coalesce(object #>> '{metadata,resourceVersion}', ''), kept_at from history where uid = any($1)`, uids)
	if err != nil {
		return nil, err
	}
	out, uid, k := map[string]Kept{}, "", Kept{}
	_, err = pgx.ForEachRow(rows, []any{&uid, &k.Version, &k.At}, func() error {
		out[uid] = k
		return nil
	})
	return out, err
}

// Past is what f picks, the newest first.
func (d *DB) Past(ctx context.Context, f PastFilter) ([]Past, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select kind, uid, name, app, task, person, created_at, ended_at, object from history
		where kind = $1 and ($2 = '' or name = $2) and ($3 = '' or task = $3) and ($4 = '' or person = $4)
			and ($5::text[] is null or app = any($5)) and ($6::timestamptz is null or ended_at >= $6) and ($7::timestamptz is null or created_at < $7)
			and ($9::text[] is null or object #>> '{spec,parent}' = any($9))
		order by created_at desc fetch first $8 rows with ties`,
		f.Kind, f.Name, f.Task, f.Person, f.Apps, orNil(f.Since), orNil(f.Before), cmp.Or(f.Limit, math.MaxInt32), f.Parents)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p Past, err error) {
		err = r.Scan(&p.Kind, &p.UID, &p.Name, &p.App, &p.Task, &p.Person, &p.Created, &p.Ended, &p.Object)
		return p, err
	})
}

// The same, in memory.

func (m *Memory) KeepPast(_ context.Context, ps []Past, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.kept == nil {
		m.kept = map[string]Kept{}
	}
	for _, p := range ps {
		var o struct {
			Metadata struct{ ResourceVersion string }
		}
		if err := json.Unmarshal(p.Object, &o); err != nil {
			return err
		}
		m.past = append(slices.DeleteFunc(m.past, func(x Past) bool { return x.UID == p.UID }), p)
		m.kept[p.UID] = Kept{Version: o.Metadata.ResourceVersion, At: at}
	}
	return nil
}

func (m *Memory) KeptPast(_ context.Context, uids []string) (map[string]Kept, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]Kept{}
	for _, uid := range uids {
		if k, ok := m.kept[uid]; ok {
			out[uid] = k
		}
	}
	return out, nil
}

// parentOf is the task that asked for the task p is.
func parentOf(p Past) string {
	var o struct {
		Spec struct{ Parent string }
	}
	_ = json.Unmarshal(p.Object, &o)
	return o.Spec.Parent
}

func (m *Memory) Past(_ context.Context, f PastFilter) ([]Past, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := slices.DeleteFunc(slices.Clone(m.past), func(p Past) bool {
		return p.Kind != f.Kind || f.Name != "" && p.Name != f.Name || f.Task != "" && p.Task != f.Task || f.Person != "" && p.Person != f.Person ||
			f.Apps != nil && !slices.Contains(f.Apps, p.App) || p.Ended.Before(f.Since) || !f.Before.IsZero() && !p.Created.Before(f.Before) ||
			f.Parents != nil && !slices.Contains(f.Parents, parentOf(p))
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
