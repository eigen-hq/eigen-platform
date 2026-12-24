package store

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/unicode/norm"
)

// A search finds a word inside a longer one too (E-970): languages such as
// German write as one word what others write as several, and a Zahnradpumpe
// is a pump. It needs no model and no dictionary, and runs on the smallest
// cell.

// marks are the accents a letter carries, apart from it: ü is u and one.
const marks = "\u0300\u0301\u0302\u0303\u0304\u0306\u0307\u0308\u030a\u030b\u030c\u0327\u0328"

// plain is s as learn keeps the words: lowercase, without accents and with
// ss for ß, so Übergabe is ubergabe however it was typed.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(marks, r) {
			return -1
		}
		return r
	}, norm.NFKD.String(strings.ToLower(s)))
	return strings.ReplaceAll(s, "ß", "ss")
}

// part is one word of a search and how it stands in an entry's plain text.
type part struct {
	word string // as it was typed, in lowercase
	stem string // plain, without its ending: pump for Pumpe and Pumpen
	in   string // the regular expression of the words that hold it
	must bool   // one of numbers, which names one thing: INV-2042 is not INV-2041
}

// endings are what a word of German or English ends in where it is one of
// several or somebody's.
const endings = "(e|en|er|ern|es|em|n|nen|s)?"

// parts are the words of a search as an entry may hold them: at the start
// of a word and at its end, in any ending, so Pumpe and Pumpen find
// Zahnradpumpen and Pumpenhaus, and amid one from five letters on, since
// akte is amid Charakter by chance. A word of up to three letters or with a
// digit counts only where a word starts. None where the search says itself
// what it wants, with quotes or a minus, and for a question a model answers.
func (q ContextQuery) parts() []part {
	if strings.Contains(q.Text, `"`) || q.Meaning != nil && isQuestion(q.Text) ||
		slices.ContainsFunc(strings.Fields(q.Text), func(w string) bool { return len(w) > 1 && w[0] == '-' }) {
		return nil
	}
	var out []part
	text := norm.NFC.String(q.Text)
	for _, n := range numbers(text) {
		out = append(out, part{word: n, stem: plain(n), in: `^` + regexp.QuoteMeta(plain(n)), must: true})
		text = strings.Replace(text, n, "", 1)
	}
	for _, w := range words(text) {
		typed := plain(w)
		n := len([]rune(typed))
		if n < 2 || slices.ContainsFunc(out, func(p part) bool { return p.word == w }) {
			continue
		}
		p := part{word: w, stem: typed, in: `^` + typed}
		if n > 3 && !strings.ContainsFunc(typed, unicode.IsNumber) {
			p.stem = stem(typed)
			p.in = `^` + p.stem
			p.in += `|` + p.stem + endings + `$`
			if n > 4 {
				p.in += `|` + typed
			}
		}
		out = append(out, p)
	}
	return out
}

// stem is a plain word without its ending, if four letters stay.
func stem(w string) string {
	for _, end := range []string{"en", "es", "e", "s", "n"} {
		if short, ok := strings.CutSuffix(w, end); ok && len([]rune(short)) > 3 && (end != "n" || !strings.HasSuffix(w, "en")) {
			return short
		}
	}
	return w
}

