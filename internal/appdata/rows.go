package appdata

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-platform/internal/connector"
)

// rowAt is where a listed row is.
type rowAt struct {
	d   *database
	r   *reading
	key []any
	// place is the table as the platform names it.
	place string
}

const (
	// sampleRows decide how a table is read.
	sampleRows = 200
	// maxNames are the names kept of a table others point to.
	maxNames = 20000
	maxFacts = 14
	// maxFact is the longest value told beside a text.
	maxFact = 160
)

// listTables lists the rows people wrote in the database, with the places
// it is made of. in goes before each table's name.
func (r *Reader) listTables(ctx context.Context, d *database, in string) ([]connector.Item, []connector.Place, error) {
	tables, err := d.catalog(ctx)
	if err != nil {
		return nil, nil, err
	}
	d.tables, d.readings, d.points = tables, map[string]*reading{}, map[*column]*table{}
	if len(r.cfg.Shared) > 0 {
		d.rules = r.rulesOf(in)
	}
	var items []connector.Item
	var places []connector.Place
	names := d.names()
	for _, name := range slices.Sorted(maps.Keys(tables)) {
		t, place := tables[name], in+name
		seen, ok := d.seen(t)
		if !ok {
			continue
		}
		d.bytesAsText(ctx, t)
		sample, err := d.rows(ctx, t, t.asked(), seen, nil, "", sampleRows, 0)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			r.missed(ctx, d, place, err)
			continue
		}
		rd := decide(t, sample, d.rules[name] != nil)
		rd.seen = seen
		d.readings[name] = rd
		if rd.skip == skipMachine || rd.skip == skipEmpty {
			continue
		}
		p := connector.Place{Name: place, Kind: "table", Title: title(strings.TrimSuffix(in, liteMark) + " " + name), Skipped: rd.skip, Columns: d.columns(rd, in)}
		if in == "" {
			p.Title = title(name)
		}
		if r.leftOut(place) {
			p.Skipped = skipLeft
		}
		if p.Found, err = d.count(ctx, t, seen, nil); err != nil && ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if p.Skipped == "" {
			is, err := r.listRows(ctx, d, rd, place, names)
			if err != nil {
				if ctx.Err() != nil {
					return nil, nil, ctx.Err()
				}
				r.missed(ctx, d, place, err)
			}
			if p.Read, items = len(is), append(items, is...); p.Found <= maxRows {
				p.Found = p.Read // the rest is in the app's bin, or without a word
			}
		}
		places = append(places, p)
	}
	return items, places, nil
}

// missed is a table that could not be read: what the index has of it stays
// until it can. Where only what is shared may be read it goes, as nobody can
// say then whether it still is, unless the database itself is away.
func (r *Reader) missed(ctx context.Context, d *database, place string, err error) {
	r.cfg.Log.Warn("reading a table", "table", place, "error", err)
	if d.rules == nil || d.db.PingContext(ctx) != nil {
		r.unsure = append(r.unsure, place)
	}
}

// bytesAsText finds the columns of bytes that hold text, as calendars keep
// their entries: a few rows show it.
func (d *database) bytesAsText(ctx context.Context, t *table) {
	for i := range t.cols {
		c := &t.cols[i]
		if c.kind != kindBytes || secretWords.MatchString(c.name) {
			continue
		}
		rows, err := d.db.QueryContext(ctx, fmt.Sprintf("select substr(%s, 1, 2000) from %s where %[1]s is not null limit 40", d.quote(c.name), d.from(t)))
		if err != nil {
			continue
		}
		all, text := 0, 0
		for rows.Next() {
			var b []byte
			if rows.Scan(&b) != nil || len(b) == 0 {
				continue
			}
			all++
			if len(b) == 2000 {
				b = bytes.TrimRightFunc(b[:1997], func(r rune) bool { return r == utf8.RuneError })
			}
			if s := string(b); utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' && r != '\n' && r != '\r' && r != '\t' }) {
				text++
			}
		}
		_ = rows.Close()
		if text > 0 && text*10 >= all*9 {
			c.kind, c.bytes = kindText, true
		}
	}
}

