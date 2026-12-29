package controller

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/exec"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The backups of every app begin one after the other, a long one holds the
// rest up for ten minutes at most, and what somebody waits for does not stand
// behind the night's (E-1256).
func TestBackupsTakeTurns(t *testing.T) {
	ctx, now := t.Context(), time.Date(2026, 12, 29, 10, 17, 0, 0, time.UTC)
	objects := []client.Object{targetSecret(), settings("14")}
	backup := func(app, reason string, labels map[string]string) string {
		name := app + "-1"
		objects = append(objects, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: app, UID: types.UID(app)}, Spec: cellv1.AppSpec{Title: strings.ToUpper(app),
			Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}}},
			Status: cellv1.AppStatus{Conditions: []metav1.Condition{{Type: condReady, Status: metav1.ConditionTrue}}}},
			&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: Namespace(app), Name: app + "-data"}},
			&cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID(name), Finalizers: []string{backupFinalizer}, Labels: labels}, Spec: cellv1.BackupSpec{App: app, Reason: reason}})
		return name
	}
	batch := map[string]string{cellv1.LabelBatch: "batch-1"}
	all := []string{backup("crm", cellv1.BackupByHand+"anna, all apps at once", batch), backup("shop", cellv1.BackupByHand+"anna, all apps at once", batch),
		backup("wiki", onSchedule, nil), backup("chat", preChange, nil), backup("forge", cellv1.BackupByHand+"anna", nil)}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(objects...).WithStatusSubresource(&cellv1.Backup{}).Build()
	r := &BackupReconciler{Client: c, Reader: c, ResticImage: "restic:test", Now: func() time.Time { return now }}
	look := func(names ...string) map[string]string {
		t.Helper()
		got := map[string]string{}
		for _, n := range names {
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: n}}); err != nil {
				t.Fatal(err)
			}
			var b cellv1.Backup
			if err := c.Get(ctx, client.ObjectKey{Name: n}, &b); err != nil {
				t.Fatal(err)
			}
			got[n] = string(b.Status.Phase)
			if b.Status.Phase == cellv1.RunPending {
				got[n] = b.Status.Message
			}
		}
		return got
	}
	// What is built has the memory a backup would need (E-1259).
	build := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: "deploy-1-buildkitd", CreationTimestamp: metav1.NewTime(now.Add(-turnForAwaited)),
		Labels: map[string]string{buildDaemonLabel: buildDaemonApp}}}
	if err := c.Create(ctx, build); err != nil {
		t.Fatal(err)
	}
	var waits cellv1.Backup
	if got := look("crm-1"); got["crm-1"] != afterBuild {
		t.Errorf("beside a build: %v", got)
	} else if err := c.Get(ctx, client.ObjectKey{Name: "crm-1"}, &waits); err != nil || !waitsForTurn(&waits) {
		t.Errorf("an update of the platform would begin before it: %v", err)
	}
	if got := look("chat-1"); got["chat-1"] != "Running" {
		t.Errorf("somebody waits two minutes for a build at most: %v", got)
	}
	build.Status.Phase = corev1.PodSucceeded
	if err := c.Status().Update(ctx, build); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"crm-1": "Running", "shop-1": "waiting for the backup of CRM", "wiki-1": "waiting for the backup of CRM", "chat-1": "Running", "forge-1": "waiting for the backup of CHAT"}
	if got := look(all...); !maps.Equal(got, want) {
		t.Fatalf("at first %v", got)
	}
	var shop, crm cellv1.Backup
	if err := errors.Join(c.Get(ctx, client.ObjectKey{Name: "shop-1"}, &shop), c.Get(ctx, client.ObjectKey{Name: "crm-1"}, &crm)); err != nil || !waitsForTurn(&shop) || waitsForTurn(&crm) {
		t.Errorf("an update of the platform would begin between two of them: %v", err)
	}

	// The list may still show one as waiting that began a moment ago.
	crm.Status = cellv1.BackupStatus{}
	if err := c.Status().Update(ctx, &crm); err != nil {
		t.Fatal(err)
	}
	if got := look("shop-1"); got["shop-1"] != want["shop-1"] {
		t.Errorf("began beside one that had just begun: %v", got)
	}
	look("crm-1")

	// One that takes hours lets the next begin after ten minutes, and that one
	// the others wait for. A person waits two.
	now = now.Add(turnForAwaited)
	if got := look("shop-1", "forge-1"); got["shop-1"] != want["shop-1"] || got["forge-1"] != "Running" {
		t.Errorf("after two minutes %v", got)
	}
	now = now.Add(turnFor - turnForAwaited)
	if got := look("shop-1", "wiki-1"); got["shop-1"] != "Running" || got["wiki-1"] != "waiting for the backup of SHOP" {
		t.Errorf("after ten minutes %v", got)
	}
	// While it waits the app may pause, with a backup of its own, or fall
	// over: then the schedule's goes, and the next comes once the app runs.
	for name, change := range map[string]func(*cellv1.App){
		"paused": func(a *cellv1.App) { a.Spec.Paused = true }, "fell over": func(a *cellv1.App) { a.Status.Conditions[0].Status = metav1.ConditionFalse }} {
		var app cellv1.App
		if err := c.Get(ctx, client.ObjectKey{Name: "wiki"}, &app); err != nil {
			t.Fatal(err)
		}
		change(&app)
		for reason, stays := range map[string]bool{onSchedule: false, preChange: true, cellv1.BackupByHand + "anna": name != "paused"} {
			b := &cellv1.Backup{Spec: cellv1.BackupSpec{App: "wiki", Reason: reason}, Status: cellv1.BackupStatus{Phase: cellv1.RunPending, Message: inTurn + "CRM"}}
			if p := (&backupPass{BackupReconciler: r, b: b, app: &app}); p.outdated() == stays {
				t.Errorf("%s, %s: stays is not %v", name, reason, stays)
			}
		}
	}

	// One that ended lets the next begin at once.
	if err := c.Get(ctx, client.ObjectKey{Name: "shop-1"}, &shop); err != nil {
		t.Fatal(err)
	}
	shop.Status.Phase, shop.Status.CompletedAt = cellv1.RunCompleted, ptr(metav1.NewTime(now))
	if err := c.Status().Update(ctx, &shop); err != nil {
		t.Fatal(err)
	}
	if got := look("wiki-1"); got["wiki-1"] != "Running" {
		t.Errorf("after the one before it %v", got)
	}
}

