package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// ContextEntry is a piece of knowledge a person shares with the cell's
// people and the agents working for them (E-147): a text, a link to where
// the rest lives, or both. Readers name who may read it besides its owner:
// ReadersAll or Group(name).
type ContextEntry struct {
	ID    int64  `json:"id,string"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	Ref   string `json:"ref,omitempty"`
	// App is the app it is about, empty for the whole cell.
	App string `json:"app,omitempty"`
	// AppTitle is what people call that app; the API sets it per call.
	AppTitle string `json:"appTitle,omitempty"`
	Owner    string `json:"owner"`
	// OwnerName is what people call the owner; the API sets it per call.
	OwnerName string `json:"ownerName,omitempty"`
	// OwnerID is the owner's account id, which no later account of the
	// same name gets.
	OwnerID string `json:"-"`
	// Mine is whether the caller owns it; the API sets it per call.
	Mine    bool     `json:"mine"`
	Readers []string `json:"readers"`
	// Names are the usernames of the persons among the readers; the API
	// sets them per call.
	Names     map[string]string `json:"names,omitempty"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
	// ReviewBy is the day, as 2006-01-02, its owner looks at it again;
	// empty for none (E-225).
	ReviewBy string `json:"reviewBy,omitempty"`
	// Snippet is where the body matched a search, as plain text.
	Snippet string `json:"snippet,omitempty"`
	// Similar is whether a search found it by its meaning: it does not hold
	// the words searched for, or only by chance those of a question (E-482).
	Similar bool `json:"similar,omitempty"`
	// Far is how far in meaning it is from a search by Meaning: the less the
	// nearer, 2 at most and where the model has not read it.
	Far float64 `json:"-"`
	// ExternalID is the id the app App gave an entry it wrote itself, empty
	// for a person's entry (E-239). Only that app changes it.
	ExternalID string `json:"externalId,omitempty"`
	// Kind is what an app's entry is: document, ticket, person or company.
	Kind string `json:"kind,omitempty"`
	// Refs are the ids of the app's other entries an app's entry names. They
	// stay in the index: one may name an entry its reader may not read
	// (E-466); readers get links instead.
	Refs []string `json:"-"`
	// Version is what the app calls this state of an entry it wrote, which
	// it reads back to see what changed (E-480).
	Version string `json:"-"`
}

// ReadersAll stands for every person of the cell.
const ReadersAll = "*"

// ReadersCheck, among an app's entry's readers, makes the app say at each
// read whether the person may read it (E-241); the other readers bound who
// is asked. No person's or app's reader is written so.
const ReadersCheck = "check"

// AppReader is the reader of what the platform read from an app (E-920):
// whoever may open the app when they ask.
func AppReader(app string) string { return "app:" + app }

// Group names a group's members as readers.
func Group(name string) string { return "group:" + name }

// ContextQuery picks the entries a reader sees: those whose readers share
// one of Principals (ReadersAll and the reader's groups), or that the
// account User owns. Text, if set, must match title or body, words also as
// prefixes; App, if set, picks one app's entries, Apps, if not nil, only
// those of the apps it lists ("" is the cell), Owners, if not nil, only
// those these accounts own, Closed leaves out what these apps wrote, whoever
// may read it. ID picks one entry, IDs, if not nil, only
// these. NoBody leaves the bodies out. Meaning, if set, also finds what is
// near in meaning, after what matches Text (E-482). Lang, if set, leaves out
// the platform's guide in every other language (E-1620), unless ID asks for it.
type ContextQuery struct {
	Text       string
	App        string
	Apps       []string
	Owners     []string
	Principals []string
	User       string
	Closed     []string
	ID         int64
	IDs        []int64
	NoBody     bool
	Meaning    *Meaning
	Lang       string
	Limit      int
}

// GuideLang is the language a page of the platform's guide is in: a German
// one goes by de/<name>, an English one by its name alone.
func GuideLang(e ContextEntry) string {
	if lang, _, ok := strings.Cut(e.ExternalID, "/"); ok {
		return lang
	}
	return "en"
}

// ErrNoEntry is an entry that is not there, or not the caller's.
var ErrNoEntry = errors.New("no such entry")

// ErrStaleEntry is a change to an entry that changed since it was read.
var ErrStaleEntry = errors.New("the entry changed since it was read")

// entryCols are an entry's columns outside a search, which fills the last three.
const entryCols = "id, title, body, " + entryRest + ", '', false, 0::float8"

