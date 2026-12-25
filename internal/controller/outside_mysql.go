package controller

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Clients outside the cell on an app's MariaDB or MySQL (E-418): no
// operator runs these servers (E-301), so the cell's operator keeps their
// outside_ logins equal to the client list, as root over TLS that checks
// the server's own certificate (E-425). Their logins exist only at
// 127.0.0.1, where the relay of the outside port connects from, and a
// locked anonymous login there refuses every other (E-429): root, the
// app's login, any login an app made.

// MySQLLogin is a login a client outside the cell gets on a MariaDB or
// MySQL: its password, and whether it changes data or only reads.
type MySQLLogin struct {
	Password string
	Write    bool
}

// MySQLLogins makes the server at addr hold exactly the outside_ logins of
// want (by user) on database, root logging in with rootPassword to the
// server that shows serverCert (PEM).
type MySQLLogins func(ctx context.Context, addr, rootPassword string, serverCert []byte, database string, want map[string]MySQLLogin) error

// mysqlPatience is how long a server may take for all of its logins. The apps
// wait in one line behind it: one that takes the call and stays silent would
// hold up the care of them all (E-1244).
var mysqlPatience = 30 * time.Second

// mysqlResync is how often the logins are made again without a change.
const mysqlResync = 10 * time.Minute

type mysqlSync struct {
	with string
	at   time.Time
}

// syncMySQLOutside makes the server of app hold the logins of clients and
// no other outside_ login. It asks the server only when the clients or its
// volume changed, or mysqlResync passed: logins live on the volume.
func (r *AppReconciler) syncMySQLOutside(ctx context.Context, app *cellv1.App, clients map[string]cell.DatabaseClient, store *corev1.Secret) error {
	ns := Namespace(app.Name)
	var pvc corev1.PersistentVolumeClaim
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: mysqlName}, &pvc); err != nil {
		return client.IgnoreNotFound(err) // no server yet: nothing to log in to
	}
	want := map[string]MySQLLogin{}
	with := string(pvc.UID)
	for _, name := range slices.Sorted(maps.Keys(clients)) {
		password := store.Data[cell.DatabaseClientKey(app.Name, name)]
		if len(password) == 0 {
			continue // the API writes it first: none means it was removed
		}
		user := cell.DatabaseClientUser(name)
		want[user] = MySQLLogin{Password: string(password), Write: clients[name].Write}
		with += fmt.Sprintf("\n%s %t %s", user, clients[name].Write, password)
	}
	with = fmt.Sprintf("%x", sha256.Sum256([]byte(with)))
	if v, ok := r.mysqlSynced.Load(app.Name); ok && v.(mysqlSync).with == with && r.now().Sub(v.(mysqlSync).at) < mysqlResync {
		return nil
	}
	var root, cert corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: mysqlRoot}, &root); err != nil {
		return err
	}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: mysqlTLS}, &cert); err != nil {
		return err
	}
	logins := r.MySQLLogins
	if logins == nil {
		logins = syncMySQLLogins
	}
	addr := mysqlAddr(ns)
	if err := logins(ctx, addr, string(root.Data["rootPassword"]), cert.Data[corev1.TLSCertKey], dbName(app), want); err != nil {
		return fmt.Errorf("making the logins of the database's clients: %w", err)
	}
	r.mysqlSynced.Store(app.Name, mysqlSync{with: with, at: r.now()})
	return nil
}

// outsideHost is where the outside port's relay connects from.
const outsideHost = "127.0.0.1"

var (
	mysqlOutsideUser = regexp.MustCompile(`^outside_[a-z0-9_]+$`)
	// mysqlHost is a host an earlier login of a client may have.
	mysqlHost   = regexp.MustCompile(`^[0-9a-z.:%_-]+$`)
	mysqlSecret = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	mysqlSchema = regexp.MustCompile(`^[a-z0-9_]+$`)
)

