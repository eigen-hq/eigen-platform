package appdata

import (
	"context"
	"path"
	"slices"
	"strings"
)

// Shared is what an app's manifest says everyone who opens the app sees in
// it (E-1194, spec.knowledge.shared). With one of them nothing else of the
// app is read: a table no rule names is only read as far as its rows belong
// to shared ones, as a comment belongs to its document, so what a new
// version of the app adds stays out until someone says who sees it.
type Shared struct {
	// Table is the table, as the platform names it.
	Table string `json:"table"`
	// Where says in the database's own SQL which of its rows are shared.
	Where string `json:"where"`
	// Alone is a table of labels: whose label is not shared may be.
	Alone bool `json:"alone,omitempty"`
	// Files are those its rows name.
	Files []SharedFiles `json:"files,omitempty"`
}

// SharedFiles are the files below In that Column names.
type SharedFiles struct {
	In     string `json:"in"`
	Column string `json:"column"`
}

// maxNested is how far a folder in a folder is followed up.
const maxNested = 6

// rulesOf are the rules for the tables of one database, in goes before
// their names.
func (r *Reader) rulesOf(in string) map[string]*Shared {
	out := map[string]*Shared{}
	for i := range r.cfg.Shared {
		s := &r.cfg.Shared[i]
		if name, ok := strings.CutPrefix(s.Table, in); ok && (in != "" || !strings.Contains(name, liteMark)) {
			out[name] = s
		}
	}
	return out
}

// seen is the condition a row of t meets when everyone in the app sees it,
// empty for every row; ok is false for a table nobody said that of.
func (d *database) seen(t *table, above ...*table) (cond string, ok bool) {
	if d.rules == nil {
		return "", true
	}
	var conds, links []string
	rule := d.rules[t.says()]
	if rule != nil {
		conds = append(conds, "("+rule.Where+")")
	}
	above = append(slices.Clone(above), t)
	for i := range t.cols {
		c := &t.cols[i]
		o := d.pointed(t, c)
		if o == nil || o.col(o.key[0]).kind != c.kind {
			continue
		}
		of := d.rules[o.says()]
		if of != nil && of.Alone {
			continue
		}
		var theirs string
		if n := len(above); slices.Contains(above, o) && (o != t || of == nil || n > maxNested && above[n-1-maxNested] == t) {
			// A circle: its own rule has to do.
			if of == nil {
				continue
			}
			theirs = "(" + of.Where + ")"
		} else if theirs, ok = d.seen(o, above...); !ok {
			continue
		}
		col := d.quote(c.name)
		conds = append(conds, "("+col+" is null or "+col+" in (select "+d.quote(o.key[0])+" from "+d.from(o)+" where "+theirs+"))")
		links = append(links, col+" is not null")
	}
	if rule == nil {
		if len(links) == 0 {
			return "", false
		}
		conds = append(conds, "("+strings.Join(links, " or ")+")")
	}
	return strings.Join(conds, " and "), true
}

// and joins conditions, those that are there.
func and(conds ...string) string {
	return strings.Join(slices.DeleteFunc(conds, func(c string) bool { return c == "" }), " and ")
}

// sharedFiles are the ids of the files that belong to shared rows, asked
// anew each time: a document may have become private since.
func (r *Reader) sharedFiles(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	for _, s := range r.cfg.Shared {
		if len(s.Files) == 0 {
			continue
		}
		d, name := r.server, s.Table
		if file, table, ok := strings.Cut(s.Table, liteMark); ok {
			d, name = nil, table
			if c := r.lite[file]; c != nil && c.refresh(ctx, r.cfg.Tmp) == nil {
				d = c.database
			}
		}
		if d == nil || d.tables[name] == nil {
			continue
		}
		t := d.tables[name]
		cond, _ := d.seen(t)
		for _, f := range s.Files {
			if t.col(f.Column) == nil {
				r.cfg.Log.Warn("the files of a table are not read: it has no such column", "table", s.Table, "column", f.Column)
				continue
			}
			err := d.each(ctx, t, []string{f.Column}, and(cond, and(d.kept(t, deletedOf(t), nil)...)), nil, "", maxWalk, 0, func(row map[string]any) {
				if v := say(row[f.Column], kindText, ""); v != "" && !strings.Contains(v, "..") {
					out[docID(path.Join(f.In, v))] = true
				}
			})
			if err != nil {
				r.cfg.Log.Warn("which files are shared", "table", s.Table, "error", err)
			}
		}
	}
	return out
}
