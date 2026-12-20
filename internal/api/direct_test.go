package api

import (
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A read the platform runs without a backup is one statement: a second
// could end its read-only transaction (E-536).
func TestStatements(t *testing.T) {
	for sql, want := range map[string]int{
		"select 1":                                1,
		"select 1;":                               1,
		"select 1; -- done":                       1,
		"select 1; /* a; b */":                    1,
		"select ';' from t":                       1,
		"select 'it''s; fine'":                    1,
		`select E'a\'; delete from t'`:            1,
		`select 'a\'; delete from t; --'`:         2,
		`select "a;b" from t`:                     1,
		"select $$a; b$$":                         1,
		"select $x$ a; $$ b $x$":                  1,
		"select a$b; delete from t":               2,
		"/* a /* nested; */ still; */ select 1":   1,
		"select 1; delete from t":                 2,
		"commit; begin read write; delete from t": 3,
		"do $$ begin delete from t; end $$":       1,
		";;":                                      0,
	} {
		if got := statements(sql, false); got != want {
			t.Errorf("%q: %d statements, want %d", sql, got, want)
		}
	}
	// As MariaDB and MySQL split them (E-603).
	for sql, want := range map[string]int{
		"select 1;":                                    1,
		`select 'it\'s; fine'`:                         1,
		`select "a\"; b" from t`:                       1,
		"select `a;b` from t":                          1,
		"select 1 # a; b":                              1,
		"select 1 -- a; b":                             1,
		"select 1 --a; b":                              2,
		"select 1 /* a /* b */ ; delete from t":        2,
		"select $$; delete from t; $$":                 3,
		"select 1; set session transaction read write": 2,
	} {
		if got := statements(sql, true); got != want {
			t.Errorf("MariaDB %q: %d statements, want %d", sql, got, want)
		}
	}
}

// Direct access waits for an admin, carries why the app's own ways do not
// work, reaches only the app's volumes and its own database,
// and never writes back a secret the agent did not see (E-536).
func TestDirectAccess(t *testing.T) {
	app := installed("notes", "oidc")
	app.Spec.Needs.Volumes = []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/var/www/html"}}
	app.Spec.Needs.Database = &cellv1.Database{Engine: "postgres"}
	wiki := installed("wiki", "oidc")
	wiki.Spec.Needs.Database = &cellv1.Database{Engine: "mariadb"}
	h := newHarness(t, app, wiki)
	h.agentTask = agentWork
	why := "The app does not start: its log names a parse error in config.php."
	for name, c := range map[string]struct {
		path string
		body map[string]any
		code int
	}{
		"no reason":      {"files/read", map[string]any{"path": "/var/www/html/config/config.php"}, 400},
		"off the volume": {"files/read", map[string]any{"path": "/etc/passwd", "reason": why}, 409},
		"a dotted path":  {"files/list", map[string]any{"path": "/var/www/html/../../etc", "reason": why}, 400},
		"a withheld secret": {"files/edit", map[string]any{"path": "/var/www/html/config/config.php", "reason": why,
			"edits": []map[string]string{{"old": "'secret' =<withheld>", "new": "'secret' => 'x',"}}}, 400},
		"two statements": {"database/sql", map[string]any{"sql": "commit; delete from users", "reason": why}, 400},
		"a psql command": {"database/sql", map[string]any{"sql": `\! id`, "reason": why, "write": true}, 400},
	} {
		if code, body := h.do("POST", "/v0/apps/notes/"+c.path, "agent", c.body); code != c.code {
			t.Errorf("%s: %d %v", name, code, body)
		}
	}
	// MariaDB and MySQL as PostgreSQL (E-603), their dialect counted.
	if code, body := h.do("POST", "/v0/apps/wiki/database/sql", "admin", map[string]any{"sql": `select 'it\'s; fine'`, "reason": why}); code != 202 || field(body, "risk") != "low" || field(body, "direct", "kind") != "query" {
		t.Errorf("a read in MariaDB: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/wiki/database/sql", "admin", map[string]any{"sql": "BEGIN NOT ATOMIC COMMIT; DELETE FROM pages; END", "reason": why}); code != 400 || field(body, "code") != "only-reads" {
		t.Errorf("a block as a read in MariaDB: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/wiki/database/sql", "admin", map[string]any{"sql": "select 1 # a; b\n; delete from pages", "reason": why}); code != 400 || field(body, "code") != "one-statement" {
		t.Errorf("two statements in MariaDB: %d %v", code, body)
	}
	// A read waits for an admin too.
	code, body := h.do("POST", "/v0/apps/notes/files/read", "agent", map[string]any{"path": "/var/www/html/config/config.php", "reason": why})
	if code != 202 || field(body, "action") != "direct" || field(body, "risk") != "low" || field(body, "approval", "decision") != nil ||
		field(body, "direct", "path") != "/var/www/html/config/config.php" || field(body, "reason") != why {
		t.Errorf("a read: %d %v", code, body)
	}
	code, body = h.do("POST", "/v0/apps/notes/database/sql", "agent", map[string]any{"sql": "alter table oc_users add column x int", "write": true, "reason": why})
	if code != 202 || field(body, "risk") != "high" || field(body, "direct", "kind") != "sql" || field(body, "approval", "decision") != nil {
		t.Errorf("a write: %d %v", code, body)
	}
	if s := (cellv1.ChangeRequestSpec{Action: "direct"}).ForAdmin(app); s == "" {
		t.Error("a person's own app's owner would decide on direct access to its data")
	}
}
