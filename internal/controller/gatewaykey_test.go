package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The backup gateway's auth proxy derives the same key in sh:
// printf '%s:%s' "$key" "$app" | sha256sum
func TestAppSecret(t *testing.T) {
	if got := (&backupTarget{GatewayKey: "gk"}).appSecret("notes"); got != "efe2d6c2964358676bd8fb3ca69af3256d04aa3fdfb761030246929a2844d53b" {
		t.Errorf("app secret %s", got)
	}
}

// Every key has its own view of the target, and an export is read back
// with another key than the ones that wrote it: a listing is at most a
// second old, or the API sees an app's folder as it was (E-509). Never 0s,
// which spins (E-510).
func TestGatewayListsWhatOtherKeysWrote(t *testing.T) {
	c := gatewayContainer(t)
	if d, err := time.ParseDuration(arg(c, "--dir-cache-time")); err != nil || d <= 0 || d > time.Second {
		t.Errorf("the gateway keeps a listing for %q", arg(c, "--dir-cache-time"))
	}
}

// The upload buffers of all keys together stay well under the gateway's
// memory limit, and the parts one key sends early take a small share of
// them, so they never hold what the uploads need to drain (E-510).
func TestGatewayBoundsItsMemory(t *testing.T) {
	c := gatewayContainer(t)
	buffers, parts := mib(arg(c, "--max-buffer-memory")), mib(arg(c, "--multipart-streaming-buffer-total"))
	if limit := c.Resources.Limits.Memory().Value(); buffers <= 0 || 2*buffers > limit || parts <= 0 || 4*parts > buffers {
		t.Errorf("buffers %d, early parts per key %d, memory limit %d", buffers, parts, limit)
	}
}

// An SFTP target allows few sessions in all (a Hetzner Storage Box 10), and
// the gateway opens its own for each folder its keys reach: each holds a
// few, closes them soon when idle, and an upload its client left lets go
// of one within an hour (E-510).
func TestGatewayStaysWithinTheTargetsSessions(t *testing.T) {
	c := gatewayContainer(t)
	n, err := strconv.Atoi(arg(c, "--sftp-connections"))
	idle, idleErr := time.ParseDuration(arg(c, "--sftp-idle-timeout"))
	left, leftErr := time.ParseDuration(arg(c, "--multipart-expiry"))
	if err != nil || n < 1 || n > 2 || idleErr != nil || idle > 10*time.Second || leftErr != nil || left > time.Hour {
		t.Errorf("the gateway runs with %v", c.Args)
	}
}

func gatewayContainer(t *testing.T) corev1.Container {
	t.Helper()
	raw, err := os.ReadFile("../../deploy/base/backup-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range strings.Split(string(raw), "\n---\n") {
		var d appsv1.Deployment
		if err := yaml.Unmarshal([]byte(doc), &d); err == nil && d.Kind == "Deployment" {
			return d.Spec.Template.Spec.Containers[0]
		}
	}
	t.Fatal("no gateway Deployment")
	return corev1.Container{}
}

// arg is the value after flag in the container's args.
func arg(c corev1.Container, flag string) string {
	if i := slices.Index(c.Args, flag); i >= 0 && i+1 < len(c.Args) {
		return c.Args[i+1]
	}
	return ""
}

// mib reads rclone's size "<n>M" in bytes, 0 for any other.
func mib(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSuffix(s, "M"), 10, 64)
	if err != nil || !strings.HasSuffix(s, "M") {
		return 0
	}
	return n << 20
}

