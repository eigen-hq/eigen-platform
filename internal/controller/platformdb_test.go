package controller

import (
	"cmp"
	"context"
	"errors"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func platformDBFixture(t *testing.T, nodes []string, gone []string, target bool, objs ...client.Object) client.Client {
	t.Helper()
	PlatformPostgresImage, VectorImage = "registry.example/pg:18@sha256:abc", "registry.example/vector:1.0.0-18-trixie@sha256:def"
	t.Cleanup(func() { PlatformPostgresImage, VectorImage = "", "" })
	for _, n := range nodes {
		objs = append(objs, &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: n}})
	}
	g := map[string]string{}
	for _, n := range gone {
		g[n] = "1765500000 admin"
	}
	objs = append(objs, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MachinesGone}, Data: g})
	if target {
		objs = append(objs, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
			Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3\n"), "password": []byte("pw"), "gatewayKey": []byte("gk")}})
	}
	return fake.NewClientBuilder().WithObjects(objs...).Build()
}

func platformCell(t *testing.T, c client.Client) *unstructured.Unstructured {
	t.Helper()
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkCluster)
	if err := c.Get(context.Background(), system(platformDB.name), u); err != nil {
		t.Fatal(err)
	}
	return u
}

// A cell without a target starts its platform database empty, one
// instance on one machine (E-537).
func TestPlatformDBEmpty(t *testing.T) {
	c := platformDBFixture(t, []string{"server"}, nil, false)
	p := &PlatformDB{Client: c, Archives: func(context.Context, *backupTarget, platformDatabase) ([]string, error) {
		t.Fatal("no target: nothing to look up")
		return nil, nil
	}}
	if err := p.step(context.Background()); err != nil {
		t.Fatal(err)
	}
	u := platformCell(t, c)
	if n, _, _ := unstructured.NestedInt64(u.Object, "spec", "instances"); n != 1 {
		t.Errorf("instances %d", n)
	}
	// Small log files: a sleeping database hands one over every five minutes (E-1127).
	if n, _, _ := unstructured.NestedInt64(u.Object, "spec", "bootstrap", "initdb", "walSegmentSize"); n != walSegment {
		t.Errorf("bootstrap %v", u.Object["spec"].(map[string]any)["bootstrap"])
	}
	if p, _, _ := unstructured.NestedSlice(u.Object, "spec", "plugins"); len(p) != 0 {
		t.Errorf("archives without a target: %v", p)
	}
	if s, _, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "postgresql", "synchronous"); s != nil {
		t.Errorf("synchronous with one instance: %v", s)
	}
}

// A new cell where a lost cell's archive lies starts from the newest, and
// archives to a new one; two machines give it a synchronous standby on the
// other (E-537). A target that cannot be read makes nothing.
func TestPlatformDBRestore(t *testing.T) {
	ctx := context.Background()
	c := platformDBFixture(t, []string{"server", "second", "dead"}, []string{"dead"}, true)
	broken := &PlatformDB{Client: c, Archives: func(context.Context, *backupTarget, platformDatabase) ([]string, error) {
		return nil, errors.New("403 Forbidden")
	}}
	if err := broken.step(ctx); err == nil {
		t.Fatal("an unreadable target let the database start")
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkCluster)
	if err := c.Get(ctx, system(platformDB.name), u); err == nil {
		t.Fatal("an unreadable target made an empty database")
	}
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	p := &PlatformDB{Client: c, Now: func() time.Time { return now }, Archives: func(_ context.Context, tg *backupTarget, db platformDatabase) ([]string, error) {
		if tg.GatewayKey != "gk" {
			t.Errorf("target %+v", tg)
		}
		if db.name != platformDB.name {
			return nil, nil
		}
		return []string{"crypt-20261212t080000", "crypt-20261101t000000"}, nil
	}}
	if err := p.step(ctx); err != nil {
		t.Fatal(err)
	}
	u = platformCell(t, c)
	if from := u.GetAnnotations()[platformDBRestored]; from != "crypt-20261212t080000" {
		t.Errorf("restored from %q", from)
	}
	ext, _, _ := unstructured.NestedSlice(u.Object, "spec", "externalClusters")
	if len(ext) != 1 {
		t.Fatalf("external clusters %v", ext)
	}
	if sn, _, _ := unstructured.NestedString(ext[0].(map[string]any), "plugin", "parameters", "serverName"); sn != "crypt-20261212t080000" {
		t.Errorf("reads %s", sn)
	}
	if src, _, _ := unstructured.NestedString(u.Object, "spec", "bootstrap", "recovery", "source"); src != "origin" {
		t.Errorf("recovery %v", u.Object["spec"].(map[string]any)["bootstrap"])
	}
	if sn := serverName(u); sn != "crypt-20261213t100000" {
		t.Errorf("archives to %s, want a new archive", sn)
	}
	if n, _, _ := unstructured.NestedInt64(u.Object, "spec", "instances"); n != 2 {
		t.Errorf("instances %d on two machines", n)
	}
	if typ, _, _ := unstructured.NestedString(u.Object, "spec", "affinity", "podAntiAffinityType"); typ != "required" {
		t.Errorf("anti-affinity %q", typ)
	}
	if d, _, _ := unstructured.NestedString(u.Object, "spec", "postgresql", "synchronous", "dataDurability"); d != "preferred" {
		t.Errorf("synchronous %v", d)
	}
	var store unstructured.Unstructured
	store.SetGroupVersionKind(gvkObjectStore)
	if err := c.Get(ctx, system(platformDB.store()), &store); err != nil {
		t.Fatalf("object store: %v", err)
	}
	var keys corev1.Secret
	if err := c.Get(ctx, system(platformDB.store()), &keys); err != nil || string(keys.Data["CRYPT_ACCESS_KEY_ID"]) != "cell-db.db" {
		t.Errorf("keys %v %v", keys.Data, err)
	}
}