const entryRest = "ref, app, owner, owner_id, readers, created_at, updated_at, coalesce(to_char(review_by, 'YYYY-MM-DD'), ''), external_id, kind, refs"

func scanEntry(row pgx.CollectableRow) (ContextEntry, error) {
	var e ContextEntry
	err := row.Scan(&e.ID, &e.Title, &e.Body, &e.Ref, &e.App, &e.Owner, &e.OwnerID, &e.Readers, &e.CreatedAt, &e.UpdatedAt, &e.ReviewBy, &e.ExternalID, &e.Kind, &e.Refs, &e.Snippet, &e.Similar, &e.Far)
	return e, err
}

// ctxQuery is the text as a web search (words, "phrases", or, -word) whose
// words also match as prefixes, so backup finds backups.
const ctxQuery = `regexp_replace(websearch_to_tsquery('simple', @text)::text, '''(?:[^'']|'''')*''', '\&:*', 'g')::tsquery`

// titleNamed is how much of an entry's title the search names, from half of it
// and two words on, or all of it: "how do I connect my own assistant" asks for
// "Connect your own assistant" (E-1286). A long text holds the same words more
// often than the page about them, which is all ts_rank counts.
const titleNamed = `coalesce((select case when named = words or named >= 2 and 2 * named >= words then named::float8 / words else 0 end from (
			select count(*) as words, count(*) filter (where exists (
				select from unnest(tsvector_to_array(to_tsvector('simple', @text))) q where q = t or length(q) > 3 and starts_with(t, q))) as named
			from unnest(tsvector_to_array(to_tsvector('simple', regexp_replace(title, '^(Guide|Anleitung): ', '')))) t) of_title where words > 0), 0)`

// readable is what of the entries a query may tell anything of: who may
// read one is decided here alone, also for what is near in meaning or
// holds the words as parts of longer ones.
const readable = `(readers && @principals::text[] or owner_id = @user)
		and not (external_id <> '' and app = any(coalesce(@closed::text[], '{}')))
		and (@apps::text[] is null or app = any(@apps))
		and (@app = '' or app = @app)
		and (@id::bigint = 0 or id = @id)
		and (@owners::text[] is null or owner_id = any(@owners))
		and (@ids::bigint[] is null or id = any(@ids))
		and (@lang = '' or @id <> 0 or kind <> 'guide' or app <> '' or @lang = case when external_id like '%/%' then split_part(external_id, '/', 1) else 'en' end)`

// ContextEntries are the entries q picks, best match first, newest first
// without Text.
func (d *DB) ContextEntries(ctx context.Context, q ContextQuery) ([]ContextEntry, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	args := pgx.NamedArgs{"text": q.Text, "principals": q.Principals, "user": q.User, "closed": q.Closed, "apps": q.Apps, "app": q.App,
		"id": q.ID, "owners": q.Owners, "ids": q.IDs, "nobody": q.NoBody, "lang": q.Lang, "limit": q.Limit}
	typed, stems, in, must := []string{}, []string{}, []string{}, []bool{}
	for _, p := range q.parts() {
		typed, stems, in, must = append(typed, p.word), append(stems, p.stem), append(in, p.in), append(must, p.must)
	}
	args["words"], args["stems"], args["parts"], args["must"] = typed, stems, in, must
	with, from, match, order, snippet, similar, far := "", "", "true", "", "''", "false", "0::float8"
	if q.Text != "" {
		with, from = heldParts, heldJoin
		match = `id in (select id from context_entries where search @@ ` + ctxQuery + ` union all select entry from held) and (kind <> 'reference' or ` + wordsMatch + ` or held.whole)`
		similar, far = "not "+wordsMatch+" and not "+wholeMatch, "coalesce(1 / (1 + held.says), 0)"
		snippet = `case when ` + wordsMatch + ` then ` + headline(ctxQuery) + ` else ` + headline("coalesce("+partsQuery+", "+ctxQuery+")") + ` end`
		order = `case when ` + wordsMatch + ` or held.whole and held.starts then 0 when held.whole then 1 else 2 end,
			case when ` + wordsMatch + ` or held.whole then ` + titleNamed + ` else 0 end desc, case when ` + wordsMatch + ` then ts_rank(search, ` + ctxQuery + `) else 0 end desc, held.says desc nulls last, `
	}
	if m := q.Meaning; m != nil {
		args["vector"], args["model"], args["within"], args["beside"] = m.Vector, m.Model, m.Within, m.Beside
		args["numbers"], args["guide"], args["question"] = numbers(q.Text), m.Guide, isQuestion(q.Text)
		with, from, far, match = heldParts, heldJoin+" "+nearby, "coalesce("+farMatch+", 2)", nearMatch
		similar = "not " + wordsFirst + " and not " + wholeMatch + " and not " + numberMatch
		snippet = `case when ` + similar + ` then coalesce(substr(body, near.at, near.len), '') else ` + snippet + ` end`
		// What holds the words comes first, then what holds them as parts of
		// longer ones, then what holds a number of the search, then the
		// nearest: INV-2041 never loses to something like it. How often words
		// stand in an entry that lacks some says nothing: Postgres ranks it by
		// those it has, and a long text has every "to" and "do".
		order = `case when ` + wordsFirst + ` or held.whole and held.starts then 0 when held.whole then 1 when ` + numberMatch + ` then 2 else 3 end,
			case when ` + wordsFirst + ` or held.whole then ` + titleNamed + ` else 0 end desc, case when ` + wordsFirst + ` then ts_rank(search, ` + ctxQuery + `) else 0 end desc, case when held.whole and not ` + wordsFirst + ` then held.says end desc nulls last, ` + farMatch + `, `
	}
	rows, err := d.pool.Query(ctx, with+" select id, title, case when @nobody then '' else body end, "+entryRest+", "+snippet+", "+similar+", "+far+`
		from context_entries `+from+`
		where `+readable+`
		and `+match+`
		order by `+order+`id desc
		limit @limit`, args)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEntry)
}

