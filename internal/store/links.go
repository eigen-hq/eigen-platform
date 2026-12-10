package store

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ContextLink says that two entries of the index belong together (E-466):
// From names To, or for LinkPage, LinkSame and LinkConnected both are equal.
// The index says it about every entry; who may know it is the API's to
// decide, by who reads both ends.
type ContextLink struct {
	From, To int64
	Kind     string
	// Key is what the rule found in both: an address, a number, a name.
	Key string
	// Author and AuthorID are the person who connected them, else empty.
	Author, AuthorID string
}

// What links two entries: the app that wrote them, a rule, or a person.
const (
	LinkRefs      = "refs"      // the app says From refers to To
	LinkAddress   = "address"   // From's text holds To's address
	LinkNumber    = "number"    // From's text holds To's number, such as INV-2041
	LinkPerson    = "person"    // From's text names the person or company To is
	LinkPage      = "page"      // both have the same link
	LinkSame      = "same"      // both are the same person
	LinkConnected = "connected" // a person connected them
	// linkRemoved keeps a pair a person took apart from being linked by a
	// rule again; it is no link and never leaves the store.
	linkRemoved = "removed"
)

// ErrNoLink is a link that is not there.
var ErrNoLink = errors.New("no such link")

const (
	// maxKey bounds one key, so an index entry holds it.
	maxKey = 1000
	// maxNames bounds what one entry can name.
	// ponytail: the first 2000; a longer text than people write loses links, never gets wrong ones
	maxNames = 2000
)

