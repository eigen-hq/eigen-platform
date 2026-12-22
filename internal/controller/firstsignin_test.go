package controller

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What an app hands its first admin is taken over into one Secret (E-420):
// the made password, a file once there, a setup command once, what the
// containers printed as they started, a chart's admin Secret.
func TestFirstSignIn(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	ns := Namespace("wiki")
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "wiki-0", UID: "p1"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{
			{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(now.Add(-2 * time.Minute))}}}}}}
	made := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "secret-admin", Labels: map[string]string{cellv1.LabelApp: "wiki"}},
		Data: map[string][]byte{"password": []byte("Gn4sT8vQ2mLx7Wpz")}}
	chart := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "wiki-initial-admin-secret"}, Data: map[string][]byte{"password": []byte("Ar9dK2wQ7zLp4Vxm")}}
	db := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "wiki-postgresql"}, Data: map[string][]byte{"postgres-password": []byte("Db7xQ2mV9pLr4sKw")}}

	type world struct {
		r    *AppReconciler
		app  *cellv1.App
		ran  []string
		logs int
		fail bool
	}
	mk := func(f *cellv1.FirstSignIn) *world {
		w := &world{app: &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki", Annotations: map[string]string{cellv1.AnnotationInstalledBy: "anna"}},
			Spec: cellv1.AppSpec{FirstSignIn: f, Needs: cellv1.Needs{Secrets: []string{"admin"}}}}}
		c := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(pod.DeepCopy(), made.DeepCopy(), chart.DeepCopy(), db.DeepCopy()).Build()
		w.r = &AppReconciler{Client: c, Now: func() time.Time { return now },
			Run: func(_ context.Context, _, pod, container string, command []string, _ int64) ([]byte, error) {
				w.ran = append(w.ran, pod+"/"+container+": "+strings.Join(command, " "))
				if w.fail {
					return nil, errors.New("command terminated with exit code 1")
				}
				return []byte("Jk3mW9pQ4xTz8Lvn\n"), nil
			},
			Logs: func(context.Context, string, string, string, bool, int64) ([]byte, error) {
				w.logs++
				return []byte("Server ready\n  Setup token: q7Rk2mZx9LwT3vPb8NcY4hJd\n"), nil
			}}
		return w
	}
	read := func(t *testing.T, w *world) cell.SignIn {
		t.Helper()
		if err := w.r.ensureFirstSignIn(ctx, w.app, map[string]any{"firstSignIn": signInData(w.app, "example.org")}); err != nil {
			t.Fatal(err)
		}
		var s corev1.Secret
		if err := w.r.Get(ctx, client.ObjectKey{Namespace: ns, Name: cell.SignInSecret}, &s); err != nil {
			t.Fatal(err)
		}
		var st cell.SignIn
		if err := json.Unmarshal(s.Data[cell.SignInKey], &st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	has := func(st cell.SignIn, source, value, login string) bool {
		for _, v := range st.Values {
			if v.Source == source && v.Value == value && v.Login == login {
				return true
			}
		}
		return false
	}

	t.Run("password, printed and chart values", func(t *testing.T) {
		w := mk(&cellv1.FirstSignIn{Way: "password", Secret: "admin", Login: "{{ .firstSignIn.login }}"})
		st := read(t, w)
		if !has(st, "password", "Gn4sT8vQ2mLx7Wpz", "anna") || !has(st, "log", "q7Rk2mZx9LwT3vPb8NcY4hJd", "") || !has(st, "secret", "Ar9dK2wQ7zLp4Vxm", "") {
			t.Fatalf("values %+v", st.Values)
		}
		if has(st, "secret", "Db7xQ2mV9pLr4sKw", "") {
			t.Error("a database's password counts as an admin's")
		}
		// The same container start is read once.
		read(t, w)
		if w.logs != 1 {
			t.Errorf("logs read %d times for one start", w.logs)
		}
	})
	t.Run("file, once there", func(t *testing.T) {
		w := mk(&cellv1.FirstSignIn{Way: "file", Path: "/var/jenkins_home/secrets/initialAdminPassword"})
		w.fail = true
		if st := read(t, w); !strings.Contains(st.Problem, "/var/jenkins_home/secrets/initialAdminPassword") {
			t.Fatalf("problem %q", st.Problem)
		}
		// Not again at once: the problem stays meanwhile.
		if st := read(t, w); len(w.ran) != 1 || st.Problem == "" {
			t.Fatalf("ran %v, %+v", w.ran, st)
		}
		now = now.Add(signInFileEvery)
		w.fail = false
		st := read(t, w)
		if !has(st, "file", "Jk3mW9pQ4xTz8Lvn", "") || st.Problem != "" {
			t.Fatalf("%+v", st)
		}
		read(t, w)
		if len(w.ran) != 2 || w.ran[1] != "wiki-0/app: cat /var/jenkins_home/secrets/initialAdminPassword" {
			t.Errorf("ran %v", w.ran)
		}
	})
	t.Run("command, once it ended well", func(t *testing.T) {
		w := mk(&cellv1.FirstSignIn{Way: "command", Secret: "admin", Login: "admin", Command: []string{"sh", "-c", "make-admin admin \"$ADMIN_PASSWORD\""}})
		w.fail = true
		st := read(t, w)
		if st.Tries != 1 || st.Ran || !strings.Contains(st.Problem, "failed") || has(st, "command", "Gn4sT8vQ2mLx7Wpz", "admin") {
			t.Fatalf("%+v", st)
		}
		// Not again within the retry pause.
		read(t, w)
		if len(w.ran) != 1 {
			t.Fatalf("ran %v", w.ran)
		}
		now = now.Add(signInRetry)
		w.fail = false
		st = read(t, w)
		if !st.Ran || st.Problem != "" || !has(st, "command", "Gn4sT8vQ2mLx7Wpz", "admin") {
			t.Fatalf("%+v", st)
		}
		now = now.Add(time.Hour)
		read(t, w)
		if len(w.ran) != 2 {
			t.Errorf("ran %v", w.ran)
		}
	})
}

// A new company app a visitor could claim waits with the admins; the rest
// do not (E-420).
func TestGuardNew(t *testing.T) {
	image := cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}
	for _, c := range []struct {
		name string
		spec cellv1.AppSpec
		want bool
	}{
		{"no way given", cellv1.AppSpec{Source: image}, true},
		{"wizard", cellv1.AppSpec{Source: image, FirstSignIn: &cellv1.FirstSignIn{Way: "wizard"}}, true},
		{"default password", cellv1.AppSpec{Source: image, FirstSignIn: &cellv1.FirstSignIn{Way: "default", Password: "admin"}}, true},
		{"cell account", cellv1.AppSpec{Source: image, FirstSignIn: &cellv1.FirstSignIn{Way: "cell"}}, false},
		{"made password", cellv1.AppSpec{Source: image, FirstSignIn: &cellv1.FirstSignIn{Way: "password", Secret: "admin"}}, false},
		{"personal", cellv1.AppSpec{Source: image, Owner: "lea"}, false},
		{"copy", cellv1.AppSpec{Source: image, CopyOf: &cellv1.CopyOf{App: "wiki"}}, false},
		{"database", cellv1.AppSpec{}, false},
	} {
		spec := c.spec
		guardNew(&spec)
		if spec.Guarded() != c.want {
			t.Errorf("%s: guarded %v, want %v", c.name, spec.Guarded(), c.want)
		}
	}
}

