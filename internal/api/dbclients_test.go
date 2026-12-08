package api

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin gives a client outside the cell a login to an app's database
// and sees its password once (E-370); databases of company apps open,
// PostgreSQL, MariaDB and MySQL alike (E-418).
func TestDatabaseClients(t *testing.T) {
	db := func(name, engine, owner string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Owner: owner, Needs: cellv1.Needs{Database: &cellv1.Database{Engine: engine}}},
			Status: cellv1.AppStatus{Outside: &cellv1.OutsideStatus{State: "Open", Port: 5432, Mesh: cell.MeshHost}}}
	}
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.DatabaseClients}},
		db("report-db", "postgres", ""), db("shop", "mariadb", ""), db("crm", "mysql", ""), db("mine", "postgres", "admin-user"), db("adas", "postgres", "ada"),
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "plain"}})
	add := func(role, app string, body map[string]any) (int, any) {
		return h.do("POST", "/v0/apps/"+app+"/database/clients", role, body)
	}
	if code, _ := add("agent", "report-db", map[string]any{"name": "bi"}); code != 403 {
		t.Errorf("agent adds a client: %d", code)
	}
	for app, body := range map[string]map[string]any{
		"report-db": {"name": "BI"}, "plain": {"name": "bi"},
		// A personal app's database opens to its owner's devices only (E-430).
		"mine": {"name": "laptop", "public": true},
		// MySQL's logins take 32 characters: outside_ and 24.
		"crm": {"name": "monthly-revenue-reporting"},
	} {
		if code, got := add("admin", app, body); code != 400 {
			t.Errorf("%s %v: %d %v", app, body, code, got)
		}
	}
	if code, got := add("admin", "adas", map[string]any{"name": "bi"}); code != 403 {
		t.Errorf("an admin opens someone else's personal database: %d %v", code, got)
	}
	if code, got := add("admin", "mine", map[string]any{"name": "dbeaver"}); code != 201 || field(got, "owner") != "admin-user" || field(got, "public") != false {
		t.Errorf("the owner opens their personal app's database: %d %v", code, got)
	}
	code, got := add("admin", "report-db", map[string]any{"name": "bi"})
	password, _ := field(got, "password").(string)
	if code != 201 || len(password) < 20 || field(got, "user") != "outside_bi" || field(got, "database") != "report_db" || field(got, "engine") != "postgres" ||
		field(got, "write") != false || field(got, "outside", "mesh") != cell.MeshHost {
		t.Fatalf("add: %d %v", code, got)
	}
	if code, _ := add("admin", "report-db", map[string]any{"name": "bi"}); code != 409 {
		t.Errorf("again: %d", code)
	}
	ctx := context.Background()
	var store corev1.Secret
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.DatabaseClients}, &store); err != nil || string(store.Data["report-db.bi"]) != password {
		t.Errorf("password stored: %v %q", err, store.Data["report-db.bi"])
	}
	if code, _ := add("admin", "report-db", map[string]any{"name": "etl", "write": true, "public": true}); code != 201 {
		t.Errorf("second client: %d", code)
	}
	if code, got := add("admin", "shop", map[string]any{"name": "power-bi"}); code != 201 || field(got, "engine") != "mariadb" || field(got, "user") != "outside_power_bi" {
		t.Errorf("a MariaDB's client: %d %v", code, got)
	}
	if code, got := add("admin", "crm", map[string]any{"name": "monthly-revenue-reportin"}); code != 201 || field(got, "engine") != "mysql" {
		t.Errorf("a MySQL's client of 24 characters: %d %v", code, got)
	}
	code, got = h.do("GET", "/v0/databases/clients", "admin", nil)
	list, _ := got.([]any)
	if code != 200 || len(list) != 5 || field(list[2], "name") != "bi" || field(list[3], "public") != true || field(list[2], "password") != nil ||
		field(list[0], "engine") != "mysql" || field(list[1], "owner") != "admin-user" || field(list[4], "engine") != "mariadb" {
		t.Errorf("list: %d %v", code, got)
	}
	if code, _ := h.do("DELETE", "/v0/apps/report-db/database/clients/bi", "admin", nil); code != 204 {
		t.Errorf("remove: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/apps/report-db/database/clients/bi", "admin", nil); code != 404 {
		t.Errorf("remove again: %d", code)
	}
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.DatabaseClients}, &store); err != nil || store.Data["report-db.bi"] != nil || store.Data["report-db.etl"] == nil {
		t.Errorf("passwords after removal: %v %v", err, store.Data)
	}
}
