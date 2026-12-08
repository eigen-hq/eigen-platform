package api

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An admin adds a database of the cell on its own (E-372), PostgreSQL,
// MariaDB or MySQL (E-NEW); it is removed only once no app shares it.
func TestDatabaseOnItsOwn(t *testing.T) {
	block := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "ledger"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	shop := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: cellv1.AppSpec{
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/shop"}}, Needs: cellv1.Needs{SharedDatabase: "ledger"}}}
	h := newHarness(t, block, shop)
	for name, req := range map[string]map[string]any{
		"an engine":    {"name": "books", "database": map[string]any{"engine": "oracle"}},
		"a schema":     {"name": "information-schema", "database": map[string]any{"engine": "mariadb"}},
		"mysql's":      {"name": "mysql", "database": map[string]any{"engine": "mysql"}},
		"no name":      {"database": map[string]any{"engine": "postgres"}},
		"and catalog":  {"name": "books", "catalog": "notes", "database": map[string]any{"engine": "postgres"}},
		"and manifest": {"name": "books", "manifest": map[string]any{"version": "1"}, "database": map[string]any{"engine": "postgres"}},
	} {
		if code, body := h.do("POST", "/v0/apps", "admin", req); code != 400 {
			t.Errorf("%s: %d %v", name, code, body)
		}
	}
	code, body := h.do("POST", "/v0/apps", "admin", map[string]any{"name": "books", "database": map[string]any{"engine": "postgres", "size": "5Gi"}})
	if code != 202 || field(body, "action") != "install" || field(body, "patch", "source") == nil || field(body, "patch", "source", "image") != nil ||
		field(body, "patch", "needs", "database", "size") != "5Gi" || field(body, "patch", "access", "subdomain") != "db-books" {
		t.Fatalf("add a database: %d %v", code, body)
	}
	code, body = h.do("POST", "/v0/apps", "admin", map[string]any{"name": "orders", "database": map[string]any{"engine": "mysql", "size": "20Gi"}})
	if code != 202 || field(body, "patch", "version") != "mysql" || field(body, "patch", "access", "port") != float64(3306) || field(body, "patch", "needs", "database", "engine") != "mysql" {
		t.Fatalf("add a MySQL: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/apps/ledger", "admin", nil); code != 409 {
		t.Errorf("remove a shared database: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/apps/shop", "admin", nil); code != 202 {
		t.Errorf("remove its sharer: %d %v", code, body)
	}
}
