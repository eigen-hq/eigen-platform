package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// AppWriting is how an app's writing to the context index goes (E-480).
type AppWriting struct {
	// Entries are those the index holds of the app.
	Entries int
	// Since is when it first wrote, At when it last called.
	Since, At time.Time
	// Total is how many documents it says it has; 0 when it does not say.
	Total int
	// Problem is what keeps it from writing, empty for none; Detail is the
	// error behind it.
	Problem, Detail string
	ProblemSince    *time.Time
	// Places are what an app the platform reads itself is made of (E-920),
	// as JSON; a report without them leaves those of the last one.
	Places []byte
}

// ReportApp notes a call of the app app: what w says of Total, Problem,
// Detail and Places.
func (d *DB) ReportApp(ctx context.Context, app string, w AppWriting) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into context_apps (app, total, problem, detail, problem_since, places)
		values ($1, $2, $3, $4, case when $3 = '' then null else now() end, $5)
		on conflict (app) do update set at = now(), total = excluded.total, problem = excluded.problem, detail = excluded.detail, places = coalesce(excluded.places, context_apps.places),
		problem_since = case when excluded.problem = context_apps.problem then context_apps.problem_since else excluded.problem_since end`,
		app, w.Total, w.Problem, w.Detail, w.Places)
	return err
}

// AppWriting answers how the app app's writing goes, nil before its first
// call.
func (d *DB) AppWriting(ctx context.Context, app string) (*AppWriting, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	var w AppWriting
	err := d.pool.QueryRow(ctx, `select (select count(*) from context_entries where app = $1 and external_id <> ''), since, at, total, problem, detail, problem_since, places
		from context_apps where app = $1`, app).Scan(&w.Entries, &w.Since, &w.At, &w.Total, &w.Problem, &w.Detail, &w.ProblemSince, &w.Places)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &w, err
}

// AppVersions are the ids of what the app app wrote, each with the version
// it gave: it finds what changed or went since (E-241, E-480).
// ponytail: all in one answer; page when an app holds 100,000s.
func (d *DB) AppVersions(ctx context.Context, app string) (map[string]string, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select external_id, version from context_entries where app = $1 and external_id <> ''", app)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var id, version string
	_, err = pgx.ForEachRow(rows, []any{&id, &version}, func() error { out[id] = version; return nil })
	return out, err
}

func (m *Memory) ReportApp(_ context.Context, app string, w AppWriting) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now, was := time.Now().UTC(), m.writers[app]
	w.Since, w.At, w.ProblemSince = was.Since, now, was.ProblemSince
	if w.Places == nil {
		w.Places = was.Places
	}
	if was.Since.IsZero() {
		w.Since = now
	}
	if w.Problem != was.Problem {
		if w.ProblemSince = nil; w.Problem != "" {
			w.ProblemSince = &now
		}
	}
	if m.writers == nil {
		m.writers = map[string]AppWriting{}
	}
	m.writers[app] = w
	return nil
}

func (m *Memory) AppWriting(_ context.Context, app string) (*AppWriting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.writers[app]
	if !ok {
		return nil, nil
	}
	w.Entries = 0
	for _, e := range m.entries {
		if e.App == app && e.ExternalID != "" {
			w.Entries++
		}
	}
	return &w, nil
}

func (m *Memory) AppVersions(_ context.Context, app string) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]string{}
	for _, e := range m.entries {
		if e.App == app && e.ExternalID != "" {
			out[e.ExternalID] = e.Version
		}
	}
	return out, nil
}
