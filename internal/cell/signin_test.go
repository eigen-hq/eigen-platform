package cell

import "testing"

// A Secret's key holds an admin's login when it names a secret and, with
// the Secret's name, an admin or the app, never a database or a service
// (E-420).
func TestAdminPassword(t *testing.T) {
	for _, c := range []struct {
		app, name, key string
		want           bool
	}{
		{"argocd", "argocd-initial-admin-secret", "password", true},
		{"rancher", "bootstrap-secret", "bootstrapPassword", true},
		{"wordpress", "wordpress", "wordpress-password", true},
		{"grafana", "grafana", "admin-password", true},
		{"grafana", "grafana", "admin-user", false},
		{"wiki", "wiki-postgresql", "postgres-password", false},
		{"wiki", "wiki-mariadb", "mariadb-root-password", false},
		{"wiki", "wiki-redis", "redis-password", false},
		{"wiki", "wiki", "smtp-password", false},
		{"wiki", "wiki-oidc", "client-secret", false},
		{"wiki", "wiki", "SECRET_KEY", false},
	} {
		if got := AdminPassword(c.app, c.name, c.key); got != c.want {
			t.Errorf("%s/%s: %v, want %v", c.name, c.key, got, c.want)
		}
	}
}
