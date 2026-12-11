//go:build e2e && dr

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An app that opens its data only with what its cell made for it, as many
// do: what its database holds is encrypted with a generated key (Laravel's
// APP_KEY), and its first start wrote the database's password into a file
// of its own (Nextcloud's config.php). It serves only once it read its
// note, so its health check says whether it could.
const sealedApp = `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: t-sealed
spec:
  title: Sealed note
  version: "12.3.4"
  digests:
    "12.3.4": sha256:627879448e584e4483ca080e2278c504e222324a745185b4e313a4e9a5ae3bba
  source:
    image:
      repository: mariadb
      command: ["bash", "/cell/start.sh"]
      env:
        - name: KEY
          valueFrom: {secretKeyRef: {name: "{{ .secrets.key }}", key: password}}
        - name: DB_PASSWORD
          valueFrom: {secretKeyRef: {name: "{{ .database.secretName }}", key: password}}
        - {name: DB_HOST, value: "{{ .database.host }}"}
        - {name: DB_USER, value: "{{ .database.user }}"}
        - {name: DB_NAME, value: "{{ .database.name }}"}
      files:
        - path: /cell/start.sh
          content: |
            set -euo pipefail
            db() { mariadb -h "$DB_HOST" -u "$DB_USER" -p"$1" -N "$DB_NAME" -e "$2"; }
            cipher() { openssl enc -aes-256-cbc -pbkdf2 -a -A -pass env:KEY "$@"; }
            if [ ! -f /data/password ]; then
              openssl rand -hex 8 > /tmp/first
              db "$DB_PASSWORD" "CREATE OR REPLACE TABLE note AS SELECT '$(cipher < /tmp/first)' AS sealed"
              printf %s "$DB_PASSWORD" > /data/password
            fi
            db "$(cat /data/password)" 'SELECT sealed FROM note' > /tmp/sealed
            cipher -d < /tmp/sealed > /tmp/note
            exec perl -MIO::Socket::INET -e '$s = IO::Socket::INET->new(LocalPort => 8080, Listen => 5, ReuseAddr => 1) or die; while ($c = $s->accept) { <$c>; print $c "HTTP/1.0 200 OK\r\n\r\nopen"; close $c }'
  needs:
    secrets: [key]
    credentials:
      - {name: OUTSIDE_KEY, description: A key only a person knows, optional: true, without: Nothing from outside}
    database: {engine: mariadb}
    bucket: true
    volumes:
      - {name: data, size: 1Gi, mountPath: /data}
  access:
    subdomain: t-sealed
    port: 8080
    auth: {mode: proxy}
  health:
    path: /
    timeoutSeconds: 300
`

