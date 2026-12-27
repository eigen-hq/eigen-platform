package deploy

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

// docs returns the documents of a manifest in base/ of the given kind, with
// placeholders filled in.
func docs(t *testing.T, file, kind string) []string {
	t.Helper()
	rendered := os.Expand(read(t, "base/"+file), func(string) string { return "x" })
	var out []string
	for doc := range strings.SplitSeq(rendered, "\n---\n") {
		var meta struct{ Kind string }
		if err := yaml.Unmarshal([]byte(doc), &meta); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if meta.Kind == kind {
			out = append(out, doc)
		}
	}
	return out
}

func deployments(t *testing.T, file string) []appsv1.Deployment {
	t.Helper()
	var out []appsv1.Deployment
	for _, doc := range docs(t, file, "Deployment") {
		var d appsv1.Deployment
		if err := yaml.UnmarshalStrict([]byte(doc), &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		t.Fatalf("%s: no Deployment", file)
	}
	return out
}

func platformToken(t *testing.T, where string, env []corev1.EnvVar, name string) {
	t.Helper()
	for _, e := range env {
		if e.Name != name {
			continue
		}
		if r := e.ValueFrom; r == nil || r.SecretKeyRef == nil || r.SecretKeyRef.Name != "identity-platform" || r.SecretKeyRef.Key != "token" {
			t.Errorf("%s: %s is not identity-platform/token: %+v", where, name, e)
		}
		return
	}
	t.Errorf("%s: no %s", where, name)
}

// Operator and API sign in to Keycloak as client cell-platform with the
// secret the installer creates; Keycloak's realm import sets that client's
// secret from the same Secret (E-235).
func TestPlatformClientSecret(t *testing.T) {
	for _, f := range []string{"api.yaml", "operator.yaml"} {
		for _, d := range deployments(t, f) {
			for _, c := range d.Spec.Template.Spec.Containers {
				platformToken(t, f+" "+c.Name, c.Env, "CELL_PLATFORM_SECRET")
			}
		}
	}
	for _, d := range deployments(t, "identity.yaml") {
		platformToken(t, "keycloak", d.Spec.Template.Spec.Containers[0].Env, "cell_platform_token")
	}
	if !strings.Contains(read(t, "bootstrap.sh"), "\nensure_secret cell-system identity-platform Opaque token=\"$(rand)\"\n") {
		t.Error("bootstrap.sh does not create Secret identity-platform")
	}
}

// Keycloak starts only once the database it signs in to answers (E-622), and
// one from a lost cell's archive has this cell's secret of the platform's own
// client by then (E-871).
func TestKeycloakWaitsForItsDatabase(t *testing.T) {
	for _, d := range deployments(t, "identity.yaml") {
		spec := d.Spec.Template.Spec
		if len(spec.InitContainers) != 2 {
			t.Fatalf("%d init containers in Keycloak's pod", len(spec.InitContainers))
		}
		for _, e := range spec.Containers[0].Env {
			if e.Name != "KC_DB_URL" {
				continue
			}
			host, _, _ := strings.Cut(strings.TrimPrefix(e.Value, "jdbc:postgresql://"), "/")
			// The last one before the server, so nothing comes between.
			first := spec.InitContainers[1]
			waits := ""
			for _, e := range first.Env {
				if e.Name == "PGHOST" {
					waits = e.Value + ":5432"
				}
			}
			cmd := strings.Join(first.Command, " ")
			if waits != host || !strings.Contains(cmd, "until psql") {
				t.Errorf("Keycloak uses %s, its init container waits for %s with %q", host, waits, cmd)
			}
			if !strings.Contains(cmd, "update client set secret = :'token' where client_id = 'cell-platform'") {
				t.Errorf("a restored database keeps the lost cell's secret: %q", cmd)
			}
			platformToken(t, "Keycloak's start", first.Env, "cell_platform_token")
			return
		}
	}
	t.Error("Keycloak has no KC_DB_URL")
}

// Keycloak starts without fitting itself to its settings again (E-1119), and
// refuses to when a setting differs from the one it was built with.
func TestKeycloakIsBuiltAhead(t *testing.T) {
	for _, d := range deployments(t, "identity.yaml") {
		spec := d.Spec.Template.Spec
		build, server := spec.InitContainers[0], spec.Containers[0]
		if !slices.Contains(server.Args, "--optimized") {
			t.Errorf("Keycloak starts with %q", server.Args)
		}
		if build.Image != server.Image || len(build.Env) == 0 {
			t.Errorf("Keycloak is built from %s with %d settings and runs from %s", build.Image, len(build.Env), server.Image)
		}
		for _, e := range build.Env {
			// What Java may take is no setting of Keycloak's (E-1252).
			if !strings.HasPrefix(e.Name, "KC_") {
				continue
			}
			if !slices.ContainsFunc(server.Env, func(o corev1.EnvVar) bool { return o.Name == e.Name && o.Value == e.Value }) {
				t.Errorf("Keycloak is built with %s=%s and starts with another value", e.Name, e.Value)
			}
		}
	}
}

// The installer asks first whether a release changes the sign-in at all
// (E-1454), and for that its file has to be whole: what is exported only later
// passes for a change, and the one that runs lends its room at every update.
func TestTheSignInIsComparedWhole(t *testing.T) {
	before, _, asks := strings.Cut(read(t, "bootstrap.sh"), "=$(identity_strategy)\n")
	if !asks {
		t.Fatal("bootstrap.sh does not ask how the sign-in changes")
	}
	exported := exports(before)
	for _, m := range regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*)`).FindAllStringSubmatch(read(t, "base/identity.yaml"), -1) {
		if m[1] != "IDENTITY_STRATEGY" && !exported[m[1]] {
			t.Errorf("the installer exports %s only after it has compared the sign-in", m[1])
		}
	}
}

// The realm the cell starts with: the platform's client takes its secret
// from the pod, and the first admin must replace the password the installer
// shows once.
func TestRealm(t *testing.T) {
	var realm struct {
		Realm   string
		Clients []struct {
			ClientID               string
			Secret                 string
			ServiceAccountsEnabled bool
		}
		Users []struct {
			Username    string
			Credentials []struct {
				Value     string
				Temporary bool
			}
		}
	}
	for _, doc := range docs(t, "identity.yaml", "ConfigMap") {
		var cm corev1.ConfigMap
		if err := yaml.Unmarshal([]byte(doc), &cm); err != nil {
			t.Fatal(err)
		}
		if cm.Name == "identity-realm" {
			// docs() filled ${...} with "x"; read the raw file for the values.
			if err := json.Unmarshal([]byte(cm.Data["cell.json"]), &realm); err != nil {
				t.Fatal(err)
			}
		}
	}
	if realm.Realm != "cell" {
		t.Fatalf("realm %q", realm.Realm)
	}
	raw := read(t, "base/identity.yaml")
	found := false
	for _, c := range realm.Clients {
		if c.ClientID == "cell-platform" {
			found = c.ServiceAccountsEnabled && strings.Contains(raw, `"secret": "${cell_platform_token}"`)
		}
	}
	if !found {
		t.Error("no service-account client cell-platform with the secret from the pod")
	}
	for _, u := range realm.Users {
		if u.Username == "admin" {
			if len(u.Credentials) != 1 || !u.Credentials[0].Temporary || !strings.Contains(raw, `"value": "${cell_admin_password}"`) {
				t.Errorf("admin credentials %+v", u.Credentials)
			}
			return
		}
	}
	t.Error("no admin in the realm")
}

// Headscale signs in at the cell's Keycloak realm: with another issuer its
// OIDC discovery fails and the mesh does not start (E-56, E-235).
func TestMeshIssuer(t *testing.T) {
	for _, doc := range docs(t, "mesh.yaml", "ConfigMap") {
		var cm corev1.ConfigMap
		if err := yaml.Unmarshal([]byte(doc), &cm); err != nil {
			t.Fatal(err)
		}
		if cm.Name != "cell-mesh" {
			continue
		}
		var cfg struct{ OIDC struct{ Issuer string } }
		if err := yaml.Unmarshal([]byte(cm.Data["config.yaml"]), &cfg); err != nil {
			t.Fatal(err)
		}
		// docs() filled ${CELL_DOMAIN} with "x".
		if want := keycloak.Issuer("https://auth.x"); cfg.OIDC.Issuer != want {
			t.Errorf("mesh issuer %q, want %q", cfg.OIDC.Issuer, want)
		}
		return
	}
	t.Fatal("no ConfigMap cell-mesh")
}

// Devices outside dial the relay at the address it advertises: behind a
// router with 1:1 NAT that is CELL_PUBLIC_IP, never the ingress address.
func TestMeshRelayAddress(t *testing.T) {
	for line := range strings.SplitSeq(read(t, "base/mesh.yaml"), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "ipv4:"); ok {
			if strings.TrimSpace(v) != "${CELL_RELAY_IP}" {
				t.Errorf("the relay advertises %q, want ${CELL_RELAY_IP}", strings.TrimSpace(v))
			}
			return
		}
	}
	t.Fatal("mesh.yaml has no relay ipv4")
}
