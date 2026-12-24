package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Search by meaning (E-482): every entry has a vector per passage of its
// text, made by one model, beside its full text. The vectors go with the
// entry, and who may find it stays ContextEntries' one question.

// Meaning is what a search looks near to.
type Meaning struct {
	// Model made Vector: an entry whose vectors are another model's, or of
	// a text it no longer holds, is not near to anything.
	Model  string
	Vector string // as Vector writes it
	// Within is the cosine distance up to which an entry is near.
	Within float64
	// Guide is how much farther than they are the platform's own pages
	// count: between two as near, what the company wrote comes first.
	Guide float64
	// Beyond is how much farther than the nearest a fourth entry may be, for
	// Nearest.
	Beyond float64
	// Beside is an entry Vector is of: what may belong to it leaves out
	// itself, what a person took apart from it and the platform's own pages.
	Beside int64
}

// Vector writes v as the database reads it.
func Vector(v []float32) string {
	b := []byte{'['}
	for i, x := range v {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendFloat(b, float64(x), 'g', 6, 32)
	}
	return string(append(b, ']'))
}

// Nearest keeps of what q found by meaning the first three, and more only
// about as near as the nearest: the vaguely near fill a list and answer
// nothing. It is for what the reader is allowed to read, after every check,
// so what they may not read changes nothing of what they see. An entry at 2
// has the words of a question by chance and no model ever reads it.
func (q ContextQuery) Nearest(es []ContextEntry) []ContextEntry {
	m := q.Meaning
	if m == nil {
		return q.closest(es)
	}
	nearest, similar := math.Inf(1), 0
	for _, e := range es {
		nearest = min(nearest, e.Far)
	}
	return slices.DeleteFunc(es, func(e ContextEntry) bool {
		if e.Similar {
			similar++
		}
		return e.Similar && (e.Far >= 2 || similar > 3 && e.Far > nearest+m.Beyond)
	})
}

// The parts of ContextEntries' query with a Meaning: its nearest passage
// per entry, what it is compared beside, the numbers in the search, how much
// farther the platform's pages count and whether the search is a question.
// ponytail: every passage of what the caller reads is compared, which is
// exact and tells nothing of other entries; an index (HNSW) when a cell
// holds 100,000s of passages.
const (
	nearby = `left join lateral (
			select v.at, v.len, v.embedding <=> @vector::text::halfvec as far from context_vectors v
			where v.entry_id = context_entries.id and context_entries.embedded = @model
			order by far limit 1) near on true`
	wordsMatch  = `(@text <> '' and search @@ ` + ctxQuery + `)`
	farMatch    = `(near.far + case when app = '' and external_id <> '' then @guide::float8 else 0 end)`
	numberMatch = `search @@ any(array(select phraseto_tsquery('simple', n) from unnest(@numbers::text[]) n))`
	// wordsFirst is an entry that holds what was searched for. That it holds
	// every word of a question is chance in a long text, so there the
	// nearest comes first, once a model has read it, unless the title has
	// them all: then the question is the title. The API's reference, which
	// no model reads, has most words of most questions.
	wordsFirst = `(` + wordsMatch + ` and (not @question or near.far is null and ` + unread + ` or to_tsvector('simple', title) @@ ` + ctxQuery + `))`
	nearMatch  = `(` + wordsMatch + ` or ` + wholeMatch + ` or ` + numberMatch + ` or near.far <= @within)
		and (@beside::bigint = 0 or id <> @beside and not (app = '' and external_id <> '')
			and not exists (select 1 from context_links r where r.kind = 'removed' and r.from_id = least(id, @beside) and r.to_id = greatest(id, @beside)))`
)

// isQuestion tells a search asked in words from one for words: a title, a
// name.
func isQuestion(text string) bool { return len(strings.Fields(text)) > 3 }

var year = regexp.MustCompile(`^(19|20)\d\d$`)

// numbers are the words of text that name one thing: an invoice, a ticket, a
// date. A year or a number below 100 stands in too many entries for that.
func numbers(text string) []string {
	out := []string{}
	for _, w := range strings.Fields(text) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
		digits := 0
		for _, r := range w {
			if unicode.IsNumber(r) {
				digits++
			}
		}
		if digits > 2 && !year.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}