// sealed is what the app named app holds: its note, what a person entered
// for it, its bucket's name and the object in it.
func (tc *testCell) sealed(t *testing.T, app string) (note, entered, bucket, object string) {
	t.Helper()
	in := func(script string) string {
		return kubectl(t, "-n", "app-"+app, "exec", "deploy/"+app, "-c", "app", "--", "sh", "-c", script)
	}
	var key corev1.Secret
	if err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: "app-" + app, Name: "cell-bucket"}, &key); err != nil {
		t.Fatal(err)
	}
	bucket = string(key.Data["bucket"])
	resp, err := http.Get(presign(http.MethodGet, forward(t, "cell-s3", 3900)+"/"+bucket+"/letter", string(key.Data["accessKeyId"]), string(key.Data["secretAccessKey"]), time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if object = readBody(t, resp); resp.StatusCode != http.StatusOK {
		object = resp.Status
	}
	return in("cat /tmp/note"), in(`printf %s "$OUTSIDE_KEY"`), bucket, object
}

// Through the API: apps are restored into a fresh cell from their backups,
// with complete data, also one that opens its data only with the keys the
// lost cell made for it (E-500). Destroys and recreates the local
// cell; the backup bucket next to it survives, like a bucket at a
// provider. Run: make dr-test.
func TestRestoreIntoFreshCell(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	install := func(a *apiClient) {
		t.Helper()
		a.installedAs(t, "t-sealed", map[string]any{"manifestYaml": sealedApp}, 15*time.Minute)
	}
	install(admin)
	admin.do(t, http.MethodPut, "/v0/apps/t-sealed/credentials", map[string]any{"values": map[string]string{"OUTSIDE_KEY": "entered-by-a-person"}}, http.StatusNoContent)
	var key corev1.Secret
	if err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: "app-t-sealed", Name: "cell-bucket"}, &key); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPut, presign(http.MethodPut, forward(t, "cell-s3", 3900)+"/"+string(key.Data["bucket"])+"/letter",
		string(key.Data["accessKeyId"]), string(key.Data["secretAccessKey"]), time.Now()), strings.NewReader("in the bucket"))
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("write into the bucket: %v %v", resp, err)
	}
	waitFor(t, 3*time.Minute, func() error {
		out, err := exec.Command(filepath.Join(repoRoot(), "bin", "kubectl"), "-n", "app-t-sealed", "exec", "deploy/t-sealed", "-c", "app", "--", "sh", "-c", `cat /tmp/note >/dev/null && printf %s "$OUTSIDE_KEY"`).Output()
		return check(err == nil && string(out) == "entered-by-a-person", "the app does not run with the key a person entered yet: %v", err)
	})
	install(admin)
	note, entered, bucket, object := tc.sealed(t, "t-sealed")
	sealedBackup := admin.backup(t, "t-sealed")
	t.Logf("backup %s holds the note %s, sealed with the cell's key", sealedBackup, note)

	admin.installed(t, "forgejo", 15*time.Minute)
	m := marker{t: t, app: "forgejo"}
	m.write("survives-the-cell")
	backup := admin.backup(t, "forgejo")

	t.Log("destroying the cell")
	run(t, "make", "cell-down")
	run(t, "make", "cell-up")

	tc = newTestCell(t) // new cell: new CA, new identity, new credentials
	admin = tc.adminAPI(t)
	install(admin)
	if fresh, _, _, _ := tc.sealed(t, "t-sealed"); fresh == note {
		t.Fatal("fresh cell already has the note")
	}
	admin.restore(t, "t-sealed", sealedBackup)
	same := func(app string) {
		t.Helper()
		n, e, b, o := tc.sealed(t, app)
		if n != note || e != entered {
			t.Errorf("%s: note %q, a person's key %q; want %q, %q", app, n, e, note, entered)
		}
		if app == "t-sealed" && b != bucket {
			t.Errorf("%s: bucket %s, want the name its data knows, %s", app, b, bucket)
		}
		if o != object || o != "in the bucket" {
			t.Errorf("%s: the bucket holds %q, want %q", app, o, object)
		}
	}
	same("t-sealed")
	t.Log("the sealed app reads its note in the fresh cell")

	// A copy starts with keys of its own, as the weekly restore test's does,
	// so it runs only on what the backup holds.
	again := admin.backup(t, "t-sealed")
	change := admin.propose(t, admin, http.MethodPost, "/v0/apps/t-sealed/copy", map[string]any{"backup": again})
	admin.waitChange(t, change, 15*time.Minute, "Succeeded")
	waitFor(t, 15*time.Minute, func() error {
		var list cellv1.RestoreList
		if err := tc.kube.List(context.Background(), &list); err != nil {
			return err
		}
		for _, rs := range list.Items {
			if rs.Spec.App == "t-sealed-copy" {
				if rs.Status.Phase == cellv1.RunFailed {
					t.Fatalf("restore of the copy failed: %s", rs.Status.Message)
				}
				return check(rs.Status.Phase == cellv1.RunCompleted, "restore %s: %s %s", rs.Name, rs.Status.Step, rs.Status.Message)
			}
		}
		return fmt.Errorf("no restore of the copy yet")
	})
	admin.installedAs(t, "t-sealed-copy", nil, 10*time.Minute)
	same("t-sealed-copy")
	admin.removed(t, "t-sealed-copy")

	admin.installed(t, "forgejo", 15*time.Minute)
	m = marker{t: t, app: "forgejo"}
	if db, _ := m.read(); db == "survives-the-cell" {
		t.Fatal("fresh cell already has the data")
	}
	// The fresh cell knows the backup only from the bucket: it is named.
	admin.restore(t, "forgejo", backup)
	m.expect("survives-the-cell")

	// The restored app works with the new cell's identity.
	user, password := "e2e-user", e2ePassword
	admin.account(t, user, password)
	br := tc.browser(t)
	base := "https://" + tc.cfg.Host("git")
	readBody(t, tc.login(t, br, base+"/user/oauth2/cell", user, password))
	for _, ra := range referenceApps {
		if ra.name == "forgejo" {
			if got := ra.whoAmI(t, br, base); got != user {
				t.Fatalf("after restore: logged in as %q", got)
			}
		}
	}
}
