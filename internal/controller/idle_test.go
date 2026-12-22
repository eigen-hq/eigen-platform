package controller

import (
	"context"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// A shared service pauses idleGrace after its last app went and wakes for
// the next app that needs it; one no app ever started stays absent.
func TestIdleServicesPauseAndWake(t *testing.T) {
	ctx := context.Background()
	one := int32(1)
	storage := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: bucketBlock},
		Spec: appsv1.DeploymentSpec{Replicas: &one}}
	c := fakeClient(healthScheme(), storage)
	r := &IdleReconciler{Client: c}
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	state := func() (int32, string) {
		t.Helper()
		var d appsv1.Deployment
		if err := c.Get(ctx, system(bucketBlock), &d); err != nil {
			t.Fatal(err)
		}
		return *d.Spec.Replicas, d.Annotations[idleSince]
	}

	res, err := r.sync(ctx, now)
	if n, mark := state(); err != nil || n != 1 || mark == "" || res.RequeueAfter != idleGrace {
		t.Fatalf("unused: replicas %d, mark %q, requeue %v, err %v; want marked, still running", n, mark, res.RequeueAfter, err)
	}
	if _, err := r.sync(ctx, now.Add(idleGrace-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n, _ := state(); n != 1 {
		t.Fatalf("paused before the grace ran out")
	}
	if _, err := r.sync(ctx, now.Add(idleGrace)); err != nil {
		t.Fatal(err)
	}
	if n, _ := state(); n != 0 {
		t.Fatalf("not paused after the grace: replicas %d", n)
	}

	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "files"}}
	app.Spec.Needs.Bucket = true
	if err := c.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	if _, err := r.sync(ctx, now.Add(2*idleGrace)); err != nil {
		t.Fatal(err)
	}
	if n, mark := state(); n != 1 || mark != "" {
		t.Fatalf("used again: replicas %d, mark %q; want woken and unmarked", n, mark)
	}
}

type heldMail struct {
	boxes   []stalwart.Mailbox
	sending bool
	err     error
}

func (h *heldMail) List(context.Context) ([]stalwart.Mailbox, error)      { return h.boxes, h.err }
func (h *heldMail) ListShared(context.Context) ([]stalwart.Shared, error) { return nil, h.err }
func (h *heldMail) Sending(context.Context) (bool, error)                 { return h.sending, h.err }

// The cell's own mail server runs only while something uses it (E-797). It
// stops only once it says itself that it holds nothing.
func TestMailServerSleepsUntilUsed(t *testing.T) {
	ctx := context.Background()
	own := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{"domain": "example.org"}}
	d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMailApp}, Spec: appsv1.DeploymentSpec{Replicas: ptr(int32(1)),
		Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "mail", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("256Mi")}}}}}}}}
	c := fakeClient(healthScheme(), own, d)
	held := &heldMail{boxes: []stalwart.Mailbox{{Name: "jane"}}}
	r := &IdleReconciler{Client: c, Reader: c, Mail: held}
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	pass := func(what string, after time.Duration, runs int32, asleep string) {
		t.Helper()
		now = now.Add(after)
		if _, err := r.sync(ctx, now); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(d), d); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(own), own); err != nil {
			t.Fatal(err)
		}
		if *d.Spec.Replicas != runs || own.Data[cell.OwnMailAsleep] != asleep {
			t.Fatalf("%s: replicas %d, asleep %q; want %d, %q", what, *d.Spec.Replicas, own.Data[cell.OwnMailAsleep], runs, asleep)
		}
	}
	const size = "268435456"
	pass("unused, marked", 0, 1, "")
	pass("it holds a mailbox nobody noted", idleGrace, 1, "")
	held.boxes, held.err = nil, stalwart.ErrDown
	pass("it does not answer", time.Hour, 1, "")
	held.err, held.sending = nil, true
	pass("mail still waits to go out", time.Hour, 1, "")
	held.sending = false
	// The record of a mailbox outlives it, for a restore.
	if err := c.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailboxOwners}, Data: map[string]string{"jane": "gone"}}); err != nil {
		t.Fatal(err)
	}
	pass("it holds nothing", time.Hour, 0, size)
	pass("and it stays stopped", time.Minute, 0, size)

	own.Data[cell.OwnMailWanted] = now.UTC().Format(time.RFC3339)
	if err := c.Update(ctx, own); err != nil {
		t.Fatal(err)
	}
	pass("somebody asked for it", 0, 1, "")
	if d.Annotations[cell.MailAwake] == "" {
		t.Error("no note of when it started: its first backup would count as late")
	}
	pass("they left again, marked", cell.OwnMailWish, 1, "")
	pass("and it stops", idleGrace, 0, size)

	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}}
	app.Spec.Needs.Mail = true
	if err := c.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	pass("an app sends mail", 0, 1, "")
	if err := c.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
	pass("the app is gone, marked", 0, 1, "")
	pass("and it stops again", idleGrace, 0, size)

	// A restore starts it itself: the note goes, nothing else is touched.
	restore := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "restore-1"}, Spec: cellv1.ChangeRequestSpec{App: cell.MailBackupKey}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning}}
	if err := c.Create(ctx, restore); err != nil {
		t.Fatal(err)
	}
	pass("a restore holds it stopped", 0, 0, size)
	if err := patchService(ctx, c, d.Name, `{"spec":{"replicas":1}}`); err != nil {
		t.Fatal(err)
	}
	pass("the restore started it", 2*idleGrace, 1, "")
}

// The platform's own jobs beside an app never wait for memory on a machine
// full of apps (E-797); without a request they would take the namespace's
// default, which is an app's.
func TestOwnJobsFitAFullMachine(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}, Volumes: []cellv1.Volume{{Name: "data", MountPath: "/data"}}}}}
	direct, _, why := directJob(&cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{Direct: &cellv1.ChangeDirect{Kind: cellv1.DirectQuery}}}, app)
	if why != "" {
		t.Fatal(why)
	}
	backup, restore := resticJob(app, "restic", "b", backupScript, nil, true), resticJob(app, "restic", "r", restoreScript, nil, false)
	stageIn(backup, "dump", dumpStage, corev1.EnvVar{}, corev1.Container{Name: "dump"}, false)
	stageIn(restore, "dump", dumpStage, corev1.EnvVar{}, corev1.Container{Name: "load"}, true)
	for name, j := range map[string]*batchv1.Job{"backup": backup, "restore": restore, "direct": direct, "export": exportJob(app, "rclone", "e", nil),
		"barman": barmanJob(app, "barman", "k", "true", nil), "purge": purgeJob(app, "rclone", "a")} {
		if n := podMemory(&corev1.Pod{Spec: j.Spec.Template.Spec}); n == 0 || n > 4<<20 {
			t.Errorf("%s asks for %d bytes", name, n)
		}
		for _, c := range append(j.Spec.Template.Spec.InitContainers, j.Spec.Template.Spec.Containers...) {
			if c.Resources.Requests.Memory().IsZero() || c.Resources.Requests.Cpu().IsZero() {
				t.Errorf("%s: container %s takes an app's default", name, c.Name)
			}
		}
	}
}
