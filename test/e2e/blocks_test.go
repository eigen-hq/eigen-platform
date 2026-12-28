//go:build e2e

package e2e

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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
	// The cell's restore test may have copied it (E-318): the copy goes too.
	a.removed(t, name+"-rtest")
	a.removed(t, name)
	t.Cleanup(func() { a.removed(t, name); a.removed(t, name+"-rtest") })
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
	got := preflight("https://elsewhere.example")
	t.Logf("preflight from another site: %s", got)
	if !strings.HasPrefix(got, "refused") {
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
			// As the app's own user, on the server's socket: at 127.0.0.1
			// only clients outside the cell log in (E-429).
			sql := func(query string) string {
				t.Helper()
				return kubectl(t, "-n", ns, "exec", "deploy/cell-mysql", "-c", "database", "--", "sh", "-c",
					`c=mariadb; command -v mariadb >/dev/null || c=mysql; `+
						`$c -u"${MARIADB_USER:-$MYSQL_USER}" -p"${MARIADB_PASSWORD:-$MYSQL_PASSWORD}" -N -B "${MARIADB_DATABASE:-$MYSQL_DATABASE}" -e "$0"`, query)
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
			admin.installedAs(t, app, nil, 10*time.Minute)
			t.Logf("Memos on %s: backup %s with its dump, restored, the app runs again", engine, b)
		})
	}
}

const pgApp = `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: t-s2-pg
spec:
  title: Database for clients outside
  version: "1.12.0"
  source:
    image:
      repository: traefik/whoami
      tag: "v{{ .app.version }}"
  needs:
    database: {engine: postgres}
  access:
    subdomain: t-s2-pg
    port: 80
    auth: {mode: proxy}
  health:
    path: /health
    timeoutSeconds: 300
`

