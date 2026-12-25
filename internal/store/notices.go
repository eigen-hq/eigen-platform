package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eigen-hq/eigen-platform/internal/webpush"
)

// NoticeBrowser is a phone or a browser a person connected: what waits for
// them reaches it while no page is open (E-1140).
type NoticeBrowser struct {
	ID       int64
	PersonID string
	// Name is what the person tells it by ("iPhone", "Chrome on Windows").
	Name string
	At   time.Time
	// LastAt is when something last went there.
	LastAt *time.Time
	webpush.Browser
}

// MaxNoticeBrowsers is how many a person connects.
const MaxNoticeBrowsers = 10

var (
	ErrNoNoticeBrowser = errors.New("no such browser")
	// ErrNoticeBrowsers is a person with MaxNoticeBrowsers.
	ErrNoticeBrowsers = errors.New("no more browsers can be connected")
)

// Heard is what a person knows of all that waits for them, and when they
// last had a word about it in the morning.
type Heard struct {
	// Items are the ids of what they saw or were told of, as far as it still
	// waits.
	Items []string
	// Morning is the day of the last word, as 2006-01-02 where the cell is.
	Morning string
}

const noticeBrowserCols = "id, person_id, name, created_at, last_at, endpoint, key, auth"

func scanNoticeBrowser(row pgx.CollectableRow) (NoticeBrowser, error) {
	var b NoticeBrowser
	err := row.Scan(&b.ID, &b.PersonID, &b.Name, &b.At, &b.LastAt, &b.Endpoint, &b.Key, &b.Auth)
	b.At = b.At.UTC()
	if b.LastAt != nil {
		t := b.LastAt.UTC()
		b.LastAt = &t
	}
	return b, err
}

// ConnectBrowser keeps b. A browser has one address at its push service, so
// one that connects again is the same one, whoever uses it now.
func (d *DB) ConnectBrowser(ctx context.Context, b NoticeBrowser) (NoticeBrowser, error) {
	if err := d.migrate(ctx); err != nil {
		return NoticeBrowser{}, err
	}
	var out NoticeBrowser
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(6, hashtext($1))", b.PersonID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, "select count(*) from notice_browsers where person_id = $1 and endpoint <> $2", b.PersonID, b.Endpoint).Scan(&n); err != nil {
			return err
		}
		if n >= MaxNoticeBrowsers {
			return fmt.Errorf("%w (%d)", ErrNoticeBrowsers, MaxNoticeBrowsers)
		}
		rows, err := tx.Query(ctx, `insert into notice_browsers (person_id, name, endpoint, key, auth) values ($1, $2, $3, $4, $5)
			on conflict (endpoint) do update set person_id = excluded.person_id, name = excluded.name, key = excluded.key, auth = excluded.auth
			returning `+noticeBrowserCols, b.PersonID, b.Name, b.Endpoint, b.Key, b.Auth)
		if err != nil {
			return err
		}
		out, err = pgx.CollectExactlyOneRow(rows, scanNoticeBrowser)
		return err
	})
	return out, err
}

// NoticeBrowsers are those of a person, of everyone with "", the oldest
// first.
func (d *DB) NoticeBrowsers(ctx context.Context, personID string) ([]NoticeBrowser, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select "+noticeBrowserCols+" from notice_browsers where $1 = '' or person_id = $1 order by id", personID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanNoticeBrowser)
}

// DisconnectBrowser forgets one of a person's.
func (d *DB) DisconnectBrowser(ctx context.Context, personID string, id int64) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	tag, err := d.pool.Exec(ctx, "delete from notice_browsers where id = $1 and person_id = $2", id, personID)
	if err == nil && tag.RowsAffected() == 0 {
		err = fmt.Errorf("%w: %d", ErrNoNoticeBrowser, id)
	}
	return err
}

// BrowserHeard notes that something went to a browser at a time.
func (d *DB) BrowserHeard(ctx context.Context, id int64, at time.Time) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, "update notice_browsers set last_at = $2 where id = $1", id, at.UTC())
	return err
}

// Heard is what each person knows of what waits for them, by their id.
func (d *DB) Heard(ctx context.Context) (map[string]Heard, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select person_id, items, coalesce(to_char(morning, 'YYYY-MM-DD'), '') from heard")
	if err != nil {
		return nil, err
	}
	out := map[string]Heard{}
	var id string
	var h Heard
	_, err = pgx.ForEachRow(rows, []any{&id, &h.Items, &h.Morning}, func() error {
		out[id] = Heard{Items: slices.Clone(h.Items), Morning: h.Morning}
		return nil
	})
	return out, err
}

// SetHeard keeps what a person knows now. Without a morning the last one
// stands.
func (d *DB) SetHeard(ctx context.Context, personID string, h Heard) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	if h.Items == nil {
		h.Items = []string{}
	}
	_, err := d.pool.Exec(ctx, `insert into heard (person_id, items, morning) values ($1, $2, nullif($3, '')::date)
		on conflict (person_id) do update set items = excluded.items, morning = coalesce(excluded.morning, heard.morning)`, personID, h.Items, h.Morning)
	return err
}

func (m *Memory) ConnectBrowser(_ context.Context, b NoticeBrowser) (NoticeBrowser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, n := slices.IndexFunc(m.browsers, func(o NoticeBrowser) bool { return o.Endpoint == b.Endpoint }), 0
	for _, o := range m.browsers {
		if o.PersonID == b.PersonID && o.Endpoint != b.Endpoint {
			n++
		}
	}
	if n >= MaxNoticeBrowsers {
		return NoticeBrowser{}, fmt.Errorf("%w (%d)", ErrNoticeBrowsers, MaxNoticeBrowsers)
	}
	if i >= 0 {
		b.ID, b.At, b.LastAt = m.browsers[i].ID, m.browsers[i].At, m.browsers[i].LastAt
		m.browsers[i] = b
		return b, nil
	}
	m.browser++
	b.ID, b.At = m.browser, time.Now().UTC()
	m.browsers = append(m.browsers, b)
	return b, nil
}

func (m *Memory) NoticeBrowsers(_ context.Context, personID string) ([]NoticeBrowser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []NoticeBrowser{}
	for _, b := range m.browsers {
		if personID == "" || b.PersonID == personID {
			out = append(out, b)
		}
	}
	return out, nil
}

func (m *Memory) DisconnectBrowser(_ context.Context, personID string, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.browsers)
	m.browsers = slices.DeleteFunc(m.browsers, func(b NoticeBrowser) bool { return b.ID == id && b.PersonID == personID })
	if len(m.browsers) == n {
		return fmt.Errorf("%w: %d", ErrNoNoticeBrowser, id)
	}
	return nil
}

func (m *Memory) BrowserHeard(_ context.Context, id int64, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.browsers {
		if m.browsers[i].ID == id {
			at = at.UTC()
			m.browsers[i].LastAt = &at
		}
	}
	return nil
}

func (m *Memory) Heard(context.Context) (map[string]Heard, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]Heard{}
	for id, h := range m.heard {
		out[id] = Heard{Items: slices.Clone(h.Items), Morning: h.Morning}
	}
	return out, nil
}

func (m *Memory) SetHeard(_ context.Context, personID string, h Heard) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.heard == nil {
		m.heard = map[string]Heard{}
	}
	if h.Morning == "" {
		h.Morning = m.heard[personID].Morning
	}
	m.heard[personID] = Heard{Items: slices.Clone(h.Items), Morning: h.Morning}
	return nil
}
