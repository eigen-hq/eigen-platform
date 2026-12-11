package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The states of a find in the quarantine (E-471).
const (
	// FindHeld: nobody decided yet; the content stays stopped.
	FindHeld = "held"
	// FindReleased: exactly this content passes from now on.
	FindReleased = "released"
	// FindDeleted: the copy is gone, and the content stays stopped.
	FindDeleted = "deleted"
)

// Quarantined is malware the scanner found in a file or a mail, and what an
// admin decided about it.
type Quarantined struct {
	ID string `json:"id"`
	// App is the app whose file it is; empty for mail, and when no app of
	// the cell had the address that asked.
	App string `json:"app,omitempty"`
	cell.ScanFind
	State string `json:"state"`
	By    string `json:"by,omitempty"`
	// Decided is when By decided.
	Decided *time.Time `json:"decided,omitempty"`
	// At is when it was first found, Last when last, Times how often the
	// same content came again at the same place.
	At    time.Time `json:"at"`
	Last  time.Time `json:"last"`
	Times int       `json:"times"`
	// Kept: the copy is there.
	Kept bool `json:"kept"`
}

// hashes are the contents the find is about, each once.
func (q *Quarantined) hashes() []string {
	var out []string
	for _, f := range q.Files {
		out = append(out, f.SHA256)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ErrNoFind is a find the quarantine does not hold (any more).
var ErrNoFind = errors.New("no such find")

// How long copies and finds stay. A release stays for good: its content
// would be stopped again without it.
const (
	copyFor = 30 * 24 * time.Hour
	findFor = 90 * 24 * time.Hour
)

// pieceSize is how much of a copy a row holds, and the API at once.
const pieceSize = 1 << 20

// scramble makes a copy unreadable for what might run it or stop a backup
// over it, and readable again: it hides it from no one.
func scramble(p []byte) {
	for i := range p {
		p[i] ^= 0x5a
	}
}

const findColumns = `id, app, find, state, decided_by, decided_at, at, last, times, exists (select from quarantine_pieces p where p.id = quarantine.id)`

func scanFind(row pgx.CollectableRow) (Quarantined, error) {
	var q Quarantined
	err := row.Scan(&q.ID, &q.App, &q.ScanFind, &q.State, &q.By, &q.Decided, &q.At, &q.Last, &q.Times, &q.Kept)
	return q, err
}

// Hold keeps find q with its content (nil for none) while all copies stay
// within room bytes: the oldest go first. It returns the find as it is now:
// released, when an admin released all its contents, and an earlier one,
// when the same content came to the same place before.
func (d *DB) Hold(ctx context.Context, q Quarantined, content io.Reader, room int64) (Quarantined, error) {
	if err := d.migrate(ctx); err != nil {
		return q, err
	}
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(4, 0)"); err != nil {
			return err
		}
		h := q.hashes()
		var released int
		if err := tx.QueryRow(ctx, "select count(distinct h) from quarantine, unnest(hashes) h where state = 'released' and h = any($1)", h).Scan(&released); err != nil {
			return err
		}
		if released == len(h) {
			q.State = FindReleased
			return nil
		}
		// A sync client tries a refused file again and again; a mail is
		// another mail each time.
		if q.Kind == cell.ScanFile {
			rows, err := tx.Query(ctx, `update quarantine set last = now(), times = times + 1 where id = (select id from quarantine
				where app = $1 and find->>'path' is not distinct from nullif($2, '') and hashes = $3 and state <> 'released' order by at desc limit 1) returning `+findColumns, q.App, q.Path, h)
			if err != nil {
				return err
			}
			again, err := pgx.CollectExactlyOneRow(rows, scanFind)
			if err == nil {
				q = again
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `insert into quarantine (id, app, find, hashes, size) values ($1, $2, $3, $4, $5) returning state, at, last, times`,
			q.ID, q.App, q.ScanFind, h, q.Size).Scan(&q.State, &q.At, &q.Last, &q.Times); err != nil {
			return err
		}
		if content == nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `delete from quarantine_pieces where id in (select id from (select id, sum(size) over (order by at desc, id) as total
			from quarantine where id <> $2 and exists (select from quarantine_pieces p where p.id = quarantine.id)) x where total > $1)`, room-q.Size, q.ID); err != nil {
			return err
		}
		for n, buf := 0, make([]byte, pieceSize); ; n++ {
			k, err := io.ReadFull(content, buf)
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				return err
			}
			if k == 0 {
				q.Kept = n > 0
				return nil
			}
			scramble(buf[:k])
			if _, err := tx.Exec(ctx, "insert into quarantine_pieces (id, n, data) values ($1, $2, $3)", q.ID, n, buf[:k]); err != nil {
				return err
			}
		}
	})
	return q, err
}

// Quarantine are the finds, the latest first.
func (d *DB) Quarantine(ctx context.Context) ([]Quarantined, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	// ponytail: the last 500, no pages; a cell that finds more has another problem.
	rows, err := d.pool.Query(ctx, "select "+findColumns+" from quarantine order by last desc, id limit 500")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanFind)
}

// Quarantined is the find id, or ErrNoFind.
func (d *DB) Quarantined(ctx context.Context, id string) (Quarantined, error) {
	if err := d.migrate(ctx); err != nil {
		return Quarantined{}, err
	}
	rows, err := d.pool.Query(ctx, "select "+findColumns+" from quarantine where id = $1", id)
	if err != nil {
		return Quarantined{}, err
	}
	q, err := pgx.CollectExactlyOneRow(rows, scanFind)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNoFind
	}
	return q, err
}