// Kubernetes was away for a moment while a database ended its backup: the
// record says "started" for good. The operator asks the database, and once
// nothing copied for ten minutes it takes the backup again (E-1255).
func TestBackupWhoseEndGotLost(t *testing.T) {
	ctx, now := t.Context(), time.Date(2026, 12, 29, 10, 17, 0, 0, time.UTC)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", UID: "quill"},
		Spec: cellv1.AppSpec{Title: "Quill", Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	away := 1 // Kubernetes, once more, as the operator lets go of the record.
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", UID: "b-1", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "quill"}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(targetSecret(), settings("14"), app, b, postgresAt("app-quill", dbCluster, "1Gi", "crypt-20261201t030000")).
		WithStatusSubresource(&cellv1.Backup{}).
		WithInterceptorFuncs(interceptor.Funcs{Delete: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
			if away > 0 {
				away--
				return errAway
			}
			return c.Delete(ctx, o, opts...)
		}, Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			o.SetCreationTimestamp(metav1.NewTime(now))
			return c.Create(ctx, o, opts...)
		}}).Build()
	var says error
	asked := 0
	r := &BackupReconciler{Client: c, Reader: c, Now: func() time.Time { return now }, Exec: func(_ context.Context, ns, pod, container string, _ []string) error {
		if asked++; ns != "app-quill" || pod != "db-1" || container != "postgres" {
			t.Errorf("asked %s/%s %s", ns, pod, container)
		}
		return says
	}}
	copying := func() *unstructured.Unstructured {
		t.Helper()
		pg := &unstructured.Unstructured{}
		pg.SetGroupVersionKind(gvkCNPGBackup)
		if err := c.Get(ctx, client.ObjectKey{Namespace: "app-quill", Name: "quill-1"}, pg); err != nil {
			t.Fatal(err)
		}
		return pg
	}
	// passes looks at the backup as often as the operator does over d.
	passes := func(d time.Duration) {
		t.Helper()
		for end := now.Add(d); !now.After(end); {
			res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)})
			if err != nil && !errors.Is(err, errAway) {
				t.Fatal(err)
			}
			now = now.Add(max(res.RequeueAfter, time.Second))
		}
	}
	starts := func() {
		t.Helper()
		pg := copying()
		pg.Object["status"] = map[string]any{"phase": "started", "instanceID": map[string]any{"podName": "db-1"}}
		if err := c.Update(ctx, pg); err != nil {
			t.Fatal(err)
		}
	}
	started := func() bool {
		_, yes := copying().Object["status"]
		return yes
	}
	gone := exec.CodeExitError{Err: errors.New("command terminated"), Code: notCopying}

	passes(20 * time.Second)
	starts()
	says = gone
	passes(askAfter - 30*time.Second)
	if asked != 0 {
		t.Errorf("asked %d times in the first two minutes", asked)
	}
	passes(lostAfter - time.Minute)
	says = nil // The archiver lists the target, or asks again after a pause.
	passes(time.Minute)
	says = errors.New("the machine does not answer")
	passes(10 * time.Minute)
	if says = gone; !started() || asked == 0 {
		t.Fatalf("a copy that runs, or that nobody can ask about, was taken again after %d questions", asked)
	}
	passes(lostAfter + time.Minute)
	if started() {
		t.Fatal("a copy that ended long ago is still waited for")
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil || b.Status.Phase != cellv1.RunRunning {
		t.Errorf("the backup does not go on: %s %q %v", b.Status.Phase, b.Status.Message, err)
	}
	// A second time it stays: should the question find no copy ever, a large
	// database still gets its backup.
	starts()
	passes(time.Hour)
	if !started() {
		t.Error("the second copy was thrown away too")
	}
	pg := copying()
	pg.Object["status"] = map[string]any{"phase": "completed", "backupId": "20261229T101700", "startedAt": now.Format(time.RFC3339), "stoppedAt": now.Format(time.RFC3339)}
	if err := c.Update(ctx, pg); err != nil {
		t.Fatal(err)
	}
	passes(time.Minute)
	if n := len(r.began) + len(r.quiet) + len(r.again); n != 0 {
		t.Errorf("the operator still remembers %d things of a backup that is over", n)
	}
}