// Clients outside the cell reach an app's PostgreSQL (E-370): a login per
// client, read only unless it writes, TLS only; the mesh's router forwards
// the database's port, and the cell's address takes it only while a client
// connects from the internet. E2E_HOLD (a duration) keeps the database open
// to the internet that long, for a client on another machine.
func TestDatabaseOutside(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const app = "t-s2-pg"
	ns := "app-" + app
	admin.testApp(t, app, pgApp, 10*time.Minute)
	m := marker{t: t, app: app}
	m.sql("create table if not exists cell_marker (v text); delete from cell_marker; insert into cell_marker values ('app')")

	add := func(body map[string]any) string {
		t.Helper()
		return field(admin.do(t, http.MethodPost, "/v0/apps/"+app+"/database/clients", body, http.StatusCreated), "password").(string)
	}
	outside := func(want func(o any) bool) any {
		t.Helper()
		var o any
		waitFor(t, 3*time.Minute, func() error {
			for _, c := range admin.do(t, http.MethodGet, "/v0/databases/clients", nil, http.StatusOK).([]any) {
				if field(c, "app") == app {
					o = field(c, "outside")
				}
			}
			return check(want(o), "outside %v", o)
		})
		return o
	}
	bi, etl := add(map[string]any{"name": "bi"}), add(map[string]any{"name": "etl", "write": true})
	o := outside(func(o any) bool { return field(o, "state") == "Open" && field(o, "public") == nil })
	port := int(field(o, "port").(float64))
	if field(o, "mesh") != "cell.mesh.internal" {
		t.Errorf("mesh %v", o)
	}

	// The logins, from a client in the cell on the database's Service.
	image := kubectl(t, "-n", "cell-system", "get", "deploy", "cell-operator", "-o", `jsonpath={.spec.template.spec.containers[0].env[?(@.name=="POSTGRES_IMAGE")].value}`)
	pod := fmt.Sprintf("psql-%d", time.Now().UnixNano()%1e6)
	// A Service just made is not served everywhere at once.
	script := `until pg_isready -q -h cell-outside -p "$PORT" -t 2; do sleep 1; done
q() { PGPASSWORD="$2" psql "host=cell-outside port=$PORT dbname=t_s2_pg user=$1 sslmode=$3 connect_timeout=10" -tAc "$4" 2>&1 | tr '\n' ' '; echo; }
echo "BI-READ:$(q outside_bi "$BI" require 'select v from cell_marker')"
echo "BI-WRITE:$(q outside_bi "$BI" require "insert into cell_marker values ('bi')")"
echo "ETL-WRITE:$(q outside_etl "$ETL" require "insert into cell_marker values ('etl')")"
echo "BI-PLAIN:$(q outside_bi "$BI" disable 'select 1')"
echo "BI-TLS:$(q outside_bi "$BI" require 'select ssl from pg_stat_ssl where pid = pg_backend_pid()')"
echo DONE`
	kubectl(t, "-n", ns, "run", pod, "--restart=Never", "--image="+image, fmt.Sprintf("--env=PORT=%d", port), "--env=BI="+bi, "--env=ETL="+etl, "--command", "--", "sh", "-c", script)
	defer kubectl(t, "-n", ns, "delete", "pod", pod, "--wait=false")
	kubectl(t, "-n", ns, "wait", "pod/"+pod, "--for=jsonpath={.status.phase}=Succeeded", "--timeout=3m")
	got := map[string]string{}
	for _, l := range strings.Split(kubectl(t, "-n", ns, "logs", pod), "\n") {
		if k, v, ok := strings.Cut(l, ":"); ok {
			got[k] = strings.TrimSpace(v)
		}
	}
	t.Logf("logins: %v", got)
	if got["BI-READ"] != "app" || !strings.Contains(got["BI-WRITE"], "permission denied") || got["ETL-WRITE"] != "INSERT 0 1" ||
		!strings.Contains(got["BI-PLAIN"], "SSL required") || got["BI-TLS"] != "t" {
		t.Errorf("logins: %v", got)
	}

	// The mesh sleeps until a device comes (E-1468): its first question wakes
	// it. This cell may be too young for it to sleep yet.
	kubectl(t, "-n", "cell-system", "scale", "--replicas=0", "deployment/cell-mesh", "deployment/cell-mesh-router")
	kubectl(t, "-n", "cell-system", "wait", "pod", "-l", "app.kubernetes.io/name in (cell-mesh, cell-mesh-router)", "--for=delete", "--timeout=2m")
	waitFor(t, 3*time.Minute, func() error {
		res, err := tc.browser(t).Get("https://mesh." + tc.cfg.Domain + "/key?v=130")
		if err != nil {
			return err
		}
		defer res.Body.Close()
		key, err := io.ReadAll(res.Body)
		return errors.Join(err, check(strings.Contains(string(key), "mkey:"), "the mesh's key: %s %s", res.Status, key))
	})
	kubectl(t, "-n", "cell-system", "rollout", "status", "deployment/cell-mesh-router", "--timeout=3m")

	// Devices in the mesh: the router forwards the port to the database.
	router := kubectl(t, "-n", "cell-system", "get", "pod", "-l", "app.kubernetes.io/name=cell-mesh-router", "-o", "jsonpath={.items[0].metadata.name}")
	waitFor(t, 3*time.Minute, func() error { // the mounted forwards follow within a minute or so
		serve := kubectl(t, "-n", "cell-system", "exec", router, "-c", "tailscale", "--", "tailscale", "serve", "status", "--json")
		return check(strings.Contains(serve, fmt.Sprintf("cell-outside.%s.svc.cluster.local:%d", ns, port)), "router forwards %s", serve)
	})
	if answer := meshPeer(t, tc, ns, port); answer != "S" {
		t.Errorf("through the mesh the database answers %q to a TLS request", answer)
	}

	// The internet reaches the database only while a client connects from it.
	addr := net.JoinHostPort(tc.cfg.Address, strconv.Itoa(port))
	answers := func() string {
		c, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			return "closed"
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 1)
		if _, err := c.Write([]byte{0, 0, 0, 8, 4, 210, 22, 47}); err != nil {
			return err.Error()
		}
		if _, err := io.ReadFull(c, b); err != nil {
			return err.Error()
		}
		return string(b)
	}
	if got := answers(); got != "closed" {
		t.Errorf("%s answers %q before a client connects from the internet", addr, got)
	}
	remote := add(map[string]any{"name": "remote", "public": true})
	outside(func(o any) bool { return field(o, "public") == tc.cfg.PublicAddress })
	waitFor(t, time.Minute, func() error { return check(answers() == "S", "%s does not answer", addr) })
	t.Logf("open from the internet at %s:%d", tc.cfg.PublicAddress, port)
	if hold, _ := time.ParseDuration(os.Getenv("E2E_HOLD")); hold > 0 {
		t.Logf("holding %s: psql \"host=%s port=%d dbname=t_s2_pg user=outside_remote sslmode=require\" with password %s", hold, tc.cfg.PublicAddress, port, remote)
		time.Sleep(hold)
	}
	admin.do(t, http.MethodDelete, "/v0/apps/"+app+"/database/clients/remote", nil, http.StatusNoContent)
	waitFor(t, 2*time.Minute, func() error { return check(answers() == "closed", "%s still answers", addr) })

	// The last client goes: the database closes.
	for _, c := range []string{"bi", "etl"} {
		admin.do(t, http.MethodDelete, "/v0/apps/"+app+"/database/clients/"+c, nil, http.StatusNoContent)
	}
	outside(func(o any) bool { return o == nil })
	waitFor(t, time.Minute, func() error {
		err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: "cell-outside"}, &corev1.Service{})
		return check(err != nil, "service cell-outside stays")
	})
}