// AddContextEntry adds e as its owner's.
func (d *DB) AddContextEntry(ctx context.Context, e ContextEntry) (ContextEntry, error) {
	var out ContextEntry
	err := d.written(ctx, func(tx pgx.Tx) ([]int64, error) {
		rows, err := tx.Query(ctx, `insert into context_entries (title, body, ref, app, owner, owner_id, readers, review_by)
			values ($1, $2, $3, $4, $5, $6, $7, nullif($8, '')::date) returning `+entryCols, e.Title, e.Body, e.Ref, e.App, e.Owner, e.OwnerID, e.Readers, e.ReviewBy)
		if err != nil {
			return nil, err
		}
		out, err = pgx.CollectExactlyOneRow(rows, scanEntry)
		return []int64{out.ID}, err
	})
	return out, err
}

// PutAppEntries writes what the app app sends (E-239): es by their
// ExternalID, new or replacing the app's entry of that id, and deletes the
// app's entries of the ids in gone; all or nothing.
func (d *DB) PutAppEntries(ctx context.Context, app string, es []ContextEntry, gone []string) (int64, error) {
	var n int64
	err := d.written(ctx, func(tx pgx.Tx) ([]int64, error) {
		ids := make([]int64, 0, len(es))
		for _, e := range es {
			var id int64
			if err := tx.QueryRow(ctx, `insert into context_entries (title, body, ref, app, owner, owner_id, readers, external_id, kind, refs, version)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, coalesce($10::text[], '{}'), $11)
				on conflict (app, external_id) where external_id <> '' do update set title = excluded.title, body = excluded.body, ref = excluded.ref,
				owner = excluded.owner, owner_id = excluded.owner_id, readers = excluded.readers, kind = excluded.kind, refs = excluded.refs, version = excluded.version,
				embedded = case when context_entries.title = excluded.title and context_entries.body = excluded.body then context_entries.embedded else '' end,
				updated_at = greatest(now(), context_entries.updated_at + interval '1 microsecond') returning id`,
				e.Title, e.Body, e.Ref, app, e.Owner, e.OwnerID, e.Readers, e.ExternalID, e.Kind, e.Refs, e.Version).Scan(&id); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		tag, err := tx.Exec(ctx, "delete from context_entries where app = $1 and external_id <> '' and external_id = any($2)", app, gone)
		n = tag.RowsAffected()
		return ids, err
	})
	return n, err
}

// DropAppEntries deletes what apps wrote that are not among keep: an app
// that is gone or writes no more takes its entries and its report along.
func (d *DB) DropAppEntries(ctx context.Context, keep []string) (int64, error) {
	if err := d.migrate(ctx); err != nil {
		return 0, err
	}
	if _, err := d.pool.Exec(ctx, "delete from context_apps where not app = any(coalesce($1::text[], '{}'))", keep); err != nil {
		return 0, err
	}
	tag, err := d.pool.Exec(ctx, "delete from context_entries where external_id <> '' and not app = any(coalesce($1::text[], '{}'))", keep)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), d.forget(ctx)
}

