package store

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Usage is what one model call of an agent used (E-169).
type Usage struct {
	// Task is the task's UID, Seq the transcript position the call's turn
	// starts at and Call the agent's name for the calls: together they make
	// a repeated record harmless, while a turn made again after a restart
	// counts (E-184).
	Task  string
	Seq   int
	Call  string
	Agent string
	Model string
	Tokens
	// Requester is the person the task works for, "" for the platform's
	// (E-284).
	Requester string
	// At is when it was recorded; the store sets it, Memory only when it
	// is zero.
	At time.Time
}

// Tokens are what calls of a model used, by what the provider takes for
// each kind: Cached is the part of Input it read from its cache, Written
// the part it put there (E-773, E-1350).
type Tokens struct {
	Input, Cached, Written, Output int64
}

func (t *Tokens) add(u Tokens) {
	t.Input, t.Cached, t.Written, t.Output = t.Input+u.Input, t.Cached+u.Cached, t.Written+u.Written, t.Output+u.Output
}

// Spend is the tokens an agent used of a model for a requester.
type Spend struct {
	Agent, Requester, Model string
	Tokens
}

// RecordUsage keeps u; a call recorded already stays as it is.
func (d *DB) RecordUsage(ctx context.Context, u Usage) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into model_usage (task, seq, call_id, agent, model, input_tokens, output_tokens, requester, cached_tokens, written_tokens)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) on conflict do nothing`, u.Task, u.Seq, u.Call, u.Agent, u.Model, u.Input, u.Output, u.Requester, u.Cached, u.Written)
	return err
}

// Spent is what each agent used of each model since a time, by agent,
// requester and model.
func (d *DB) Spent(ctx context.Context, since time.Time) ([]Spend, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select agent, requester, model, sum(input_tokens)::bigint, sum(cached_tokens)::bigint, sum(written_tokens)::bigint, sum(output_tokens)::bigint
		from model_usage where at >= $1 group by agent, requester, model order by agent, requester, model`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Spend])
}

// TaskUsage is what a task (its UID) used of a model.
type TaskUsage struct {
	Task, Model string
	Tokens
}

// UsageByTask is what each task used of each model since a time, by task
// and model.
func (d *DB) UsageByTask(ctx context.Context, since time.Time) ([]TaskUsage, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select task, model, sum(input_tokens)::bigint, sum(cached_tokens)::bigint, sum(written_tokens)::bigint, sum(output_tokens)::bigint
		from model_usage where at >= $1 group by task, model order by task, model`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TaskUsage])
}

func (m *Memory) UsageByTask(_ context.Context, since time.Time) ([]TaskUsage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []TaskUsage{}
	for _, u := range m.usage {
		if u.At.Before(since) {
			continue
		}
		i := slices.IndexFunc(out, func(x TaskUsage) bool { return x.Task == u.Task && x.Model == u.Model })
		if i < 0 {
			out, i = append(out, TaskUsage{Task: u.Task, Model: u.Model}), len(out)
		}
		out[i].add(u.Tokens)
	}
	slices.SortFunc(out, func(a, b TaskUsage) int { return cmp.Or(cmp.Compare(a.Task, b.Task), cmp.Compare(a.Model, b.Model)) })
	return out, nil
}

func (m *Memory) RecordUsage(_ context.Context, u Usage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.ContainsFunc(m.usage, func(x Usage) bool { return x.Task == u.Task && x.Seq == u.Seq && x.Call == u.Call }) {
		if u.At.IsZero() {
			u.At = time.Now()
		}
		m.usage = append(m.usage, u)
	}
	return nil
}

func (m *Memory) Spent(_ context.Context, since time.Time) ([]Spend, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Spend{}
	for _, u := range m.usage {
		if u.At.Before(since) {
			continue
		}
		i := slices.IndexFunc(out, func(s Spend) bool { return s.Agent == u.Agent && s.Requester == u.Requester && s.Model == u.Model })
		if i < 0 {
			out, i = append(out, Spend{Agent: u.Agent, Requester: u.Requester, Model: u.Model}), len(out)
		}
		out[i].add(u.Tokens)
	}
	slices.SortFunc(out, func(a, b Spend) int {
		return cmp.Or(cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Requester, b.Requester), cmp.Compare(a.Model, b.Model))
	})
	return out, nil
}

// GatewayUsage is the tokens the model gateway counted for an account of a
// model (E-232): keys from outside report nothing themselves.
type GatewayUsage struct {
	Account, Model string
	Tokens
	// At is when it was recorded; the store sets it, Memory only when it
	// is zero.
	At time.Time
}

// RecordGatewayUsage keeps us, all or none.
func (d *DB) RecordGatewayUsage(ctx context.Context, us []GatewayUsage) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	b := &pgx.Batch{}
	for _, u := range us {
		b.Queue(`insert into gateway_usage (account, model, input_tokens, cached_tokens, written_tokens, output_tokens) values ($1, $2, $3, $4, $5, $6)`, u.Account, u.Model, u.Input, u.Cached, u.Written, u.Output)
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error { return tx.SendBatch(ctx, b).Close() })
}

// GatewaySpent is what the gateway counted for each account of each model
// since a time, by account and model.
func (d *DB) GatewaySpent(ctx context.Context, since time.Time) ([]GatewayUsage, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select account, model, sum(input_tokens)::bigint, sum(cached_tokens)::bigint, sum(written_tokens)::bigint, sum(output_tokens)::bigint
		from gateway_usage where at >= $1 group by account, model order by account, model`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (GatewayUsage, error) {
		var u GatewayUsage
		return u, r.Scan(&u.Account, &u.Model, &u.Input, &u.Cached, &u.Written, &u.Output)
	})
}