// meshPeer joins the mesh as a device of a test user (a key of the cell's
// Headscale, ephemeral) in namespace ns and asks the database at
// cell.mesh.internal:port for TLS; it returns the first byte of the answer.
// A device, not the router itself, so the mesh's rule for members counts.
// Its input stays open until the answer is in: the router's forward drops a
// connection whose client closed its side.
func meshPeer(t *testing.T, tc *testCell, ns string, port int) string {
	t.Helper()
	const user = "e2e-mesh"
	hs := func(args ...string) []map[string]any {
		t.Helper()
		out := kubectl(t, append([]string{"-n", "cell-system", "exec", "deploy/cell-mesh", "-c", "headscale", "--", "headscale", "-o", "json"}, args...)...)
		var list []map[string]any
		if strings.HasPrefix(out, "{") {
			var one map[string]any
			if err := json.Unmarshal([]byte(out), &one); err != nil {
				t.Fatalf("headscale %v: %v", args, err)
			}
			return []map[string]any{one}
		}
		if err := json.Unmarshal([]byte(cmp.Or(out, "[]")), &list); err != nil {
			t.Fatalf("headscale %v: %v: %s", args, err, out)
		}
		return list
	}
	userID := func() string {
		for _, u := range hs("users", "list") {
			if u["name"] == user {
				return fmt.Sprint(u["id"])
			}
		}
		return ""
	}
	if userID() == "" {
		hs("users", "create", user)
	}
	id := userID()
	// Gone before the test closes the database: its last client going
	// rewrites the mesh's rules, and Headscale restarts with them.
	defer func() {
		for _, n := range hs("nodes", "list", "-u", user) {
			hs("nodes", "delete", "-i", fmt.Sprint(n["id"]), "--force")
		}
		hs("users", "destroy", "-i", id, "--force")
	}()
	key := fmt.Sprint(hs("preauthkeys", "create", "-u", id, "--ephemeral", "-e", "15m")[0]["key"])
	image := kubectl(t, "-n", "cell-system", "get", "deploy", "cell-mesh-router", "-o", "jsonpath={.spec.template.spec.containers[0].image}")
	script := `tailscaled --tun=userspace-networking --state=mem: --socket=/tmp/ts.sock >/tmp/d.log 2>&1 &
ts() { tailscale --socket=/tmp/ts.sock "$@"; }
sleep 2
ts up --login-server="$LOGIN" --authkey="$KEY" --hostname=e2e-peer || { tail -20 /tmp/d.log; exit 1; }
for i in $(seq 1 30); do
  a=$( (printf '\000\000\000\010\004\322\026\057'; sleep 3) | timeout 10 tailscale --socket=/tmp/ts.sock nc cell.mesh.internal "$PORT" | head -c 1)
  [ "$a" = S ] && break
  sleep 2
done
echo "MESH:$a"
ts logout`
	pod := map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": "mesh-peer", "namespace": ns},
		"spec": map[string]any{
			"restartPolicy": "Never",
			"containers": []any{map[string]any{
				"name": "peer", "image": image, "command": []string{"sh", "-c", script},
				"env": []any{
					map[string]any{"name": "LOGIN", "value": "https://mesh." + tc.cfg.Domain},
					map[string]any{"name": "KEY", "value": key},
					map[string]any{"name": "PORT", "value": fmt.Sprint(port)},
					map[string]any{"name": "SSL_CERT_FILE", "value": "/certs/ca-certificates.crt"},
				},
				"volumeMounts": []any{map[string]any{"name": "ca", "mountPath": "/certs"}},
			}},
			"volumes": []any{map[string]any{"name": "ca", "configMap": map[string]any{"name": "cell-ca"}}},
		},
	}
	raw, err := json.Marshal(pod)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "peer.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	kubectl(t, "apply", "-f", file)
	defer kubectl(t, "-n", ns, "delete", "pod", "mesh-peer", "--wait=false")
	kubectl(t, "-n", ns, "wait", "pod/mesh-peer", "--for=jsonpath={.status.phase}=Succeeded", "--timeout=3m")
	logs := kubectl(t, "-n", ns, "logs", "mesh-peer")
	_, answer, ok := strings.Cut(logs, "MESH:")
	if !ok {
		t.Logf("mesh peer: %s", logs)
	}
	return strings.TrimSpace(answer)
}

