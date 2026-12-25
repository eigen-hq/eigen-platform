package appdata

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"modernc.org/sqlite" // also registers the driver
)

// Server is an app's own database server.
type Server struct {
	// Engine is postgres, or mysql for MariaDB and MySQL.
	Engine string
	// Addr is host:port.
	Addr, User, Password, Name string
	// Cert is the certificate the server shows (PEM), for mysql.
	Cert []byte
}

// kind is what a column holds.
type kind string

const (
	kindText   kind = "text"
	kindData   kind = "data" // JSON
	kindNumber kind = "number"
	kindYesNo  kind = "yesno"
	kindTime   kind = "time"
	kindBytes  kind = "bytes" // text once a sample shows that it is
	kindOther  kind = ""      // arrays, shapes: never read
)

type column struct {
	name string
	kind kind
	// of is the table whose key its value is.
	of string
	// bytes is text the app keeps in a column of bytes.
	bytes bool
}

type table struct {
	// schema is empty where the engine's own does.
	schema, name string
	cols         []column
	key          []string
}

// says is how the platform names the table.
func (t *table) says() string {
	if t.schema == "" {
		return t.name
	}
	return t.schema + "." + t.name
}

func (t *table) col(name string) *column {
	for i := range t.cols {
		if t.cols[i].name == name {
			return &t.cols[i]
		}
	}
	return nil
}

// database is one an app keeps its data in, opened to read only.
type database struct {
	db *sql.DB
	dialect
	// readings are how its tables are read, as the last List found them.
	readings map[string]*reading
	tables   map[string]*table
	// points is what each column of them points to, once asked.
	points map[*column]*table
	// rules say what of it everyone in the app sees, nil for all of it.
	rules map[string]*Shared
}

// dialect is how an engine says things.
type dialect struct {
	engine string
	// back is the quote of names, `"` or "`".
	back string
}

func (d dialect) quote(name string) string {
	return d.back + strings.ReplaceAll(name, d.back, d.back+d.back) + d.back
}

func (d dialect) from(t *table) string {
	if t.schema == "" {
		return d.quote(t.name)
	}
	return d.quote(t.schema) + "." + d.quote(t.name)
}

