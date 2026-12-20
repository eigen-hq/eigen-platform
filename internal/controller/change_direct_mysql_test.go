package controller

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// TestRunSQL runs direct SQL on a real MariaDB and MySQL, when the
// environment names them, as the app's login (E-603), for example:
//
//	docker run -d --rm --name sqltest -e MARIADB_ROOT_PASSWORD=r -e MARIADB_DATABASE=wiki -e MARIADB_USER=wiki -e MARIADB_PASSWORD=w -p 127.0.0.1:53306:3306 mariadb:<MARIADB_VERSION>
//	CELL_TEST_MARIADB='wiki:w@tcp(127.0.0.1:53306)/wiki?tls=skip-verify' go test -run TestRunSQL ./internal/controller/
//
// CELL_TEST_MYSQL likewise with mysql:<MYSQL_VERSION> and MYSQL_ variables.
func TestRunSQL(t *testing.T) {
	ran := false
	for env, limit := range map[string]string{"CELL_TEST_MARIADB": "max_statement_time = 100", "CELL_TEST_MYSQL": "max_execution_time = 100000"} {
		dsn := os.Getenv(env)
		if dsn == "" {
			continue
		}
		ran = true
		t.Run(env, func(t *testing.T) {
			ctx := context.Background()
			do := func(text string, write bool) (string, error) {
				t.Helper()
				cfg, err := mysql.ParseDSN(dsn)
				if err != nil {
					t.Fatal(err)
				}
				return runSQL(ctx, cfg, limit, text, write)
			}
			refused := func(err error) uint16 {
				var e *mysql.MySQLError
				if errors.As(err, &e) {
					return e.Number
				}
				return 0
			}
			if out, err := do("DROP TABLE IF EXISTS cell_check; CREATE TABLE cell_check (id int PRIMARY KEY, name text); INSERT INTO cell_check VALUES (1, 'one'), (2, NULL)", true); err != nil ||
				out != "ran 3 statements; rows changed by each: 0, 0, 2\n" {
				t.Fatalf("a write: %q %v", out, err)
			}
			want := " id | name\n----+------\n 1  | one\n 2  | NULL\n(2 rows)\n"
			if out, err := do("SELECT id, name FROM cell_check ORDER BY id", false); err != nil || out != want {
				t.Errorf("a read: %q %v", out, err)
			}
			// What a read cannot do, whatever it says: the platform refuses
			// what starts otherwise than a query, the server writes past one.
			for _, text := range []string{"DELETE FROM cell_check", "ALTER USER CURRENT_USER() IDENTIFIED BY 'gone'", "CALL cell_wipe()",
				"BEGIN NOT ATOMIC SET SESSION TRANSACTION READ WRITE; COMMIT; DELETE FROM cell_check; COMMIT; END",
				"/*!BEGIN NOT ATOMIC SET SESSION TRANSACTION READ WRITE; COMMIT; DELETE FROM cell_check; COMMIT; END */"} {
				if _, err := do(text, false); !errors.As(err, new(*directStop)) {
					t.Errorf("a read ran %q: %v", text, err)
				}
			}
			if _, err := do("WITH c AS (SELECT 1) DELETE FROM cell_check", false); refused(err) != 1792 {
				t.Errorf("a read that writes past its first word: %v", err)
			}
			if _, err := do("SELECT 1; DELETE FROM cell_check", false); refused(err) != 1064 {
				t.Errorf("a read of two statements: %v", err)
			}
			// A failing write takes its row changes back.
			if _, err := do("UPDATE cell_check SET name = 'changed'; INSERT INTO cell_none VALUES (1)", true); refused(err) != 1146 {
				t.Errorf("a failing write: %v", err)
			}
			if out, err := do("SELECT id, name FROM cell_check ORDER BY id", false); err != nil || out != want {
				t.Errorf("after the refused reads and the failing write: %q %v", out, err)
			}
			if out, err := do("INSERT INTO cell_check SELECT seq, REPEAT('x', 100) FROM (WITH RECURSIVE s(seq) AS (SELECT 3 UNION ALL SELECT seq + 1 FROM s WHERE seq < 900) SELECT seq FROM s) n", true); err != nil || out != "ran: 898 rows changed\n" {
				t.Fatalf("many rows: %q %v", out, err)
			}
			if out, err := do("SELECT * FROM cell_check", false); err != nil || len(out) > directOutput+100 || !strings.HasSuffix(out, "[more rows: cut at 32 KiB]\n") {
				t.Errorf("a large read is %d bytes, ends %q: %v", len(out), out[len(out)-20:], err)
			}
			if _, err := do("DROP TABLE cell_check", true); err != nil {
				t.Error(err)
			}
		})
	}
	if !ran {
		t.Skip("CELL_TEST_MARIADB and CELL_TEST_MYSQL name no server")
	}
}