// An existing database is moved to what the cell needs: archiving once a
// target is set, the standby once a second machine joined, no pin to the
// server, a fast shutdown, a base backup every night (the first one:
// TestPlatformDBBase).
func TestPlatformDBKeep(t *testing.T) {
	ctx := context.Background()
	old := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
		"metadata": map[string]any{"name": platformDB.name, "namespace": cell.SystemNamespace},
		"spec": map[string]any{
			"instances": int64(1), "imageName": "registry.example/pg:18@sha256:abc", "storage": map[string]any{"size": "2Gi"},
			"affinity":  map[string]any{"nodeSelector": map[string]any{"node-role.kubernetes.io/control-plane": "true"}},
			"bootstrap": map[string]any{"initdb": map[string]any{"database": "cell", "owner": "cell"}},
		},
		"status": map[string]any{"readyInstances": int64(1)},
	}}
	c := platformDBFixture(t, []string{"server", "second"}, nil, true, old)
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	// The sign-in's database is not there yet, and the target holds none.
	p := &PlatformDB{Client: c, Now: func() time.Time { return now }, Archives: func(context.Context, *backupTarget, platformDatabase) ([]string, error) { return nil, nil }}
	for range 2 {
		if err := p.step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	u := platformCell(t, c)
	if sel, ok, _ := unstructured.NestedMap(u.Object, "spec", "affinity", "nodeSelector"); ok && len(sel) > 0 {
		t.Errorf("still pinned: %v", sel)
	}
	if n, _, _ := unstructured.NestedInt64(u.Object, "spec", "instances"); n != 2 {
		t.Errorf("instances %d", n)
	}
	if ext, _, _ := unstructured.NestedSlice(u.Object, "spec", "postgresql", "extensions"); len(ext) != 1 || !hasAll(ext[0], map[string]any{"name": "pgvector", "image": map[string]any{"reference": VectorImage}}) {
		t.Errorf("no vectors: %v", ext)
	}
	sn := serverName(u)
	if sn != "crypt-20261213t100000" {
		t.Errorf("archive %q", sn)
	}
	if src, _, _ := unstructured.NestedString(u.Object, "spec", "bootstrap", "initdb", "database"); src != "cell" {
		t.Error("the bootstrap changed")
	}
	if n, ok, _ := unstructured.NestedInt64(u.Object, "spec", "smartShutdownTimeout"); !ok || n != 0 {
		t.Errorf("smart shutdown %d %v", n, ok)
	}
	// The lock of an API pod whose machine died goes within half a minute
	// (E-1050).
	if s, _, _ := unstructured.NestedStringMap(u.Object, "spec", "postgresql", "parameters"); s["tcp_keepalives_idle"] != "10" || s["tcp_keepalives_count"] != "3" || s["wal_keep_size"] != "512MB" {
		t.Errorf("parameters %v", s)
	}
	// The primary's copy is complete once its log is in the archive (E-1906).
	if s, _, _ := unstructured.NestedString(u.Object, "spec", "backup", "target"); s != "primary" {
		t.Errorf("its copies come from %q", s)
	}
	if n, _, _ := unstructured.NestedInt64(u.Object, "spec", "probes", "startup", "periodSeconds"); n != 1 {
		t.Errorf("while it starts it is asked every %d seconds", n)
	}
	// The standby takes over soon after the first machine goes; without one
	// the database writes its lease a fifth as often.
	every := func(u *unstructured.Unstructured) int64 {
		n, _, _ := unstructured.NestedInt64(u.Object, "spec", "primaryLease", "retryPeriodSeconds")
		return n
	}
	if n := every(u); n != 2 {
		t.Errorf("with a standby the lease is renewed every %d seconds", n)
	}
	sb := &unstructured.Unstructured{}
	sb.SetGroupVersionKind(gvkScheduledBackup)
	if err := c.Get(ctx, system(platformDB.schedule()), sb); err != nil {
		t.Fatalf("daily base backup: %v", err)
	}
	// One machine again: the standby goes, and with it synchronous commits.
	if err := c.Delete(ctx, &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "second"}}); err != nil {
		t.Fatal(err)
	}
	if err := p.step(ctx); err != nil {
		t.Fatal(err)
	}
	u = platformCell(t, c)
	if n, _, _ := unstructured.NestedInt64(u.Object, "spec", "instances"); n != 1 {
		t.Errorf("instances %d on one machine", n)
	}
	if n := every(u); n != 10 {
		t.Errorf("alone the lease is renewed every %d seconds", n)
	}
	if s, _, _ := unstructured.NestedFieldNoCopy(u.Object, "spec", "postgresql", "synchronous"); s != nil {
		t.Errorf("synchronous without a standby: %v", s)
	}
	if s, _, _ := unstructured.NestedString(u.Object, "spec", "postgresql", "parameters", "wal_keep_size"); s != "0" {
		t.Errorf("without a standby it keeps %q of its log for one", s)
	}
}