func (d dialect) arg(n int) string {
	if d.engine == "postgres" {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

// text is the column's value as text, to search it.
func (d dialect) text(col string, bytes bool) string {
	switch d.engine {
	case "postgres":
		if bytes {
			return "encode(" + d.quote(col) + ", 'escape')"
		}
		return d.quote(col) + "::text"
	case "mysql":
		return "cast(" + d.quote(col) + " as char)"
	}
	return "cast(" + d.quote(col) + " as text)"
}

func (s *Server) open() (*database, error) {
	switch s.Engine {
	case "postgres":
		cfg, err := pgx.ParseConfig((&url.URL{Scheme: "postgres", User: url.UserPassword(s.User, s.Password), Host: s.Addr, Path: "/" + s.Name, RawQuery: "sslmode=prefer&connect_timeout=10"}).String())
		if err != nil {
			return nil, err
		}
		// The server refuses every write of this login's sessions.
		cfg.RuntimeParams["default_transaction_read_only"] = "on"
		cfg.RuntimeParams["statement_timeout"] = "30000"
		cfg.RuntimeParams["application_name"] = "cell-connector"
		// Types the app made (enums, citext) come as text.
		cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		return &database{db: few(stdlib.OpenDB(*cfg)), dialect: dialect{"postgres", `"`}}, nil
	case "mysql":
		cfg := mysql.NewConfig()
		cfg.User, cfg.Passwd, cfg.Net, cfg.Addr, cfg.DBName = s.User, s.Password, "tcp", s.Addr, s.Name
		cfg.Timeout, cfg.ReadTimeout, cfg.ParseTime = 10*time.Second, 60*time.Second, true
		cfg.InterpolateParams = true
		if len(s.Cert) > 0 {
			host, _, err := net.SplitHostPort(s.Addr)
			if err != nil {
				return nil, err
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(s.Cert) {
				return nil, errors.New("the server's certificate is no PEM")
			}
			cfg.TLS = &tls.Config{RootCAs: pool, ServerName: host, MinVersion: tls.VersionTLS12}
		}
		c, err := mysql.NewConnector(cfg)
		if err != nil {
			return nil, err
		}
		return &database{db: few(sql.OpenDB(readOnly{c})), dialect: dialect{"mysql", "`"}}, nil
	}
	return nil, fmt.Errorf("engine %q", s.Engine)
}

func few(db *sql.DB) *sql.DB {
	// One question at a time: the app's people come first.
	db.SetMaxOpenConns(2)
	db.SetConnMaxIdleTime(time.Minute)
	return db
}

// readOnly has the server refuse every write of each new session.
type readOnly struct{ driver.Connector }

func (r readOnly) Connect(ctx context.Context) (driver.Conn, error) {
	c, err := r.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	x, ok := c.(driver.ExecerContext)
	if !ok {
		_ = c.Close()
		return nil, errors.New("this driver sets no session to read only")
	}
	if _, err := x.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY", nil); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// openLite opens a copy of an SQLite file.
func openLite(path string) (*database, error) {
	_ = sqlite.Driver{}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", OmitHost: true, Path: path, RawQuery: "_pragma=query_only(1)&_pragma=trusted_schema(0)"}).String())
	if err != nil {
		return nil, err
	}
	return &database{db: few(db), dialect: dialect{"sqlite", `"`}}, nil
}

// catalog reads which tables there are, with their columns, keys and what
// they point to.
func (d *database) catalog(ctx context.Context) (map[string]*table, error) {
	switch d.engine {
	case "postgres":
		return d.catalogOf(ctx, `select case when n.nspname = 'public' then '' else n.nspname end, c.relname, a.attname,
				case when t.typname in ('json', 'jsonb') then 'json' when t.typname = 'uuid' then 'uuid' when t.typname = 'bytea' then 'bytes'
				when t.typcategory in ('S', 'E') then 'text' when t.typcategory = 'N' then 'number' when t.typcategory = 'B' then 'bool'
				when t.typcategory = 'D' then 'time' else '' end,
				coalesce(a.attnum = any(i.indkey), false),
				coalesce((select r.relname from pg_constraint f join pg_class r on r.oid = f.confrelid where f.contype = 'f' and f.conrelid = c.oid and f.conkey = array[a.attnum] limit 1), '')
			from pg_class c join pg_namespace n on n.oid = c.relnamespace join pg_attribute a on a.attrelid = c.oid join pg_type t on t.oid = a.atttypid
			left join pg_index i on i.indrelid = c.oid and i.indisprimary
			where c.relkind in ('r', 'p') and not c.relispartition and n.nspname not in ('pg_catalog', 'information_schema') and n.nspname not like 'pg\_%'
			and a.attnum > 0 and not a.attisdropped order by 1, 2, a.attnum`)
	case "mysql":
		return d.catalogOf(ctx, `select '', c.table_name, c.column_name, case when c.column_type = 'tinyint(1)' then 'bool' else lower(c.data_type) end, c.column_key = 'PRI',
				coalesce((select max(k.referenced_table_name) from information_schema.key_column_usage k where k.table_schema = c.table_schema and k.table_name = c.table_name and k.column_name = c.column_name and k.referenced_table_name is not null), '')
			from information_schema.columns c join information_schema.tables t on t.table_schema = c.table_schema and t.table_name = c.table_name
			where c.table_schema = database() and t.table_type = 'BASE TABLE' order by c.table_name, c.ordinal_position`)
	}
	return d.catalogOf(ctx, `select '', l.name, c.name, lower(c.type), c.pk > 0, coalesce((select max(f."table") from pragma_foreign_key_list(l.name) f where f."from" = c.name), '')
		from pragma_table_list l join pragma_table_info(l.name) c
		where l.schema = 'main' and l.type = 'table' and l.name not like 'sqlite\_%' escape '\' order by l.name, c.cid`)
}

func (d *database) catalogOf(ctx context.Context, query string) (map[string]*table, error) {
	rows, err := d.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("reading which tables there are: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]*table{}
	for rows.Next() {
		var schema, name, col, typ, of string
		var key bool
		if err := rows.Scan(&schema, &name, &col, &typ, &key, &of); err != nil {
			return nil, err
		}
		t := &table{schema: schema, name: name}
		if have := out[t.says()]; have != nil {
			t = have
		}
		out[t.says()] = t
		t.cols = append(t.cols, column{name: col, kind: kindOf(typ), of: of})
		if key {
			t.key = append(t.key, col)
		}
	}
	return out, rows.Err()
}

// kindOf reads a type's name, MySQL's or whatever an SQLite table was
// declared with.
func kindOf(typ string) kind {
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(typ, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("json"):
		return kindData
	case has("char", "text", "clob", "enum", "uuid", "string"), typ == "set":
		return kindText
	case has("bool"):
		return kindYesNo
	case has("date", "time", "year"):
		return kindTime
	case has("blob", "binary", "bytes"):
		return kindBytes
	case has("int", "num", "dec", "real", "float", "double"):
		return kindNumber
	}
	return kindOther
}
