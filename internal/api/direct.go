package api

import (
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strings"
	"unicode"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Direct access to an app's files and database (E-536): the last resort,
// for a recovery or an emergency, when the app's API, CLI and tools cannot
// do it (the app does not start, its data is broken). It skips what the
// app does itself, so an admin approves each step, reads included, the
// agent says why the usual way does not work, and the change log keeps it
// as direct access. The operator does the access; agents only propose it.

// directReason is the reason every direct access carries.
func directReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 10 {
		return "", &Error{Status: http.StatusBadRequest, Code: "no-reason", Msg: "Say why the app's own ways cannot do it",
			Detail: "Direct access skips the app's own checks, side effects and sign-in. An admin approves it after reading why the app's API, its command line and its tools cannot do the job.",
			Next:   []Step{{Text: "Give reason: what you tried through the app, and why it does not work (the app does not start, its data is broken)."}}}
	}
	return reason, nil
}

// directPath checks a path on the app's volumes, as its containers see it.
func directPath(app *cellv1.App, p string) error {
	if !strings.HasPrefix(p, "/") || path.Clean(p) != p || len(p) > 1000 || strings.IndexFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return errorf(http.StatusBadRequest, "path %q: an absolute path as the app's containers see it, without .. or a trailing slash", p)
	}
	if _, _, ok := app.Spec.VolumeAt(p); !ok {
		var mounts []string
		for _, v := range app.Spec.Needs.Volumes {
			if v.MountPath != "" {
				mounts = append(mounts, v.MountPath)
			}
		}
		detail := app.Name + " keeps no files on volumes of its own here."
		if len(mounts) > 0 {
			detail = app.Name + " keeps its files on " + strings.Join(mounts, ", ") + "."
		}
		return &Error{Status: http.StatusConflict, Code: "not-on-a-volume", Msg: p + " is on none of " + app.Name + "'s volumes",
			Detail: detail + " Only those hold its data; the rest of a container is its image, which a restart brings back.",
			Next:   []Step{{Text: "Name a path on one of its volumes (getApp: needs.volumes)."}}}
	}
	return nil
}

func (s *Server) directOf(w http.ResponseWriter, r *http.Request, c *Caller, reason string, d *cellv1.ChangeDirect) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if reason, err = directReason(reason); err != nil {
		return err
	}
	switch d.Kind {
	case cellv1.DirectList, cellv1.DirectRead, cellv1.DirectEdit:
		err = directPath(app, d.Path)
	default:
		err = directSQL(app, d)
	}
	if err != nil {
		return err
	}
	risk := "high"
	if d.Reads() {
		risk = "low"
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "direct", Reason: reason, Risk: risk, Direct: d})
}

// listAppFiles lists a folder on the app's volumes.
func (s *Server) listAppFiles(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	return s.directOf(w, r, c, req.Reason, &cellv1.ChangeDirect{Kind: cellv1.DirectList, Path: req.Path})
}

// readAppFile reads a file on the app's volumes.
func (s *Server) readAppFile(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	return s.directOf(w, r, c, req.Reason, &cellv1.ChangeDirect{Kind: cellv1.DirectRead, Path: req.Path})
}