const (
	// heldParts are the entries that hold parts of the search. told is what
	// it asks for, without the words every text of a language has, each with
	// the words of the entries that hold it, those that start with it apart;
	// of very many the shortest, the nearest to it. held is what holds them.
	// An entry says the more the fewer others hold the same, more in its
	// title, and less in a long text, which holds much by chance.
	// ponytail: a search looks through all words, a few hundred thousand
	// where a cell holds 10,000s of entries, in some 50 ms for each of its
	// own; an index of trigrams (pg_trgm) when that is too slow.
	heldParts = `with told as materialized (
			-- To PostgreSQL the 2042 of INV-2042 is the number -2042.
			select part, must, starts, case when starts then concat_ws(' | ',
				case when must then '(' || phraseto_tsquery('simple', typed)::text || ')' else typed || ':*' end,
				case when typed ~ '^[0-9]+$' then '''-' || typed || ''':*' end, at) else at end::tsquery as at
			from unnest(@words::text[], @stems::text[], @parts::text[], @must::bool[]) t (typed, stem, part, must) cross join (values (true), (false)) s (starts)
			cross join lateral (
				select string_agg('''' || replace(replace(word, '\', '\\'), '''', '''''') || '''', ' | ') as at
				from (select word from context_words
					-- The quick test first: a pattern costs ten times as much.
					where case when strpos(plain, stem) > 0 then plain ~ part and starts_with(plain, stem) = starts end
					order by length(word), word limit 1000) w) found
			where not exists (select from pg_ts_dict where dictname like '%\_stem' and ts_lexize(oid::regdictionary, typed) = '{}')),
		held as materialized (
			select id as entry, count(*) = (select count(distinct part) from told) as whole, bool_and(starts) as starts,
				sum((case when titled then 1.5 else 1 end) / (1 + ln(of))) / (1 + long / 20000.0) as says
			from (select id, long, must, starts, titled, count(*) over (partition by part) as of
				from (select id, part, must, octet_length(body) as long, bool_or(starts) as starts, bool_or(to_tsvector('simple', title) @@ at) as titled
					from told join context_entries on search @@ at
					where ` + readable + `
					group by id, part, must) h) p
			group by id, long
			having count(*) filter (where must) = (select count(distinct part) from told where must))`
	heldJoin = `left join held on held.entry = context_entries.id`

	// wholeMatch is an entry that holds everything the search asks for, at
	// least as parts of longer words.
	wholeMatch = `coalesce(held.whole, false)`

	// partsQuery are the words that hold a part of the search, to cut the
	// snippet around.
	partsQuery = `(select string_agg(at::text, ' | ')::tsquery from told)`
)

// learn keeps the words of the entries ids, each once and plain, for a
// search to find one inside another. The database lowers no Ü: it is made
// without a language. One with a digit is a number or a name of its own.
func learn(ctx context.Context, tx pgx.Tx, ids []int64) error {
	_, err := tx.Exec(ctx, `insert into context_words (word, plain)
		select word, replace(translate(normalize(lower(word collate pg_c_utf8), NFKD), $2, ''), 'ß', 'ss')
		from (select distinct lexeme as word from context_entries, unnest(search) where id = any($1)) w
		where length(word) between 2 and 60 and word !~ '[0-9/@]'
		on conflict do nothing`, ids, marks)
	return err
}

// forget drops the words no entry holds any more, once a day: what was
// deleted is gone from here too.
func (d *DB) forget(ctx context.Context) error {
	d.mu.Lock()
	due := time.Since(d.forgot) > 24*time.Hour
	if due {
		d.forgot = time.Now()
	}
	d.mu.Unlock()
	if !due {
		return nil
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		// No entry is written meanwhile (written), or its words would go.
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(4, 0)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "delete from context_words where word not in (select word from ts_stat('select search from context_entries'))")
		return err
	})
}

// headline cuts the snippet around the words of the tsquery query.
func headline(query string) string {
	return `ts_headline('simple', body, ` + query + `, 'MaxFragments=1, MaxWords=30, MinWords=10, StartSel="", StopSel=""')`
}

// closest keeps of what holds some of a search's words what says at least a
// third as much as the best of it, and none beside an entry that holds them
// all, unless the search is a question: that nearly never stands in the
// entry that answers it. As Nearest, it is for what the reader may read.
func (q ContextQuery) closest(es []ContextEntry) []ContextEntry {
	best := math.Inf(1)
	for _, e := range es {
		if e.Similar {
			best = min(best, e.Far)
		} else if !isQuestion(q.Text) {
			best = 0
		}
	}
	says := func(far float64) float64 { return 1/far - 1 }
	return slices.DeleteFunc(es, func(e ContextEntry) bool { return e.Similar && (best == 0 || says(e.Far) < says(best)/3) })
}
