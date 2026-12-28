package store

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// How long the database keeps what people leave behind (E-1078). What serves
// nobody any more goes by itself: a conversation a year after its last word,
// with what the models used for it, and the record of who changed what once
// it can settle no claim any more.

// TalksKept is how long a conversation with the agents stays after its last
// word, and as long what the models used.
const TalksKept = 366 * 24 * time.Hour

// recordYears are the whole years the change log and the audit log reach back.
const recordYears = 3

// RecordFrom is how far back the change log and the audit log reach at now:
// three whole years and the one under way. A claim lapses three years after
// the year it arose in (§§ 195, 199 BGB); until then the record can settle it.
func RecordFrom(now time.Time) time.Time {
	return time.Date(now.UTC().Year()-recordYears, 1, 1, 0, 0, 0, 0, time.UTC)
}

// ago is the time d before now.
func ago(d time.Duration) func(time.Time) time.Time {
	return func(now time.Time) time.Time { return now.Add(-d) }
}

// forgets are what goes row by row: $1 is the first moment that stays, $2 how
// many rows go at once.
var forgets = []struct {
	sql   string
	from  func(now time.Time) time.Time
	batch int
}{
	{"delete from promises where id in (select id from promises where state <> 'open' and ended_at < $1 limit $2)", ago(PromisesKept), 1000},
	{"delete from model_usage where ctid in (select ctid from model_usage where at < $1 limit $2)", ago(TalksKept), 5000},
	{"delete from gateway_usage where ctid in (select ctid from gateway_usage where at < $1 limit $2)", ago(TalksKept), 5000},
	// One that was written only now is still in the cluster (archive): it goes
	// from there first.
	{`delete from history where uid in (select uid from history where kind = 'change' and ended_at < $1
		and kept_at < now() - interval '2 days' limit $2)`, RecordFrom, 500},
	// Which machines joined and left stays: whoever joined and is gone has
	// left (recordRuns).
	{`delete from actions where id in (select id from actions where started_at < $1
		and (key is null or not (starts_with(key, 'join/') or starts_with(key, 'leave/'))) limit $2)`, RecordFrom, 5000},
	// What people's assistants came across, by the day in its name (E-1613).
	{"delete from web_seen where ctid in (select ctid from web_seen where starts_with(task, 'assistant/') and split_part(task, '/', 2) < to_char($1::timestamptz at time zone 'utc', 'YYYY-MM-DD') limit $2)", ago(48 * time.Hour), 5000},
	{"delete from breaches where id in (select id from breaches where closed_at < $1 limit $2)", RecordFrom, 500},
}

// Forget lets go of what is kept longer than its time at now; the API runs it
// every hour.
func (d *DB) Forget(ctx context.Context, now time.Time) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	for {
		// From what left the cluster and from what a lost cell left: one whose
		// task the cluster still has keeps every word.
		rows, err := d.pool.Query(ctx, `(select uid from history where kind = 'task' and ended_at < $1 and kept_at < now() - interval '2 days'
				and not exists (select 1 from task_headers h, cell_identity c where h.uid = history.uid and h.cell = c.id) limit $2)
			union (select h.uid from task_headers h, cell_identity c where h.cell <> c.id and h.at < $1 limit $2)`, now.Add(-TalksKept), 50)
		if err != nil {
			return err
		}
		uids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(uids) == 0 {
			break
		}
		if err := d.DropTalks(ctx, uids, nil); err != nil {
			return err
		}
	}
	for _, f := range forgets {
		for {
			tag, err := d.pool.Exec(ctx, f.sql, f.from(now), f.batch)
			if err != nil {
				return err
			}
			if tag.RowsAffected() < int64(f.batch) {
				break
			}
		}
	}
	return nil
}

// DropTalks deletes everything the database holds of these conversations, by
// the UIDs and the names of their tasks: every word and step, what people
// thought of the answers, the files sent with them and what the agent promised
// in them. What the models used stays, as numbers.
func (d *DB) DropTalks(ctx context.Context, uids, names []string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		for _, q := range []string{
			"delete from task_items where task = any($1)",
			"delete from task_steps where task = any($1)",
			"delete from task_ratings where task = any($1)",
			"delete from talk_reads where task = any($1)",
			"delete from web_seen where task = any($1)",
			"delete from live_turns where task = any($1)",
			"delete from traces_sent where task = any($1)",
			"delete from attachments where task = any($1)",
			"delete from task_headers where uid = any($1)",
			"delete from history where uid = any($1)",
		} {
			if _, err := tx.Exec(ctx, q, uids); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "delete from promises where task = any($1)", names)
		return err
	})
}

// The same, in memory.

func (m *Memory) DropTalks(_ context.Context, uids, names []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, uid := range uids {
		delete(m.items, uid)
		delete(m.steps, uid)
		delete(m.kept, uid)
		delete(m.sh.seen, uid)
		delete(m.sh.turns, uid)
	}
	gone := func(uid string) bool { return slices.Contains(uids, uid) }
	m.ratings = slices.DeleteFunc(m.ratings, func(r Rating) bool { return gone(r.Task) })
	m.reads = slices.DeleteFunc(m.reads, func(r TalkRead) bool { return gone(r.Task) })
	m.traces = slices.DeleteFunc(m.traces, func(t TraceSent) bool { return gone(t.Task) })
	m.files = slices.DeleteFunc(m.files, func(f memFile) bool { return gone(f.Task) })
	m.headers = slices.DeleteFunc(m.headers, func(h memHeader) bool { return gone(h.UID) })
	m.past = slices.DeleteFunc(m.past, func(p Past) bool { return gone(p.UID) })
	m.promises = slices.DeleteFunc(m.promises, func(p Promise) bool { return slices.Contains(names, p.Task) })
	return nil
}
