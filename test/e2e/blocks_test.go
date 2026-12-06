//go:build e2e

package e2e

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/garage"
)

// testApp installs an app from its manifest through an approved change and
// removes it with its data when the test ends.
func (a *apiClient) testApp(t *testing.T, name, manifest string, timeout time.Duration) {
	t.Helper()
	a.removed(t, name)
	t.Cleanup(func() { a.removed(t, name) })
	change := a.propose(t, a, http.MethodPost, "/v0/apps", map[string]any{"manifestYaml": manifest})
	a.waitChange(t, change, timeout, "Succeeded")
}

// backupStatus is what the operator recorded for a backup.
func (tc *testCell) backupStatus(t *testing.T, name string) cellv1.BackupStatus {
	t.Helper()
	var b cellv1.Backup
	if err := tc.kube.Get(context.Background(), client.ObjectKey{Name: name}, &b); err != nil {
		t.Fatal(err)
	}
	return b.Status
}

// The app serves its bucket with rclone, reaching it with the key and
// address the templates give it; the test writes through the app's own
// container, as the app would.
const bucketApp = `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: t-s2-bucket
spec:
  title: Bucket test
  version: "1.76.0"
  source:
    image:
      repository: rclone/rclone
      args: ["serve", "http", "bucket:{{ .bucket.name }}", "--addr", ":8080"]
      env:
        - {name: BUCKET, value: "{{ .bucket.name }}"}
        - {name: PUBLIC_URL, value: "{{ .bucket.publicUrl }}"}
        - {name: RCLONE_CONFIG_BUCKET_TYPE, value: s3}
        - {name: RCLONE_CONFIG_BUCKET_PROVIDER, value: Other}
        - {name: RCLONE_CONFIG_BUCKET_ENDPOINT, value: "{{ .bucket.url }}"}
        - {name: RCLONE_CONFIG_BUCKET_REGION, value: "{{ .bucket.region }}"}
        - {name: RCLONE_CONFIG_BUCKET_FORCE_PATH_STYLE, value: "true"}
        - {name: RCLONE_CONFIG_BUCKET_NO_CHECK_BUCKET, value: "true"}
        - name: RCLONE_CONFIG_BUCKET_ACCESS_KEY_ID
          valueFrom: {secretKeyRef: {name: "{{ .bucket.secretName }}", key: accessKeyId}}
        - name: RCLONE_CONFIG_BUCKET_SECRET_ACCESS_KEY
          valueFrom: {secretKeyRef: {name: "{{ .bucket.secretName }}", key: secretAccessKey}}
  needs:
    bucket: true
    bucketPublic: true
  access:
    subdomain: t-s2-bucket
    port: 8080
    auth: {mode: proxy}
  health:
    path: /
    timeoutSeconds: 300
`

