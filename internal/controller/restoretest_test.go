package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// Each app's newest backup comes back as a copy once a week, one at a
// time and only while the copy fits below the cell's line, also with a
// disk warning open; the result goes to the app and the copy goes (E-275).
func TestRestoreTester(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	sized := func(name string, tested time.Duration, size string) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.AppSpec{Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse(size)}}}}}
		a.Status.Phase = cellv1.PhaseReady
		if tested > 0 {
			a.Status.RestoreTest = &cellv1.RestoreTest{At: metav1.NewTime(now.Add(-tested)), Passed: true}
		}
		return a
	}
	app := func(name string, tested time.Duration) *cellv1.App { return sized(name, tested, "1Gi") }
	done := func(name, app string) *cellv1.Backup {
		at := metav1.NewTime(now.Add(-time.Hour))
		return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.BackupSpec{App: app},
			Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &at}}
	}
	status := func(findings ...health.Finding) *corev1.ConfigMap {
		raw, _ := json.Marshal(health.Status{State: health.StateOK, Checked: now, Findings: findings})
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap}, Data: map[string]string{health.Key: string(raw)}}
	}
	disk := health.Finding{Result: health.Result{ID: "disk/m1", Severity: health.Warn}}
	cm := status(disk)
	// 5 GiB below the 75 % line, 2 GiB left for what volumes ask for
	// (Longhorn refuses a volume past either).
	const gib = int64(1) << 30
	node := &unstructured.Unstructured{Object: map[string]any{
		"spec": map[string]any{"disks": map[string]any{"default": map[string]any{"storageReserved": 10 * gib}}},
		"status": map[string]any{"diskStatus": map[string]any{
			"default": map[string]any{"storageMaximum": 100 * gib, "storageAvailable": 30 * gib, "storageScheduled": 178 * gib}}}}}
	node.SetAPIVersion("longhorn.io/v1beta2")
	node.SetKind("Node")
	node.SetNamespace("longhorn-system")
	node.SetName("m1")
	// A chart's volumes are not declared: its claims count.
	chart := sized("chart", 0, "1Gi")
	chart.Spec.Needs.Volumes, chart.Spec.Source.Helm = nil, &cellv1.HelmSource{Chart: "chart"}
	chart.Status.Data = &cellv1.DataStatus{Size: resource.MustParse("3Gi")}
	// An app on a shared database has no copy (E-372): the tester skips it
	// and tests the next.
	shared := app("ashop", 0)
	shared.Spec.Needs.SharedDatabase = "shop"
	// The target changed since this one's backup: a copy would find nothing in
	// the new one and call a good backup lost.
	formerly := done("atlas-1", "atlas")
	formerly.Labels = map[string]string{cellv1.LabelFormerTarget: "true"}
	c := fakeClient(k8s.Scheme(), app("atlas", 0), formerly, shared, done("ashop-1", "ashop"), sized("big", 0, "10Gi"), chart, done("chart-1", "chart"), app("crm", 0), app("wiki", 2*24*time.Hour), app("notes", 10*24*time.Hour),
		done("big-1", "big"), done("crm-1", "crm"), done("wiki-1", "wiki"), done("notes-1", "notes"), cm, node)
	tester := &RestoreTester{Client: c, Reader: c, Now: func() time.Time { return now }}
	copies := func() []cellv1.App {
		t.Helper()
		var list cellv1.AppList
		if err := c.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		var out []cellv1.App
		for _, a := range list.Items {
			if a.Labels[cellv1.LabelRestoreTest] != "" {
				out = append(out, a)
			}
		}
		return out
	}
	test := func() {
		t.Helper()
		if err := tester.Test(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// While somebody's change runs, no test takes the room beside it (E-909).
	busy := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "crm-copy-1"}, Spec: cellv1.ChangeRequestSpec{App: "crm-copy", Action: "install"}}
	if err := c.Create(ctx, busy); err != nil {
		t.Fatal(err)
	}
	busy.Status.Phase = cellv1.RunRunning
	if err := c.Status().Update(ctx, busy); err != nil {
		t.Fatal(err)
	}
	test()
	if len(copies()) != 0 {
		t.Fatal("a test beside a change that runs")
	}
	busy.Status.Phase = cellv1.RunSucceeded
	if err := c.Status().Update(ctx, busy); err != nil {
		t.Fatal(err)
	}
	// Nor while an install waits for it, unless it has for a day: that one may
	// be forgotten (E-1243).
	waits := func(name string, since time.Duration) *cellv1.ChangeRequest {
		t.Helper()
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(now.Add(-since))}, Spec: cellv1.ChangeRequestSpec{App: name, Action: "install"}}
		if err := c.Create(ctx, cr); err != nil {
			t.Fatal(err)
		}
		cr.Status.Phase, cr.Status.Code = cellv1.RunPending, cellv1.CodeNoRoom
		if err := c.Status().Update(ctx, cr); err != nil {
			t.Fatal(err)
		}
		return cr
	}
	waits("forgotten", 25*time.Hour)
	wished := waits("wished", time.Hour)
	test()
	if len(copies()) != 0 {
		t.Fatal("a test beside an install that waits for room")
	}
	if err := c.Delete(ctx, wished); err != nil {
		t.Fatal(err)
	}
	test()
	test()
	cs := copies()
	if len(cs) != 1 || cs[0].Name != "crm-rtest" || cs[0].Spec.CopyOf == nil || cs[0].Spec.CopyOf.Backup != "crm-1" ||
		cs[0].Spec.Access.Subdomain != "crm-rtest" || cs[0].Labels[cellv1.LabelRestoreTest] != "crm" {
		t.Fatalf("the never tested app that fits first, once: %+v", cs)
	}

	// An app too big for any machine's disk says so, once a day.
	var big cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "big"}, &big); err != nil || big.Status.RestoreTest != nil || big.Status.RestoreTestHeld == nil ||
		!strings.Contains(big.Status.RestoreTestHeld.Message, "needs 10 GiB of disk on one machine, and the most any has free for it is 2 GiB") {
		t.Fatalf("no room: %v %+v", err, big.Status.RestoreTestHeld)
	}

	// The copy comes up empty before its data is back: that proves nothing.
	cs[0].Status.Phase = cellv1.PhaseReady
	if err := c.Status().Update(ctx, &cs[0]); err != nil {
		t.Fatal(err)
	}
	test()
	if len(copies()) != 1 {
		t.Fatal("passed before the backup was back")
	}
	// It comes up with its data: the app has passed, the copy goes.
	restored := func(cp string, at time.Time) {
		t.Helper()
		rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: cp + "-1", Labels: map[string]string{cellv1.LabelApp: cp}}, Spec: cellv1.RestoreSpec{App: cp}}
		if err := c.Create(ctx, rs); err != nil {
			t.Fatal(err)
		}
		rs.Status = cellv1.RestoreStatus{Phase: cellv1.RunCompleted, CompletedAt: &metav1.Time{Time: at}}
		if err := c.Status().Update(ctx, rs); err != nil {
			t.Fatal(err)
		}
	}
	restored("crm-rtest", now)
	test()
	var crm cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "crm"}, &crm); err != nil || crm.Status.RestoreTest == nil || !crm.Status.RestoreTest.Passed ||
		crm.Status.RestoreTest.Backup != "crm-1" || len(copies()) != 0 {
		t.Fatalf("passed: %v %+v %d", err, crm.Status.RestoreTest, len(copies()))
	}

	// The next is the one tested longest ago; with its data back, its app
	// stops again and again for an hour: the backup failed.
	test()
	if cs = copies(); len(cs) != 1 || cs[0].Name != "notes-rtest" {
		t.Fatalf("next: %+v", cs)
	}
	restored("notes-rtest", now.Add(90*time.Minute)) // a long restore takes nothing off the hour
	if err := c.Create(ctx, crashing("app-notes-rtest")); err != nil {
		t.Fatal(err)
	}
	tester.Now = func() time.Time { return now.Add(2 * time.Hour) }
	if test(); len(copies()) != 1 {
		t.Fatal("the hour started before the data was back")
	}
	tester.Now = func() time.Time { return now.Add(3 * time.Hour) }
	test()
	var notes cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "notes"}, &notes); err != nil || notes.Status.RestoreTest == nil || notes.Status.RestoreTest.Passed ||
		!strings.Contains(notes.Status.RestoreTest.Message, "does not start with it") || len(copies()) != 0 {
		t.Fatalf("failed: %v %+v", err, notes.Status.RestoreTest)
	}
	// A failed one is tried again the next day, on a newer backup by then.
	for after, want := range map[time.Duration]bool{23 * time.Hour: false, 25 * time.Hour: true} {
		if got := restoreTestDue(&notes, now.Add(3*time.Hour+after), time.Time{}); got != want {
			t.Errorf("due %s after it failed: %v", after, got)
		}
	}

	// A removed copy's data goes; a namespace that is not a copy's, or of
	// a copy still installed, stays.
	space := func(name string, l map[string]string) *corev1.Namespace {
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: l}}
		if err := c.Create(ctx, ns); err != nil {
			t.Fatal(err)
		}
		return ns
	}
	space("app-crm-rtest", map[string]string{cellv1.LabelRestoreTest: "crm", cellv1.LabelRetained: "true"})
	space("app-wiki-rtest", map[string]string{cellv1.LabelRestoreTest: "wiki"})
	space("app-notes-rtest", map[string]string{cellv1.LabelRetained: "true"})
	// An app removed while its copy ran: its backups stay, so does the
	// copy's data, until the tester drops it.
	space("app-gone-rtest", map[string]string{cellv1.LabelRestoreTest: "gone", cellv1.LabelRetained: "true"})
	if err := c.Create(ctx, &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "gone-1"}, Spec: cellv1.BackupSpec{App: "gone"}}); err != nil {
		t.Fatal(err)
	}
	test()
	for name, kept := range map[string]bool{"app-crm-rtest": false, "app-wiki-rtest": true, "app-notes-rtest": true, "app-gone-rtest": false} {
		if err := c.Get(ctx, client.ObjectKey{Name: name}, &corev1.Namespace{}); (err == nil) != kept {
			t.Errorf("%s kept %v: %v", name, kept, err)
		}
	}
}