// columns are what a look at the table may name.
func (d *database) columns(rd *reading, in string) []connector.Column {
	var out []connector.Column
	for _, name := range rd.t.asked() {
		c := rd.t.col(name)
		col := connector.Column{Name: name, Kind: string(c.kind), Key: slices.Contains(rd.t.key, name)}
		if of := d.pointed(rd.t, c); of != nil {
			col.Of = in + of.says()
		}
		out = append(out, col)
	}
	return out
}

// pointed is the table c's value is a key of: as the database declares it,
// or as its name says (project_id of projects).
func (d *database) pointed(t *table, c *column) *table {
	of, ok := d.points[c]
	if !ok {
		if of = d.pointing(t, c); d.points != nil {
			d.points[c] = of
		}
	}
	return of
}

func (d *database) pointing(t *table, c *column) *table {
	if c.of != "" {
		for _, o := range d.tables {
			if o.name == c.of && o.schema == t.schema && len(o.key) == 1 {
				return o
			}
		}
	}
	ws := tokens(c.name)
	if len(ws) < 2 || ws[len(ws)-1] != "id" || slices.Contains(t.key, c.name) && len(t.key) == 1 {
		return nil
	}
	is := strings.Join(ws[:len(ws)-1], "_")
	prefix := t.name[:strings.LastIndexAny(t.name, "_")+1]
	for _, n := range []string{is, is + "s", strings.TrimSuffix(is, "y") + "ies", prefix + is, prefix + is + "s"} {
		for _, o := range d.tables {
			if o != t && o.schema == t.schema && len(o.key) == 1 && strings.EqualFold(strings.Join(tokens(o.name), "_"), strings.Join(tokens(n), "_")) {
				return o
			}
		}
	}
	return nil
}

// naming knows the names of the rows others point to.
type naming struct {
	d    *database
	have map[*table]map[string]string
}

func (d *database) names() *naming { return &naming{d: d, have: map[*table]map[string]string{}} }

// of is the name of row key of t, empty for one without.
func (n *naming) of(ctx context.Context, t *table, key string) string {
	if key == "" {
		return ""
	}
	if n.have[t] == nil {
		n.have[t] = map[string]string{}
		// Which column names it needs no sample: accounts have a name too.
		by := decide(t, nil, false).title
		if by == "" {
			return ""
		}
		seen := ""
		if rule := n.d.rules[t.says()]; rule != nil {
			seen = rule.Where // a label only its owner sees names nothing
		}
		rows, err := n.d.rows(ctx, t, []string{t.key[0], by}, seen, nil, "", maxNames, 0)
		if err != nil {
			return ""
		}
		k := t.col(t.key[0])
		for _, row := range rows {
			if name := oneLine(say(row[by], kindText, by), 120); wordy(name) {
				n.have[t][say(row[t.key[0]], k.kind, "")] = name
			}
		}
	}
	return n.have[t][key]
}

// rows asks for rows of t, by column.
func (d *database) rows(ctx context.Context, t *table, cols []string, where string, args []any, order string, limit, offset int) ([]map[string]any, error) {
	var out []map[string]any
	err := d.each(ctx, t, cols, where, args, order, limit, offset, func(row map[string]any) { out = append(out, row) })
	return out, err
}

func (d *database) each(ctx context.Context, t *table, cols []string, where string, args []any, order string, limit, offset int, f func(map[string]any)) error {
	if len(cols) == 0 {
		return nil
	}
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = d.quote(c)
	}
	q := "select " + strings.Join(quoted, ", ") + " from " + d.from(t)
	if where != "" {
		q += " where " + where
	}
	if order == "" && len(t.key) > 0 {
		order = d.quote(t.key[0]) + " desc"
	}
	if order != "" {
		q += " order by " + order
	}
	q += fmt.Sprintf(" limit %d offset %d", limit, offset)
	rows, err := d.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		vals, at := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			at[i] = &vals[i]
		}
		if err := rows.Scan(at...); err != nil {
			return err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			row[c] = vals[i]
		}
		f(row)
	}
	return rows.Err()
}

func (d *database) count(ctx context.Context, t *table, where string, args []any) (int, error) {
	q := "select count(*) from " + d.from(t)
	if where != "" {
		q += " where " + where
	}
	var n int
	err := d.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n, err
}