// syncMySQLLogins is MySQLLogins on the server itself. Every value lands
// in SQL as a literal, so each is checked against the few characters the
// platform makes it of.
func syncMySQLLogins(ctx context.Context, addr, rootPassword string, serverCert []byte, database string, want map[string]MySQLLogin) error {
	if !mysqlSchema.MatchString(database) {
		return fmt.Errorf("database name %q", database)
	}
	for user, l := range want {
		if !mysqlOutsideUser.MatchString(user) || !mysqlSecret.MatchString(l.Password) {
			return fmt.Errorf("login %q or its password has a character the platform does not make", user)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, mysqlPatience)
	defer cancel()
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.Net, cfg.Addr = "root", rootPassword, "tcp", addr
	tlsCfg, err := serverTLS(addr, serverCert)
	if err != nil {
		return err
	}
	cfg.TLS = tlsCfg
	cfg.Timeout = 10 * time.Second
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return err
	}
	db := sql.OpenDB(connector)
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	exec := func(stmt string) error {
		_, err := db.ExecContext(ctx, stmt)
		return err
	}
	// The anonymous login at 127.0.0.1 is the most specific match there for
	// any name but the clients' own, and it is locked.
	if err := exec("CREATE USER IF NOT EXISTS ''@'127.0.0.1' ACCOUNT LOCK"); err != nil {
		return fmt.Errorf("locking the outside port: %w", err)
	}
	have, err := column(ctx, db, `SELECT CONCAT(User, '@', Host) FROM mysql.user WHERE User LIKE 'outside\_%'`)
	if err != nil {
		return err
	}
	// A session keeps the rights and the login it started with on both
	// engines, also past DROP USER and REVOKE: it ends.
	endSessions := func(user string) error {
		ids, err := column(ctx, db, fmt.Sprintf("SELECT ID FROM information_schema.PROCESSLIST WHERE USER = '%s'", user))
		if err != nil {
			return err
		}
		for _, id := range ids {
			var gone *mysql.MySQLError
			if err := exec("KILL " + id); err != nil && (!errors.As(err, &gone) || gone.Number != 1094) { // ended meanwhile
				return err
			}
		}
		return nil
	}
	for _, login := range have {
		user, host, _ := strings.Cut(login, "@")
		if _, ok := want[user]; (ok && host == outsideHost) || !mysqlOutsideUser.MatchString(user) || !mysqlHost.MatchString(host) {
			continue
		}
		// Dropped first, so it cannot log in again.
		if err := exec(fmt.Sprintf("DROP USER IF EXISTS '%s'@'%s'", user, host)); err != nil {
			return err
		}
		if err := endSessions(user); err != nil {
			return err
		}
	}
	// A backslash makes _ in a grant's database name literal: else my_sql
	// would match the server's own schema mysql.
	on := fmt.Sprintf("`%s`.*", strings.ReplaceAll(database, "_", `\_`))
	for _, user := range slices.Sorted(maps.Keys(want)) {
		l, who := want[user], fmt.Sprintf("'%s'@'%s'", user, outsideHost)
		stmts := []string{
			fmt.Sprintf("CREATE USER IF NOT EXISTS %s IDENTIFIED BY '%s' REQUIRE SSL", who, l.Password),
			fmt.Sprintf("ALTER USER %s IDENTIFIED BY '%s' REQUIRE SSL", who, l.Password),
		}
		// Granting only adds, so a client's reads never stop while its
		// rights are made again.
		grant := "SELECT, SHOW VIEW"
		if l.Write {
			grant += ", INSERT, UPDATE, DELETE"
		}
		stmts = append(stmts, fmt.Sprintf("GRANT %s ON %s TO %s", grant, on, who))
		for _, s := range stmts {
			if err := exec(s); err != nil {
				return fmt.Errorf("%s: %w", strings.Fields(s)[0], err)
			}
		}
		if l.Write {
			continue
		}
		// A client that wrote before (removed and added again) loses that;
		// MySQL refuses to revoke what a login does not hold.
		grants, err := column(ctx, db, "SHOW GRANTS FOR "+who)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(grants, func(g string) bool { return strings.Contains(g, " INSERT") }) {
			continue
		}
		if err := exec(fmt.Sprintf("REVOKE INSERT, UPDATE, DELETE ON %s FROM %s", on, who)); err != nil {
			return fmt.Errorf("REVOKE: %w", err)
		}
		if err := endSessions(user); err != nil {
			return err
		}
	}
	return nil
}

// serverTLS trusts only serverCert, the certificate the platform made for
// the server at addr (E-425): the root password goes to no other server.
// MySQL 9's root needs TLS to log in by password at all.
func serverTLS(addr string, serverCert []byte) (*tls.Config, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(serverCert) {
		return nil, fmt.Errorf("the server's certificate in Secret %s is no PEM", mysqlTLS)
	}
	return &tls.Config{RootCAs: pool, ServerName: host, MinVersion: tls.VersionTLS12}, nil
}

// column is the first column of query's rows, as text.
func column(ctx context.Context, db *sql.DB, query string) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
