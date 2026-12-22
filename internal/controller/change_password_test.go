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
)

// A new admin password reaches the app's command on its input and the
// Sign-in sheet, and nothing agents or logs read (E-635). It takes the place
// of the first one for good; one that failed leaves the old one.
func TestNewPassword(t *testing.T) {
	ctx := context.Background()
	const old = "Gn4sT8vQ2mLx7Wpz"
	type world struct {
		r             *ChangeReconciler
		app           *cellv1.App
		argv          []string
		pod, password string
		runs          int
		fail          bool
	}
	mk := func(t *testing.T, f *cellv1.FirstSignIn, pods ...client.Object) *world {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki", Generation: 2, Annotations: map[string]string{cellv1.AnnotationInstalledBy: "anna"}},
			Spec: cellv1.AppSpec{FirstSignIn: f, Needs: cellv1.Needs{Secrets: []string{"admin"}}}}
		state, err := json.Marshal(cell.SignIn{Problem: "old", Values: []cell.SignInValue{{PrintedValue: cell.PrintedValue{Label: "Password", Value: old}, Login: "admin", Source: "password"}}})
		if err != nil {
			t.Fatal(err)
		}
		made := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "secret-admin"}, Data: map[string][]byte{"password": []byte(old)}}
		kept := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: cell.SignInSecret}, Data: map[string][]byte{cell.SignInKey: state}}
		config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-config"}, Data: map[string]string{"domain": "cell.test"}}
		w := &world{app: app}
		w.r = &ChangeReconciler{Client: fakeClient(k8s.Scheme(), append(pods, app, made, kept, config)...), Now: time.Now,
			CommandInput: func(_ context.Context, _, pod, container string, argv []string, input string, _ int64) ([]byte, error) {
				w.runs, w.pod, w.argv, w.password = w.runs+1, pod+"/"+container, argv, strings.TrimSuffix(input, "\n")
				out := []byte("set " + w.password + " for admin\n")
				if w.fail {
					return out, errors.New("command terminated with exit code 1")
				}
				return out, nil
			}}
		return w
	}
	pod := func() client.Object {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "wiki-0", Namespace: "app-wiki"},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	}
	change := func(name string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "wiki", Action: "password",
			Requester: cellv1.Requester{Kind: "Human", Name: "admin"},
			Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: "admin", At: ptr(metav1.Now())}}}
	}
	run := func(t *testing.T, w *world, cr *cellv1.ChangeRequest) *cellv1.ChangeRequest {
		t.Helper()
		if err := w.r.Create(ctx, cr); err != nil {
			t.Fatal(err)
		}
		var got cellv1.ChangeRequest
		for range 6 {
			if _, err := w.r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cr)}); err != nil {
				t.Fatal(err)
			}
			if err := w.r.Get(ctx, client.ObjectKeyFromObject(cr), &got); err != nil {
				t.Fatal(err)
			}
			if got.Status.Phase.Ended() {
				break
			}
		}
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if w.password != "" && (strings.Contains(string(raw), w.password) || strings.Contains(strings.Join(w.argv, " "), w.password)) {
			t.Fatalf("the password shows in the change or the command's arguments: %s, %v", raw, w.argv)
		}
		return &got
	}
	shown := func(t *testing.T, w *world) cell.SignIn {
		t.Helper()
		st, _, err := w.r.signIn(ctx, w.app)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	reset := []string{"sh", "-c", "read -r PASS && export PASS && exec set-password"}

	t.Run("made, set and shown", func(t *testing.T) {
		w := mk(t, &cellv1.FirstSignIn{Way: "password", Secret: "admin", Login: "{{ .firstSignIn.login }}", Reset: reset}, pod())
		got := run(t, w, change("new"))
		if got.Status.Phase != cellv1.RunSucceeded || w.runs != 1 || w.pod != "wiki-0/app" || len(w.password) < 32 || got.Status.Backup != "none" {
			t.Fatalf("%s %q, %d runs in %s, backup %q", got.Status.Phase, got.Status.Message, w.runs, w.pod, got.Status.Backup)
		}
		check := func(when string) {
			t.Helper()
			st := shown(t, w)
			if len(st.Values) != 1 || st.Values[0].Value != w.password || st.Values[0].Login != "anna" || st.Values[0].Source != signInReset || st.Problem != "" {
				t.Fatalf("%s: %+v", when, st)
			}
		}
		check("after the change")
		// The app's own controller still has the first one, and leaves it.
		ar := &AppReconciler{Client: w.r.Client, Now: time.Now, Logs: func(context.Context, string, string, string, bool, int64) ([]byte, error) {
			return []byte("Setup token: q7Rk2mZx9LwT3vPb8NcY4hJd\n"), nil
		}}
		if err := ar.ensureFirstSignIn(ctx, w.app, map[string]any{"firstSignIn": signInData(w.app, "example.org")}); err != nil {
			t.Fatal(err)
		}
		check("after the app was looked at again")
		// A second one takes the place of the first.
		first := w.password
		if got := run(t, w, change("again")); got.Status.Phase != cellv1.RunSucceeded || w.password == first {
			t.Fatalf("again: %s %q", got.Status.Phase, got.Status.Message)
		}
		check("after a second one")
	})

	for name, c := range map[string]struct {
		reset []string
		pods  []client.Object
		fail  bool
		at    bool
		runs  int
		says  string
	}{
		"the command fails":      {reset, []client.Object{pod()}, true, false, 1, "[withheld]"},
		"no command known":       {nil, []client.Object{pod()}, false, false, 0, "Ask an agent"},
		"the app is not running": {reset, nil, false, false, 0, "is not running"},
		"the operator restarted": {reset, []client.Object{pod()}, false, true, 0, "may not have been set"},
	} {
		t.Run(name, func(t *testing.T) {
			w := mk(t, &cellv1.FirstSignIn{Way: "password", Secret: "admin", Login: "admin", Reset: c.reset}, c.pods...)
			w.fail = c.fail
			cr := change("new")
			if c.at {
				cr.Status = cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, StartedAt: ptr(metav1.Now()), AppliedAt: ptr(metav1.Now())}
			}
			got := run(t, w, cr)
			if got.Status.Phase != cellv1.RunFailed || w.runs != c.runs || !strings.Contains(got.Status.Message, c.says) {
				t.Fatalf("%s %q, %d runs", got.Status.Phase, got.Status.Message, w.runs)
			}
			if st := shown(t, w); len(st.Values) != 1 || st.Values[0].Value != old {
				t.Fatalf("the old password is gone: %+v", st.Values)
			}
		})
	}
}