// A bucket of the app's own (E-300, E-303, E-305) on a real Garage: the
// app writes to it with its key, a backup takes the objects and a restore
// brings exactly those back; browsers reach it through presigned links at
// s3.<domain> with CORS for the app's own address only; removing the app
// with its data removes the bucket.
func TestBucketBlock(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const app = "t-s2-bucket"
	ns := "app-" + app
	admin.testApp(t, app, bucketApp, 10*time.Minute)

	inApp := func(script string) string {
		t.Helper()
		return kubectl(t, "-n", ns, "exec", "deploy/"+app, "-c", "app", "--", "sh", "-c", script)
	}
	objects := func() string {
		t.Helper()
		return strings.Join(strings.Fields(inApp(`rclone lsf bucket:$BUCKET`)), " ")
	}
	inApp(`echo before | rclone rcat bucket:$BUCKET/marker`)
	b := admin.backup(t, app)
	if !tc.backupStatus(t, b).Bucket {
		t.Fatalf("backup %s does not hold the bucket", b)
	}
	inApp(`echo after | rclone rcat bucket:$BUCKET/marker && echo late | rclone rcat bucket:$BUCKET/late`)
	admin.restore(t, app, b)
	if got := objects(); got != "marker" {
		t.Errorf("objects after the restore: %q, want only marker", got)
	}
	if got := inApp(`rclone cat bucket:$BUCKET/marker`); got != "before" {
		t.Errorf("marker after the restore: %q", got)
	}
	t.Logf("%s wrote to its bucket, backup %s held it, the restore brought back exactly its objects", app, b)

	// Signed links from outside (E-305).
	public := inApp(`printf %s "$PUBLIC_URL"`)
	if want := "https://" + tc.cfg.Host("s3"); public != want {
		t.Fatalf("publicUrl %q, want %q", public, want)
	}
	var key corev1.Secret
	if err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: "cell-bucket"}, &key); err != nil {
		t.Fatal(err)
	}
	bucket, id, secret := string(key.Data["bucket"]), string(key.Data["accessKeyId"]), string(key.Data["secretAccessKey"])
	object := public + "/" + bucket + "/upload.txt"
	origin := "https://" + tc.cfg.Host("t-s2-bucket")
	hc := tc.browser(t)
	preflight := func(from string) string {
		req, _ := http.NewRequest(http.MethodOptions, object, nil)
		req.Header.Set("Origin", from)
		req.Header.Set("Access-Control-Request-Method", http.MethodPut)
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		// A browser goes on only after a preflight answered 2xx.
		if resp.StatusCode/100 != 2 {
			return fmt.Sprintf("refused (HTTP %d)", resp.StatusCode)
		}
		return resp.Header.Get("Access-Control-Allow-Origin")
	}
	var allowed string
	waitFor(t, 2*time.Minute, func() error { // the route and its certificate follow the app
		allowed = preflight(origin)
		return check(allowed == origin, "preflight from %s: allowed %q", origin, allowed)
	})
	if got := preflight("https://elsewhere.example"); !strings.HasPrefix(got, "refused") {
		t.Errorf("preflight from another site allowed %q", got)
	}
	req, _ := http.NewRequest(http.MethodPut, presign(http.MethodPut, object, id, secret, time.Now()), strings.NewReader("from a browser"))
	req.Header.Set("Origin", origin)
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || resp.Header.Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("presigned upload: HTTP %d, allowed %q: %s", resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin"), body)
	}
	resp, err = hc.Get(presign(http.MethodGet, object, id, secret, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || body != "from a browser" {
		t.Fatalf("presigned download: HTTP %d %q", resp.StatusCode, body)
	}
	resp, err = hc.Get(object)
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); resp.StatusCode != http.StatusForbidden {
		t.Errorf("unsigned download: HTTP %d %.200s", resp.StatusCode, body)
	}
	if got := inApp(`rclone cat bucket:$BUCKET/upload.txt`); got != "from a browser" {
		t.Errorf("the app reads the upload as %q", got)
	}
	// Only the buckets of apps that ask are routed.
	var other corev1.Secret
	if err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: "app-forge", Name: "cell-bucket"}, &other); err == nil {
		resp, err := hc.Get(public + "/" + string(other.Data["bucket"]) + "/")
		if err != nil {
			t.Fatal(err)
		}
		if body := readBody(t, resp); resp.StatusCode != http.StatusNotFound || strings.Contains(body, "<Error>") {
			t.Errorf("another app's bucket at the public address: HTTP %d %.200s", resp.StatusCode, body)
		}
	}
	t.Logf("presigned upload and download at %s, CORS for %s only", public, origin)

	admin.removed(t, app)
	var token corev1.Secret
	if err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: "cell-s3"}, &token); err != nil {
		t.Fatal(err)
	}
	g := &garage.Client{URL: forward(t, "cell-s3", 3903), HTTP: &http.Client{Timeout: 30 * time.Second}}
	left, err := g.Buckets(context.Background(), string(token.Data["adminToken"]), ns+"-")
	if err != nil {
		t.Fatal(err)
	}
	if len(left) > 0 {
		t.Errorf("buckets left after removal with the data: %v", left)
	}
	waitFor(t, 2*time.Minute, func() error {
		resp, err := hc.Get(object)
		if err != nil {
			return nil // no route, no certificate: the address is closed
		}
		resp.Body.Close()
		return check(resp.StatusCode == http.StatusNotFound, "%s still answers %d", object, resp.StatusCode)
	})
}

