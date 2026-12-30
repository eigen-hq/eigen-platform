package controller

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// An app that ran and answers is not down because something it gets from the
// cell is away, such as the mail server during an update (E-1258): a pass that
// ends before the health check asks the app itself.
func TestAppRunsOn(t *testing.T) {
	ctx := context.Background()
	mail := cell.PartMail.Waits("the mail server is starting")
	behind := func(svc string, ready bool) client.Object {
		return &discoveryv1.EndpointSlice{ObjectMeta: metav1.ObjectMeta{Namespace: "app-office", Name: svc + "-1", Labels: map[string]string{discoveryv1.LabelServiceName: svc}},
			AddressType: discoveryv1.AddressTypeIPv4, Endpoints: []discoveryv1.Endpoint{{Addresses: []string{"10.0.0.1"}, Conditions: discoveryv1.EndpointConditions{Ready: &ready}}}}
	}
	in := func(ns string, o client.Object) client.Object { o.SetNamespace(ns); return o }
	all := []client.Object{behind("db-rw", true), behind(cacheName, true), behind(loginProxy, true), in(cell.SystemNamespace, behind(bucketBlock, true)), in("app-sales", behind("db-rw", true))}
	sales := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "sales"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	for name, c := range map[string]struct {
		msg    string
		probe  error
		well   int64
		behind []client.Object
		shares bool
		want   bool
	}{
		"the mail server is away":              {msg: mail, well: 2, behind: all, want: true},
		"it does not answer":                   {msg: mail, probe: errors.New("refused"), well: 2, behind: all},
		"its database is away too":             {msg: mail, well: 2, behind: append([]client.Object{behind("db-rw", false)}, all[1:]...)},
		"the sign-in in front of it is away":   {msg: mail, well: 2, behind: slices.Concat(all[:2], all[3:])},
		"where its files lie is away":          {msg: mail, well: 2, behind: slices.Concat(all[:3], all[4:])},
		"it shares a database":                 {msg: mail, well: 2, behind: all, shares: true, want: true},
		"the database it shares is away":       {msg: cell.PartDatabase.Waits("database sales is starting"), well: 2, behind: all[:4], shares: true},
		"it never ran as it is set up now":     {msg: mail, well: 1, behind: all},
		"its own health check failed just now": {msg: cell.PartHealth.Waits("refused"), well: 2, behind: all},
		"it waits for a certificate":           {msg: certPrefix + beingIssued, well: 2, behind: all},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "office", Generation: 2}, Spec: cellv1.AppSpec{
			Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/office"}},
			Access: cellv1.Access{Subdomain: "office", Port: 80, Auth: cellv1.Auth{Mode: "proxy"}},
			Needs:  cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}, Cache: &cellv1.Cache{}, Bucket: true},
		}, Status: cellv1.AppStatus{WellGeneration: c.well}}
		if c.shares {
			app.Spec.Needs.Database, app.Spec.Needs.SharedDatabase = nil, "sales"
		}
		var asked string
		r := &AppReconciler{Client: fakeClient(append([]client.Object{sales.DeepCopy()}, c.behind...)...), Probe: func(_ context.Context, url, host string) error { asked = url + " " + host; return c.probe }}
		p := r.pass(app, nil)
		p.host = "office.cell.example"
		// A pass that ran out of time is no reason to call the app down.
		late, cancel := context.WithCancel(ctx)
		cancel()
		if got := p.runsOn(late, c.msg, false); got != c.want || got && asked != "http://office.app-office.svc.cluster.local:80/ office.cell.example" {
			t.Errorf("%s: runs on: %v, asked %q", name, got, asked)
		}
	}
	// Whether an assistant rests, the mail server says too: while that is away
	// it does what it did before.
	for name, c := range map[string]struct {
		probe error
		rests bool
		want  bool
	}{
		"an assistant":                    {want: true},
		"an assistant that broke with it": {probe: errors.New("refused")},
		"an assistant that rests":         {probe: errors.New("refused"), rests: true, want: true},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-ada", Generation: 2}, Spec: cellv1.AppSpec{Owner: "ada", Assistant: &cellv1.AssistantSettings{},
			Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/assistant"}},
			Access: cellv1.Access{Subdomain: "assistant-ada", Port: 80, Auth: cellv1.Auth{Mode: "proxy"}}, Needs: cellv1.Needs{Mail: true},
		}, Status: cellv1.AppStatus{WellGeneration: 2}}
		r := &AppReconciler{Mail: &fakeAppMail{err: stalwart.ErrDown}, Probe: func(context.Context, string, string) error { return c.probe },
			Client: fakeClient(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{"domain": "cell.example"}})}
		r.condition(app, condReady, true, "Healthy", "health check passed")
		if c.rests {
			r.condition(app, condReady, true, cell.AssistantRests, resting)
		}
		p := r.pass(app, nil)
		p.host, p.data = "assistant-ada.cell.example", map[string]any{}
		msg, err := p.mail(ctx)
		if err != nil || !strings.HasPrefix(msg, string(cell.PartMail)) {
			t.Fatalf("%s: waits for %q %v", name, msg, err)
		}
		if got := p.runsOn(ctx, msg, false); got != c.want {
			t.Errorf("%s: runs on: %v", name, got)
		}
		// An update of the cell replaces the mail server and updates the
		// assistant at once. Nothing of one that rests is down meanwhile, but
		// the update has not worked before the assistant passes with it.
		app.Generation = 3
		act := activity{phase: cellv1.PhaseUpdating}
		act.runsOn = p.runsOn(ctx, msg, true)
		r.setPhase(app, false, msg, act)
		app.Status.ObservedGeneration = 3
		if isReady(app) != c.rests || rested(app) != c.rests || app.Status.Phase != cellv1.PhaseUpdating || appReadyAt(app, 3) {
			t.Errorf("%s: while it is updated: %s %+v", name, app.Status.Phase, app.Status.Conditions)
		}
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "up"}, Spec: cellv1.ChangeRequestSpec{App: app.Name, Action: actionUpdate}}
		if f := unhealthy(cr, app, 3, time.Minute); !strings.Contains(f.Raw+f.Why, "mail server is starting") {
			t.Errorf("%s: an update that ran out of time says %+v", name, f)
		}
		act = activity{failedChange: "change up: Failed"}
		act.runsOn = p.runsOn(ctx, msg, false)
		if r.setPhase(app, false, msg, act); app.Status.Phase != cellv1.PhaseNeedsAttention {
			t.Errorf("%s: after an update that failed: %s", name, app.Status.Phase)
		}
	}
}

