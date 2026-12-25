package appdata

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/eigen-hq/eigen-platform/internal/connector"
)

const (
	// maxLook rows answer one look, lookBytes of text all of them, lookCell
	// one value among several rows.
	maxLook, lookBytes, lookCell = 100, 24000, 600
)

var errNoTable = errors.New("no such table")

func limitOf(l connector.Look) int { return min(max(1, cmp.Or(l.Limit, 20)), maxLook) }

// ops are the conditions of a look as SQL has them.
var ops = map[string]string{"is": "=", "isNot": "<>", "below": "<", "above": ">", "atMost": "<=", "atLeast": ">="}

// look answers rows of a table as they are now. The names in l are checked
// against what the platform may read of the table and its values go as
// arguments: nothing of a look is SQL.
func (d *database) look(ctx context.Context, name string, l connector.Look) (*connector.Looked, error) {
	t, rd := d.tables[name], d.readings[name]
	if t == nil || rd == nil || rd.skip == skipMachine {
		return nil, errNoTable
	}
	may := slices.DeleteFunc(t.asked(), func(c string) bool { return secretWords.MatchString(c) || t.col(c).kind == kindOther })
	check := func(col string) error {
		if !slices.Contains(may, col) {
			return connector.BadLook(fmt.Sprintf("%s has no column %q to look at; it has %s", name, col, strings.Join(may, ", ")))
		}
		return nil
	}
	var where []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return d.arg(len(args))
	}
	for _, w := range l.Where {
		if err := check(w.Column); err != nil {
			return nil, err
		}
		col := d.quote(w.Column)
		switch op := ops[w.Is]; {
		case op != "":
			v := w.Value
			if t.col(w.Column).kind == kindYesNo {
				yes := slices.Contains([]string{"yes", "true", "1"}, strings.ToLower(v))
				if d.engine != "postgres" {
					where = append(where, fmt.Sprintf("coalesce(%s, 0) %s %s", col, op, arg(map[bool]int{true: 1}[yes])))
					continue
				}
				where = append(where, fmt.Sprintf("coalesce(%s, false) %s %s", col, op, arg(yes)))
				continue
			}
			where = append(where, fmt.Sprintf("%s %s %s", col, op, arg(v)))
		case w.Is == "contains":
			where = append(where, d.holds(t.col(w.Column), w.Value, arg))
		case w.Is == "empty" && t.col(w.Column).kind == kindText:
			where = append(where, "("+col+" is null or "+col+" = '')")
		case w.Is == "empty":
			where = append(where, col+" is null")
		case w.Is == "filled" && t.col(w.Column).kind == kindText:
			where = append(where, "("+col+" is not null and "+col+" <> '')")
		case w.Is == "filled":
			where = append(where, col+" is not null")
		default:
			return nil, connector.BadLook(fmt.Sprintf("a condition is one of is, isNot, below, above, atMost, atLeast, contains, empty and filled, not %q", w.Is))
		}
	}
	// What is in the app's bin is gone, unless the look asks for it.
	where = append(where, d.kept(t, rd.deleted, func(c string) bool {
		return slices.ContainsFunc(l.Where, func(w connector.Where) bool { return w.Column == c })
	})...)
	for word := range strings.FieldsSeq(l.Search) {
		var any []string
		for _, c := range may {
			if k := t.col(c).kind; k == kindText || k == kindData {
				any = append(any, d.holds(t.col(c), word, arg))
			}
		}
		if len(any) == 0 {
			return nil, connector.BadLook(name + " has no text to search in")
		}
		where = append(where, "("+strings.Join(any, " or ")+")")
	}
	cols := l.Columns
	for _, c := range cols {
		if err := check(c); err != nil {
			return nil, err
		}
	}
	if len(cols) == 0 {
		cols = may
	}
	order := ""
	if l.Sort != "" {
		if err := check(l.Sort); err != nil {
			return nil, err
		}
		order = d.quote(l.Sort)
		if l.Down {
			order += " desc"
		}
	}
	cond := and(append(where, rd.seen)...)
	total, err := d.count(ctx, t, cond, args)
	if err != nil {
		return nil, d.wrong(err)
	}
	limit := limitOf(l)
	rows, err := d.rows(ctx, t, cols, cond, args, order, limit, max(0, l.Offset))
	if err != nil {
		return nil, d.wrong(err)
	}
	out := &connector.Looked{Total: total, Rows: []map[string]any{}}
	names, size := d.names(), 0
	for _, row := range rows {
		say := map[string]any{}
		for _, c := range cols {
			v := d.told(ctx, t, c, row[c], names, len(rows) > 1)
			if v == "" || v == "0" && strings.HasSuffix(strings.ToLower(c), "id") {
				continue
			}
			say[c] = v
			size += len(c) + len(v)
		}
		if size > lookBytes && len(out.Rows) > 0 {
			break
		}
		out.Rows = append(out.Rows, say)
	}
	out.More = max(0, l.Offset)+len(out.Rows) < total
	return out, nil
}

