package store

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Lookup is how often a source looked up an outside name on a day (E-512):
// the cell's DNS answered it, or refused it to an own app that reaches
// nothing outside.
type Lookup struct {
	// Day is the UTC day, at midnight.
	Day time.Time
	// Source is app/<name>, platform/<part>, or cell for an address the API
	// could tie to no pod it reads.
	Source, Host string
	Refused      bool
	Lookups      int64
	First, Last  time.Time
}

// LookupKeep is how long lookups are kept.
const LookupKeep = 35 * 24 * time.Hour

// RecordLookups adds ls to what each day, source and name holds, and drops
// the days before LookupKeep.
func (d *DB) RecordLookups(ctx context.Context, ls []Lookup) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	b := &pgx.Batch{}
	for _, l := range ls {
		b.Queue(`insert into dns_lookups (day, source, host, refused, lookups, first_at, last_at) values ($1, $2, $3, $4, $5, $6, $7)
			on conflict (day, source, host, refused) do update set lookups = dns_lookups.lookups + excluded.lookups,
			first_at = least(dns_lookups.first_at, excluded.first_at), last_at = greatest(dns_lookups.last_at, excluded.last_at)`,
			l.Day, l.Source, l.Host, l.Refused, l.Lookups, l.First, l.Last)
	}
	b.Queue(`delete from dns_lookups where day < $1`, time.Now().Add(-LookupKeep).UTC().Truncate(24*time.Hour))
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error { return tx.SendBatch(ctx, b).Close() })
}

// Lookups are the days from since on, by day, source and name.
func (d *DB) Lookups(ctx context.Context, since time.Time) ([]Lookup, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select day, source, host, refused, lookups, first_at, last_at from dns_lookups
		where day >= $1 order by day, source, host, refused`, since.UTC().Truncate(24*time.Hour))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Lookup, error) {
		var l Lookup
		err := r.Scan(&l.Day, &l.Source, &l.Host, &l.Refused, &l.Lookups, &l.First, &l.Last)
		l.Day, l.First, l.Last = l.Day.UTC(), l.First.UTC(), l.Last.UTC()
		return l, err
	})
}

// LastLookup is the newest lookup kept, zero without one.
func (d *DB) LastLookup(ctx context.Context) (time.Time, error) {
	if err := d.migrate(ctx); err != nil {
		return time.Time{}, err
	}
	var t *time.Time
	if err := d.pool.QueryRow(ctx, `select max(last_at) from dns_lookups`).Scan(&t); err != nil || t == nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

// ExpectedHosts are the names an admin marked expected, by app.
func (d *DB) ExpectedHosts(ctx context.Context) (map[string][]string, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select app, host from expected_hosts order by app, host`)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	var app, host string
	_, err = pgx.ForEachRow(rows, []any{&app, &host}, func() error {
		out[app] = append(out[app], host)
		return nil
	})
	return out, err
}

// SetExpectedHosts makes hosts the app's expected names; by is who said so.
func (d *DB) SetExpectedHosts(ctx context.Context, app string, hosts []string, by string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `delete from expected_hosts where app = $1 and not (host = any(coalesce($2::text[], '{}')))`, app, hosts); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into expected_hosts (app, host, by_user) select $1, h, $3 from unnest($2::text[]) h on conflict do nothing`, app, hosts, by)
		return err
	})
}

func (m *Memory) RecordLookups(_ context.Context, ls []Lookup) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range ls {
		i := slices.IndexFunc(m.lookups, func(x Lookup) bool {
			return x.Day.Equal(l.Day) && x.Source == l.Source && x.Host == l.Host && x.Refused == l.Refused
		})
		if i < 0 {
			m.lookups = append(m.lookups, l)
			continue
		}
		x := &m.lookups[i]
		x.Lookups += l.Lookups
		if l.First.Before(x.First) {
			x.First = l.First
		}
		if l.Last.After(x.Last) {
			x.Last = l.Last
		}
	}
	keep := time.Now().Add(-LookupKeep).UTC().Truncate(24 * time.Hour)
	m.lookups = slices.DeleteFunc(m.lookups, func(l Lookup) bool { return l.Day.Before(keep) })
	return nil
}

func (m *Memory) Lookups(_ context.Context, since time.Time) ([]Lookup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	from := since.UTC().Truncate(24 * time.Hour)
	out := slices.DeleteFunc(slices.Clone(m.lookups), func(l Lookup) bool { return l.Day.Before(from) })
	slices.SortFunc(out, func(a, b Lookup) int {
		return cmp.Or(a.Day.Compare(b.Day), cmp.Compare(a.Source, b.Source), cmp.Compare(a.Host, b.Host))
	})
	return out, nil
}

func (m *Memory) LastLookup(context.Context) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var t time.Time
	for _, l := range m.lookups {
		if l.Last.After(t) {
			t = l.Last
		}
	}
	return t, nil
}

func (m *Memory) ExpectedHosts(context.Context) (map[string][]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string][]string{}
	for app, hosts := range m.expected {
		out[app] = slices.Sorted(slices.Values(hosts))
	}
	return out, nil
}

func (m *Memory) SetExpectedHosts(_ context.Context, app string, hosts []string, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.expected == nil {
		m.expected = map[string][]string{}
	}
	m.expected[app] = slices.Clone(hosts)
	if len(hosts) == 0 {
		delete(m.expected, app)
	}
	return nil
}
