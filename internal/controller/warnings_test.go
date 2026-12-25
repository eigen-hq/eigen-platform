package controller

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// A diagnose task the operator opens mails the admins once, through the
// cell's mail server; without one set, or for others' tasks, nothing goes.
func TestWarnings(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	task := func(name, requester string, age time.Duration) *cellv1.Task {
		return &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(now.Add(-age))},
			Spec: cellv1.TaskSpec{Kind: "diagnose", App: "wiki", Input: "Cause: health checks fail since 2026-11-26T10:00:00Z\n\nReady=False",
				Requester: cellv1.Requester{Kind: requester, Name: "x"}}}
	}
	c := fakeClient(k8s.Scheme(),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-config"}, Data: map[string]string{"domain": "cell.example.com"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: `{"configured":true}`}},
		task("new", "Operator", time.Minute), task("old", "Operator", 2*time.Hour), task("asked", "User", time.Minute))
	type sent struct {
		to            []string
		subject, body string
	}
	var mails []sent
	var fail error
	r := &WarningReconciler{Client: c, Reader: c, Now: func() time.Time { return now },
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
		Send: func(_ context.Context, m cell.Mail, to []string, subject, body string) error {
			if m.Host != "smtp.example.com" {
				t.Errorf("mail server %+v", m)
			}
			mails = append(mails, sent{to, subject, body})
			return fail
		}}
	run := func(name string) error {
		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: name}})
		return err
	}
	if err := run("new"); err != nil || len(mails) != 0 {
		t.Fatalf("without mail set: %v %v", err, mails)
	}
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	if err := c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-mail"}, Data: m.Data()}); err != nil {
		t.Fatal(err)
	}
	// A mail that fails is kept and goes out later, once, whatever restarts.
	fail = errors.New("421 try later")
	if err := run("new"); err != nil {
		t.Fatal(err)
	}
	fail = nil
	for range 2 {
		if err := (&Later{Client: c, Send: r.Send, Recipients: r.Recipients, Everyone: r.Recipients}).Pass(ctx, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"new", "new", "old", "asked"} {
		if err := run(n); err != nil {
			t.Fatal(err)
		}
	}
	if len(mails) != 2 || mails[1].to[0] != "it@example.com" || mails[1].subject != "wiki has a problem" ||
		!strings.Contains(mails[1].body, "has not been answering properly since 2026-11-26 10:00 UTC") || !strings.Contains(mails[1].body, "https://console.cell.example.com/apps/wiki") {
		t.Errorf("mails %+v", mails)
	}
	var got cellv1.Task
	if err := c.Get(ctx, client.ObjectKey{Name: "new"}, &got); err != nil || got.Annotations[WarnedAnnotation] != notYet {
		t.Errorf("not marked: %v %v", err, got.Annotations)
	}
	// While the app is still down it is never too late for its warning: the
	// mail server may be new, or was the trouble (E-1054).
	down := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Status: cellv1.AppStatus{Conditions: []metav1.Condition{
		{Type: condReady, Status: metav1.ConditionFalse, LastTransitionTime: metav1.NewTime(now.Add(-2*time.Hour - time.Minute))}}}}
	mails = nil
	if err := errors.Join(c.Create(ctx, down), c.Status().Update(ctx, down), c.Create(ctx, task("before", "Operator", 5*time.Hour)), run("before"), run("old")); err != nil {
		t.Fatal(err)
	}
	if len(mails) != 1 {
		t.Errorf("the outage that lasts: %+v", mails)
	}
	if err := c.Delete(ctx, down); err != nil {
		t.Fatal(err)
	}

	// The cell's incident mails once, and the apps it takes down mail
	// nobody while it lasts (E-212).
	cellTask := task("diagnose-cell-1", "Operator", time.Minute)
	cellTask.Spec.App, cellTask.Spec.Input = "", "Cause: the cell is degraded since 2026-12-03T10:00:00Z: slider-1: NotReady\n\nfail machine/slider-1"
	st, err := json.Marshal(health.Status{State: health.StateDegraded, Checked: now, Since: now.Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []client.Object{cellTask, task("down", "Operator", time.Minute),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: health.ConfigMap}, Data: map[string]string{health.Key: string(st)}}} {
		if err := c.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	// The cell itself cannot wait for anyone's quiet hours (E-554).
	r.Everyone = func(context.Context) ([]cell.Reader, error) {
		return []cell.Reader{{Address: "it@example.com"}, {Address: "asleep@example.com"}}, nil
	}
	mails = nil
	for _, n := range []string{"diagnose-cell-1", "down", "diagnose-cell-1"} {
		if err := run(n); err != nil {
			t.Fatal(err)
		}
	}
	if len(mails) != 1 || mails[0].subject != "Your cell has a problem" || len(mails[0].to) != 2 ||
		!strings.Contains(mails[0].body, "For technicians: the cell is degraded since 2026-12-03 10:00 UTC: slider-1: NotReady\n") ||
		!strings.Contains(mails[0].body, "https://console.cell.example.com/\n") {
		t.Errorf("cell mails %+v", mails)
	}
	if err := c.Get(ctx, client.ObjectKey{Name: "down"}, &got); err != nil || !strings.HasPrefix(got.Annotations[WarnedAnnotation], "with the cell's incident") {
		t.Errorf("app in the incident not marked: %v %v", err, got.Annotations)
	}

	// Nor does an app on a machine whose planned work holds a failure; an
	// app elsewhere still does (E-421).
	st, err = json.Marshal(health.Status{State: health.StatePlanned, Checked: now, Findings: []health.Finding{{Result: health.Result{
		ID: "machine/slider-1", Layer: health.Machine, Component: "slider-1", Severity: health.Fail, Planned: "slider-1"}, Since: now}}})
	if err != nil {
		t.Fatal(err)
	}
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: health.ConfigMap}, &cm); err != nil {
		t.Fatal(err)
	}
	cm.Data[health.Key] = string(st)
	if err := c.Update(ctx, &cm); err != nil {
		t.Fatal(err)
	}
	mails = nil
	if err := errors.Join(c.Create(ctx, task("elsewhere", "Operator", time.Minute)), run("elsewhere")); err != nil {
		t.Fatal(err)
	}
	if len(mails) != 1 || len(mails[0].to) != 1 {
		t.Errorf("an app on no machine with planned work: %+v", mails)
	}
	mails = nil
	if err := errors.Join(c.Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "wiki-0"}, Spec: corev1.PodSpec{NodeName: "slider-1"}}),
		c.Create(ctx, task("paused", "Operator", time.Minute)), run("paused")); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKey{Name: "paused"}, &got); err != nil || len(mails) != 0 || got.Annotations[WarnedAnnotation] != "with the cell's planned work" {
		t.Errorf("app under planned work: %v %v %+v", err, got.Annotations, mails)
	}

	// Every admin in their quiet hours: the warning waits in the console,
	// and its mark says why (E-554).
	r.Recipients = func(context.Context) ([]cell.Reader, error) { return nil, nil }
	night := task("night", "Operator", time.Minute)
	night.Spec.App = "blog"
	if err := errors.Join(c.Create(ctx, night), run("night")); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKey{Name: "night"}, &got); err != nil || len(mails) != 0 || got.Annotations[WarnedAnnotation] != health.Asleep {
		t.Errorf("at night: %v %v %+v", err, got.Annotations, mails)
	}
	// A failing backup puts data at risk: it reaches the sleeping admins (E-568).
	risk := task("risk", "Operator", time.Minute)
	risk.Annotations = map[string]string{cellv1.AnnotationFinding: "backup/app-blog"}
	risk.Spec.App = "blog"
	if err := c.Create(ctx, risk); err != nil {
		t.Fatal(err)
	}
	risk.Status.Phase = cellv1.RunFailed
	if err := errors.Join(c.Status().Update(ctx, risk), run("risk")); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKey{Name: "risk"}, &got); err != nil || got.Annotations[WarnedAnnotation] == health.Asleep || got.Annotations[WarnedAnnotation] == "" {
		t.Errorf("backup at night: %v %v", err, got.Annotations)
	}
}

