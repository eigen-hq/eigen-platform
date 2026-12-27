package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/controller"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An app whose API takes only its own keys makes the person one the first
// time somebody works in it for them (E-1196): nobody makes a key by hand,
// and one the app no longer knows is made anew.
func TestAppMakesThePersonsKey(t *testing.T) {
	t.Parallel()
	var good atomic.Value
	good.Store("key-one-1")
	h, reqs, _ := appHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token "+good.Load().(string) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// As Paperless does, it shows people their key.
		_, _ = io.WriteString(w, `{"ok":true,"auth_token":"`+good.Load().(string)+`"}`)
	})
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	h.server.Identity.(*fakeIdentity).users["admin-user"] = keycloak.User{UID: "uid-admin-user", Username: "admin-user", Name: "Ada\nLind", Address: "ada@example.test", Active: true, Groups: []string{GroupAdmins}}
	var app cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "tasks"}, &app); err != nil {
		t.Fatal(err)
	}
	app.Spec.Access.Auth.PersonKey = &cellv1.PersonKey{Scheme: "Token", Command: []string{"make-key"}}
	if err := h.kube.Update(ctx, &app); err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "tasks-1", Namespace: "app-tasks"},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	if err := h.kube.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	// The operator at its work, and what the app's command answers.
	var mu sync.Mutex
	var asked []string
	says, fails := "a warning\nkey-one-1\n", error(nil)
	operator := &controller.PersonKeyReconciler{Client: h.kube, Reader: h.kube, Input: func(_ context.Context, ns, pod, container string, command []string, input string, _ int64) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, strings.Join(append([]string{ns, pod, container}, command...), " ")+" < "+input)
		return []byte(says), fails
	}}
	var working sync.WaitGroup
	defer working.Wait()
	defer stop()
	working.Go(func() {
		for ctx.Err() == nil {
			if _, err := operator.Reconcile(ctx, ctrl.Request{}); err != nil && ctx.Err() == nil {
				t.Error(err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(20 * time.Millisecond):
			}
		}
	})
	set := func(out string, err error) { mu.Lock(); defer mu.Unlock(); says, fails = out, err }
	read := func() (int, any) {
		return h.do("POST", "/v0/apps/tasks/api", "admin", map[string]any{"method": "GET", "path": "/api/v1/tasks"})
	}

	for range 2 { // made once, then kept
		if code, body := read(); code != 200 || field(body, "status") != float64(200) || field(body, "as") != "admin-user, with "+madeKeyHow || strings.Contains(toJSON(body), "key-one-1") {
			t.Fatalf("call: %d %v", code, body)
		}
	}
	if want := []string{"app-tasks tasks-1 app make-key < admin-user\nada@example.test\nAda Lind\n"}; !slices.Equal(asked, want) {
		t.Errorf("the app was asked %q, want %q", asked, want)
	}
	// It is no key they gave.
	if code, body := h.do("GET", "/v0/me/app-keys", "admin", nil); code != 200 || len(field(body, "data").([]any)) != 0 {
		t.Errorf("their keys: %d %v", code, body)
	}
	// The app came back from a backup that did not know the key.
	good.Store("key-two-2")
	set("key-two-2\n", nil)
	if code, body := read(); code != 200 || field(body, "status") != float64(200) {
		t.Fatalf("after a restore: %d %v", code, body)
	}
	if n := len(*reqs); n != 4 {
		t.Errorf("the app got %d calls, want 4: two, the refused one and the one with the new key", n)
	}
	// Whom the app does not know, and an app that cannot, say so, and the
	// next call asks again.
	for _, c := range []struct {
		out  string
		err  error
		code string
	}{{"", nil, codeNoSignIn}, {"", errors.New("boom"), "no-key-made"}, {"Usage: make-key NAME\n", nil, "no-key-made"}} {
		set(c.out, c.err)
		if err := h.server.patchAppKeys(ctx, cell.AppKeyName("tasks", "uid-admin-user"), nil); err != nil {
			t.Fatal(err)
		}
		if code, body := read(); field(body, "code") != c.code {
			t.Errorf("%q %v: %d %v", c.out, c.err, code, body)
		}
	}
	set("key-two-2\n", nil)
	if code, body := read(); code != 200 {
		t.Errorf("once it works again: %d %v", code, body)
	}
}