// Of the platform's own databases a record that never ends goes before the
// next night, or no later copy begins (E-1255).
func TestPlatformBackupWhoseEndGotLost(t *testing.T) {
	now := time.Date(2026, 12, 29, 14, 30, 0, 0, time.UTC)
	c := platformDBFixture(t, []string{"server"}, nil, true)
	for name, of := range map[string]struct {
		phase string
		ago   time.Duration
	}{"lost": {"started", 13 * time.Hour}, "running": {"started", 2 * time.Hour}, "done": {"completed", 13 * time.Hour}, "waits": {"pending", 13 * time.Hour}} {
		b := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"cluster": map[string]any{"name": identityDB.name}}, "status": map[string]any{"phase": of.phase}}}
		b.SetGroupVersionKind(gvkCNPGBackup)
		b.SetNamespace(cell.SystemNamespace)
		b.SetName(name)
		b.SetCreationTimestamp(metav1.NewTime(now.Add(-of.ago)))
		if err := c.Create(t.Context(), b); err != nil {
			t.Fatal(err)
		}
	}
	p := &PlatformDB{Client: c, Now: func() time.Time { return now }}
	if err := p.pruneRecords(t.Context(), c, identityDB); err != nil {
		t.Fatal(err)
	}
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkCNPGBackup.GroupVersion().WithKind("BackupList"))
	if err := c.List(t.Context(), list, client.InNamespace(cell.SystemNamespace)); err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, b := range list.Items {
		left = append(left, b.GetName())
	}
	if slices.Sort(left); !slices.Equal(left, []string{"done", "running", "waits"}) {
		t.Errorf("left %v", left)
	}
}