// A change a task proposed (E-109) warns IT of each failure once: while its
// task follows it once the task heard the news, after a fallback at once,
// and its diagnose tasks mail nobody. Good news and old news warn nobody.
func TestChangeWarnings(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	at := metav1.NewTime(now)
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	checks := []cellv1.Check{{Kind: "noRestarts", For: 3600}, {Kind: "memoryBelow", Max: 1 << 30, For: 86400}}
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "wiki-update"},
		Spec: cellv1.ChangeRequestSpec{App: "wiki", Task: "asked", Checks: checks},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, Message: "app healthy", FinishedAt: &at, FollowedBy: followTask,
			Checks: make([]cellv1.CheckResult, 2)}}
	task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "asked"}, Status: cellv1.TaskStatus{Phase: cellv1.RunRunning}}
	c := fakeClient(k8s.Scheme(), cr, task,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-config"}, Data: map[string]string{"domain": "cell.example.com"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: `{"configured":true}`}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-mail"}, Data: m.Data()})
	var bodies []string
	r := changeWarnings{&WarningReconciler{Client: c, Reader: c, Now: func() time.Time { return now },
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
		Send: func(_ context.Context, _ cell.Mail, _ []string, _, body string) error {
			bodies = append(bodies, body)
			return nil
		}}}
	run := func(name string) {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: name}}); err != nil {
			t.Fatal(err)
		}
	}
	update := func(f func()) {
		t.Helper()
		if err := c.Get(ctx, client.ObjectKey{Name: cr.Name}, cr); err != nil {
			t.Fatal(err)
		}
		f()
		if err := c.Status().Update(ctx, cr); err != nil {
			t.Fatal(err)
		}
	}
	check := func(i int, state, msg string) {
		t.Helper()
		update(func() { cr.Status.Checks[i] = cellv1.CheckResult{State: state, Message: msg, At: &at} })
	}
	// The task heard the news: the operator records it on the change.
	tell := func() {
		t.Helper()
		update(func() { cr.Status.Told = cell.NewsID(news(cr)) })
	}
	tell()
	run(cr.Name)
	if len(bodies) != 0 {
		t.Fatalf("good news warned: %q", bodies)
	}
	// A failure waits until the task heard it, and looks again: nothing else
	// tells of an agent that starts to wait.
	check(0, checkFailed, "1 container restarts")
	if res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cr)}); err != nil || res.RequeueAfter == 0 || len(bodies) != 0 {
		t.Fatalf("warned before the task heard: %+v %v %q", res, err, bodies)
	}
	tell()
	run(cr.Name)
	run(cr.Name)
	if len(bodies) != 1 || !strings.Contains(bodies[0], "For technicians: check no restarts for 1 hour of change wiki-update failed: 1 container restarts\n") ||
		!strings.Contains(bodies[0], "The agent that proposed the change is already looking into it") {
		t.Fatalf("failed check: %q", bodies)
	}
	// The watch is over with the same failure, then another check fails.
	check(1, checkPassed, "peak 300Mi")
	tell()
	run(cr.Name)
	// It waits for its AI provider: nobody hears of it unless a mail says so.
	check(1, checkFailed, "reached 1Gi")
	task.Status = cellv1.TaskStatus{Phase: cellv1.RunPending, Waits: &cellv1.TaskWaits{Reason: cellv1.WaitAway}}
	if err := c.Status().Update(ctx, task); err != nil {
		t.Fatal(err)
	}
	run(cr.Name)
	tell()
	run(cr.Name)
	if len(bodies) != 2 || !strings.Contains(bodies[1], "check memory below") || strings.Contains(bodies[1], "no restarts") ||
		!strings.Contains(bodies[1], "cannot look into it yet: it waits for the AI provider") {
		t.Fatalf("second check: %q", bodies)
	}
	if err := c.Delete(ctx, task); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKey{Name: cr.Name}, cr); err != nil || cr.Annotations[WarnedAnnotation] != "check-0,check-1" {
		t.Fatalf("marked %q %v", cr.Annotations[WarnedAnnotation], err)
	}
	// A fallback opens its diagnose tasks, here before the change's mail:
	// they carry the change's mark and mail nobody, the change warns at once
	// of what IT has not heard, its failed end.
	update(func() {
		cr.Status.FollowedBy, cr.Status.Phase, cr.Status.Message = followDiagnose, cellv1.RunRolledBack, "check failed"
	})
	for i := range cr.Status.Checks {
		if err := (&ChangeReconciler{Client: c}).diagnoseCheck(ctx, cr, i); err != nil {
			t.Fatal(err)
		}
	}
	var opened cellv1.TaskList
	if err := c.List(ctx, &opened); err != nil || len(opened.Items) != 2 {
		t.Fatalf("diagnose tasks %+v %v", opened.Items, err)
	}
	for _, d := range opened.Items {
		if d.Annotations[WarnedAnnotation] != "with change wiki-update" {
			t.Errorf("diagnose task %s not marked: %v", d.Name, d.Annotations)
		}
	}
	run(cr.Name)
	run(cr.Name)
	if len(bodies) != 3 || !strings.Contains(bodies[2], "the cell put the app back as it was before.\n") ||
		!strings.Contains(bodies[2], "The Ops agent is already looking into it") {
		t.Fatalf("after the fallback: %q", bodies)
	}
	// A change that rolled back, with its failed check, is one mail.
	failed := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "wiki-fix"},
		Spec: cellv1.ChangeRequestSpec{App: "wiki", Task: "asked", Checks: checks[:1]},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRolledBack, Message: "check failed", FinishedAt: &at, FollowedBy: followTask,
			Checks: []cellv1.CheckResult{{State: checkFailed, Message: "2 container restarts", At: &at}}}}
	failed.Status.Told = cell.NewsID(news(failed))
	if err := c.Create(ctx, failed); err != nil {
		t.Fatal(err)
	}
	if err := c.Status().Update(ctx, failed); err != nil {
		t.Fatal(err)
	}
	run(failed.Name)
	run(failed.Name)
	if len(bodies) != 4 || !strings.Contains(bodies[3], "For technicians:\nchange wiki-fix ended RolledBack (check failed)\ncheck no restarts for 1 hour of change wiki-fix failed: 2 container restarts\n") {
		t.Fatalf("rolled back: %q", bodies)
	}
	// Facts older than the warning's hour warn nobody, unwarned as they are,
	// also when the fallback comes late: the change's own times count.
	if err := c.Get(ctx, client.ObjectKey{Name: cr.Name}, cr); err != nil {
		t.Fatal(err)
	}
	cr.Annotations = nil
	if err := c.Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	old := metav1.NewTime(now.Add(-2 * time.Hour))
	for _, by := range []string{followTask, followDiagnose} {
		update(func() {
			cr.Status.FollowedBy, cr.Status.FinishedAt = by, &old
			for i := range cr.Status.Checks {
				cr.Status.Checks[i].At = &old
			}
			cr.Status.Told = cell.NewsID(news(cr))
		})
		run(cr.Name)
	}
	if len(bodies) != 4 {
		t.Fatalf("old facts warned: %q", bodies)
	}
}