// The gateway's auth proxy gives an app's key its plain directory and the
// "<app>.db" key the encrypted database archive, keyed by the backup
// password alone (E-67) beside the app's own bucket (E-642), both always there, and refuses any
// other key id. It writes nothing: the key is checked after it ran.
func TestGatewayProxy(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/base/backup-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cm corev1.ConfigMap
	if err := yaml.Unmarshal([]byte(strings.SplitN(string(raw), "\n---\n", 2)[0]), &cm); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := map[string]string{"gatewayKey": "gk", "root": "bucket/cell", "password": "pw"}
	for k, v := range files {
		if err := os.WriteFile(filepath.Join(dir, k), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := strings.ReplaceAll(strings.ReplaceAll(cm.Data["proxy"], "/target/", dir+"/"), "/proxy/", dir+"/")
	// holds is what the look at the folder's holder says (E-1785).
	holds := func(sh string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "hold"), []byte(sh), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	holds("echo ours")
	// rclone only obscures, and says which key a listing signs with.
	fakeRclone := `#!/bin/sh
[ "$1" != obscure ] || echo "obscured-$2"
[ "$1" != lsd ] || echo "$RCLONE_S3_ACCESS_KEY_ID $RCLONE_S3_SECRET_ACCESS_KEY"
`
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "rclone"), []byte(fakeRclone), 0o700); err != nil {
		t.Fatal(err)
	}
	proxy := func(user string) (map[string]string, error) {
		cmd := exec.Command("sh", "-c", script)
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		cmd.Stdin = strings.NewReader(`{"user": "` + user + `", "pass": "x"}`)
		out, err := cmd.Output()
		if err != nil {
			return nil, err
		}
		var m map[string]string
		return m, json.Unmarshal(out, &m)
	}
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	gk := &backupTarget{GatewayKey: "gk"}

	plain, err := proxy("notes")
	if err != nil || plain["type"] != "alias" || plain["remote"] != "target:bucket/cell/apps/notes" ||
		plain["_secret_access_key"] != gk.appSecret("notes") {
		t.Errorf("app key: %v %v", plain, err)
	}
	db, err := proxy("notes.db")
	upstream := func(root string) string {
		crypt := `:crypt,remote='target:` + root + `/apps/notes/crypt',password='obscured-` + sum("crypt:notes:pw") +
			"',password2='obscured-" + sum("crypt-salt:notes:pw") + "'"
		return `"postgres=` + crypt + `:postgres" "bucket=` + crypt + `:bucket"`
	}
	if err != nil || db["type"] != "combine" || db["upstreams"] != upstream("bucket/cell") || db["_secret_access_key"] != gk.appSecret("notes.db") {
		t.Errorf("database key: %v %v", db, err)
	}
	// A read key (E-318): the same backups through a union whose upstreams
	// are all read-only, under a secret of its own.
	read, err := proxy("notes.read")
	if err != nil || read["type"] != "union" || read["upstreams"] != `"target:bucket/cell/apps/notes:ro" :memory::ro` ||
		read["_secret_access_key"] != gk.appSecret("notes.read") || read["_secret_access_key"] == gk.appSecret("notes") {
		t.Errorf("read key: %v %v", read, err)
	}
	// The S3 server refuses a key id under three characters before it asks
	// the proxy: a short name gets a longer one (E-1022), a longer name
	// keeps its own. Each key an app gets opens that app's folder.
	for name, want := range map[string]string{"x": "x.volumes", "hr": "hr.volumes", "crm": "crm", "notes": "notes"} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}}
		twin := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name + "-copy"}, Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: name}}}
		folder := "target:bucket/cell/apps/" + name
		for _, k := range []struct {
			app              *cellv1.App
			id, field, opens string
		}{
			{app, want, "remote", folder},
			{twin, name + ".read", "upstreams", `"` + folder + `:ro" :memory::ro`},
		} {
			creds := backupResources(k.app, gk)[0].(*corev1.Secret).StringData
			id, dbID := creds["AWS_ACCESS_KEY_ID"], creds["CRYPT_ACCESS_KEY_ID"]
			if id != k.id || len(id) < minKeyID || len(dbID) < minKeyID {
				t.Errorf("%s has the keys %q and %q", k.app.Name, id, dbID)
			}
			if out, err := proxy(id); err != nil || out[k.field] != k.opens || out["_secret_access_key"] != creds["AWS_SECRET_ACCESS_KEY"] {
				t.Errorf("key %q: %v %v", id, out, err)
			}
			if out, err := proxy(dbID); err != nil || !strings.Contains(out["upstreams"], folder+"/crypt'") || out["_secret_access_key"] != creds["CRYPT_ACCESS_SECRET_KEY"] {
				t.Errorf("key %q: %v %v", dbID, out, err)
			}
		}
	}
	dbRead, err := proxy("notes.db.read")
	crypt := `:crypt,remote='target:bucket/cell/apps/notes/crypt',password='obscured-` + sum("crypt:notes:pw") + "',password2='obscured-" + sum("crypt-salt:notes:pw") + "'"
	if err != nil || dbRead["type"] != "union" || dbRead["upstreams"] != `"`+crypt+`::ro" :memory::ro` || dbRead["_secret_access_key"] != gk.appSecret("notes.db.read") {
		t.Errorf("database read key: %v %v", dbRead, err)
	}
	// Once another cell writes to the folder, every key only reads (E-1785),
	// and none is served while nobody can tell.
	holds("echo other")
	for id, opens := range map[string]string{"notes": read["upstreams"], "notes.db": dbRead["upstreams"]} {
		if out, err := proxy(id); err != nil || out["type"] != "union" || out["upstreams"] != opens || out["_secret_access_key"] != gk.appSecret(id) {
			t.Errorf("key %q of a cell whose folder another one holds: %v %v", id, out, err)
		}
	}
	holds("exit 1")
	if out, err := proxy("notes"); err == nil {
		t.Errorf("a key is served though the target does not say who holds it: %v", out)
	}
	holds("echo ours")
	// Exports (E-507) beside the cell's folder: the API's key reads and
	// writes them all, an app's export key writes its part with its four
	// folders always there, its import key reads it.
	all, err := proxy("cell-exports")
	if err != nil || all["type"] != "alias" || all["remote"] != "target:bucket/exports" || all["_secret_access_key"] != gk.appSecret("cell-exports") {
		t.Errorf("exports key: %v %v", all, err)
	}
	// A new cell reads every app's backups of its folder to find a lost
	// cell's apps (E-522), and writes none.
	lost, err := proxy("cell-backups")
	if err != nil || lost["type"] != "union" || lost["upstreams"] != `"target:bucket/cell/apps:ro" ":combine,upstreams='""cell-apps=target:bucket/cell/apps""'::ro"` || lost["_secret_access_key"] != gk.appSecret("cell-backups") {
		t.Errorf("backups key: %v %v", lost, err)
	}
	// The liveness probe's key opens nothing of the target's, so a target
	// that is away never restarts the gateway (E-1051); the probe signs with
	// the secret the proxy knows.
	live, err := proxy("cell-live")
	if err != nil || live["type"] != "memory" || live["remote"] != "" || live["upstreams"] != "" || live["_secret_access_key"] != gk.appSecret("cell-live") {
		t.Errorf("the probe's key: %v %v", live, err)
	}
	probe := gatewayContainer(t).LivenessProbe
	if probe == nil || probe.Exec == nil || !slices.Equal(probe.Exec.Command, []string{"sh", "/proxy/live"}) || probe.TimeoutSeconds < 20 || probe.FailureThreshold*probe.PeriodSeconds < 300 {
		t.Errorf("the gateway's liveness probe: %+v", probe)
	}
	ask := exec.Command("sh", "-c", strings.ReplaceAll(cm.Data["live"], "/target/", dir+"/"))
	ask.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	if out, err := ask.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "cell-live "+gk.appSecret("cell-live") {
		t.Errorf("the probe asks with %s: %v", out, err)
	}
	part, err := proxy("notes.export.cell.test-20261212-0300")
	base := "target:bucket/exports/cell.test-20261212-0300/apps/notes"
	if err != nil || part["type"] != "combine" || part["_secret_access_key"] != gk.appSecret("notes.export.cell.test-20261212-0300") ||
		part["upstreams"] != `"files=`+base+`/files" "database=`+base+`/database" "bucket=`+base+`/bucket" "keys=`+base+`/keys"` {
		t.Errorf("export key: %v %v", part, err)
	}
	in, err := proxy("notes.import.cell.test-20261212-0300")
	if err != nil || in["type"] != "union" || in["upstreams"] != `"`+base+`:ro" :memory::ro` {
		t.Errorf("import key: %v %v", in, err)
	}
	for _, bad := range []string{"notes.export.", "notes.export.../x", "notes.export.a/b", "Notes.export.x", "notes.copy.x", "notes.export..x", "notes.export.-x"} {
		if out, err := proxy(bad); err == nil {
			t.Errorf("key id %q accepted: %v", bad, out)
		}
	}
	// Any root a target may have: quoted for the list, the connection
	// string and JSON.
	if err := os.WriteFile(filepath.Join(dir, "root"), []byte(`my "bucket"/O'Reilly\x`), 0o600); err != nil {
		t.Fatal(err)
	}
	plain, err = proxy("notes")
	if err != nil || plain["remote"] != `target:my "bucket"/O'Reilly\x/apps/notes` {
		t.Errorf("app key under a root with quotes: %v %v", plain, err)
	}
	if lost, err := proxy("cell-backups"); err != nil || lost["upstreams"] != `"target:my ""bucket""/O'Reilly\x/apps:ro" ":combine,upstreams='""cell-apps=target:my """"bucket""""/O''Reilly\x/apps""'::ro"` {
		t.Errorf("backups key under a root with quotes: %v %v", lost, err)
	}
	if db, err := proxy("notes.db"); err != nil || db["upstreams"] != upstream(`my ""bucket""/O''Reilly\x`) {
		t.Errorf("database key under a root with quotes: %v %v", db, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "root"), []byte(files["root"]), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", ".db", "notes.db.db", "Notes", "-notes", "notes-.db", "a/b", ".read", "notes.read.read", "notes.read.db",
		".volumes", "hr.db.volumes", "hr.read.volumes", "hr.volumes.db", "hr.volumes.read", "hr.volumes.volumes"} {
		if out, err := proxy(bad); err == nil {
			t.Errorf("key id %q accepted: %v", bad, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "password"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := proxy("notes.db"); err == nil {
		t.Errorf("archive without backup password: %v", out)
	}
	if out, err := proxy("notes"); err != nil {
		t.Errorf("app key needs no backup password: %v %v", out, err)
	}
}

// An app with a short name that a cell already runs holds the key the
// gateway refuses, so it could neither be changed nor removed. The operator
// gives it the longer one by itself, and its removal, which backs it up
// first, goes through (E-1022).
func TestShortNameRecovers(t *testing.T) {
	ctx := context.Background()
	app := readyDataApp(t, "hr")
	phase(t, "hr", cellv1.PhaseReady)
	target, err := loadTarget(ctx, k8s)
	if err != nil || target == nil {
		t.Fatalf("target %v (%v)", target, err)
	}
	var s corev1.Secret
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-hr", Name: backupSecret}, &s); err != nil {
			return err
		}
		s.Data["AWS_ACCESS_KEY_ID"], s.Data["AWS_SECRET_ACCESS_KEY"] = []byte("hr"), []byte(target.appSecret("hr"))
		return k8s.Update(ctx, &s)
	})
	// The operator of a new release looks at every app once it starts.
	if err := k8s.Patch(ctx, app, client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"test/looked-at":"again"}}}`))); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		if ok, err := backupReady(ctx, k8s, app, target); err != nil || !ok {
			return fmt.Errorf("the app still holds the refused key (%v)", err)
		}
		return nil
	})
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(&s), &s); err != nil || string(s.Data["AWS_ACCESS_KEY_ID"]) != "hr.volumes" {
		t.Errorf("key id %q (%v)", s.Data["AWS_ACCESS_KEY_ID"], err)
	}
	approvedChange(t, "remove-hr", cellv1.ChangeRequestSpec{App: "hr", Action: "remove"})
	completeBackup(t, "app-hr", "remove-hr-pre", "pre-hr", "snap-hr")
	gone(t, app)
	changePhase(t, "remove-hr", cellv1.RunSucceeded)
}

// Archives are encrypted, and a restore reads the encrypted store.
func TestArchiveStores(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"},
		Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	sn := newServerName(time.Date(2026, 11, 26, 3, 0, 0, 0, time.UTC), "")
	if sn != "crypt-20261126t030000" || archiverPlugin(sn)["parameters"].(map[string]any)["barmanObjectName"] != cryptStore {
		t.Errorf("new archive %s: %v", sn, archiverPlugin(sn))
	}
	u := recoveryDatabase(app, cellv1.DatabaseBackup{ServerName: sn, BackupID: "b"}, newServerName(time.Now(), ""), "uid", nil)
	ext, _, _ := unstructured.NestedSlice(u.Object, "spec", "externalClusters")
	if got, _, _ := unstructured.NestedString(ext[0].(map[string]any), "plugin", "parameters", "barmanObjectName"); got != cryptStore {
		t.Errorf("restore reads %s, want %s", got, cryptStore)
	}
	objs := backupResources(app, &backupTarget{Password: "pw", GatewayKey: "gk", KeepDays: 14})
	creds := objs[0].(*corev1.Secret).StringData
	if creds["CRYPT_ACCESS_KEY_ID"] != "notes.db" || creds["CRYPT_ACCESS_SECRET_KEY"] != (&backupTarget{GatewayKey: "gk"}).appSecret("notes.db") {
		t.Errorf("credentials %v", creds)
	}
	if len(objs) != 2 || objs[1].GetName() != cryptStore {
		t.Fatalf("stores %v", objs)
	}
	store := objs[1].(*unstructured.Unstructured).Object
	if key, _, _ := unstructured.NestedString(store, "spec", "configuration", "s3Credentials", "accessKeyId", "key"); key != "CRYPT_ACCESS_KEY_ID" {
		t.Errorf("encrypted store signs with %s", key)
	}
	if p, _, _ := unstructured.NestedString(store, "spec", "retentionPolicy"); p != "14d" {
		t.Errorf("store keeps %q", p)
	}
	if now, _, _ := unstructured.NestedBool(store, "spec", "configuration", "data", "immediateCheckpoint"); !now {
		t.Error("a backup waits for PostgreSQL's slow checkpoint")
	}
}
