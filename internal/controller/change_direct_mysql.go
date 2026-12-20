package controller

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Direct SQL in an app's MariaDB or MySQL (E-603). Unlike PostgreSQL it
// needs no pod: the operator reaches the server itself, as it does for the
// logins of the database's outside clients (E-418), over TLS that trusts
// only the server's own certificate (E-425), and as the app's own login,
// never as root.

// SQLRun runs text on the server cfg names: limit is the session's
// statement time limit, write whether it may change anything.
type SQLRun func(ctx context.Context, cfg *mysql.Config, limit, text string, write bool) (string, error)

// mysqlLogin is the app's own login on its MariaDB or MySQL, or why there
// is none.
func (r *ChangeReconciler) mysqlLogin(ctx context.Context, app *cellv1.App) (*mysql.Config, string, error) {
	ns := Namespace(app.Name)
	var login, cert corev1.Secret
	for name, s := range map[string]*corev1.Secret{mysqlName: &login, mysqlTLS: &cert} {
		if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, s); apierrors.IsNotFound(err) {
			return nil, "its database is not set up yet (no Secret " + name + ")", nil
		} else if err != nil {
			return nil, "", err
		}
	}
	addr := fmt.Sprintf("%s.%s.svc.cluster.local:%d", mysqlName, ns, mysqlPort)
	tlsCfg, err := serverTLS(addr, cert.Data[corev1.TLSCertKey])
	if err != nil {
		return nil, err.Error(), nil
	}
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.Net, cfg.Addr, cfg.DBName = string(login.Data["username"]), string(login.Data["password"]), "tcp", addr, dbName(app)
	cfg.TLS, cfg.Timeout = tlsCfg, 10*time.Second
	return cfg, "", nil
}

// runSQL is SQLRun on the server itself. A read is one statement, which
// the server makes sure of: the connection does not speak multi-statements,
// so it refuses a second. It starts with a reading keyword
// (cell.MySQLReadOnly), so it is no block or CALL that could commit. And
// the session's transactions are read-only, so the server refuses every
// write: rows, tables, the login itself (tried on both engines). A write may be several statements, without
// autocommit: a failing one takes back the row changes since the last
// change to a table's structure, which both engines commit at once.
func runSQL(ctx context.Context, cfg *mysql.Config, limit, text string, write bool) (string, error) {
	if !write && !cell.MySQLReadOnly(text) {
		return "", &directStop{"a read starts with " + strings.Join(cell.MySQLReads, ", ") + ", and holds no executable comment"}
	}
	cfg.MultiStatements = write
	// Until the agent's SQL runs, a failure changed nothing.
	unreached := func(err error) error { return &directStop{"it could not reach the database: " + err.Error()} }
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return "", unreached(err)
	}
	db := sql.OpenDB(connector)
	// Closing the connection takes back what no COMMIT kept.
	defer func() { _ = db.Close() }()
	conn, err := db.Conn(ctx)
	if err != nil {
		return "", unreached(err)
	}
	defer func() { _ = conn.Close() }()
	setup := "SET SESSION " + limit + ", SESSION innodb_lock_wait_timeout = 10, SESSION lock_wait_timeout = 10, SESSION autocommit = 0"
	if _, err := conn.ExecContext(ctx, setup); err != nil {
		return "", unreached(err)
	}
	if !write {
		if _, err := conn.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY"); err != nil {
			return "", unreached(err)
		}
		return sqlRows(ctx, conn, text)
	}
	var changed []int64
	if err := conn.Raw(func(c any) error {
		res, err := c.(driver.ExecerContext).ExecContext(ctx, text, nil)
		if err != nil {
			return err
		}
		changed = res.(mysql.Result).AllRowsAffected()
		return nil
	}); err != nil {
		return "", err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return "", err
	}
	if len(changed) == 1 {
		return fmt.Sprintf("ran: %d rows changed\n", changed[0]), nil
	}
	each := make([]string, len(changed))
	for i, n := range changed {
		each[i] = fmt.Sprint(n)
	}
	return fmt.Sprintf("ran %d statements; rows changed by each: %s\n", len(changed), strings.Join(each, ", ")), nil
}

// sqlRows is what a read returned as a table, its rows up to the bound of
// what a read keeps.
func sqlRows(ctx context.Context, conn *sql.Conn, text string) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	rows, err := conn.QueryContext(ctx, text)
	if err != nil {
		cancel()
		return "", err
	}
	// Canceled first: closing rows of a large table would read them all.
	defer func() { cancel(); _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return "", err
	}
	if len(cols) == 0 {
		return "done\n", nil
	}
	table := [][]string{cols}
	vals := make([]sql.RawBytes, len(cols))
	into := make([]any, len(cols))
	for i := range vals {
		into[i] = &vals[i]
	}
	size, cut := 0, false
	for !cut && rows.Next() {
		if err := rows.Scan(into...); err != nil {
			return "", err
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			row[i] = "NULL"
			if v != nil {
				row[i] = strings.ReplaceAll(string(v), "\n", `\n`)
			}
			size += len(row[i]) + 3
		}
		table = append(table, row)
		cut = size > directOutput
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return textTable(table, cut), nil
}

// textTable lays rows out as psql does: a header, a rule, the rows and
// their count. A column is as wide as its widest cell up to 40 characters;
// a longer cell overflows rather than widen every row.
func textTable(rows [][]string, cut bool) string {
	width := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, c := range row {
			width[i] = max(width[i], min(utf8.RuneCountInString(c), 40))
		}
	}
	var b strings.Builder
	line := func(row []string) {
		var l strings.Builder
		for i, c := range row {
			if i > 0 {
				l.WriteString(" |")
			}
			l.WriteString(" " + c + strings.Repeat(" ", max(0, width[i]-utf8.RuneCountInString(c))))
		}
		b.WriteString(strings.TrimRight(l.String(), " ") + "\n")
	}
	line(rows[0])
	for i, w := range width {
		if i > 0 {
			b.WriteString("+")
		}
		b.WriteString(strings.Repeat("-", w+2))
	}
	b.WriteString("\n")
	for _, row := range rows[1:] {
		line(row)
	}
	switch n := len(rows) - 1; {
	case cut:
		b.WriteString("[more rows: cut at 32 KiB]\n")
	case n == 1:
		b.WriteString("(1 row)\n")
	default:
		fmt.Fprintf(&b, "(%d rows)\n", n)
	}
	return b.String()
}