var (
	urlIn    = regexp.MustCompile("https?://[^\\s<>\"'`\\\\]+")
	mailIn   = regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)+`)
	numberIn = regexp.MustCompile(`[A-Z][A-Z0-9]{1,9}-[0-9]{2,12}`)
	number   = regexp.MustCompile(`^` + numberIn.String() + `$`)
)

// linkKeys are what an entry is known by and what it names, each a link's
// kind and key with a colon between them. Two entries are linked when one
// names what the other is, or both are the same address or person: the rules
// look at these two entries and at no third, so a link, or a missing one,
// says nothing about an entry its reader may not read.
func linkKeys(e ContextEntry, console string) (is, names []string) {
	key := func(list *[]string, kind, k string) {
		if k != "" && len(k) <= maxKey && !slices.Contains(*list, kind+":"+k) {
			*list = append(*list, kind+":"+k)
		}
	}
	text := e.Title + "\n" + e.Body
	// The platform's own pages (E-406) know each other by their references
	// alone: the addresses and names in them are examples.
	platform := e.App == "" && e.ExternalID != ""
	if e.ExternalID != "" {
		key(&is, LinkRefs, e.App+"/"+e.ExternalID)
		for _, r := range e.Refs {
			key(&names, LinkRefs, e.App+"/"+r)
		}
	}
	if platform {
		if console != "" && e.Kind == "guide" {
			key(&is, LinkAddress, address(console+"/guide/"+e.ExternalID))
		}
		return is, names
	}
	if console != "" {
		key(&is, LinkAddress, address(console+"/knowledge/"+strconv.FormatInt(e.ID, 10)))
	}
	key(&is, LinkAddress, address(e.Ref))
	if number.MatchString(e.ExternalID) {
		key(&is, LinkNumber, e.ExternalID)
	}
	mails := []string{}
	for _, m := range mailIn.FindAllString(text, -1) {
		if m = strings.ToLower(strings.TrimRight(m, ".-")); !slices.Contains(mails, m) {
			mails = append(mails, m)
		}
	}
	// A person with two addresses may be listed with a colleague's: none is
	// surely theirs.
	if e.Kind == "person" && len(mails) == 1 {
		key(&is, LinkPerson, mails[0])
	}
	if e.Kind == "person" || e.Kind == "company" {
		key(&is, LinkPerson, fullName(e.Title))
	}

	seen := map[string]bool{}
	name := func(kind, k string) {
		if k = kind + ":" + k; len(names) < maxNames && len(k) <= maxKey && !seen[k] && !slices.Contains(is, k) {
			seen[k] = true
			names = append(names, k)
		}
	}
	for _, u := range urlIn.FindAllString(text, -1) {
		if a := address(trimURL(u)); a != "" {
			name(LinkAddress, a)
		}
	}
	for _, at := range numberIn.FindAllStringIndex(text, -1) {
		if alone(text, at[0], at[1]) {
			name(LinkNumber, text[at[0]:at[1]])
		}
	}
	for _, m := range mails {
		name(LinkPerson, m)
	}
	for _, n := range fullNames(text) {
		name(LinkPerson, n)
	}
	return is, names
}

// address is the form two spellings of one address share; empty for what
// is no address of one page, such as a site's front page.
func address(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	if path == "" && u.RawQuery == "" {
		return ""
	}
	host := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(u.Host), ":443"), ":80")
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return host + path
}

// trimURL drops what ends the sentence an address stands in.
func trimURL(u string) string {
	for {
		t := strings.TrimRight(u, ".,;:!?*_|]}")
		if strings.HasSuffix(t, ")") && !strings.Contains(t, "(") {
			t = strings.TrimSuffix(t, ")")
		}
		if t == u {
			return t
		}
		u = t
	}
}

// alone is whether text[from:to] is no part of a longer word or number.
func alone(text string, from, to int) bool {
	part := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-' || r == '_' }
	before := []rune(text[max(0, from-4):from])
	after := []rune(text[to:min(len(text), to+4)])
	return (len(before) == 0 || !part(before[len(before)-1])) && (len(after) == 0 || !part(after[0]))
}

// joiners are the small words inside a name: Anna van der Berg.
var joiners = map[string]bool{"&": true, "and": true, "und": true, "of": true, "von": true, "van": true, "der": true, "den": true, "de": true, "di": true, "da": true, "del": true, "la": true, "le": true, "zu": true}

// maxName is the most words a name has.
const maxName = 5

// nameRuns are the stretches of text a name can stand in: words that start
// with a capital and the small words between them, up to the end of a
// sentence or a line.
func nameRuns(text string) [][]string {
	var runs [][]string
	var run []string
	end := func() {
		if len(run) > 0 {
			runs, run = append(runs, run), nil
		}
	}
	for line := range strings.Lines(text) {
		for _, w := range strings.Fields(line) {
			core := strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '&' })
			if core == "" {
				end()
				continue
			}
			at := strings.Index(w, core)
			if at > 0 {
				end()
			}
			core = strings.TrimSuffix(strings.TrimSuffix(core, "'s"), "\u2019s")
			if first := []rune(core)[0]; !unicode.IsUpper(first) && !joiners[core] {
				end()
				continue
			}
			run = append(run, core)
			// A dot after a short word belongs to it: Co., Dr., St.
			if tail := w[at+len(core):]; tail != "" && (tail != "." || len([]rune(core)) > 3) {
				end()
			}
		}
		end()
	}
	return runs
}

// fullNames are the names of two words or more text may hold.
func fullNames(text string) []string {
	var out []string
	for _, run := range nameRuns(text) {
		for i := range run {
			for j := i + 2; j <= min(len(run), i+maxName); j++ {
				if !joiners[run[i]] && !joiners[run[j-1]] {
					out = append(out, strings.Join(run[i:j], " "))
				}
			}
		}
	}
	return out
}

// fullName is title as fullNames finds it in a text, empty if it is no name
// of two words or more: one word, Apple, says too little.
func fullName(title string) string {
	runs := nameRuns(title)
	if len(runs) != 1 || len(runs[0]) != len(strings.Fields(title)) || len(runs[0]) < 2 || len(runs[0]) > maxName {
		return ""
	}
	if n := fullNames(title); len(n) > 0 && slices.Contains(n, strings.Join(runs[0], " ")) {
		return strings.Join(runs[0], " ")
	}
	return ""
}

// relink makes the links of the entries ids follow what these say now: in
// the transaction that changed them, so no link is ever stale.
func (d *DB) relink(ctx context.Context, tx pgx.Tx, ids []int64) error {
	rows, err := tx.Query(ctx, "select "+entryCols+", '' from context_entries where id = any($1)", ids)
	if err != nil {
		return err
	}
	es, err := pgx.CollectRows(rows, scanEntry)
	if err != nil {
		return err
	}
	type key struct {
		Entry int64
		Key   string
		Named bool
	}
	rows, err = tx.Query(ctx, "select entry_id, key, named from context_keys where entry_id = any($1)", ids)
	if err != nil {
		return err
	}
	were, err := pgx.CollectRows(rows, pgx.RowToStructByPos[key])
	if err != nil {
		return err
	}
	had := map[int64]map[key]bool{}
	for _, k := range were {
		if had[k.Entry] == nil {
			had[k.Entry] = map[key]bool{}
		}
		had[k.Entry][k] = true
	}
	// An entry that names the same and goes by the same keeps its links:
	// an app sends much again that did not change.
	var changed []int64
	var put [][]any
	for _, e := range es {
		is, names := linkKeys(e, d.Console)
		keys, same := [][]any{}, true
		for i, k := range slices.Concat(is, names) {
			named := i >= len(is)
			keys = append(keys, []any{e.ID, k, named})
			same = same && had[e.ID][key{e.ID, k, named}]
		}
		if !same || len(keys) != len(had[e.ID]) {
			changed, put = append(changed, e.ID), append(put, keys...)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, "delete from context_keys where entry_id = any($1)", changed); err != nil {
		return err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"context_keys"}, []string{"entry_id", "key", "named"}, pgx.CopyFromRows(put)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "delete from context_links where kind not in ('connected', 'removed') and (from_id = any($1) or to_id = any($1))", changed); err != nil {
		return err
	}
	return d.link(ctx, tx, changed)
}

// link adds what the rules and the apps link the entries ids with.
func (d *DB) link(ctx context.Context, tx pgx.Tx, ids []int64) error {
	_, err := tx.Exec(ctx, `insert into context_links (from_id, to_id, kind, key)
		select f, t, kind, substr(k, strpos(k, ':') + 1) from (
			select x.entry_id, e.entry_id, split_part(x.key, ':', 1), x.key
			from context_keys x join context_keys e on e.key = x.key and not e.named and e.entry_id <> x.entry_id
			where x.entry_id = any($1) and x.named
			union
			select e.entry_id, x.entry_id, split_part(x.key, ':', 1), x.key
			from context_keys x join context_keys e on e.key = x.key and e.named and e.entry_id <> x.entry_id
			where x.entry_id = any($1) and not x.named
			union
			select least(a.id, b.id), greatest(a.id, b.id), case when x.key like 'address:%' then 'page' else 'same' end, x.key
			from context_keys x join context_keys e on e.key = x.key and not e.named and e.entry_id <> x.entry_id
			join context_entries a on a.id = x.entry_id join context_entries b on b.id = e.entry_id
			where x.entry_id = any($1) and not x.named and (x.key like 'person:%@%'
				or x.key like 'address:%' and (a.app <> b.app or a.external_id = '' or b.external_id = ''))
		) found (f, t, kind, k)
		where not exists (select 1 from context_links r where r.kind = 'removed' and r.from_id = least(f, t) and r.to_id = greatest(f, t))
		on conflict do nothing`, ids)
	return err
}

// written runs f, which changes entries and says which, and has their links
// follow. One at a time: two entries written at once would miss each other.
func (d *DB) written(ctx context.Context, f func(tx pgx.Tx) ([]int64, error)) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(4, 0)"); err != nil {
			return err
		}
		ids, err := f(tx)
		if err != nil || len(ids) == 0 {
			return err
		}
		return d.relink(ctx, tx, ids)
	})
}

// RelinkContext makes the links of all entries anew: at the API's start,
// since a release can bring other rules.
func (d *DB) RelinkContext(ctx context.Context) error {
	for last := int64(0); ; {
		var ids []int64
		if err := d.written(ctx, func(tx pgx.Tx) ([]int64, error) {
			rows, err := tx.Query(ctx, "select id from context_entries where id > $1 order by id limit 200", last)
			if err != nil {
				return nil, err
			}
			ids, err = pgx.CollectRows(rows, pgx.RowTo[int64])
			return ids, err
		}); err != nil || len(ids) == 0 {
			return err
		}
		last = ids[len(ids)-1]
	}
}

// ContextLinks are the links that start or end at the entries ids, and
// those by the same number or name as one of them: more than one entry that
// goes by it makes it say nothing.
func (d *DB) ContextLinks(ctx context.Context, ids []int64) ([]ContextLink, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, `select from_id, to_id, kind, key, author, author_id from context_links l
		where kind <> 'removed' and (from_id = any($1) or to_id = any($1)
			or kind in ('number', 'person') and exists (select 1 from context_links s
				where s.to_id = any($1) and s.from_id = l.from_id and s.kind = l.kind and s.key = l.key))
		order by from_id, to_id, kind, key`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ContextLink])
}

// pair is two entries in the one order a link both ends share is kept in.
func pair(a, b int64) (int64, int64) { return min(a, b), max(a, b) }

// ConnectContext has a person say that entries a and b belong together; a
// pair someone took apart before is one again, for the rules too.
func (d *DB) ConnectContext(ctx context.Context, a, b int64, author, authorID string) error {
	a, b = pair(a, b)
	err := d.written(ctx, func(tx pgx.Tx) ([]int64, error) {
		if _, err := tx.Exec(ctx, "delete from context_links where kind = 'removed' and from_id = $1 and to_id = $2", a, b); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, "insert into context_links (from_id, to_id, kind, author, author_id) values ($1, $2, 'connected', $3, $4) on conflict do nothing", a, b, author, authorID); err != nil {
			return nil, err
		}
		return nil, d.link(ctx, tx, []int64{a})
	})
	if pg := (*pgconn.PgError)(nil); errors.As(err, &pg) && pg.Code == "23503" { // an end went meanwhile
		return fmt.Errorf("%w: %d or %d", ErrNoEntry, a, b)
	}
	return err
}

// DisconnectContext has a person say that a and b do not belong together:
// every link between them goes, and no rule links them again.
func (d *DB) DisconnectContext(ctx context.Context, a, b int64, author, authorID string) error {
	a, b = pair(a, b)
	return d.written(ctx, func(tx pgx.Tx) ([]int64, error) {
		tag, err := tx.Exec(ctx, "delete from context_links where kind <> 'removed' and (from_id = $1 and to_id = $2 or from_id = $2 and to_id = $1)", a, b)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, fmt.Errorf("%w: %d and %d", ErrNoLink, a, b)
		}
		_, err = tx.Exec(ctx, "insert into context_links (from_id, to_id, kind, author, author_id) values ($1, $2, 'removed', $3, $4)", a, b, author, authorID)
		return nil, err
	})
}

// links are all links of the double: the rules' made on every call, the
// persons' kept.
func (m *Memory) links() []ContextLink {
	var out []ContextLink
	add := func(l ContextLink) {
		a, b := pair(l.From, l.To)
		if !slices.Contains(out, l) && !slices.ContainsFunc(m.said, func(r ContextLink) bool { return r.Kind == linkRemoved && r.From == a && r.To == b }) {
			out = append(out, l)
		}
	}
	is, names, there := map[int64][]string{}, map[int64][]string{}, map[int64]bool{}
	for _, e := range m.entries {
		there[e.ID] = true
		is[e.ID], names[e.ID] = linkKeys(e, m.Console)
	}
	for _, x := range m.entries {
		for _, e := range m.entries {
			if x.ID == e.ID {
				continue
			}
			for _, k := range is[e.ID] {
				kind, key, _ := strings.Cut(k, ":")
				if slices.Contains(names[x.ID], k) {
					add(ContextLink{From: x.ID, To: e.ID, Kind: kind, Key: key})
				}
				if x.ID > e.ID || !slices.Contains(is[x.ID], k) {
					continue
				}
				switch {
				case kind == LinkPerson && strings.Contains(key, "@"):
					add(ContextLink{From: x.ID, To: e.ID, Kind: LinkSame, Key: key})
				case kind == LinkAddress && (x.App != e.App || x.ExternalID == "" || e.ExternalID == ""):
					add(ContextLink{From: x.ID, To: e.ID, Kind: LinkPage, Key: key})
				}
			}
		}
	}
	for _, l := range m.said {
		if l.Kind == LinkConnected && there[l.From] && there[l.To] {
			out = append(out, l)
		}
	}
	return out
}

func (m *Memory) ContextLinks(_ context.Context, ids []int64) ([]ContextLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := m.links()
	return slices.DeleteFunc(slices.Clone(all), func(l ContextLink) bool {
		return !slices.Contains(ids, l.From) && !slices.Contains(ids, l.To) && !slices.ContainsFunc(all, func(s ContextLink) bool {
			return (l.Kind == LinkNumber || l.Kind == LinkPerson) && slices.Contains(ids, s.To) && s.From == l.From && s.Kind == l.Kind && s.Key == l.Key
		})
	}), nil
}

func (m *Memory) ConnectContext(_ context.Context, a, b int64, author, authorID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, b = pair(a, b)
	m.said = slices.DeleteFunc(m.said, func(l ContextLink) bool { return l.Kind == linkRemoved && l.From == a && l.To == b })
	if !slices.ContainsFunc(m.said, func(l ContextLink) bool { return l.From == a && l.To == b }) {
		m.said = append(m.said, ContextLink{From: a, To: b, Kind: LinkConnected, Author: author, AuthorID: authorID})
	}
	return nil
}

func (m *Memory) DisconnectContext(_ context.Context, a, b int64, author, authorID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, b = pair(a, b)
	if !slices.ContainsFunc(m.links(), func(l ContextLink) bool { x, y := pair(l.From, l.To); return x == a && y == b }) {
		return fmt.Errorf("%w: %d and %d", ErrNoLink, a, b)
	}
	m.said = slices.DeleteFunc(m.said, func(l ContextLink) bool { return l.From == a && l.To == b })
	m.said = append(m.said, ContextLink{From: a, To: b, Kind: linkRemoved, Author: author, AuthorID: authorID})
	return nil
}
