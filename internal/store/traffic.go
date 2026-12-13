package store

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Kinds of traffic (E-530).
const (
	// TrafficCalls are requests through the ingress.
	TrafficCalls = "calls"
	// TrafficTools are tool calls of a person's assistant through the MCP
	// gateway.
	TrafficTools = "tools"
	// TrafficConnections are connections to a database an app shares.
	TrafficConnections = "connections"
)

// Traffic is how much a source used a target in a UTC hour (E-530).
type Traffic struct {
	// Hour is the UTC hour; summed over a span, the newest one.
	Hour time.Time
	// Source is app/<name>, platform/<part>, person/<username> for their
	// own assistant, or cell for an address the API ties to no pod; Target
	// is app/<name>.
	Source, Target, Kind string
	// N is the calls or tool calls, or for connections the busy ones: per
	// minute, those that ran a query when it was asked.
	N int64
	// Peak is, for connections, the most open at once.
	Peak int64
	// ReadTo is the end of the read N came from; the meter goes on from
	// the newest.
	ReadTo time.Time
}

// TrafficKeep is how long traffic is kept.
const TrafficKeep = 35 * 24 * time.Hour

// RecordTraffic adds ts to what each hour, source, target and kind holds,
// and drops the hours before TrafficKeep.
func (d *DB) RecordTraffic(ctx context.Context, ts []Traffic) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	b := &pgx.Batch{}
	for _, t := range ts {
		b.Queue(`insert into traffic (hour, source, target, kind, n, peak, read_to) values ($1, $2, $3, $4, $5, $6, $7)
			on conflict (hour, source, target, kind) do update set n = traffic.n + excluded.n,
			peak = greatest(traffic.peak, excluded.peak), read_to = greatest(traffic.read_to, excluded.read_to)`,
			t.Hour.UTC().Truncate(time.Hour), t.Source, t.Target, t.Kind, t.N, t.Peak, t.ReadTo)
	}
	b.Queue(`delete from traffic where hour < $1`, time.Now().Add(-TrafficKeep).UTC().Truncate(time.Hour))
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error { return tx.SendBatch(ctx, b).Close() })
}

// TrafficSince is the traffic of the hours from since's on, summed per
// source, target and kind.
func (d *DB) TrafficSince(ctx context.Context, since time.Time) ([]Traffic, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select max(hour), source, target, kind, sum(n)::bigint, max(peak), max(read_to) from traffic
		where hour >= $1 group by source, target, kind order by source, target, kind`, since.UTC().Truncate(time.Hour))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Traffic, error) {
		var t Traffic
		err := r.Scan(&t.Hour, &t.Source, &t.Target, &t.Kind, &t.N, &t.Peak, &t.ReadTo)
		t.Hour, t.ReadTo = t.Hour.UTC(), t.ReadTo.UTC()
		return t, err
	})
}

// TrafficReadTo is where the newest read of kind ended, zero before one.
func (d *DB) TrafficReadTo(ctx context.Context, kind string) (time.Time, error) {
	if err := d.migrate(ctx); err != nil {
		return time.Time{}, err
	}
	var t *time.Time
	if err := d.pool.QueryRow(ctx, `select max(read_to) from traffic where kind = $1`, kind).Scan(&t); err != nil || t == nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func (m *Memory) RecordTraffic(_ context.Context, ts []Traffic) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range ts {
		t.Hour = t.Hour.UTC().Truncate(time.Hour)
		i := slices.IndexFunc(m.traffic, func(x Traffic) bool {
			return x.Hour.Equal(t.Hour) && x.Source == t.Source && x.Target == t.Target && x.Kind == t.Kind
		})
		if i < 0 {
			m.traffic = append(m.traffic, t)
			continue
		}
		x := &m.traffic[i]
		x.N += t.N
		x.Peak = max(x.Peak, t.Peak)
		if t.ReadTo.After(x.ReadTo) {
			x.ReadTo = t.ReadTo
		}
	}
	return nil
}

func (m *Memory) TrafficSince(_ context.Context, since time.Time) ([]Traffic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	from := since.UTC().Truncate(time.Hour)
	var out []Traffic
	for _, t := range m.traffic {
		if t.Hour.Before(from) {
			continue
		}
		i := slices.IndexFunc(out, func(x Traffic) bool { return x.Source == t.Source && x.Target == t.Target && x.Kind == t.Kind })
		if i < 0 {
			out = append(out, t)
			continue
		}
		x := &out[i]
		x.N += t.N
		x.Peak = max(x.Peak, t.Peak)
		if t.Hour.After(x.Hour) {
			x.Hour = t.Hour
		}
		if t.ReadTo.After(x.ReadTo) {
			x.ReadTo = t.ReadTo
		}
	}
	slices.SortFunc(out, func(a, b Traffic) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Target, b.Target), cmp.Compare(a.Kind, b.Kind))
	})
	return out, nil
}

func (m *Memory) TrafficReadTo(_ context.Context, kind string) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var t time.Time
	for _, x := range m.traffic {
		if x.Kind == kind && x.ReadTo.After(t) {
			t = x.ReadTo
		}
	}
	return t, nil
}

// Work is how many actions an agent took on a target since a time.
type Work struct {
	Agent, Target string
	N             int64
}

// AgentWork is the actions agents took since a time, per agent and target.
func (d *DB) AgentWork(ctx context.Context, since time.Time) ([]Work, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select actor, t, count(*) from actions, unnest(targets) t
		where actor_kind = 'agent' and started_at >= $1 group by actor, t order by actor, t`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Work])
}

func (m *Memory) AgentWork(_ context.Context, since time.Time) ([]Work, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Work
	for _, a := range m.actions {
		if a.ActorKind != ByAgent || a.StartedAt.Before(since) {
			continue
		}
		for _, t := range a.Targets {
			i := slices.IndexFunc(out, func(w Work) bool { return w.Agent == a.Actor && w.Target == t })
			if i < 0 {
				out, i = append(out, Work{Agent: a.Actor, Target: t}), len(out)
			}
			out[i].N++
		}
	}
	slices.SortFunc(out, func(a, b Work) int { return cmp.Or(cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Target, b.Target)) })
	return out, nil
}