// Passage is a stretch of an entry's body, in characters from 1, and what
// a model reads of it: the title goes along, since a passage alone often
// does not say what it is about.
type Passage struct {
	At, Len int
	Text    string
}

// maxPassage is the most bytes of the body in one passage. One of about
// 300 tokens finds best (E-482), and with a title of 200 characters even
// a text of one token per byte stays under the 2048 tokens a model reads.
const maxPassage = 1200

// Passages cuts an entry's body at the ends of paragraphs, else of lines,
// sentences or words. An entry without a body is its title.
func Passages(title, body string) []Passage {
	out := []Passage{}
	at := 1
	for rest := body; rest != "" || len(out) == 0; {
		n := len(rest)
		if n > maxPassage {
			n = maxPassage
			for !isStart(rest[n]) {
				n--
			}
			for _, end := range []string{"\n\n", "\n", ". ", " "} {
				// Not in the first half: a short passage says little.
				if i := strings.LastIndex(rest[:n], end); i > maxPassage/2 {
					n = i + len(end)
					break
				}
			}
		}
		p := Passage{At: at, Len: len([]rune(rest[:n])), Text: title + "\n" + rest[:n]}
		out, at, rest = append(out, p), at+p.Len, rest[n:]
	}
	return out
}

// isStart is whether b starts a character of UTF-8.
func isStart(b byte) bool { return b&0xC0 != 0x80 }

// ErrNoVectors is a database that cannot hold vectors yet: the database
// operator adds the extension, which the platform's own login may not.
var ErrNoVectors = errors.New("the platform database cannot hold vectors yet: its extension is not there")

// PrepareMeaning makes the table of the vectors. Apart from the
// migrations: without the extension everything else works.
func (d *DB) PrepareMeaning(ctx context.Context) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `create table if not exists context_vectors (
		entry_id bigint not null references context_entries (id) on delete cascade,
		part integer not null,
		at integer not null,
		len integer not null,
		embedding halfvec not null,
		primary key (entry_id, part))`)
	if pg := (*pgconn.PgError)(nil); errors.As(err, &pg) && pg.Code == "42704" { // no type halfvec
		return ErrNoVectors
	}
	return err
}

// unread leaves out the API's own description: agents find it by its words,
// and people read the guide (E-412).
const unread = "kind <> 'reference'"

// ContextToRead are up to limit entries model has made no vectors of for
// what they say now, the newest first.
func (d *DB) ContextToRead(ctx context.Context, model string, limit int) ([]ContextEntry, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select "+entryCols+" from context_entries where embedded <> $1 and "+unread+" order by id desc limit $2", model, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEntry)
}

