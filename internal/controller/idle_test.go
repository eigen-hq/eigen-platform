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
	c := fakeClient(storage)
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

// Flux runs only while an app comes as a Helm chart (E-1129), with the one
// right the operator has over it: how many pods.
func TestFluxSleepsUntilAnAppIsAChart(t *testing.T) {
	ctx := context.Background()
	operator, err := client.New(as(operatorAccount), client.Options{Scheme: k8s.Scheme()})
	if err != nil {
		t.Fatal(err)
	}
	one, labels := int32(1), map[string]string{"app": "flux"}
	for _, name := range fluxParts {
		d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: fluxNamespace, Name: name}, Spec: appsv1.DeploymentSpec{
			Replicas: &one, Selector: &metav1.LabelSelector{MatchLabels: labels}, Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "x", Image: "x"}}}}}}
		if err := k8s.Create(ctx, d); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = k8s.Delete(ctx, d) })
	}
	r := &IdleReconciler{Client: operator}
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	chart := []cellv1.App{{}, {Spec: cellv1.AppSpec{Source: cellv1.Source{Helm: &cellv1.HelmSource{}}}}}
	for _, s := range []struct {
		name string
		apps []cellv1.App
		at   time.Duration
		next time.Duration
		pods int32
	}{
		{"no chart yet", chart[:1], 0, idleGrace, 1},
		{"before the grace ran out", chart[:1], idleGrace - time.Minute, time.Minute, 1},
		{"nothing to install", chart[:1], idleGrace, 0, 0},
		{"still asleep", chart[:1], 2 * idleGrace, 0, 0},
		{"an app comes as a chart", chart, 3 * idleGrace, 0, 1},
		{"it stays while the app does", chart, 9 * idleGrace, 0, 1},
		{"the app went", nil, 10 * idleGrace, idleGrace, 1},
	} {
		next, err := r.syncFlux(ctx, s.apps, now.Add(s.at))
		if err != nil || next != s.next {
			t.Errorf("%s: look again in %v, %v; want %v", s.name, next, err, s.next)
		}
		for _, name := range fluxParts {
			var d appsv1.Deployment
			if err := k8s.Get(ctx, client.ObjectKey{Namespace: fluxNamespace, Name: name}, &d); err != nil || *d.Spec.Replicas != s.pods {
				t.Errorf("%s: %s has %d pods, want %d (%v)", s.name, name, *d.Spec.Replicas, s.pods, err)
			}
		}
	}
}

type heldMail struct {
	holds bool
	err   error
}

func (h *heldMail) HoldsMail(context.Context) (bool, error) { return h.holds, h.err }

// The cell's own mail server runs only while something uses it (E-797). It
// stops only once it says itself that it holds nothing.
func TestMailServerSleepsUntilUsed(t *testing.T) {
	ctx := context.Background()
	own := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{"domain": "example.org"}}
	d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMailApp}, Spec: appsv1.DeploymentSpec{Replicas: ptr(int32(1)),
		Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "mail", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("256Mi")}}}}}}}}
	c := fakeClient(own, d)
	held := &heldMail{holds: true}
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
	held.holds, held.err = false, stalwart.ErrDown
	pass("it does not answer", time.Hour, 1, "")
	held.err = nil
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

	// While the cell moves, its server stays as the move has it (E-1862).
	move := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MoveOut}, Data: map[string]string{cell.MoveAt: now.Format(time.RFC3339), cell.MoveQuiet: now.Format(time.RFC3339)}}
	if err := c.Create(ctx, move); err != nil {
		t.Fatal(err)
	}
	d.Spec.Replicas = new(int32)
	if err := c.Update(ctx, d); err != nil {
		t.Fatal(err)
	}
	pass("the cell moves", 0, 0, "")
	if err := c.Delete(ctx, move); err != nil {
		t.Fatal(err)
	}
	pass("the move is called off", 0, 1, "")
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

	// An app that runs without mail too starts it only where it has room.
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "a", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}},
		Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")}, Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	office := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "office"}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
	office.Spec.Needs.Mail, office.Spec.Needs.Optional = true, []string{"mail"}
	for _, o := range []client.Object{node, office} {
		if err := c.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	pass("mail is optional, and it has no room", 0, 0, size)
	if again, err := r.sync(ctx, now); err != nil || again.RequeueAfter != idleGrace {
		t.Errorf("it looks again for room: %v %v", again, err)
	}
	node.Status.Allocatable[corev1.ResourceMemory] = resource.MustParse("2Gi")
	if err := c.Status().Update(ctx, node); err != nil {
		t.Fatal(err)
	}
	pass("mail is optional, and it has room", idleGrace, 1, "")
	if err := c.Delete(ctx, office); err != nil {
		t.Fatal(err)
	}
	pass("the app with optional mail is gone, marked", 0, 1, "")
	pass("and it stops once more", idleGrace, 0, size)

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

	// Set up for the first time, it starts once more to open its ports, but
	// never in the middle of a restore (E-1124).
	const at = "2026-12-22T10:00:00Z"
	own.Data[cell.OwnMailSetUp], own.Data[cell.OwnMailWanted] = at, now.UTC().Format(time.RFC3339)
	if err := c.Update(ctx, own); err != nil {
		t.Fatal(err)
	}
	pass("set up while a restore runs", 0, 1, "")
	if got := d.Spec.Template.Annotations[cell.MailSetUp]; got != "" {
		t.Errorf("restarted in the middle of a restore: %q", got)
	}
	if err := c.Delete(ctx, restore); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		pass("set up", 0, 1, "")
		if got := d.Spec.Template.Annotations[cell.MailSetUp]; got != at {
			t.Errorf("no new start to open its ports: %q", got)
		}
	}
}

// The platform's own jobs beside an app never wait for memory on a machine
// full of apps (E-797): the scheduler asks how much is free only for a pod
// that wants some, and 1 MiB was too much on the test cell (E-1257). They say
// that it is nothing: left out it would be the namespace's default, an app's.
func TestOwnJobsFitAFullMachine(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}, Bucket: true, Volumes: []cellv1.Volume{{Name: "data", MountPath: "/data"}}}}}
	direct, _, why := directJob(&cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{Direct: &cellv1.ChangeDirect{Kind: cellv1.DirectQuery}}}, app)
	if why != "" {
		t.Fatal(why)
	}
	backup, restore := resticJob(app, "restic", "b", backupScript, nil, true), resticJob(app, "restic", "r", restoreScript, nil, false)
	stageIn(backup, "dump", dumpStage, corev1.EnvVar{}, corev1.Container{Name: "dump"}, false)
	stageIn(restore, "dump", dumpStage, corev1.EnvVar{}, corev1.Container{Name: "load"}, true)
	withBucket(backup, "restic", "rclone", false, 0)
	withBucket(restore, "restic", "rclone", true, 0)
	for name, j := range map[string]*batchv1.Job{"backup": backup, "restore": restore, "direct": direct, "export": exportJob(app, "rclone", "e", nil),
		"barman": barmanJob(app, "barman", "k", "true", nil), "purge": purgeJob(app, "rclone", "a"), "pull": pullJob(app, "p", "one", []string{"app:1"})} {
		for _, c := range append(j.Spec.Template.Spec.InitContainers, j.Spec.Template.Spec.Containers...) {
			for _, r := range []corev1.ResourceName{corev1.ResourceCPU, corev1.ResourceMemory} {
				if q, said := c.Resources.Requests[r]; !said || !q.IsZero() {
					t.Errorf("%s: container %s asks for %s of %s, said: %v", name, c.Name, q.String(), r, said)
				}
			}
		}
	}
}