// The accounts (E-871): a new cell without a lost cell's archive makes the
// database of the sign-in empty, one with it starts from the newest, with
// this cell's own password for Keycloak; it stays one instance beside
// Keycloak on the first machine, also on a cell of two. Its keys open its
// own archive alone.
func TestIdentityDBRestore(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	for _, from := range []string{"", "crypt-20261212t080000"} {
		c := platformDBFixture(t, []string{"server", "second"}, nil, true)
		p := &PlatformDB{Client: c, Now: func() time.Time { return now }, Archives: func(_ context.Context, _ *backupTarget, db platformDatabase) ([]string, error) {
			if db.name != identityDB.name || from == "" {
				return nil, nil
			}
			return []string{from, "crypt-20261101t000000"}, nil
		}}
		if err := p.step(ctx); err != nil {
			t.Fatal(err)
		}
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(gvkCluster)
		if err := c.Get(ctx, system("identity-db"), u); err != nil {
			t.Fatal(err)
		}
		how := "initdb"
		if from != "" {
			how = "recovery"
			ext, _, _ := unstructured.NestedSlice(u.Object, "spec", "externalClusters")
			if len(ext) != 1 {
				t.Fatalf("external clusters %v", ext)
			}
			params, _, _ := unstructured.NestedStringMap(ext[0].(map[string]any), "plugin", "parameters")
			if params["serverName"] != from || params["barmanObjectName"] != "identity-db-backup" {
				t.Errorf("reads %v", params)
			}
		}
		boot, _, _ := unstructured.NestedMap(u.Object, "spec", "bootstrap", how)
		if boot["database"] != "keycloak" || boot["owner"] != "keycloak" || boot["secret"].(map[string]any)["name"] != "identity-db-credentials" {
			t.Errorf("from %q: %s %v", from, how, u.Object["spec"].(map[string]any)["bootstrap"])
		}
		if back, there, err := accountsFrom(ctx, c); err != nil || !there || back != from {
			t.Errorf("from %q: the accounts came from %q %v %v", from, back, there, err)
		}
		if sn := serverName(u); sn != "crypt-20261213t100000" {
			t.Errorf("archives to %q, want a new archive", sn)
		}
		n, _, _ := unstructured.NestedInt64(u.Object, "spec", "instances")
		pin, _, _ := unstructured.NestedStringMap(u.Object, "spec", "affinity", "nodeSelector")
		if n != 1 || pin["node-role.kubernetes.io/control-plane"] != "true" {
			t.Errorf("%d instances on %v, want one beside Keycloak", n, pin)
		}
		var keys corev1.Secret
		if err := c.Get(ctx, system("identity-db-backup"), &keys); err != nil || string(keys.Data["CRYPT_ACCESS_KEY_ID"]) != "cell-identity.db" {
			t.Errorf("keys %v %v", keys.Data, err)
		}
	}
}

