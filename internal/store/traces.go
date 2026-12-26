package store

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// TraceSent is an answer of an agent (run Run of a task, by its UID) that
// an app (its UID) has got as a trace (E-774).
type TraceSent struct {
	App, Task string
	Run       int
	At        time.Time
}

// TracesKept is how long a sent trace is remembered. Nothing older than
// that is sent again, so it is longer than the platform looks back.
const TracesKept = 60 * 24 * time.Hour

// TraceWasSent keeps that an app got a trace, and forgets those older than
// TracesKept.
func (d *DB) TraceWasSent(ctx context.Context, t TraceSent) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	b := &pgx.Batch{}
	b.Queue("insert into traces_sent (app, task, run) values ($1, $2, $3) on conflict do nothing", t.App, t.Task, t.Run)
	b.Queue("delete from traces_sent where at < now() - make_interval(secs => $1)", TracesKept.Seconds())
	return d.pool.SendBatch(ctx, b).Close()
}

// TracesSent is what app has got, in the order it got them.
func (d *DB) TracesSent(ctx context.Context, app string) ([]TraceSent, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select app, task, run, at from traces_sent where app = $1 order by at, task, run", app)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TraceSent])
}

// UsageOf is what each model call of a task used, in the order of its
// transcript.
func (d *DB) UsageOf(ctx context.Context, task string) ([]Usage, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select task, seq, call_id, agent, model, input_tokens, cached_tokens, written_tokens, output_tokens, requester, at
		from model_usage where task = $1 order by seq, at`, task)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Usage])
}

func (m *Memory) TraceWasSent(_ context.Context, t TraceSent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.ContainsFunc(m.traces, func(x TraceSent) bool { return x.App == t.App && x.Task == t.Task && x.Run == t.Run }) {
		t.At = time.Now()
		m.traces = append(m.traces, t)
	}
	return nil
}

func (m *Memory) TracesSent(_ context.Context, app string) ([]TraceSent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []TraceSent{}
	for _, t := range m.traces {
		if t.App == app {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *Memory) UsageOf(_ context.Context, task string) ([]Usage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Usage{}
	for _, u := range m.usage {
		if u.Task == task {
			out = append(out, u)
		}
	}
	slices.SortStableFunc(out, func(a, b Usage) int { return cmp.Or(cmp.Compare(a.Seq, b.Seq), a.At.Compare(b.At)) })
	return out, nil
}