// FindCopy writes the copy of the find id to w.
func (d *DB) FindCopy(ctx context.Context, id string, w io.Writer) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	for n := 0; ; n++ {
		var data []byte
		err := d.pool.QueryRow(ctx, "select data from quarantine_pieces where id = $1 and n = $2", id, n).Scan(&data)
		if errors.Is(err, pgx.ErrNoRows) {
			if n == 0 {
				return ErrNoFind
			}
			return nil
		}
		if err != nil {
			return err
		}
		scramble(data)
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
}

// Decide records by's decision about the find id. drop also lets go of the
// copy, as a deletion always does. As a release is for the content, it
// counts for each held file that is the same, and taking one back takes back
// every other that would still let the content through.
func (d *DB) Decide(ctx context.Context, id, state, by string, drop bool) (Quarantined, error) {
	if err := d.migrate(ctx); err != nil {
		return Quarantined{}, err
	}
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `with this as (select state, hashes from quarantine where id = $1)
			update quarantine q set state = $2, decided_by = $3, decided_at = now() from this where q.id = $1
				or $2 = 'released' and q.state = 'held' and q.find->>'kind' = 'file' and q.hashes <@ this.hashes
				or $2 = 'deleted' and q.state = 'released' and this.state = 'released' and q.hashes && this.hashes returning q.id`, id, state, by)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err == nil && len(ids) == 0 {
			err = ErrNoFind
		}
		if err != nil || !drop && state != FindDeleted {
			return err
		}
		if state != FindDeleted {
			ids = []string{id}
		}
		_, err = tx.Exec(ctx, "delete from quarantine_pieces where id = any($1)", ids)
		return err
	})
	if err != nil {
		return Quarantined{}, err
	}
	return d.Quarantined(ctx, id)
}

// PruneQuarantine lets go of the copies and finds whose time is over; the
// API runs it every hour.
func (d *DB) PruneQuarantine(ctx context.Context) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, fmt.Sprintf(`with old as (delete from quarantine where state <> 'released' and last < now() - make_interval(secs => %d))
		delete from quarantine_pieces where id in (select id from quarantine where at < now() - make_interval(secs => %d))`, int(findFor.Seconds()), int(copyFor.Seconds())))
	return err
}

type memFind struct {
	Quarantined
	copy []byte
}

func (f memFind) view() Quarantined {
	f.Kept = f.copy != nil
	return f.Quarantined
}

func (m *Memory) Hold(_ context.Context, q Quarantined, content io.Reader, room int64) (Quarantined, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := q.hashes()
	released := map[string]bool{}
	for _, f := range m.finds {
		if f.State == FindReleased {
			for _, x := range f.hashes() {
				released[x] = true
			}
		}
	}
	if !slices.ContainsFunc(h, func(x string) bool { return !released[x] }) {
		q.State = FindReleased
		return q, nil
	}
	now := time.Now().UTC()
	for i := range m.finds {
		if f := &m.finds[i]; q.Kind == cell.ScanFile && f.Kind == q.Kind && f.App == q.App && f.Path == q.Path && f.State != FindReleased && slices.Equal(f.hashes(), h) {
			f.Last, f.Times = now, f.Times+1
			return f.view(), nil
		}
	}
	q.State, q.At, q.Last, q.Times = FindHeld, now, now, 1
	f := memFind{Quarantined: q}
	if content != nil {
		var err error
		if f.copy, err = io.ReadAll(content); err != nil {
			return q, err
		}
		left := room - q.Size
		for i := range m.finds {
			if n := int64(len(m.finds[i].copy)); n > left {
				m.finds[i].copy, left = nil, 0
			} else {
				left -= n
			}
		}
	}
	m.finds = slices.Insert(m.finds, 0, f)
	return f.view(), nil
}

func (m *Memory) Quarantine(context.Context) ([]Quarantined, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Quarantined{}
	for _, f := range m.finds {
		out = append(out, f.view())
	}
	return out, nil
}

func (m *Memory) find1(id string) *memFind {
	if i := slices.IndexFunc(m.finds, func(f memFind) bool { return f.ID == id }); i >= 0 {
		return &m.finds[i]
	}
	return nil
}

func (m *Memory) Quarantined(_ context.Context, id string) (Quarantined, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if f := m.find1(id); f != nil {
		return f.view(), nil
	}
	return Quarantined{}, ErrNoFind
}

func (m *Memory) FindCopy(_ context.Context, id string, w io.Writer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.find1(id)
	if f == nil || f.copy == nil {
		return ErrNoFind
	}
	_, err := w.Write(f.copy)
	return err
}

func (m *Memory) Decide(_ context.Context, id, state, by string, drop bool) (Quarantined, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.find1(id)
	if f == nil {
		return Quarantined{}, ErrNoFind
	}
	now := time.Now().UTC()
	was, h := f.State, f.hashes()
	shared := func(x string) bool { return slices.Contains(h, x) }
	for i := range m.finds {
		o := &m.finds[i]
		if o != f && (state != FindReleased || o.State != FindHeld || o.Kind != cell.ScanFile || slices.ContainsFunc(o.hashes(), func(x string) bool { return !shared(x) })) &&
			(state != FindDeleted || o.State != FindReleased || was != FindReleased || !slices.ContainsFunc(o.hashes(), shared)) {
			continue
		}
		o.State, o.By, o.Decided = state, by, &now
		if state == FindDeleted || o == f && drop {
			o.copy = nil
		}
	}
	return f.view(), nil
}