// SetMeaning keeps the vectors model made of e's passages, in place of
// those before. An entry that changed or went meanwhile stays to be read.
func (d *DB) SetMeaning(ctx context.Context, e ContextEntry, model string, ps []Passage, vectors []string) error {
	if len(ps) != len(vectors) {
		return fmt.Errorf("%d vectors for %d passages", len(vectors), len(ps))
	}
	at, length := make([]int, len(ps)), make([]int, len(ps))
	for i, p := range ps {
		at[i], length[i] = p.At, p.Len
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "update context_entries set embedded = $2 where id = $1 and title = $3 and body = $4", e.ID, model, e.Title, e.Body)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if _, err := tx.Exec(ctx, "delete from context_vectors where entry_id = $1", e.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into context_vectors (entry_id, part, at, len, embedding)
			select $1, n, at, len, v::halfvec from unnest($2::int[], $3::int[], $4::text[]) with ordinality p (at, len, v, n)`, e.ID, at, length, vectors)
		return err
	})
}

// ContextMeaning is the middle of entry id's vectors, what the entry as a
// whole is about; empty while model has none of it.
func (d *DB) ContextMeaning(ctx context.Context, id int64, model string) (string, error) {
	if err := d.migrate(ctx); err != nil {
		return "", err
	}
	var v string
	err := d.pool.QueryRow(ctx, `select coalesce(avg(v.embedding)::text, '') from context_vectors v
		join context_entries e on e.id = v.entry_id where e.id = $1 and e.embedded = $2`, id, model).Scan(&v)
	return v, err
}

// Reading is how much of the entries a model has read.
type Reading struct {
	Read, All int
	// Shared says that any is not the owner's asked for: there is more than
	// the platform's own pages.
	Shared bool
	// Bytes is how long all texts are together.
	Bytes int64
}

// ContextRead counts the entries model has read of all.
func (d *DB) ContextRead(ctx context.Context, model, owner string) (r Reading, err error) {
	if err := d.migrate(ctx); err != nil {
		return r, err
	}
	err = d.pool.QueryRow(ctx, `select count(*) filter (where embedded = $1), count(*), coalesce(bool_or(owner_id <> $2), false),
		coalesce(sum(octet_length(title) + octet_length(body)), 0)::bigint from context_entries where `+unread,
		model, owner).Scan(&r.Read, &r.All, &r.Shared, &r.Bytes)
	return r, err
}

// The double: the same rules over vectors kept in memory.

type memoryVectors struct {
	model, title, body string
	parts              []Passage
	values             []string
}

// of is the model whose vectors e has for what it says now.
func (v memoryVectors) of(e ContextEntry) string {
	if v.title != e.Title || v.body != e.Body {
		return ""
	}
	return v.model
}

func parseVector(s string) []float64 {
	var out []float64
	for _, f := range strings.Split(strings.Trim(s, "[]"), ",") {
		x, _ := strconv.ParseFloat(f, 64)
		out = append(out, x)
	}
	return out
}

func far(a, b []float64) float64 {
	var ab, aa, bb float64
	for i := range a {
		ab, aa, bb = ab+a[i]*b[i], aa+a[i]*a[i], bb+b[i]*b[i]
	}
	return 1 - ab/math.Sqrt(aa*bb)
}

// near is how far e is from what m looks near to; ok is false if it is not near.
func (m *Memory) near(e ContextEntry, q *Meaning) (nearest float64, ok bool) {
	if q == nil {
		return 0, false
	}
	nearest, own := math.Inf(1), e.App == "" && e.ExternalID != ""
	if v := m.vectors[e.ID]; v.of(e) == q.Model {
		for _, x := range v.values {
			nearest = min(nearest, far(parseVector(x), parseVector(q.Vector)))
		}
	}
	if q.Beside != 0 {
		a, b := pair(e.ID, q.Beside)
		if e.ID == q.Beside || own || slices.ContainsFunc(m.said, func(l ContextLink) bool { return l.Kind == linkRemoved && l.From == a && l.To == b }) {
			return nearest, false
		}
	}
	if ok = nearest <= q.Within; own {
		nearest += q.Guide
	}
	return nearest, ok
}

func (m *Memory) PrepareMeaning(context.Context) error { return nil }

func (m *Memory) ContextToRead(_ context.Context, model string, limit int) ([]ContextEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []ContextEntry{}
	for _, e := range slices.Backward(m.entries) {
		if m.vectors[e.ID].of(e) != model && e.Kind != "reference" && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *Memory) SetMeaning(_ context.Context, e ContextEntry, model string, ps []Passage, vectors []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if slices.ContainsFunc(m.entries, func(o ContextEntry) bool { return o.ID == e.ID && o.Title == e.Title && o.Body == e.Body }) {
		if m.vectors == nil {
			m.vectors = map[int64]memoryVectors{}
		}
		m.vectors[e.ID] = memoryVectors{model, e.Title, e.Body, ps, vectors}
	}
	return nil
}

func (m *Memory) ContextMeaning(_ context.Context, id int64, model string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v := m.vectors[id]; v.model == model && len(v.values) > 0 {
		return v.values[0], nil
	}
	return "", nil
}

func (m *Memory) ContextRead(_ context.Context, model, owner string) (r Reading, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries {
		if e.Kind == "reference" {
			continue
		}
		r.All++
		r.Shared = r.Shared || e.OwnerID != owner
		r.Bytes += int64(len(e.Title) + len(e.Body))
		if m.vectors[e.ID].of(e) == model {
			r.Read++
		}
	}
	return r, nil
}