// The sign-in's database of a cell from before E-871 only gains its archive
// and its daily base backup: nothing else of it changes, so an update
// restarts it once.
func TestIdentityDBKeep(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	old := platformCluster(identityDB, 1, "", "")
	c := platformDBFixture(t, []string{"server"}, nil, true)
	old.Object["spec"].(map[string]any)["imageName"] = PlatformPostgresImage
	delete(old.Object["spec"].(map[string]any), "smartShutdownTimeout")
	if err := unstructured.SetNestedSlice(old.Object, []any{map[string]any{"type": "ContinuousArchiving", "status": "True"}}, "status", "conditions"); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, old); err != nil {
		t.Fatal(err)
	}
	p := &PlatformDB{Client: c, Now: func() time.Time { return now }, Archives: func(context.Context, *backupTarget, platformDatabase) ([]string, error) { return nil, nil }}
	for range 3 {
		if err := p.step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkCluster)
	if err := c.Get(ctx, system("identity-db"), u); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := unstructured.NestedString(u.Object, "spec", "postgresql", "parameters", "wal_keep_size"); s != "0" {
		t.Errorf("it keeps %q of its log for a standby it never has", s)
	}
	if sn := serverName(u); sn != "crypt-20261213t100000" {
		t.Errorf("archive %q", sn)
	}
	if from := u.GetAnnotations()[platformDBRestored]; from != "" {
		t.Errorf("a running database started over from %q", from)
	}
	sb := &unstructured.Unstructured{}
	sb.SetGroupVersionKind(gvkScheduledBackup)
	if err := c.Get(ctx, system("identity-db-daily"), sb); err != nil {
		t.Fatalf("daily base backup: %v", err)
	}
	if name, _, _ := unstructured.NestedString(sb.Object, "spec", "cluster", "name"); name != "identity-db" {
		t.Errorf("backs up %q", name)
	}
}

// A running database gets its archive, and with it a base backup as soon as
// an instance can take one; one that failed is tried again within minutes,
// not in the night, and an archive in a new backup target gets one too.
func TestPlatformDBBase(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 23, 4, 51, 0, 0, time.UTC)
	c := platformDBFixture(t, []string{"server"}, nil, true)
	p := &PlatformDB{Client: c, Now: func() time.Time { return now }, Archives: func(context.Context, *backupTarget, platformDatabase) ([]string, error) { return nil, nil }}
	// step looks as often as the operator does over d.
	step := func(d time.Duration) {
		t.Helper()
		for end := now.Add(d); ; now = now.Add(platformDBTick) {
			if err := p.step(ctx); err != nil {
				t.Fatal(err)
			}
			if !now.Before(end) {
				return
			}
		}
	}
	get := func(gvk schema.GroupVersionKind, name string) *unstructured.Unstructured {
		t.Helper()
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(gvk)
		if err := c.Get(ctx, system(name), u); apierrors.IsNotFound(err) {
			return nil
		} else if err != nil {
			t.Fatal(err)
		}
		return u
	}
	base := func() *unstructured.Unstructured { return get(gvkCNPGBackup, "identity-db-base") }
	// is says which base backup is there: none, one just made (this client
	// gives it no time) or the one that ended.
	is := func() string {
		t.Helper()
		b := base()
		if b == nil {
			return "none"
		}
		at := b.GetCreationTimestamp()
		if at.IsZero() {
			return "new"
		}
		return at.UTC().Format("15:04:05")
	}
	// set writes a field of u's status.
	set := func(u *unstructured.Unstructured, value any, path ...string) {
		t.Helper()
		if err := unstructured.SetNestedField(u.Object, value, append([]string{"status"}, path...)...); err != nil {
			t.Fatal(err)
		}
		if err := c.Update(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	// ends ends the base backup, made now, in phase.
	ends := func(phase string) {
		t.Helper()
		b := base()
		if b == nil {
			t.Fatal("no base backup was asked for")
		}
		b.SetCreationTimestamp(metav1.NewTime(now))
		set(b, phase, "phase")
	}

	// From before E-871: it serves without an archive, and says it archives.
	old := platformCluster(identityDB, 1, "", "")
	old.Object["status"] = map[string]any{"conditions": []any{map[string]any{"type": "ContinuousArchiving", "status": "True"}}}
	if err := c.Create(ctx, old); err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "identity-db-1", Namespace: cell.SystemNamespace, Labels: map[string]string{"cnpg.io/cluster": "identity-db", "cnpg.io/podRole": "instance"}},
		Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}}}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	step(5 * time.Minute)
	if is() != "none" {
		t.Fatal("asked an instance without the archiver for a base backup")
	}
	if err := c.Delete(ctx, pod); err != nil {
		t.Fatal(err)
	}
	pod.ResourceVersion, pod.Spec.InitContainers = "", []corev1.Container{{Name: archiverSidecar}}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	step(0)
	ends("failed")
	was := is()
	step(time.Minute)
	if is() != was {
		t.Errorf("tried again at once: %s", is())
	}
	step(2 * time.Minute)
	if is() != "new" {
		t.Fatalf("not tried again: %s", is())
	}

	// The archive lists it: that is all until the target is another one.
	ends("completed")
	sn := serverName(get(gvkCluster, "identity-db"))
	set(get(gvkObjectStore, "identity-db-backup"), now.Format(time.RFC3339), "serverRecoveryWindow", sn, "firstRecoverabilityPoint")
	was = is()
	step(2 * time.Hour)
	if is() != was {
		t.Fatalf("a second first base backup: %s", is())
	}
	set(get(gvkObjectStore, "identity-db-backup"), map[string]any{}, "serverRecoveryWindow", sn)
	step(time.Minute)
	if is() != "new" {
		t.Errorf("a new target without a base backup: %s", is())
	}
}