// needed are the columns a row's document is made of.
func (rd *reading) needed() []string {
	out := slices.Clone(rd.t.key)
	for _, c := range append(append(append([]string{rd.title, rd.changed}, rd.texts...), rd.facts...), rd.deleted...) {
		if c != "" && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

func (r *Reader) listRows(ctx context.Context, d *database, rd *reading, place string, names *naming) ([]connector.Item, error) {
	order := ""
	if rd.changed != "" {
		order = d.quote(rd.changed) + " desc"
		if d.engine == "postgres" {
			order += " nulls last"
		}
	}
	var items []connector.Item
	listed := map[string]bool{}
	// Row by row, and only each one's fingerprint is kept: a table may hold
	// more text than this process has room for. The names others point to
	// are read before: one connection may serve both.
	for _, c := range rd.facts {
		if of := d.pointed(rd.t, rd.t.col(c)); of != nil {
			names.of(ctx, of, " ")
		}
	}
	err := d.each(ctx, rd.t, rd.needed(), rd.seen, nil, order, maxRows, 0, func(row map[string]any) {
		doc, ok := d.document(ctx, rd, place, row, names)
		if !ok {
			return
		}
		h := sha256.New()
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s\x00%s", readerVersion, doc.Kind, doc.Title, doc.Body, strings.Join(doc.Refs, " "), r.cfg.URL)
		key := make([]any, len(rd.t.key))
		for i, k := range rd.t.key {
			key[i] = row[k]
			if b, ok := key[i].([]byte); ok {
				key[i] = string(b)
			}
		}
		r.rows[doc.ID] = rowAt{d: d, r: rd, key: key, place: place}
		if k := rd.keyed(); k != "" {
			listed[say(row[k], kindText, "")] = true
		}
		items = append(items, connector.Item{Partial: true, Document: connector.Document{ID: doc.ID, Version: hex.EncodeToString(h.Sum(nil)[:10])}})
	})
	// A store of keys and values keeps parts of a thing under longer keys
	// (its states of before, its chat): the thing itself says it all.
	if k := rd.keyed(); k != "" {
		items = slices.DeleteFunc(items, func(it connector.Item) bool {
			v := say(r.rows[it.ID].key[0], kindText, "")
			for i := strings.IndexAny(v, ":/"); i >= 0; {
				if listed[v[:i]] {
					delete(r.rows, it.ID)
					return true
				}
				n := strings.IndexAny(v[i+1:], ":/")
				if n < 0 {
					break
				}
				i += 1 + n
			}
			return false
		})
	}
	return items, err
}

// keyed is the key of a table that is a store of keys and values, empty for
// any other.
func (rd *reading) keyed() string {
	if rd.title != "" || len(rd.t.key) != 1 {
		return ""
	}
	if k := rd.t.key[0]; rd.t.col(k).kind == kindText && keyName.MatchString(k) {
		return k
	}
	return ""
}

var (
	// openName are the yes or no people ask for both ways.
	openName = regexp.MustCompile(`(?i)(done|complete|finish|closed|resolved|paid|approved|active|open|enabled|erledigt|bezahlt)`)
	whenMark = regexp.MustCompile(` (at|ts|on|unix|timestamp)$`)
)

var keyName = regexp.MustCompile(`(?i)^(key|k|name|path|slug)$`)

// rowID names a row's document.
func rowID(place string, t *table, row map[string]any) string {
	keys := make([]string, len(t.key))
	for i, k := range t.key {
		keys[i] = say(row[k], t.col(k).kind, "")
	}
	return docID(place + "/" + strings.Join(keys, ","))
}

// docID keeps an id short enough for the index.
func docID(id string) string {
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, id)
	if len(clean) <= 180 && clean == id {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	return strings.ToValidUTF8(clean[:min(len(clean), 140)], "") + "#" + hex.EncodeToString(sum[:8])
}

// document makes a row what the index takes, or says that there is nothing
// in it: in the app's bin, or without a word.
func (d *database) document(ctx context.Context, rd *reading, place string, row map[string]any, names *naming) (connector.Document, bool) {
	t := rd.t
	for _, c := range rd.deleted {
		if v := say(row[c], t.col(c).kind, ""); v != "" && v != "no" && v != "0" {
			return connector.Document{}, false
		}
	}
	doc := connector.Document{ID: rowID(place, t, row), Kind: kindOfTable(t.name)}
	if k := rd.keyed(); k != "" {
		// A store of keys and values: the key names what it holds.
		v := say(row[k], kindText, "")
		if secretWords.MatchString(v) {
			return doc, false
		}
		if v = v[strings.LastIndexAny(v, ":/")+1:]; wordy(v) {
			doc.Title = v
		}
	} else if rd.title != "" {
		doc.Title = oneLine(written(say(row[rd.title], t.col(rd.title).kind, rd.title), kindText), 180)
	}
	var texts []string
	for i, c := range rd.texts {
		text := written(say(row[c], t.col(c).kind, c), t.col(c).kind)
		if text == "" || random(text) {
			continue
		}
		if i > 0 && len(rd.texts) > 1 && len(texts) > 0 {
			text = "## " + title(c) + "\n\n" + text
		}
		texts = append(texts, text)
	}
	var facts []string
	tells := len(texts) > 0
	about := ""
	prefix, _, _ := strings.Cut(place, t.says())
	for _, c := range rd.facts {
		col := t.col(c)
		v := say(row[c], col.kind, c)
		if v == "" || len(facts) >= maxFacts {
			continue
		}
		if col.kind == kindYesNo && v == "no" && !openName.MatchString(c) || col.kind == kindNumber && v == "0" {
			continue // the way it is until someone sets it
		}
		label := title(whenMark.ReplaceAllString(strings.Join(tokens(c), " "), ""))
		if of := d.pointed(t, col); of != nil {
			name := names.of(ctx, of, v)
			if name == "" {
				continue
			}
			if o := d.readings[of.says()]; o == nil || o.skip == "" {
				doc.Refs = append(doc.Refs, rowID(prefix+of.says(), of, map[string]any{of.key[0]: v}))
			}
			if about == "" && !isPeople(of.name) {
				about = name
			}
			label = strings.TrimSuffix(label, " id")
			v = name
		} else if strings.HasSuffix(strings.ToLower(c), "id") && !strings.Contains(v, " ") || col.kind == kindText && (random(v) || len(v) > maxFact || strings.Contains(v, "\n")) {
			continue
		}
		facts = append(facts, label+": "+v)
		tells = tells || telling.MatchString(c)
	}
	if !tells || len(texts) == 0 && doc.Title == "" {
		return doc, false
	}
	if doc.Title == "" && about != "" {
		// A comment says little by itself: what it is about names it.
		doc.Title = oneLine(title(strings.TrimSuffix(tokens(t.name)[len(tokens(t.name))-1], "s"))+": "+about, 180)
	}
	if doc.Title == "" && len(texts) > 0 {
		doc.Title = oneLine(texts[0], 90)
	}
	if doc.Title == "" {
		doc.Title = title(t.name)
	}
	body := strings.Join(texts, "\n\n")
	if len(facts) > 0 {
		body = strings.TrimSpace(body + "\n\n" + strings.Join(facts, "\n"))
		if len(body) > partBytes {
			// Told with the first part, not at the end of a long text.
			body = strings.Join(facts, "\n") + "\n\n" + strings.Join(texts, "\n\n")
		}
	}
	doc.Body = body
	return doc, true
}

func isPeople(name string) bool {
	return slices.ContainsFunc(tokens(name), func(w string) bool { return people[w] })
}

func (r *Reader) readRow(ctx context.Context, at rowAt, d *connector.Document) error {
	var where []string
	for i, k := range at.r.t.key {
		where = append(where, at.d.quote(k)+" = "+at.d.arg(i+1))
	}
	rows, err := at.d.rows(ctx, at.r.t, at.r.needed(), and(append(where, at.r.seen)...), at.key, "", 1, 0)
	if err != nil {
		if perr := at.d.db.PingContext(ctx); perr != nil {
			return fmt.Errorf("%w: %w", connector.ErrAway, errors.Join(err, perr))
		}
		return fmt.Errorf("reading %s: %w", d.ID, err)
	}
	if len(rows) == 0 {
		return connector.ErrGone
	}
	if r.naming == nil || r.naming.d != at.d {
		r.naming = at.d.names()
	}
	doc, ok := at.d.document(ctx, at.r, at.place, rows[0], r.naming)
	if !ok {
		return connector.ErrGone
	}
	d.Kind, d.Title, d.Refs, d.URL = doc.Kind, doc.Title, doc.Refs, r.cfg.URL
	fill(d, doc.Body)
	return nil
}