// kept are the conditions that a row is not in the app's bin, which the
// columns deleted say; one that asked names is left alone.
func (d *database) kept(t *table, deleted []string, asked func(col string) bool) []string {
	var where []string
	for _, c := range deleted {
		if asked != nil && asked(c) {
			continue
		}
		col := d.quote(c)
		switch k := t.col(c).kind; {
		case k == kindYesNo && d.engine == "postgres":
			where = append(where, "coalesce("+col+", false) = false")
		case k == kindYesNo || k == kindNumber:
			where = append(where, "coalesce("+col+", 0) = 0")
		case k == kindText:
			where = append(where, "("+col+" is null or "+col+" in ('', '0'))")
		default:
			where = append(where, col+" is null")
		}
	}
	return where
}

// told is a value as a look answers it: what it points to by name, a long
// text cut while there are several.
func (d *database) told(ctx context.Context, t *table, c string, raw any, names *naming, several bool) string {
	col := t.col(c)
	v := say(raw, col.kind, c)
	if of := d.pointed(t, col); of != nil && v != "" {
		if name := names.of(ctx, of, v); name != "" {
			return v + " (" + name + ")"
		}
		return v
	}
	if col.kind == kindText || col.kind == kindData {
		if random(v) && !slices.Contains(t.key, c) {
			return ""
		}
		v = written(v, col.kind)
	}
	most := lookBytes
	if several {
		most = lookCell
	}
	if len(v) > most {
		v = strings.ToValidUTF8(v[:most], "") + " ..."
	}
	return v
}

// holds is the condition that a column's text has the words in it.
func (d *database) holds(col *column, words string, arg func(any) string) string {
	var any []string
	for _, w := range lowered(words) {
		like := "%" + strings.NewReplacer(`!`, `!!`, `%`, `!%`, `_`, `!_`).Replace(w) + "%"
		any = append(any, "lower("+d.text(col.name, col.bytes)+") like "+arg(like)+" escape '!'")
	}
	return "(" + strings.Join(any, " or ") + ")"
}

// lowered are the ways words stand in what a database lowers: SQLite, and a
// PostgreSQL made without a language as the cell's are, leave Ü a capital
// (E-970), where a word starts with it or all of it is in capitals.
func lowered(words string) []string {
	low := strings.ToLower(words)
	raise := func(all bool) string {
		start := true
		return strings.Map(func(r rune) rune {
			first := start
			start = !unicode.IsLetter(r) && !unicode.IsNumber(r)
			if r > unicode.MaxASCII && (all || first) {
				return unicode.ToUpper(r)
			}
			return r
		}, low)
	}
	return slices.Compact([]string{low, raise(false), raise(true)})
}

// wrong tells a look that does not fit a column (a word where a number is)
// from trouble with the database.
func (d *database) wrong(err error) error {
	if s := err.Error(); strings.Contains(s, "invalid input syntax") || strings.Contains(s, "SQLSTATE 22") || strings.Contains(s, "SQLSTATE 42883") || strings.Contains(s, "Incorrect") {
		return connector.BadLook("a value does not fit its column: " + s)
	}
	return err
}
