package store

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Made is a picture or a film the cell had made (E-1731), without its data.
type Made struct {
	ID string
	// Account pays for it, by its name in gateway_usage; for an agent's it is
	// empty, and Agent, Task (a UID) and Requester say whose it is.
	Account, Agent, Task, Requester string
	// Owner may see it: a person's name, or the account of a key.
	Owner string
	Kind  string
	// Model made it, by its gateway name; Job is the provider's number of a
	// film under way.
	Model, Job string
	State      string
	// Why nothing came of it, one of internal/media's.
	Why string
	// Micros is what it cost, in millionths of a US dollar; while it is being
	// made, what it is expected to.
	Micros int64
	Type   string
	At     time.Time
}

const (
	MadeMaking = "making"
	MadeDone   = "done"
	MadeFailed = "failed"
	// MadeKept is how long one stays.
	MadeKept = 7 * 24 * time.Hour
	// MadeRoom is how many bytes of them the cell keeps; the oldest go first.
	MadeRoom = 1 << 30
)

// ErrNoMade is one the store does not hold (any more).
var ErrNoMade = errors.New("no such picture or film")

const madeColumns = "id, account, agent, task, requester, owner, kind, model, job, state, why, micros, type, at"

// StartMade keeps m as being made, a new one or the same by another model, if
// may says yes to it beside the others under way. They are paid for only once
// they are done, so this is what holds a program that asks without end; one is
// asked about at a time, over all pods.
func (d *DB) StartMade(ctx context.Context, m Made, may func(others []Made) error) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(4, 0)"); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "select "+madeColumns+" from made where state = 'making' and id <> $1", m.ID)
		if err != nil {
			return err
		}
		others, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Made])
		if err != nil {
			return err
		}
		if err := may(others); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into made (`+madeColumns+`) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'making', '', $10, '', now())
			on conflict (id) do update set model = excluded.model, micros = excluded.micros where made.state = 'making'`,
			m.ID, m.Account, m.Agent, m.Task, m.Requester, m.Owner, m.Kind, m.Model, m.Job, m.Micros)
		return err
	})
}

// NoteMade keeps who makes it, and its number there, while it is being made.
func (d *DB) NoteMade(ctx context.Context, id, model, job string, micros int64) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, "update made set model = $2, job = $3, micros = $4 where id = $1 and state = 'making'", id, model, job, micros)
	return err
}

// EndMade ends m, which was being made, with what came of it, and books what
// it cost for who pays, as model: both or nothing, and only once.
func (d *DB) EndMade(ctx context.Context, m Made, model string, data []byte) (ended bool, err error) {
	if err := d.migrate(ctx); err != nil {
		return false, err
	}
	err = pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "update made set state = $2, why = $3, micros = $4, type = $5, model = $6, data = $7 where id = $1 and state = 'making'",
			m.ID, m.State, m.Why, m.Micros, m.Type, m.Model, data)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		ended = true
		return book(ctx, tx, m, model)
	})
	return ended && err == nil, err
}

// Book books what m cost for who pays, as model, where nothing is kept of it:
// what was heard or read aloud (E-1732).
func (d *DB) Book(ctx context.Context, m Made, model string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	if m.ID == "" {
		m.ID = rand.Text()
	}
	return book(ctx, d.pool, m, model)
}

func book(ctx context.Context, to interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, m Made, model string) (err error) {
	switch {
	case m.Micros <= 0:
		return nil
	case m.Agent != "":
		_, err = to.Exec(ctx, `insert into model_usage (task, seq, call_id, agent, model, input_tokens, output_tokens, requester)
			values ($1, 0, $2, $3, $4, 0, $5, $6) on conflict do nothing`, m.Task, m.ID, m.Agent, model, m.Micros, m.Requester)
	default:
		_, err = to.Exec(ctx, "insert into gateway_usage (account, model, input_tokens, output_tokens) values ($1, $2, 0, $3)", m.Account, model, m.Micros)
	}
	return err
}

// MadeOf is the one of id, with its data if asked.
func (d *DB) MadeOf(ctx context.Context, id string, whole bool) (m Made, data []byte, err error) {
	if err := d.migrate(ctx); err != nil {
		return m, nil, err
	}
	rows, err := d.pool.Query(ctx, "select "+madeColumns+" from made where id = $1", id)
	if err != nil {
		return m, nil, err
	}
	if m, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Made]); errors.Is(err, pgx.ErrNoRows) {
		return m, nil, ErrNoMade
	}
	if err == nil && whole {
		err = d.pool.QueryRow(ctx, "select data from made where id = $1", id).Scan(&data)
	}
	return m, data, err
}

// Making are all that are being made, the oldest first.
func (d *DB) Making(ctx context.Context) ([]Made, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select "+madeColumns+" from made where state = 'making' order by at, id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Made])
}

// PruneMade lets go of the ones whose time is over, and of the oldest while
// all take more than their room.
func (d *DB) PruneMade(ctx context.Context, now time.Time) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `delete from made where state <> 'making' and (at < $1 or id in (
		select id from (select id, sum(coalesce(octet_length(data), 0)) over (order by at desc, id) used from made) x where used > $2))`, now.Add(-MadeKept), int64(MadeRoom))
	return err
}

type memMade struct {
	Made
	data []byte
}

func (m *Memory) StartMade(_ context.Context, x Made, may func(others []Made) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var others []Made
	for _, o := range m.made {
		if o.State == MadeMaking && o.ID != x.ID {
			others = append(others, o.Made)
		}
	}
	if err := may(others); err != nil {
		return err
	}
	if o := m.making(x.ID); o != nil {
		o.Model, o.Micros = x.Model, x.Micros
		return nil
	}
	x.State, x.At = MadeMaking, time.Now()
	m.made = append(m.made, memMade{Made: x})
	return nil
}

func (m *Memory) making(id string) *memMade {
	if i := slices.IndexFunc(m.made, func(o memMade) bool { return o.ID == id && o.State == MadeMaking }); i >= 0 {
		return &m.made[i]
	}
	return nil
}

func (m *Memory) NoteMade(_ context.Context, id, model, job string, micros int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.making(id); o != nil {
		o.Model, o.Job, o.Micros = model, job, micros
	}
	return nil
}

func (m *Memory) EndMade(ctx context.Context, x Made, model string, data []byte) (bool, error) {
	m.mu.Lock()
	o := m.making(x.ID)
	if o != nil {
		o.State, o.Why, o.Micros, o.Type, o.Model, o.data = x.State, x.Why, x.Micros, x.Type, x.Model, data
	}
	m.mu.Unlock()
	if o == nil {
		return false, nil
	}
	return true, m.Book(ctx, x, model)
}

// Book is DB.Book.
func (m *Memory) Book(ctx context.Context, x Made, model string) error {
	switch {
	case x.Micros <= 0:
		return nil
	case x.Agent != "":
		return m.RecordUsage(ctx, Usage{Task: x.Task, Call: x.ID, Agent: x.Agent, Model: model, Requester: x.Requester, Tokens: Tokens{Output: x.Micros}})
	}
	return m.RecordGatewayUsage(ctx, []GatewayUsage{{Account: x.Account, Model: model, Tokens: Tokens{Output: x.Micros}}})
}

func (m *Memory) MadeOf(_ context.Context, id string, _ bool) (Made, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, o := range m.made {
		if o.ID == id {
			return o.Made, o.data, nil
		}
	}
	return Made{}, nil, ErrNoMade
}

func (m *Memory) Making(context.Context) ([]Made, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Made
	for _, o := range m.made {
		if o.State == MadeMaking {
			out = append(out, o.Made)
		}
	}
	return out, nil
}

func (m *Memory) PruneMade(_ context.Context, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.made = slices.DeleteFunc(m.made, func(o memMade) bool { return o.State != MadeMaking && o.At.Before(now.Add(-MadeKept)) })
	return nil
}
