package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Promise is what an agent said it will come back to, and when (E-554):
// "I'll check at 16:00 whether it runs". At its time the platform wakes its
// task.
type Promise struct {
	ID   int64  `json:"id,string"`
	Task string `json:"task"`
	// Agent is the account of the agent that promised it.
	Agent string `json:"agent"`
	// Person is who it was promised to, the task's person; "" in a task
	// the platform opened, which is the admins'.
	Person   string    `json:"person,omitempty"`
	PersonID string    `json:"-"`
	What     string    `json:"what"`
	Due      time.Time `json:"due"`
	At       time.Time `json:"at"`
	// State is open, kept (the platform woke the task at its time),
	// released (its person let the agent off) or missed (the task could
	// not take it; Why says why).
	State   string     `json:"state"`
	EndedAt *time.Time `json:"endedAt,omitempty"`
	EndedBy string     `json:"endedBy,omitempty"`
	Why     string     `json:"why,omitempty"`
	// Private: its task read what only its person reads (E-236), so What
	// is left out for anyone else. The API sets it as it answers.
	Private bool `json:"private,omitempty"`
}

// Promise states.
const (
	PromiseOpen     = "open"
	PromiseKept     = "kept"
	PromiseReleased = "released"
	PromiseMissed   = "missed"
)

// MaxPromises is the most open promises a task holds: a promise is a
// time to come back, not a schedule.
const MaxPromises = 10

// PromisesKept is how long an ended promise stays listed.
const PromisesKept = 7 * 24 * time.Hour

var (
	ErrNoPromise = errors.New("no such promise")
	// ErrPromiseState is a change a promise in its state cannot take.
	ErrPromiseState = errors.New("the promise cannot change so")
	// ErrPromises is a task that holds MaxPromises open promises.
	ErrPromises = errors.New("the task holds the most open promises it can")
)

// PromiseFilter picks promises: open ones due by DueBy when it is set,
// else open ones and those ended within PromisesKept, of PersonID when set
// (with those promised to nobody when Unowned).
type PromiseFilter struct {
	DueBy    time.Time
	PersonID string
	Unowned  bool
}

const promiseCols = "id, task, agent, person, person_id, what, due_at, created_at, state, ended_at, ended_by, why"

func scanPromise(row pgx.CollectableRow) (Promise, error) {
	var p Promise
	err := row.Scan(&p.ID, &p.Task, &p.Agent, &p.Person, &p.PersonID, &p.What, &p.Due, &p.At, &p.State, &p.EndedAt, &p.EndedBy, &p.Why)
	p.Due, p.At = p.Due.UTC(), p.At.UTC()
	if p.EndedAt != nil {
		t := p.EndedAt.UTC()
		p.EndedAt = &t
	}
	return p, err
}

// AddPromise keeps p as an open promise, if its task has room.
func (d *DB) AddPromise(ctx context.Context, p Promise) (Promise, error) {
	if err := d.migrate(ctx); err != nil {
		return Promise{}, err
	}
	var out Promise
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(4, 0)"); err != nil {
			return err
		}
		var open int
		if err := tx.QueryRow(ctx, "select count(*) from promises where task = $1 and state = 'open'", p.Task).Scan(&open); err != nil {
			return err
		}
		if open >= MaxPromises {
			return fmt.Errorf("%w (%d)", ErrPromises, MaxPromises)
		}
		rows, err := tx.Query(ctx, `insert into promises (task, agent, person, person_id, what, due_at) values ($1, $2, $3, $4, $5, $6)
			returning `+promiseCols, p.Task, p.Agent, p.Person, p.PersonID, p.What, p.Due.UTC())
		if err != nil {
			return err
		}
		out, err = pgx.CollectExactlyOneRow(rows, scanPromise)
		return err
	})
	return out, err
}

// Promises are the promises f picks, the soonest due first.
func (d *DB) Promises(ctx context.Context, f PromiseFilter) ([]Promise, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select "+promiseCols+` from promises
		where (case when $1::timestamptz is null then state = 'open' or ended_at > now() - make_interval(secs => $4)
			else state = 'open' and due_at <= $1 end)
		and ($2 = '' or person_id = $2 or ($3 and person_id = ''))
		order by due_at, id`, nullTime(f.DueBy), f.PersonID, f.Unowned, PromisesKept.Seconds())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPromise)
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// EndPromise moves promise id from state from to state to, by whom and
// why; to open brings a released one back. check, if set, sees the
// promise first and can refuse.
func (d *DB) EndPromise(ctx context.Context, id int64, from, to, by, why string, check func(Promise) error) (Promise, error) {
	if err := d.migrate(ctx); err != nil {
		return Promise{}, err
	}
	var out Promise
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "select "+promiseCols+" from promises where id = $1 for update", id)
		if err != nil {
			return err
		}
		p, err := pgx.CollectExactlyOneRow(rows, scanPromise)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %d", ErrNoPromise, id)
		}
		if err != nil {
			return err
		}
		if check != nil {
			if err := check(p); err != nil {
				return err
			}
		}
		if p.State != from {
			return fmt.Errorf("%w: promise %d is %s", ErrPromiseState, id, p.State)
		}
		rows, err = tx.Query(ctx, `update promises set state = $2,
			ended_at = case when $2 = 'open' then null else now() end, ended_by = $3, why = $4
			where id = $1 returning `+promiseCols, id, to, by, why)
		if err != nil {
			return err
		}
		out, err = pgx.CollectExactlyOneRow(rows, scanPromise)
		return err
	})
	return out, err
}

func (m *Memory) AddPromise(_ context.Context, p Promise) (Promise, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	open := 0
	for _, x := range m.promises {
		if x.Task == p.Task && x.State == PromiseOpen {
			open++
		}
	}
	if open >= MaxPromises {
		return Promise{}, fmt.Errorf("%w (%d)", ErrPromises, MaxPromises)
	}
	m.ids++
	p.ID, p.Due, p.At, p.State, p.EndedAt, p.EndedBy, p.Why = m.ids, p.Due.UTC(), time.Now().UTC(), PromiseOpen, nil, "", ""
	m.promises = append(m.promises, p)
	return p, nil
}

func (m *Memory) Promises(_ context.Context, f PromiseFilter) ([]Promise, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Promise{}
	for _, p := range m.promises {
		picked := p.State == PromiseOpen || p.EndedAt != nil && time.Since(*p.EndedAt) < PromisesKept
		if !f.DueBy.IsZero() {
			picked = p.State == PromiseOpen && !p.Due.After(f.DueBy)
		}
		if picked && (f.PersonID == "" || p.PersonID == f.PersonID || f.Unowned && p.PersonID == "") {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b Promise) int { return cmp.Or(a.Due.Compare(b.Due), cmp.Compare(a.ID, b.ID)) })
	return out, nil
}

func (m *Memory) EndPromise(_ context.Context, id int64, from, to, by, why string, check func(Promise) error) (Promise, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.promises, func(p Promise) bool { return p.ID == id })
	if i < 0 {
		return Promise{}, fmt.Errorf("%w: %d", ErrNoPromise, id)
	}
	p := &m.promises[i]
	if check != nil {
		if err := check(*p); err != nil {
			return Promise{}, err
		}
	}
	if p.State != from {
		return Promise{}, fmt.Errorf("%w: promise %d is %s", ErrPromiseState, id, p.State)
	}
	p.State, p.EndedBy, p.Why, p.EndedAt = to, by, why, nil
	if to != PromiseOpen {
		now := time.Now().UTC()
		p.EndedAt = &now
	}
	return *p, nil
}