// sharerApp is a web app that shares database t-s2-db (E-372).
func sharerApp(name string) string {
	return `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: ` + name + `
spec:
  title: Shares a database
  version: "1.12.0"
  source:
    image:
      repository: traefik/whoami
      tag: "v{{ .app.version }}"
      env:
        - {name: DATABASE, value: "{{ .database.host }}/{{ .database.name }}"}
  needs:
    sharedDatabase: t-s2-db
  access:
    subdomain: ` + name + `
    port: 80
    auth: {mode: proxy}
  health:
    path: /health
    timeoutSeconds: 300
`
}

// A database of the cell on its own (E-372): an admin adds it by name, two
// apps share it (what one creates the other writes), only they reach it,
// clients from outside open on it, its backup and restore are its own, and
// it is removed only once no app shares it. Three test apps at once.
func TestSharedDatabaseBlock(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const block, a, b = "t-s2-db", "t-s2-db-a", "t-s2-db-b"
	for _, n := range []string{a, b, block, block + "-rtest"} {
		admin.removed(t, n)
	}
	t.Cleanup(func() { admin.removed(t, block); admin.removed(t, block+"-rtest") }) // after the apps' own cleanups
	change := admin.propose(t, admin, http.MethodPost, "/v0/apps", map[string]any{"name": block, "database": map[string]any{"engine": "postgres"}})
	admin.waitChange(t, change, 10*time.Minute, "Succeeded")
	admin.testApp(t, a, sharerApp(a), 10*time.Minute)
	admin.testApp(t, b, sharerApp(b), 10*time.Minute)

	image := kubectl(t, "-n", "cell-system", "get", "deploy", "cell-operator", "-o", `jsonpath={.spec.template.spec.containers[0].env[?(@.name=="POSTGRES_IMAGE")].value}`)
	password := kubectl(t, "-n", "app-"+a, "get", "secret", "db-credentials", "-o", "jsonpath={.data.password}")
	// sql runs a query as the database's owner from a pod in namespace ns.
	// It waits until the database answers, unless reach is "no".
	sql := func(ns, query string, reach ...string) string {
		t.Helper()
		pod := fmt.Sprintf("psql-%d", time.Now().UnixNano()%1e6)
		script := `export PGPASSWORD="$(echo "$PW" | base64 -d)"
[ "$REACH" = no ] || until pg_isready -q -h db-rw.app-t-s2-db.svc.cluster.local -t 2; do sleep 1; done
psql "host=db-rw.app-t-s2-db.svc.cluster.local dbname=t_s2_db user=t_s2_db connect_timeout=10" -tAc "$Q" 2>&1 | tr '\n' ' '; echo`
		kubectl(t, "-n", ns, "run", pod, "--restart=Never", "--image="+image, "--env=PW="+password, "--env=Q="+query, "--env=REACH="+strings.Join(reach, ""), "--command", "--", "sh", "-c", script)
		defer kubectl(t, "-n", ns, "delete", "pod", pod, "--wait=false")
		kubectl(t, "-n", ns, "wait", "pod/"+pod, "--for=jsonpath={.status.phase}=Succeeded", "--timeout=3m")
		return strings.TrimSpace(kubectl(t, "-n", ns, "logs", pod))
	}
	if got := sql("app-"+a, "create table shared (v text); insert into shared values ('a')"); got != "CREATE TABLE INSERT 0 1" {
		t.Fatalf("app a creates a table: %q", got)
	}
	if got := sql("app-"+b, "insert into shared values ('b'); select string_agg(v, ',' order by v) from shared"); got != "INSERT 0 1 a,b" {
		t.Fatalf("app b writes app a's table: %q", got)
	}
	if env := kubectl(t, "-n", "app-"+a, "get", "deploy", a, "-o", `jsonpath={.spec.template.spec.containers[0].env[?(@.name=="DATABASE")].value}`); env != "db-rw.app-t-s2-db.svc.cluster.local/t_s2_db" {
		t.Errorf("app a's database values: %q", env)
	}

	// A client from outside opens on it like on an app's database.
	admin.do(t, http.MethodPost, "/v0/apps/"+block+"/database/clients", map[string]any{"name": "bi"}, http.StatusCreated)
	waitFor(t, 3*time.Minute, func() error {
		for _, c := range admin.do(t, http.MethodGet, "/v0/databases/clients", nil, http.StatusOK).([]any) {
			if field(c, "app") == block && field(c, "outside", "state") == "Open" {
				return nil
			}
		}
		return fmt.Errorf("client bi of %s not open", block)
	})
	admin.do(t, http.MethodDelete, "/v0/apps/"+block+"/database/clients/bi", nil, http.StatusNoContent)

	// Its backup and restore are its own; the apps keep running.
	m := marker{t: t, app: block}
	bk := admin.backup(t, block)
	m.sql("insert into shared values ('after')")
	admin.restore(t, block, bk)
	if got := sql("app-"+a, "select string_agg(v, ',' order by v) from shared"); got != "a,b" {
		t.Errorf("after the restore: %q, want a,b", got)
	}

	// While shared it stays; an app that stops sharing loses its way in.
	if code, body := admin.call(t, http.MethodDelete, "/v0/apps/"+block, nil); code != http.StatusConflict {
		t.Errorf("remove while shared: %d %v", code, body)
	}
	stop := admin.propose(t, admin, http.MethodPatch, "/v0/apps/"+b, map[string]any{
		"patch": map[string]any{"needs": map[string]any{"sharedDatabase": nil}, "source": map[string]any{"image": map[string]any{"env": nil}}}, "reason": "e2e: stops sharing"})
	admin.waitChange(t, stop, 10*time.Minute, "Succeeded")
	// The cell's network rules reject it (refused) or drop it (timeout);
	// the app that still shares it gets in.
	waitFor(t, 2*time.Minute, func() error {
		got := sql("app-"+b, "select 1", "no")
		return check(strings.Contains(got, "timeout") || strings.Contains(got, "Connection refused"), "a former sharer still reaches it: %q", got)
	})
	if got := sql("app-"+a, "select 1"); got != "1" {
		t.Errorf("the app that still shares it: %q", got)
	}
	t.Logf("%s shared by %s and %s: tables shared, only sharers admitted, backup and restore its own", block, a, b)
}
