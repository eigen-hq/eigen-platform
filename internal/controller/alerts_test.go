package controller

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What the sensor saw (E-516): a rule that acts cuts the app off at once,
// every alert gets Ops' task, the admins hear once when the app is cut off
// or Ops is unsure, what an admin allowed for good does nothing, and an old
// alert goes.
func TestAlertReconciler(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	app := func(name string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID("uid-" + name)}, Spec: cellv1.AppSpec{Title: strings.ToUpper(name[:1]) + name[1:], Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}}}
	}
	alert := func(name, appName, rule string, seen time.Time) *cellv1.Alert {
		at := metav1.NewTime(seen)
		return &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: at}, Spec: cellv1.AlertSpec{App: appName, AppUID: "uid-" + appName, Rule: rule, Program: "/bin/sh", Command: "sh -i"},
			Status: cellv1.AlertStatus{Count: 1, FirstAt: &at, LastAt: &at}}
	}
	smtp := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithStatusSubresource(&cellv1.Alert{}, &cellv1.Task{}, &cellv1.ChangeRequest{}).WithObjects(
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.example.com"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, Data: smtp.Data()},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Sensor}, Data: map[string]string{"wiki": `{"uid":"uid-wiki","rules":["shell"]}`}},
		app("shop"), app("wiki"),
		alert("shop-reverse-shell", "shop", "reverse-shell", now),
		alert("shop-shell", "shop", "shell", now),
		alert("wiki-shell", "wiki", "shell", now),
		alert("old", "shop", "shell", now.Add(-91*24*time.Hour)),
	).Build()
	var mails []string
	r := &AlertReconciler{Client: c, Reader: c, Now: func() time.Time { return now },
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
		Send: func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
			mails = append(mails, subject+"\n"+body)
			return nil
		}}
	run := func(name string) (ctrl.Result, cellv1.Alert) {
		t.Helper()
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: name}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var a cellv1.Alert
		if err := c.Get(ctx, client.ObjectKey{Name: name}, &a); err != nil && !apierrors.IsNotFound(err) {
			t.Fatal(err)
		}
		return res, a
	}

	// Cut off at once, Ops asked, the mail waits for Ops' verdict.
	res, rs := run("shop-reverse-shell")
	var cr cellv1.ChangeRequest
	if err := c.Get(ctx, client.ObjectKey{Name: rs.Status.Cut}, &cr); err != nil {
		t.Fatalf("no cut: %v %+v", err, rs.Status)
	}
	if a := cr.Spec.Approval; cr.Spec.Action != actionIsolate || a.By != cellv1.PolicySensor || a.Decision != "Approved" || a.AppUID != "uid-shop" || cr.Spec.Requester.Kind != "Operator" {
		t.Errorf("cut %+v", cr.Spec)
	}
	var task cellv1.Task
	if err := c.Get(ctx, client.ObjectKey{Name: rs.Status.Task}, &task); err != nil || task.Spec.Kind != cellv1.TaskAlert || task.Spec.App != "shop" || !strings.Contains(task.Spec.Input, "sh -i") {
		t.Fatalf("task %v %+v", err, task.Spec)
	}
	if len(mails) != 0 || res.RequeueAfter <= 0 || res.RequeueAfter > cell.AlertWait {
		t.Fatalf("told before Ops: %d mails, again in %s", len(mails), res.RequeueAfter)
	}
	// Ops' verdict: one mail, with it.
	rs.Status.Verdict, rs.Status.Reason = cellv1.VerdictMalicious, "Nothing in Shop starts a shell."
	if err := c.Status().Update(ctx, &rs); err != nil {
		t.Fatal(err)
	}
	run("shop-reverse-shell")
	run("shop-reverse-shell")
	if len(mails) != 1 || !strings.Contains(mails[0], "Shop is disconnected: it handed a command line to a connection") || !strings.Contains(mails[0], "Nothing in Shop starts a shell.") ||
		!strings.Contains(mails[0], "https://console.cell.example.com/malware/shop-reverse-shell") {
		t.Fatalf("mails %q", mails)
	}

	// Everybody's assistant may be called the same: the mail says whose it is (E-1668).
	mika := app("assistant-anna")
	mika.Spec.Title, mika.Spec.Owner, mika.Spec.Assistant = "Mika", "anna", &cellv1.AssistantSettings{}
	if l := alertMail(mika, &rs, nil, cell.Config{Domain: "cell.example.com"}, false); !strings.HasPrefix(l.Subject, "Mika (anna) is disconnected") {
		t.Errorf("whose assistant it is: %q", l.Subject)
	}

	// A false alarm says so first, with the one step that is left, unless
	// something else behind the same cut is none (E-1500).
	rs.Status.Verdict, rs.Status.Reason = cellv1.VerdictHarmless, "It is a small web server."
	for _, want := range []bool{true, false} {
		if !want {
			other := alert("shop-secrets", "shop", "secrets", now)
			other.Status.Cut, other.Status.Verdict = rs.Status.Cut, cellv1.VerdictMalicious
			if err := c.Create(ctx, other); err != nil {
				t.Fatal(err)
			}
			if err := c.Status().Update(ctx, other); err != nil {
				t.Fatal(err)
			}
		}
		mistaken, err := r.allHarmless(ctx, &rs)
		l := alertMail(app("shop"), &rs, nil, cell.Config{Domain: "cell.example.com"}, mistaken)
		if err != nil || (l.Subject == "Shop is stopped, most likely for no reason") != want || strings.Contains(strings.Join(append(l.Say, l.More...), " "), "run anything in the app") == want {
			t.Errorf("a false alarm %v: %v %+v", want, err, l)
		}
	}

	// A shell: no cut, no mail, until Ops is unsure.
	_, sh := run("shop-shell")
	if sh.Status.Cut != "" || sh.Status.Task == "" || len(mails) != 1 {
		t.Fatalf("shell %+v, %d mails", sh.Status, len(mails))
	}
	sh.Status.Verdict, sh.Status.Reason = cellv1.VerdictUnsure, "It may be a plugin."
	if err := c.Status().Update(ctx, &sh); err != nil {
		t.Fatal(err)
	}
	if _, sh = run("shop-shell"); sh.Status.ToldAt == nil || len(mails) != 2 || !strings.Contains(mails[1], "is that its work?") || sh.Status.Cut != "" {
		t.Errorf("unsure: %+v %q", sh.Status, mails)
	}

	// Allowed for good: nothing at all.
	if _, w := run("wiki-shell"); w.Status.Task != "" || w.Status.Cut != "" {
		t.Errorf("allowed: %+v", w.Status)
	}
	// 90 days after it was last seen, an alert goes.
	if _, old := run("old"); old.Name != "" {
		t.Errorf("old alert kept")
	}
}