// A change a task proposed that ended before the operator followed changes
// has no follow-up: it does not warn itself, so its diagnose tasks do.
func TestUnfollowedChangeWarnsThroughItsTasks(t *testing.T) {
	ctx := context.Background()
	at := metav1.NewTime(time.Now())
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "wiki-update"},
		Spec: cellv1.ChangeRequestSpec{App: "wiki", Task: "asked", Checks: []cellv1.Check{{Kind: "noRestarts", For: 86400}}},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, FinishedAt: &at,
			Checks: []cellv1.CheckResult{{State: checkFailed, Message: "1 container restarts", At: &at}}}}
	c := fakeClient(k8s.Scheme(), cr)
	if err := (&ChangeReconciler{Client: c}).diagnoseCheck(ctx, cr, 0); err != nil {
		t.Fatal(err)
	}
	var opened cellv1.TaskList
	if err := c.List(ctx, &opened); err != nil || len(opened.Items) != 1 || opened.Items[0].Annotations[WarnedAnnotation] != "" {
		t.Fatalf("diagnose task of an unfollowed change: %+v %v", opened.Items, err)
	}
	if warnsItself(cr) {
		t.Error("an unfollowed change warns itself")
	}
}

// The message is plain text with one line per header; a line break in a
// header is refused.
func TestMailSettingsRoundTrip(t *testing.T) {
	m := cell.Mail{Host: "smtp.example.com", Port: 465, Username: "u", Password: "p", From: "cell@example.com", TLS: true}
	got, err := cell.ReadMail(m.Data())
	if err != nil || got != m {
		t.Errorf("read %+v %v", got, err)
	}
	if _, err := cell.ReadMail(map[string][]byte{"host": []byte("h")}); err == nil {
		t.Error("incomplete settings read")
	}
	bad := m
	bad.From = "cell@example.com\r\nBcc: x@example.org"
	if err := bad.Send(context.Background(), []string{"a@example.com"}, "s", "b"); err == nil || !strings.Contains(err.Error(), "line break") {
		t.Errorf("header injection: %v", err)
	}
}