// presign is a SigV4 presigned URL for rawURL, valid 10 minutes, as an app
// hands it to a browser.
func presign(method, rawURL, keyID, secret string, now time.Time) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	date, stamp := now.UTC().Format("20060102"), now.UTC().Format("20060102T150405Z")
	scope := date + "/us-east-1/s3/aws4_request"
	q := url.Values{
		"X-Amz-Algorithm":     {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":    {keyID + "/" + scope},
		"X-Amz-Date":          {stamp},
		"X-Amz-Expires":       {strconv.Itoa(600)},
		"X-Amz-SignedHeaders": {"host"},
	}
	query := strings.ReplaceAll(q.Encode(), "+", "%20")
	canonical := strings.Join([]string{method, u.EscapedPath(), query, "host:" + u.Host + "\n", "host", "UNSIGNED-PAYLOAD"}, "\n")
	sum := sha256.Sum256([]byte(canonical))
	mac := func(key []byte, data string) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte(data))
		return h.Sum(nil)
	}
	k := mac(mac(mac(mac([]byte("AWS4"+secret), date), "us-east-1"), "s3"), "aws4_request")
	sig := hex.EncodeToString(mac(k, "AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+hex.EncodeToString(sum[:])))
	return u.Scheme + "://" + u.Host + u.EscapedPath() + "?" + query + "&X-Amz-Signature=" + sig
}

// memosOn is Memos on a MariaDB or MySQL of its own: a real app that makes
// its tables there.
func memosOn(engine string) string {
	return fmt.Sprintf(`apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: t-s2-%[1]s
spec:
  title: Memos on %[1]s
  version: "26.11.1"
  digests:
    "26.11.1": sha256:5dcd6e6b973a55b964f2fe2ccdaa33319463ab448a23404ebb5d2acbd19299ba
  source:
    image:
      repository: neosmemo/memos
      env:
        - name: DB_PASSWORD
          valueFrom: {secretKeyRef: {name: "{{ .database.secretName }}", key: password}}
        - {name: MEMOS_DRIVER, value: mysql}
        - {name: MEMOS_DSN, value: "{{ .database.user }}:$(DB_PASSWORD)@tcp({{ .database.host }}:{{ .database.port }})/{{ .database.name }}"}
  needs:
    database:
      engine: %[1]s
  access:
    subdomain: t-s2-%[1]s
    port: 5230
    auth: {mode: proxy}
  health:
    path: /healthz
    timeoutSeconds: 600
`, engine)
}

// MariaDB and MySQL of the app's own (E-301): Memos runs on each, a backup
// holds the dump, a restore brings back what it held. One app at a time.
func TestMySQLBlock(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	for _, engine := range []string{"mariadb", "mysql"} {
		t.Run(engine, func(t *testing.T) {
			app := "t-s2-" + engine
			ns := "app-" + app
			admin.testApp(t, app, memosOn(engine), 15*time.Minute)
			// As the app's own user, over the server's TCP port.
			sql := func(query string) string {
				t.Helper()
				return kubectl(t, "-n", ns, "exec", "deploy/cell-mysql", "-c", "database", "--", "sh", "-c",
					`c=mariadb; command -v mariadb >/dev/null || c=mysql; `+
						`$c -h127.0.0.1 -u"${MARIADB_USER:-$MYSQL_USER}" -p"${MARIADB_PASSWORD:-$MYSQL_PASSWORD}" -N -B "${MARIADB_DATABASE:-$MYSQL_DATABASE}" -e "$0"`, query)
			}
			tables := sql("select count(*) from information_schema.tables where table_schema = database() and table_name = 'memo'")
			if tables != "1" {
				t.Fatalf("Memos made no table memo in its %s: %q", engine, tables)
			}
			write := func(v string) {
				sql("create table if not exists cell_marker (v text); delete from cell_marker; insert into cell_marker values ('" + v + "')")
			}
			write("before")
			b := admin.backup(t, app)
			if got := tc.backupStatus(t, b).Dump; got != engine {
				t.Fatalf("backup %s holds dump %q, want %s", b, got, engine)
			}
			write("after")
			admin.restore(t, app, b)
			if got := sql("select v from cell_marker"); got != "before" {
				t.Errorf("marker after the restore: %q", got)
			}
			admin.installed(t, app, 10*time.Minute)
			t.Logf("Memos on %s: backup %s with its dump, restored, the app runs again", engine, b)
		})
	}
}