// crashing is a pod whose app stops again and again.
func crashing(ns string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "web-1"}, Status: corev1.PodStatus{Phase: corev1.PodRunning,
		ContainerStatuses: []corev1.ContainerStatus{{Name: "app", RestartCount: 16, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error"}}}}}}
}

// Only what speaks against the backup is a failed test, which warns; what
// kept the test from running is said and tried again (E-476).
func TestRestoreTestHeld(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	pod := func(st corev1.PodStatus) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-crm-rtest", Name: "crm-rtest-1"}, Status: st}
	}
	waiting := func(reason string) corev1.PodStatus {
		return corev1.PodStatus{Phase: corev1.PodPending, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", Image: "example/crm:1",
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason}}}}}
	}
	killed := crashing("app-crm-rtest")
	killed.Status.ContainerStatuses[0].LastTerminationState.Terminated.Reason = "OOMKilled"
	// What stopped once and runs again, and what a job of the app left behind,
	// says nothing against the backup.
	up, job := crashing("app-crm-rtest"), crashing("app-crm-rtest")
	up.Status.ContainerStatuses[0].Ready, up.Status.ContainerStatuses[0].State = true, corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}
	job.OwnerReferences = []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: "nightly", UID: "j"}}
	done := cellv1.RestoreStatus{Phase: cellv1.RunCompleted, CompletedAt: &metav1.Time{Time: now.Add(-2 * time.Hour)}}
	for name, c := range map[string]struct {
		restore      cellv1.RestoreStatus
		state        string
		pod          *corev1.Pod
		failed, held string
		began        time.Duration // how long ago, 3 hours if not set
	}{
		"backup unreadable":   {restore: cellv1.RestoreStatus{Phase: cellv1.RunFailed, Message: "volumes: no snapshot"}, failed: "the data could not be brought back Details: volumes: no snapshot"},
		"app crashes on it":   {restore: done, pod: crashing("app-crm-rtest"), failed: "does not start with it Details: app stopped 16 times, last with exit code 1"},
		"app answers 500":     {restore: done, state: "health check: HTTP 500", failed: "does not work with it Details: Installing, health check: HTTP 500"},
		"volume not attached": {restore: cellv1.RestoreStatus{Phase: cellv1.RunFailed, Blocked: true, Message: "volumes: insufficient storage"}, held: "insufficient storage"},
		"never set up":        {restore: cellv1.RestoreStatus{Phase: cellv1.RunPending}, state: "database: starting", held: "not ready within an hour Details: Installing, database: starting"},
		"restore never ends":  {restore: cellv1.RestoreStatus{Phase: cellv1.RunRunning, Message: "finding the backup"}, began: 25 * time.Hour, held: "took longer than a day Details: finding the backup"},
		"no room": {restore: done, held: "no machine had room for a copy of the app Details: 0/2 nodes are available: 2 Insufficient memory.",
			pod: pod(corev1.PodStatus{Phase: corev1.PodPending, Conditions: []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Message: "0/2 nodes are available: 2 Insufficient memory."}}})},
		"no image":                 {restore: done, pod: pod(waiting("ImagePullBackOff")), held: "could not be downloaded again to try it Details: image example/crm:1"},
		"out of memory":            {restore: done, pod: killed, held: "ran out of memory"},
		"slow start":               {restore: done, state: "health check: connection refused", pod: pod(corev1.PodStatus{Phase: corev1.PodRunning}), held: "still starting an hour after its data came back"},
		"up after a stop":          {restore: done, state: "health check: connection refused", pod: up, held: "still starting an hour after its data came back"},
		"a job of its own stopped": {restore: done, state: "health check: connection refused", pod: job, held: "still starting an hour after its data came back"},
	} {
		t.Run(name, func(t *testing.T) {
			app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "crm"}, Status: cellv1.AppStatus{RestoreTest: &cellv1.RestoreTest{At: metav1.NewTime(now.Add(-9 * 24 * time.Hour)), Backup: "crm-0", Passed: true}}}
			cp := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "crm-rtest", Labels: map[string]string{cellv1.LabelRestoreTest: "crm"},
				Annotations: map[string]string{restoreTestStarted: now.Add(-cmp.Or(c.began, 3*time.Hour)).Format(time.RFC3339)}},
				Spec:   cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: "crm", Backup: "crm-1"}},
				Status: cellv1.AppStatus{Phase: cellv1.PhaseInstalling, Conditions: []metav1.Condition{{Type: condReady, Status: metav1.ConditionFalse, Message: c.state}}}}
			objs := []client.Object{app, cp, &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "r", Labels: map[string]string{cellv1.LabelApp: "crm-rtest"}}, Status: c.restore}}
			if c.pod != nil {
				objs = append(objs, c.pod)
			}
			cl := fakeClient(k8s.Scheme(), objs...)
			if err := (&RestoreTester{Client: cl, Reader: cl, Now: func() time.Time { return now }}).Test(ctx); err != nil {
				t.Fatal(err)
			}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
				t.Fatal(err)
			}
			got, held := app.Status.RestoreTest, app.Status.RestoreTestHeld
			if c.failed != "" && (got.Passed || held != nil || !strings.Contains(got.Message, c.failed)) {
				t.Errorf("failed: %+v, held %+v, want %q", got, held, c.failed)
			}
			// The last result stays, and the next try comes a day later, or
			// once the platform began anew.
			if c.held != "" && (!got.Passed || got.Backup != "crm-0" || held == nil || !strings.Contains(held.Message, c.held) ||
				restoreTestDue(app, now.Add(23*time.Hour), now) || !restoreTestDue(app, now.Add(25*time.Hour), now) || !restoreTestDue(app, now.Add(time.Hour), now.Add(time.Minute))) {
				t.Errorf("held: %+v, last result %+v, want %q", held, got, c.held)
			}
		})
	}
}