// editAppFile replaces text in a file on the app's volumes. Never a whole
// file: what an agent read had its secrets withheld, and writing that back
// would put "<withheld>" where a password was.
func (s *Server) editAppFile(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Path   string            `json:"path"`
		Edits  []cellv1.FileEdit `json:"edits"`
		Reason string            `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if len(req.Edits) == 0 || len(req.Edits) > 10 {
		return errorf(http.StatusBadRequest, "edits: 1 to 10 replacements, each an old text that occurs once in the file and its new text")
	}
	for i, e := range req.Edits {
		if e.Old == "" || len(e.Old) > 8000 || len(e.New) > 8000 {
			return errorf(http.StatusBadRequest, "edit %d: old is the text to replace, 1 to 8000 bytes; new at most 8000", i+1)
		}
		if strings.Contains(e.Old, "<withheld") || strings.Contains(e.New, "<withheld") {
			return &Error{Status: http.StatusBadRequest, Code: "withheld", Msg: fmt.Sprintf("Edit %d holds a secret you did not see", i+1),
				Detail: "Where the read showed <withheld>, the file holds a secret that never reached you. An edit with it would put that text in its place.",
				Next:   []Step{{Text: "Replace only text around the secret; the platform leaves it as it is."}}}
		}
	}
	return s.directOf(w, r, c, req.Reason, &cellv1.ChangeDirect{Kind: cellv1.DirectEdit, Path: req.Path, Edits: req.Edits})
}

// runAppSql runs SQL in the app's own database, as the app's own role.
func (s *Server) runAppSql(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		SQL    string `json:"sql"`
		Write  bool   `json:"write"`
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	d := &cellv1.ChangeDirect{Kind: cellv1.DirectQuery, SQL: strings.TrimSpace(req.SQL)}
	if req.Write {
		d.Kind = cellv1.DirectSQL
	}
	return s.directOf(w, r, c, req.Reason, d)
}

// directSQL checks SQL for the app's own database: PostgreSQL, MariaDB or
// MySQL. A read is one statement that the platform, not the agent's word,
// makes sure changes nothing: PostgreSQL runs it in a read-only
// transaction, MariaDB and MySQL in a read-only session that takes one
// statement (E-603).
func directSQL(app *cellv1.App, d *cellv1.ChangeDirect) error {
	db := app.Spec.Needs.Database
	switch {
	case app.Spec.Needs.SharedDatabase != "":
		return &Error{Status: http.StatusConflict, Code: "shared-database", Msg: app.Name + " uses the database " + app.Spec.Needs.SharedDatabase,
			Detail: "Its data lives in the database " + app.Spec.Needs.SharedDatabase + " shares with other apps, and a rollback would take all of them back.",
			Next:   []Step{{Text: "Run it on " + app.Spec.Needs.SharedDatabase + " itself, whose rollback is its own.", Operation: "runAppSql"}}}
	case db == nil:
		return &Error{Status: http.StatusConflict, Code: "no-database", Msg: app.Name + " has no database of the cell",
			Detail: "Only a database the cell runs for the app is reachable here; an app may keep its data in files instead.",
			Next:   []Step{{Text: "Look at its files.", Operation: "listAppFiles"}}}
	}
	if d.SQL == "" || len(d.SQL) > 20000 || strings.IndexFunc(d.SQL, func(r rune) bool { return !unicode.IsPrint(r) && !unicode.IsSpace(r) }) >= 0 {
		return errorf(http.StatusBadRequest, "sql: up to 20000 characters of SQL, without characters that do not show")
	}
	// psql runs a string that starts with a backslash as its own command,
	// \! a shell among them. MariaDB and MySQL get the SQL from the
	// operator itself, past any client.
	if db.Engine == "postgres" && strings.HasPrefix(d.SQL, `\`) {
		return errorf(http.StatusBadRequest, "sql: SQL only, no psql command")
	}
	if d.Kind == cellv1.DirectQuery && db.Engine != "postgres" && !cell.MySQLReadOnly(d.SQL) {
		return &Error{Status: http.StatusBadRequest, Code: "only-reads", Msg: "A read in " + db.Engine + " starts with " + strings.Join(cell.MySQLReads, ", "),
			Detail: "A read runs at once without a backup. MariaDB runs a block (BEGIN NOT ATOMIC ... END) or a procedure as one statement that may commit and write, so a read is a query that only reads, without an executable comment (/*! */).",
			Next:   []Step{{Text: "Ask with SELECT, SHOW or DESCRIBE."}, {Text: "Or set write: true, which backs the app up first.", Operation: "runAppSql"}}}
	}
	if d.Kind == cellv1.DirectQuery && statements(d.SQL, db.Engine != "postgres") != 1 {
		return &Error{Status: http.StatusBadRequest, Code: "one-statement", Msg: "A read is one statement",
			Detail: "A read runs at once without a backup, so the platform makes sure it only reads: one statement in a read-only transaction. A second could end that transaction.",
			Next:   []Step{{Text: "Send one statement per read."}, {Text: "Or set write: true, which backs the app up first.", Operation: "runAppSql"}}}
	}
	return nil
}

var dollarTag = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)?\$`)

// statements counts the statements in sql as PostgreSQL splits them: at
// semicolons outside strings, quoted names, dollar quotes and comments.
// Nothing but space and comments after the last semicolon is no statement.
// With mysql, as MariaDB and MySQL split them: backslashes escape in
// strings, # starts a comment, comments do not nest and there are no
// dollar quotes. Only an early answer: the database itself refuses a
// second statement in a read.
func statements(sql string, mysql bool) int {
	ident := func(c byte) bool {
		return c == '_' || c == '$' || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z' || c >= 0x80
	}
	quoted := func(i int, q byte, esc bool) int {
		for i++; i < len(sql); i++ {
			if esc && sql[i] == '\\' {
				i++
			} else if sql[i] == q {
				if i+1 < len(sql) && sql[i+1] == q {
					i++
					continue
				}
				break
			}
		}
		return i
	}
	n, open := 0, false
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case c == ';':
			if open {
				n, open = n+1, false
			}
			continue
		case strings.HasPrefix(sql[i:], "--") && (!mysql || i+2 == len(sql) || sql[i+2] <= ' '), mysql && c == '#':
			if j := strings.IndexByte(sql[i:], '\n'); j >= 0 {
				i += j
			} else {
				i = len(sql)
			}
			continue
		case strings.HasPrefix(sql[i:], "/*"):
			for depth := 0; i < len(sql); i++ {
				if strings.HasPrefix(sql[i:], "/*") && (!mysql || depth == 0) {
					depth, i = depth+1, i+1
				} else if strings.HasPrefix(sql[i:], "*/") {
					if depth, i = depth-1, i+1; depth == 0 {
						break
					}
				}
			}
			continue
		case unicode.IsSpace(rune(c)):
			continue
		}
		open = true
		switch {
		case c == '\'' && mysql, c == '"' && mysql:
			i = quoted(i, c, true)
		case c == '\'':
			// E'...' takes backslash escapes; a plain string does not.
			i = quoted(i, c, i > 0 && sql[i-1]|0x20 == 'e' && (i < 2 || !ident(sql[i-2])))
		case c == '"', c == '`' && mysql:
			for i++; i < len(sql) && sql[i] != c; i++ {
			}
		case c == '$' && !mysql && (i == 0 || !ident(sql[i-1])):
			if tag := dollarTag.FindString(sql[i:]); tag != "" {
				if end := strings.Index(sql[i+len(tag):], tag); end >= 0 {
					i += len(tag) + end + len(tag) - 1
				} else {
					i = len(sql)
				}
			}
		case ident(c):
			for i+1 < len(sql) && ident(sql[i+1]) {
				i++
			}
		}
	}
	if open {
		n++
	}
	return n
}
