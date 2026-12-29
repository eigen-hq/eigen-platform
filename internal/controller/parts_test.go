package controller

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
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
	all := []client.Object{behind("db-rw", true), behind(cacheName, true), behind(loginProxy, true)}
	for name, c := range map[string]struct {
		msg    string
		probe  error
		well   int64
		behind []client.Object
		want   bool
	}{
		"the mail server is away":              {msg: mail, well: 2, behind: all, want: true},
		"it does not answer":                   {msg: mail, probe: errors.New("refused"), well: 2, behind: all},
		"its database is away too":             {msg: mail, well: 2, behind: []client.Object{behind("db-rw", false), behind(cacheName, true), behind(loginProxy, true)}},
		"the sign-in in front of it is away":   {msg: mail, well: 2, behind: all[:2]},
		"it never ran as it is set up now":     {msg: mail, well: 1, behind: all},
		"its own health check failed just now": {msg: cell.PartHealth.Waits("refused"), well: 2, behind: all},
		"it waits for a certificate":           {msg: certPrefix + beingIssued, well: 2, behind: all},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "office", Generation: 2}, Spec: cellv1.AppSpec{
			Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/office"}},
			Access: cellv1.Access{Subdomain: "office", Port: 80, Auth: cellv1.Auth{Mode: "proxy"}},
			Needs:  cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}, Cache: &cellv1.Cache{}},
		}, Status: cellv1.AppStatus{WellGeneration: c.well}}
		var asked string
		r := &AppReconciler{Client: fakeClient(c.behind...), Probe: func(_ context.Context, url, host string) error { asked = url + " " + host; return c.probe }}
		p := r.pass(app, nil)
		p.host = "office.cell.example"
		// A pass that ran out of time is no reason to call the app down.
		late, cancel := context.WithCancel(ctx)
		cancel()
		if got := p.runsOn(late, c.msg); got != c.want || got && asked != "http://office.app-office.svc.cluster.local:80/ office.cell.example" {
			t.Errorf("%s: runs on: %v, asked %q", name, got, asked)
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
	healthy.Store("runson", false)
	is("it stopped answering", metav1.ConditionFalse, "")
	healthy.Store("runson", true)
	is("it answers again", metav1.ConditionTrue, metav1.ConditionFalse)
	store.Data = map[string][]byte{"TOKEN": []byte("one")}
	if err := k8s.Update(ctx, store); err != nil {
		t.Fatal(err)
	}
	is("nothing is missing", metav1.ConditionTrue, metav1.ConditionTrue)
}