// A reinstall over kept data skips the guard only when the namespace says
// the same app was set up, and is not on its way out (E-420).
func TestSetUpNamespace(t *testing.T) {
	image := cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}
	waiting := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Source: image}}
	guardNew(&waiting.Spec)
	done := waiting.DeepCopy()
	done.Spec.FirstSignIn.Pending = false
	if setUp(namespaceObj(waiting, true), &waiting.Spec) {
		t.Error("an app still waiting for its setup counts as set up")
	}
	ns := namespaceObj(done, true)
	if !setUp(ns, &done.Spec) {
		t.Error("a set-up app's namespace does not count")
	}
	other := done.Spec.DeepCopy()
	other.Source.Image.Repository = "y"
	if setUp(ns, other) {
		t.Error("another app under the name counts as set up")
	}
	ns.DeletionTimestamp = ptr(metav1.Now())
	if setUp(ns, &done.Spec) {
		t.Error("a namespace on its way out counts")
	}
	if setUp(&corev1.Namespace{}, &done.Spec) {
		t.Error("a namespace without the mark counts")
	}
}

// A command or a file read reaches the app's own pods only, never the
// platform's next to it (E-420).
func TestHookPodSkipsPlatform(t *testing.T) {
	running := corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{
		{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}
	db := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "wiki-db-1", Labels: map[string]string{"cnpg.io/cluster": "wiki-db", "app.kubernetes.io/managed-by": "cloudnative-pg"}}, Status: running}
	c := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(db).WithStatusSubresource(db).Build()
	if pod, err := hookPod(context.Background(), c, "app-wiki", "app"); err != nil || pod != "" {
		t.Fatalf("picked %q, %v", pod, err)
	}
}

// An app that waits for its setup keeps its extra hosts and ports closed:
// they skip the login, so a visitor could claim it there first. They open
// once an admin marks the setup done (E-440).
func TestGuardClosesHostsAndPorts(t *testing.T) {
	ctx := context.Background()
	spec := plainSpec("claim")
	spec.FirstSignIn = &cellv1.FirstSignIn{Way: "wizard", Pending: true}
	spec.Access.Ports = []cellv1.Port{{Name: "media", Port: 17893, Protocol: corev1.ProtocolUDP}}
	spec.Access.Hosts = []cellv1.Host{{Name: "turn", Subdomain: "claim-relay", Kind: "tcp", Port: 5349}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "claim"}, Spec: spec}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, app) })
	kubelet(t, "app-claim", "claim")
	portState(t, "claim", "media", "Waiting", "setup is done")
	if _, err := get(ctx, gvkRouteTCP, "app-claim", hostRoutes); !apierrors.IsNotFound(err) {
		t.Errorf("a tcp host is routed while the app waits for its setup: %v", err)
	}
	var port corev1.Service
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-claim", Name: "port-media"}, &port); !apierrors.IsNotFound(err) {
		t.Errorf("a port is open while the app waits for its setup: %v", err)
	}

	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		app.Spec.FirstSignIn.Pending = false
		return k8s.Update(ctx, app)
	}); err != nil {
		t.Fatal(err)
	}
	portState(t, "claim", "media", "Open", "")
	eventually(t, func() error {
		_, err := get(ctx, gvkRouteTCP, "app-claim", hostRoutes)
		return err
	})
}