// UpdateContextEntry replaces what entry e.ID says and who reads it, if
// the account e.OwnerID owns it and it was last changed at e.UpdatedAt.
func (d *DB) UpdateContextEntry(ctx context.Context, e ContextEntry) (ContextEntry, error) {
	var out ContextEntry
	err := d.written(ctx, func(tx pgx.Tx) ([]int64, error) {
		rows, err := tx.Query(ctx, `update context_entries set title = $3, body = $4, ref = $5, app = $6, readers = $7, owner = $8, review_by = nullif($11, '')::date,
		embedded = case when title = $3 and body = $4 then embedded else '' end,
		-- The version moves on, also when the clock repeats or goes back.
		updated_at = greatest(now(), updated_at + interval '1 microsecond')
		-- pgx sends microseconds: a finer version ($10 false) is none the database gave.
		where id = $1 and owner_id = $2 and external_id = '' and updated_at = $9 and $10 returning `+entryCols,
			e.ID, e.OwnerID, e.Title, e.Body, e.Ref, e.App, e.Readers, e.Owner, e.UpdatedAt, e.UpdatedAt.Nanosecond()%1000 == 0, e.ReviewBy)
		if err != nil {
			return nil, err
		}
		out, err = pgx.CollectExactlyOneRow(rows, scanEntry)
		return []int64{e.ID}, err
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	var owned bool
	if err := d.pool.QueryRow(ctx, "select exists (select 1 from context_entries where id = $1 and owner_id = $2 and external_id = '')", e.ID, e.OwnerID).Scan(&owned); err != nil {
		return ContextEntry{}, err
	}
	if owned {
		return ContextEntry{}, fmt.Errorf("%w: %d", ErrStaleEntry, e.ID)
	}
	return ContextEntry{}, fmt.Errorf("%w: %d of %s", ErrNoEntry, e.ID, e.OwnerID)
}

// DeleteContextEntry deletes entry id, if the account owner owns it.
func (d *DB) DeleteContextEntry(ctx context.Context, id int64, owner string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	tag, err := d.pool.Exec(ctx, "delete from context_entries where id = $1 and owner_id = $2 and external_id = ''", id, owner)
	if err == nil && tag.RowsAffected() == 0 {
		err = fmt.Errorf("%w: %d of %s", ErrNoEntry, id, owner)
	}
	return err
}

// words splits s as the search does: lowercase runs of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// ponytail: the double matches every query word as a prefix of a word in
// title or body or as a part of one, counts the words of a question all
// alike and knows no or, phrases or ranking; the contract test asks no more
// of it.
func (m *Memory) ContextEntries(_ context.Context, q ContextQuery) ([]ContextEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []ContextEntry{}
	for _, e := range slices.Backward(m.entries) {
		seen := e.OwnerID == q.User || slices.ContainsFunc(e.Readers, func(r string) bool { return slices.Contains(q.Principals, r) })
		if !seen || (e.ExternalID != "" && slices.Contains(q.Closed, e.App)) || (q.Apps != nil && !slices.Contains(q.Apps, e.App)) || (q.Owners != nil && !slices.Contains(q.Owners, e.OwnerID)) || (q.App != "" && e.App != q.App) || (q.ID != 0 && e.ID != q.ID) || (q.IDs != nil && !slices.Contains(q.IDs, e.ID)) || (q.Lang != "" && q.ID == 0 && e.Kind == "guide" && e.App == "" && GuideLang(e) != q.Lang) {
			continue
		}
		holds := func(text string) bool {
			have := words(text)
			return all(words(q.Text), func(w string) bool {
				return slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, w) })
			})
		}
		parts, held, lacks := q.parts(), 0, e.Kind == "reference"
		for _, p := range parts {
			text := plain(e.Title + " " + e.Body)
			if p.must && strings.Contains(text, p.stem) || slices.ContainsFunc(words(text), regexp.MustCompile(p.in).MatchString) {
				held++
			} else {
				lacks = lacks || p.must
			}
		}
		e.Similar = !holds(e.Title+" "+e.Body) && (held == 0 || held < len(parts)) || q.Text == "" && q.Meaning != nil
		far, ok := m.near(e, q.Meaning)
		if q.Meaning == nil && e.Similar && held > 0 && !lacks {
			far, ok = 1/float64(1+held), true
		}
		if e.Similar && !ok {
			continue
		}
		e.Far = min(far, 2)
		e.Similar = e.Similar || q.Meaning != nil && isQuestion(q.Text) && (e.Far < 2 || e.Kind == "reference") && !holds(e.Title)
		e.Readers = slices.Clone(e.Readers)
		if q.NoBody {
			e.Body = ""
		}
		out = append(out, e)
		if len(out) == q.Limit && q.Meaning == nil && q.Text == "" {
			break
		}
	}
	slices.SortStableFunc(out, func(a, b ContextEntry) int {
		if a.Similar != b.Similar {
			if a.Similar {
				return 1
			}
			return -1
		}
		return cmp.Compare(a.Far, b.Far)
	})
	if q.Limit > 0 {
		out = out[:min(len(out), q.Limit)]
	}
	return out, nil
}

