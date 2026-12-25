package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Breach is a case in which people's data may have got out, or got lost
// (E-1263, GDPR Art. 33): opened by the platform or by somebody who noticed,
// and kept with what became of it, as the law wants it on file.
type Breach struct {
	ID int64 `json:"-"`
	// Key is what it is about, so that the platform opens it once; "" in one
	// a person opened.
	Key string `json:"-"`
	// Opened is since when the company knows, and the 72 hours count from
	// there; Closed when it was decided on.
	Opened time.Time  `json:"-"`
	Closed *time.Time `json:"-"`

	// Kind is attack, lost or told; App and Device what it is about.
	Kind   string `json:"kind"`
	App    string `json:"app,omitempty"`
	Device string `json:"device,omitempty"`
	// What happened, in the words of By; By is "" for the platform.
	What string `json:"what"`
	By   string `json:"by,omitempty"`
	ByID string `json:"byId,omitempty"`

	// What the admins found out. GotOut and Sensitive are yes, no, unknown or
	// "" for not said.
	Began     string `json:"began,omitempty"`
	GotOut    string `json:"gotOut,omitempty"`
	Sensitive string `json:"sensitive,omitempty"`
	People    string `json:"people,omitempty"`
	Data      string `json:"data,omitempty"`
	Count     *int   `json:"count,omitempty"`
	Effects   string `json:"effects,omitempty"`
	Done      string `json:"done,omitempty"`

	// State is open, reported or notNeeded; DecidedBy is "" for the platform.
	State     string     `json:"state"`
	DecidedBy string     `json:"decidedBy,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	Informed  *time.Time `json:"informed,omitempty"`
	// Told is how much of it the admins have heard: 1 that it is open, 2
	// that a day is left.
	Told int `json:"told,omitempty"`
}

// The states of a Breach.
const (
	BreachOpen      = "open"
	BreachReported  = "reported"
	BreachNotNeeded = "notNeeded"
)

// ErrNoBreach is a case the database does not hold.
var ErrNoBreach = errors.New("no such case")

func scanBreach(row pgx.CollectableRow) (Breach, error) {
	var (
		b      Breach
		id     int64
		key    string
		opened time.Time
		closed *time.Time
	)
	err := row.Scan(&id, &key, &opened, &closed, &b)
	b.ID, b.Key, b.Opened, b.Closed = id, key, opened.UTC(), closed
	if closed != nil {
		b.Closed = new(closed.UTC())
	}
	return b, err
}

const breachCols = "id, coalesce(key, ''), opened_at, closed_at, doc"

// OpenBreach keeps b. One with a Key that is there already stays as it is,
// and opened is false.
func (d *DB) OpenBreach(ctx context.Context, b Breach) (out Breach, opened bool, err error) {
	if err := d.migrate(ctx); err != nil {
		return b, false, err
	}
	doc, err := json.Marshal(b)
	if err != nil {
		return b, false, err
	}
	err = d.pool.QueryRow(ctx, `insert into breaches (key, opened_at, closed_at, doc) values (nullif($1, ''), $2, $3, $4)
		on conflict (key) do nothing returning id`, b.Key, b.Opened.UTC(), b.Closed, doc).Scan(&b.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, false, nil
	}
	return b, err == nil, err
}

// Breaches are all cases, the newest first.
func (d *DB) Breaches(ctx context.Context) ([]Breach, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select "+breachCols+" from breaches order by opened_at desc, id desc")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanBreach)
}

// ChangeBreach changes case id; an error of change leaves it as it is.
func (d *DB) ChangeBreach(ctx context.Context, id int64, change func(*Breach) error) (Breach, error) {
	if err := d.migrate(ctx); err != nil {
		return Breach{}, err
	}
	var b Breach
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "select "+breachCols+" from breaches where id = $1 for update", id)
		if err != nil {
			return err
		}
		b, err = pgx.CollectExactlyOneRow(rows, scanBreach)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoBreach
		}
		if err != nil {
			return err
		}
		if err := change(&b); err != nil {
			return err
		}
		doc, err := json.Marshal(b)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "update breaches set opened_at = $2, closed_at = $3, doc = $4 where id = $1", id, b.Opened.UTC(), b.Closed, doc)
		return err
	})
	return b, err
}

func (m *Memory) OpenBreach(_ context.Context, b Breach) (Breach, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b.Key != "" && slices.ContainsFunc(m.breaches, func(x Breach) bool { return x.Key == b.Key }) {
		return b, false, nil
	}
	m.ids++
	b.ID, b.Opened = m.ids, b.Opened.UTC()
	m.breaches = append(m.breaches, b)
	return b, true, nil
}

func (m *Memory) Breaches(context.Context) ([]Breach, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]Breach{}, m.breaches...)
	slices.SortFunc(out, func(a, b Breach) int {
		if c := b.Opened.Compare(a.Opened); c != 0 {
			return c
		}
		return int(b.ID - a.ID)
	})
	return out, nil
}

func (m *Memory) ChangeBreach(_ context.Context, id int64, change func(*Breach) error) (Breach, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.breaches, func(b Breach) bool { return b.ID == id })
	if i < 0 {
		return Breach{}, ErrNoBreach
	}
	b := m.breaches[i]
	if err := change(&b); err != nil {
		return Breach{}, err
	}
	m.breaches[i] = b
	return b, nil
}