// What people see of such an app: it stays ready, says what is missing, and is
// down only while it does not answer.
func TestAnsweringAppIsNotDown(t *testing.T) {
	ctx := context.Background()
	store := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore("runson", "")}, Data: map[string][]byte{"TOKEN": []byte("one")}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "runson"}, Spec: cellv1.AppSpec{
		Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/runson"}},
		Access: cellv1.Access{Subdomain: "runson", Port: 80, Auth: cellv1.Auth{Mode: "none"}},
		Needs:  cellv1.Needs{Credentials: []cellv1.Credential{{Name: "TOKEN"}}},
	}}
	for _, o := range []client.Object{store, app} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = k8s.Delete(ctx, o) })
	}
	is := func(when string, ready, parts metav1.ConditionStatus) (since time.Time) {
		t.Helper()
		eventually(t, func() error {
			var a cellv1.App
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), &a); err != nil {
				return err
			}
			var have metav1.ConditionStatus
			if c := apimeta.FindStatusCondition(a.Status.Conditions, condParts); c != nil {
				have = c.Status
			}
			r := apimeta.FindStatusCondition(a.Status.Conditions, condReady)
			if r == nil || r.Status != ready || have != parts || a.Status.Phase != cellv1.PhaseReady {
				return fmt.Errorf("%s: %s %+v", when, a.Status.Phase, a.Status.Conditions)
			}
			since = r.LastTransitionTime.Time
			return nil
		})
		return since
	}
	healthy.Store("runson", true)
	kubelet(t, "app-runson", "runson")
	issued(t, "runson", "runson.cell.localhost")
	from := is("it runs", metav1.ConditionTrue, "")
	store.Data = map[string][]byte{}
	if err := k8s.Update(ctx, store); err != nil {
		t.Fatal(err)
	}
	if at := is("something is missing", metav1.ConditionTrue, metav1.ConditionFalse); !at.Equal(from) {
		t.Errorf("ready since %s, want %s as before", at, from)
	}
	missing := func() time.Time {
		t.Helper()
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), &a); err != nil {
			t.Fatal(err)
		}
		return apimeta.FindStatusCondition(a.Status.Conditions, condParts).LastTransitionTime.Time
	}
	first := missing()
	time.Sleep(time.Second) // conditions count seconds
	healthy.Store("runson", false)
	is("it stopped answering", metav1.ConditionFalse, metav1.ConditionFalse)
	healthy.Store("runson", true)
	is("it answers again", metav1.ConditionTrue, metav1.ConditionFalse)
	if at := missing(); !at.Equal(first) {
		t.Errorf("a short outage made the missing part a new problem: since %s, was %s", at, first)
	}
	store.Data = map[string][]byte{"TOKEN": []byte("one")}
	if err := k8s.Update(ctx, store); err != nil {
		t.Fatal(err)
	}
	is("nothing is missing", metav1.ConditionTrue, metav1.ConditionTrue)
}

// A missing part is one problem from when it went until it is back, whatever
// happens to the app meanwhile: each new start would be a new task for an agent.
// A pass that got as far as the health check found every part.
func TestMissingPartIsOneProblem(t *testing.T) {
	now := time.Date(2026, 12, 29, 2, 0, 0, 0, time.UTC)
	r := &AppReconciler{Now: func() time.Time { return now }}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "office", Generation: 1}, Spec: cellv1.AppSpec{Version: "1"}}
	mail := cell.PartMail.Waits("not ready")
	r.setPhase(app, true, "", activity{})
	if unwell(app) != nil || steady(app).IsZero() || apimeta.FindStatusCondition(app.Status.Conditions, condParts) != nil {
		t.Fatalf("well: %+v", app.Status.Conditions)
	}
	for _, x := range []struct {
		msg string
		act activity
	}{{mail, activity{runsOn: true}}, {mail, activity{phase: cellv1.PhaseUpdating}}, {mail, activity{}}, {mail, activity{runsOn: true}}} {
		r.setPhase(app, false, x.msg, x.act)
		if c := apimeta.FindStatusCondition(app.Status.Conditions, condParts); c == nil || c.Status != metav1.ConditionFalse || !steady(app).IsZero() {
			t.Fatalf("%+v: %+v", x, app.Status.Conditions)
		}
		now = now.Add(20 * time.Minute)
	}
	if c := unwell(app); c.Type != condParts || c.Message != mail {
		t.Errorf("it answers, and mail is missing: %+v", c)
	}
	if since, long := r.unhealthyTooLong(app); !long || app.Status.Phase != cellv1.PhaseNeedsAttention {
		t.Errorf("mail is missing since %s, %s", since, app.Status.Phase)
	}
	r.setPhase(app, false, cell.PartHealth.Waits("refused"), activity{})
	if c := unwell(app); c.Type != condReady || !apimeta.IsStatusConditionTrue(app.Status.Conditions, condParts) {
		t.Errorf("mail is back, the app is away: %+v", app.Status.Conditions)
	}
}