func all[T any](s []T, f func(T) bool) bool {
	return !slices.ContainsFunc(s, func(v T) bool { return !f(v) })
}

func (m *Memory) AddContextEntry(_ context.Context, e ContextEntry) (ContextEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ids++
	e.ID, e.CreatedAt, e.UpdatedAt, e.Snippet = m.ids, time.Now().UTC(), time.Now().UTC(), ""
	e.Readers = slices.Clone(e.Readers)
	m.entries = append(m.entries, e)
	return e, nil
}

func (m *Memory) entry(id int64, owner string) (int, error) {
	i := slices.IndexFunc(m.entries, func(e ContextEntry) bool { return e.ID == id && e.OwnerID == owner && e.ExternalID == "" })
	if i < 0 {
		return 0, fmt.Errorf("%w: %d of %s", ErrNoEntry, id, owner)
	}
	return i, nil
}

func (m *Memory) UpdateContextEntry(_ context.Context, e ContextEntry) (ContextEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, err := m.entry(e.ID, e.OwnerID)
	if err != nil {
		return ContextEntry{}, err
	}
	old := m.entries[i]
	if !old.UpdatedAt.Equal(e.UpdatedAt) {
		return ContextEntry{}, fmt.Errorf("%w: %d", ErrStaleEntry, e.ID)
	}
	e.CreatedAt, e.UpdatedAt, e.Snippet, e.Readers = old.CreatedAt, later(old.UpdatedAt), "", slices.Clone(e.Readers)
	m.entries[i] = e
	return e, nil
}

// later is now, or just after t if the clock repeats or went back.
func later(t time.Time) time.Time {
	now := time.Now().UTC()
	if now.After(t) {
		return now
	}
	return t.Add(time.Microsecond)
}

func (m *Memory) DeleteContextEntry(_ context.Context, id int64, owner string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i, err := m.entry(id, owner)
	if err != nil {
		return err
	}
	m.entries = slices.Delete(m.entries, i, i+1)
	return nil
}

func (m *Memory) PutAppEntries(_ context.Context, app string, es []ContextEntry, gone []string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range es {
		e.App, e.Snippet, e.Readers, e.Refs = app, "", slices.Clone(e.Readers), slices.Clone(e.Refs)
		i := slices.IndexFunc(m.entries, func(o ContextEntry) bool { return o.App == app && o.ExternalID == e.ExternalID })
		if i < 0 {
			m.ids++
			e.ID, e.CreatedAt, e.UpdatedAt = m.ids, time.Now().UTC(), time.Now().UTC()
			m.entries = append(m.entries, e)
			continue
		}
		e.ID, e.CreatedAt, e.UpdatedAt = m.entries[i].ID, m.entries[i].CreatedAt, later(m.entries[i].UpdatedAt)
		m.entries[i] = e
	}
	n := len(m.entries)
	m.entries = slices.DeleteFunc(m.entries, func(e ContextEntry) bool {
		return e.App == app && e.ExternalID != "" && slices.Contains(gone, e.ExternalID)
	})
	return int64(n - len(m.entries)), nil
}

func (m *Memory) DropAppEntries(_ context.Context, keep []string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.entries)
	m.entries = slices.DeleteFunc(m.entries, func(e ContextEntry) bool { return e.ExternalID != "" && !slices.Contains(keep, e.App) })
	maps.DeleteFunc(m.writers, func(app string, _ AppWriting) bool { return !slices.Contains(keep, app) })
	return int64(n - len(m.entries)), nil
}