type fakeMailIdentity struct {
	set  []cell.Mail
	fail error
}

func (f *fakeMailIdentity) SetMail(_ context.Context, m cell.Mail) error {
	if f.fail != nil {
		return f.fail
	}
	f.set = append(f.set, m)
	return nil
}

// The identity's mail stage follows Secret cell-mail; a failed set is an
// error, so it is tried again.
func TestMailSync(t *testing.T) {
	ctx := context.Background()
	c := fakeClient(k8s.Scheme())
	id := &fakeMailIdentity{}
	r := &MailReconciler{Client: c, Reader: c, Identity: id}
	if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil || len(id.set) != 0 {
		t.Fatalf("without settings: %v %v", err, id.set)
	}
	m := cell.Mail{Host: "smtp.example.com", Port: 587, Username: "u", Password: "p", From: "cell@example.com"}
	if err := c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-mail"}, Data: m.Data()}); err != nil {
		t.Fatal(err)
	}
	id.fail = errors.New("identity starting")
	if _, err := r.Reconcile(ctx, ctrl.Request{}); err == nil {
		t.Error("a failed set is not tried again")
	}
	id.fail = nil
	if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil || len(id.set) != 1 || id.set[0] != m {
		t.Errorf("set %v %v", err, id.set)
	}
}