func (m *Memory) RecordGatewayUsage(_ context.Context, us []GatewayUsage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range us {
		if u.At.IsZero() {
			u.At = time.Now()
		}
		m.gateway = append(m.gateway, u)
	}
	return nil
}

func (m *Memory) GatewaySpent(_ context.Context, since time.Time) ([]GatewayUsage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []GatewayUsage{}
	for _, u := range m.gateway {
		if u.At.Before(since) {
			continue
		}
		i := slices.IndexFunc(out, func(s GatewayUsage) bool { return s.Account == u.Account && s.Model == u.Model })
		if i < 0 {
			out, i = append(out, GatewayUsage{Account: u.Account, Model: u.Model}), len(out)
		}
		out[i].add(u.Tokens)
	}
	slices.SortFunc(out, func(a, b GatewayUsage) int {
		return cmp.Or(cmp.Compare(a.Account, b.Account), cmp.Compare(a.Model, b.Model))
	})
	return out, nil
}

// DayUsage is the tokens an agent's calls (Agent) or a gateway account
// (Account) used of a model on the day that starts at Day (E-533).
type DayUsage struct {
	Day                   time.Time
	Agent, Account, Model string
	Tokens
}

// UsageByDay is what the agents and the gateway's accounts used of each
// model per day since a time, the days starting at midnight in loc.
func (d *DB) UsageByDay(ctx context.Context, since time.Time, loc *time.Location) ([]DayUsage, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select date_trunc('day', at, $2), agent, '', model, sum(input_tokens)::bigint, sum(cached_tokens)::bigint, sum(written_tokens)::bigint, sum(output_tokens)::bigint
		from model_usage where at >= $1 group by 1, 2, 4
		union all
		select date_trunc('day', at, $2), '', account, model, sum(input_tokens)::bigint, sum(cached_tokens)::bigint, sum(written_tokens)::bigint, sum(output_tokens)::bigint
		from gateway_usage where at >= $1 group by 1, 3, 4
		order by 1, 2, 3, 4`, since, loc.String())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DayUsage])
}

func (m *Memory) UsageByDay(_ context.Context, since time.Time, loc *time.Location) ([]DayUsage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []DayUsage{}
	add := func(at time.Time, agent, account, model string, t Tokens) {
		if at.Before(since) {
			return
		}
		y, mo, d := at.In(loc).Date()
		day := time.Date(y, mo, d, 0, 0, 0, 0, loc)
		i := slices.IndexFunc(out, func(x DayUsage) bool {
			return x.Day.Equal(day) && x.Agent == agent && x.Account == account && x.Model == model
		})
		if i < 0 {
			out, i = append(out, DayUsage{Day: day, Agent: agent, Account: account, Model: model}), len(out)
		}
		out[i].add(t)
	}
	for _, u := range m.usage {
		add(u.At, u.Agent, "", u.Model, u.Tokens)
	}
	for _, u := range m.gateway {
		add(u.At, "", u.Account, u.Model, u.Tokens)
	}
	slices.SortFunc(out, func(a, b DayUsage) int {
		return cmp.Or(a.Day.Compare(b.Day), cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Account, b.Account), cmp.Compare(a.Model, b.Model))
	})
	return out, nil
}