func TestBaseBackupInfo(t *testing.T) {
	for key, want := range map[string]string{
		"crypt-20261212t080000/base/20261212T080102/backup.info":                  "crypt-20261212t080000",
		"crypt-20261212t080000/wals/0000000100000000/000000010000000000000001.gz": "",
		"crypt-x/base/1/backup.info":                                              "",
	} {
		got := ""
		if m := baseBackupInfo.FindStringSubmatch(key); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
}

// A standby whose machine is switched off for a weekend does not fill the
// disk of the one that serves (E-1062).
func TestStandbyAwayTooLong(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	pod := func(name string, ready corev1.ConditionStatus, since time.Duration, of string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name, Labels: map[string]string{"cnpg.io/cluster": of, "cnpg.io/podRole": "instance"}},
			Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: ready, LastTransitionTime: metav1.NewTime(now.Add(-since))}}}}
	}
	for name, c := range map[string]struct {
		pods            []client.Object
		primary, target string
		gives           string
	}{
		"its machine restarts": {pods: []client.Object{pod("cell-db-1", "True", 90*time.Hour, "cell-db"), pod("cell-db-2", "False", 20*time.Minute, "cell-db")}},
		"its machine is off":   {pods: []client.Object{pod("cell-db-1", "True", 90*time.Hour, "cell-db"), pod("cell-db-2", "False", 3*time.Hour, "cell-db")}, gives: "cell-db-2"},
		"both run":             {pods: []client.Object{pod("cell-db-1", "True", 90*time.Hour, "cell-db"), pod("cell-db-2", "True", 3*time.Hour, "cell-db")}},
		"the first one went, the second serves": {pods: []client.Object{pod("cell-db-1", "False", 3*time.Hour, "cell-db"), pod("cell-db-2", "True", 90*time.Hour, "cell-db")},
			primary: "cell-db-2", target: "cell-db-2", gives: "cell-db-1"},
		// Then the copy may be all there is.
		"neither runs":           {pods: []client.Object{pod("cell-db-1", "False", 3*time.Hour, "cell-db"), pod("cell-db-2", "False", 3*time.Hour, "cell-db")}},
		"they are changing over": {pods: []client.Object{pod("cell-db-1", "True", 90*time.Hour, "cell-db"), pod("cell-db-2", "False", 3*time.Hour, "cell-db")}, target: "cell-db-2"},
		"another database's":     {pods: []client.Object{pod("cell-db-1", "True", 90*time.Hour, "cell-db"), pod("other-2", "False", 3*time.Hour, "other")}},
	} {
		cluster := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"name": "cell-db", "namespace": cell.SystemNamespace},
			"status": map[string]any{"instanceNames": []any{"cell-db-1", "cell-db-2"}, "currentPrimary": cmp.Or(c.primary, "cell-db-1"), "targetPrimary": cmp.Or(c.target, "cell-db-1")}}}
		k := fake.NewClientBuilder().WithObjects(c.pods...).Build()
		p := &PlatformDB{Client: k, Now: func() time.Time { return now }}
		if err := p.renewStandby(context.Background(), k, cluster); err != nil {
			t.Fatal(name, err)
		}
		var pods corev1.PodList
		if err := k.List(context.Background(), &pods); err != nil {
			t.Fatal(err)
		}
		gave := ""
		for _, pod := range pods.Items {
			if pod.Annotations[standbyLost] == "true" {
				gave += pod.Name
			}
		}
		if gave != c.gives {
			t.Errorf("%s: gave up %q, want %q", name, gave, c.gives)
		}
	}
}
