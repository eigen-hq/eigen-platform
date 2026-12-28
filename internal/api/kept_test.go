package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/test/apiserver"
)

// TestKept keeps the platform's objects in memory against a real API server
// (E-585): a list right after a write shows it, dry runs pass, lists come by
// name, and an event stream tells only what moves.
func TestKept(t *testing.T) {
	cfg := apiserver.For(t, "../../deploy/crd")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	kube, err := Keep(ctx, slog.New(slog.DiscardHandler), cfg, newHarness(t).kube.Scheme())
	if err != nil {
		t.Fatal(err)
	}
	k := kube.(*kept)
	if !Filled(ctx, kube) {
		t.Fatal("the memory never filled")
	}
	get := context.WithValue(ctx, answersGet{}, true)
	change := func(name string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "restart", Reason: "a test",
			Requester: cellv1.Requester{Kind: "Human", Name: "ada"}}}
	}
	if err := k.Create(ctx, change("dry"), client.DryRunAll); err != nil {
		t.Fatalf("a dry run: %v", err)
	}
	// Each write shows in the list right after it, whatever the watch's delay.
	for i := range 30 {
		name := fmt.Sprintf("c-%02d", 29-i)
		c := change(name)
		if err := k.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
		var list cellv1.ChangeRequestList
		if err := k.List(get, &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Items) != i+1 || list.Items[0].Name != name {
			t.Fatalf("after %s: %d changes, the first %s", name, len(list.Items), list.Items[0].Name)
		}
		if len(list.Items[0].ManagedFields) > 0 {
			t.Fatal("the list is not from memory")
		}
		c.Status.Phase = cellv1.RunRunning
		if err := k.Status().Update(ctx, c); err != nil {
			t.Fatal(err)
		}
		if err := k.List(get, &list); err != nil {
			t.Fatal(err)
		}
		if list.Items[0].Status.Phase != cellv1.RunRunning {
			t.Fatalf("%s: the list is from before its status was written", name)
		}
	}
	// A pass over the cell that may reads there too, and takes what it finds
	// with a write that fails when it changed since (E-991).
	var seen cellv1.ChangeRequestList
	if err := k.List(repeated{memory: true}.in(ctx), &seen, client.UnsafeDisableDeepCopy); err != nil {
		t.Fatal(err)
	}
	if len(seen.Items) != 30 || seen.Items[0].Name != "c-00" || len(seen.Items[0].ManagedFields) > 0 {
		t.Fatalf("a pass did not list from memory: %d", len(seen.Items))
	}
	stale := seen.Items[0].DeepCopy()
	stale.ResourceVersion = "1"
	if err := k.Update(ctx, stale); !apierrors.IsConflict(err) {
		t.Fatalf("a change from before was written: %v", err)
	}
	// Outside a GET and those passes the cluster itself is read.
	var live cellv1.ChangeRequestList
	if err := k.List(ctx, &live); err != nil {
		t.Fatal(err)
	}
	if len(live.Items) != 30 || len(live.Items[0].ManagedFields) == 0 {
		t.Fatalf("a read outside a GET came from memory: %d", len(live.Items))
	}

	// An API that just started tells nothing of what was there before (E-593).
	// A cluster that does not answer it at first costs the memory only until
	// it does (E-1056).
	shaky, asked := rest.CopyConfig(cfg), atomic.Int32{}
	shaky.Wrap(func(rt http.RoundTripper) http.RoundTripper {
		return roundTrip(func(r *http.Request) (*http.Response, error) {
			if asked.Add(1) == 1 {
				return nil, errors.New("connection refused")
			}
			return rt.RoundTrip(r)
		})
	})
	again, err := Keep(ctx, slog.New(slog.DiscardHandler), shaky, newHarness(t).kube.Scheme())
	if err != nil {
		t.Fatal(err)
	}
	if !Filled(ctx, again) {
		t.Fatal("the second memory never filled")
	}
	started, err := again.Watch(get, &cellv1.ChangeRequestList{})
	if err != nil {
		t.Fatal(err)
	}
	defer started.Stop()
	select {
	case e := <-started.ResultChan():
		t.Fatalf("the stream of an API that just started begins with %s %s", e.Type, e.Object.(*cellv1.ChangeRequest).Name)
	case <-time.After(300 * time.Millisecond):
	}

	// A stream that opens starts with what moved a moment ago only.
	k.mu.Lock()
	clear(k.moved)
	k.moved[live.Items[3].UID] = time.Now()
	k.mu.Unlock()
	w, err := k.Watch(get, &cellv1.ChangeRequestList{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Stop()
	next := func() (watch.EventType, *cellv1.ChangeRequest) {
		select {
		case e := <-w.ResultChan():
			return e.Type, e.Object.(*cellv1.ChangeRequest)
		case <-time.After(5 * time.Second):
			t.Fatal("no event")
		}
		return "", nil
	}
	if kind, c := next(); kind != watch.Added || c.Name != "c-03" {
		t.Errorf("the stream starts with %s %s", kind, c.Name)
	}
	done := live.Items[7].DeepCopy()
	done.Status.Phase = cellv1.RunSucceeded
	if err := k.Status().Update(ctx, done); err != nil {
		t.Fatal(err)
	}
	if kind, c := next(); kind != watch.Modified || c.Name != "c-07" || c.Status.Phase != cellv1.RunSucceeded {
		t.Errorf("then %s %s %s", kind, c.Name, c.Status.Phase)
	}

	// While an update is at the cell's data the API writes none of it: a call
	// hears so, and what the API does by itself waits until it is over. What
	// belongs to an app and what only asks goes on (E-1580).
	defer func(d time.Duration) { heldAgain = d }(heldAgain)
	heldAgain = 10 * time.Millisecond
	call := context.WithValue(ctx, inCall{}, make(chan struct{}))
	system := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: cell.SystemNamespace}}
	if err := k.Create(ctx, system); client.IgnoreAlreadyExists(err) != nil {
		t.Fatal(err)
	}
	setting := func(namespace, name string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name}}
	}
	key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-model-keys"}}
	budget := setting(cell.SystemNamespace, "cell-budget")
	for _, o := range []client.Object{key, budget} {
		if err := k.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	now := change("c-07")
	if err := k.Get(ctx, client.ObjectKeyFromObject(now), now); err != nil {
		t.Fatal(err)
	}
	same := client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"labels":{"by":"hand"}}}`))
	writes := map[string]func(context.Context) error{
		"a change":          func(ctx context.Context) error { return k.Create(ctx, change("late")) },
		"a change again":    func(ctx context.Context) error { return k.Update(ctx, now.DeepCopy()) },
		"a change in part":  func(ctx context.Context) error { return k.Patch(ctx, now.DeepCopy(), same) },
		"how a change went": func(ctx context.Context) error { return k.Status().Update(ctx, now.DeepCopy()) },
		"part of how":       func(ctx context.Context) error { return k.Status().Patch(ctx, now.DeepCopy(), same) },
		"a change gone":     func(ctx context.Context) error { return k.Delete(ctx, change("late")) },
		"a setting":         func(ctx context.Context) error { return k.Update(ctx, budget.DeepCopy()) },
		"a key":             func(ctx context.Context) error { return k.Patch(ctx, key.DeepCopy(), same) },
	}
	here := strconv.Itoa(format.Current)
	note := setting(cell.SystemNamespace, "cell-format")
	note.Data = map[string]string{"format": strconv.Itoa(format.Current + 1)}
	if err := k.WithWatch.Create(ctx, note); err != nil {
		t.Fatal(err)
	}
	byItself := make(chan error, 1)
	go func() { byItself <- k.Create(ctx, change("by-itself")) }()
	for i, at := range []map[string]string{note.Data, {"format": here, "looking": "9"}, {"format": here, "running": "9"}} {
		note.Data = at
		if err := k.WithWatch.Update(ctx, note); err != nil {
			t.Fatal(err)
		}
		for what, write := range writes {
			if err := write(call); !errors.Is(err, format.ErrHeld) {
				t.Errorf("%v: %s was written: %v", at, what, err)
			}
		}
		soon, end := context.WithTimeout(ctx, 30*time.Millisecond)
		if err := writes["a setting"](soon); !errors.Is(err, format.ErrHeld) {
			t.Errorf("%v: what cannot wait that long was written: %v", at, err)
		}
		end()
		select {
		case err := <-byItself:
			t.Fatalf("%v: what the API does by itself did not wait: %v", at, err)
		default:
		}
		if err := k.Update(ctx, now.DeepCopy(), client.DryRunAll); err != nil {
			t.Errorf("%v: a dry run: %v", at, err)
		}
		if err := k.Create(ctx, setting("default", fmt.Sprintf("an-apps-%d", i))); err != nil {
			t.Errorf("%v: what is an app's: %v", at, err)
		}
		if err := k.List(get, &seen); err != nil {
			t.Errorf("%v: a list: %v", at, err)
		}
	}
	note.Data = map[string]string{"format": here, "before": "2"}
	if err := k.WithWatch.Update(ctx, note); err != nil {
		t.Fatal(err)
	}
	for _, what := range []string{"a change", "a change in part", "part of how", "a key", "a change gone"} {
		if err := writes[what](call); err != nil {
			t.Errorf("after the update, %s: %v", what, err)
		}
	}
	if err := <-byItself; err != nil {
		t.Errorf("after the update, what waited: %v", err)
	}
}

// updateLooks is what an update notes while it looks at the cell's data.
func updateLooks() *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-format"},
		Data: map[string]string{"format": strconv.Itoa(format.Current), "looking": strconv.Itoa(format.Current + 1)}}
}

// writesAsKept has the API write with the client it has in a cell.
func (h *harness) writesAsKept(t *testing.T) {
	before := heldAgain
	t.Cleanup(func() { heldAgain = before })
	heldAgain = 5 * time.Millisecond
	h.server.Kube = &kept{WithWatch: h.server.Kube, log: slog.New(slog.DiscardHandler), moved: map[types.UID]time.Time{}}
}

// Whoever was told of something hears of it once, also when an update holds up
// the note that they were (E-1580).
func TestToldOnceWhileUpdating(t *testing.T) {
	ctx, end := context.WithCancel(context.Background())
	defer end()
	h := newRequests(t, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()})
	admin := h.id.users["admin-user"]
	admin.Email = "admin@example.com"
	h.id.users["admin-user"] = admin
	var sent, minutes atomic.Int32
	h.server.Send = func(context.Context, cell.Mail, []string, string, string) error { sent.Add(1); return nil }
	h.as("person:ana", "POST", "/v0/me/requests", map[string]any{"kind": "app", "catalog": "vaultwarden"}, http.StatusCreated)
	asked := h.now
	h.server.Now = func() time.Time { return asked.Add(time.Duration(minutes.Load()) * time.Minute) }
	h.writesAsKept(t)
	note := updateLooks()
	if err := h.kube.Create(ctx, note); err != nil {
		t.Fatal(err)
	}
	go h.server.keepRequests(ctx)
	rounds := func() {
		for range 4 {
			minutes.Add(1)
			select {
			case h.server.kicks() <- struct{}{}:
			default:
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	rounds()
	if n := sent.Load(); n != 1 {
		t.Errorf("while an update holds the note, the admin got %d mails", n)
	}
	if err := h.kube.Delete(ctx, note); err != nil {
		t.Fatal(err)
	}
	rounds()
	if n := sent.Load(); n != 1 {
		t.Errorf("after it, the admin has %d mails", n)
	}
}

// TestWhileUpdating: somebody who changes something while an update is at the
// cell's data hears that nothing of it has begun and that it works in a
// moment. Everything else is there as always (E-1580).
func TestWhileUpdating(t *testing.T) {
	note := updateLooks()
	h := newHarness(t, installed("notes", "oidc"), note)
	for _, call := range [][2]string{{"POST", "/v0/apps/notes/restart"}, {"PUT", "/v0/apps/notes/access"}, {"DELETE", "/v0/apps/notes"}} {
		req := httptest.NewRequest(call[0], call[1], nil)
		req.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		h.srv.Config.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"code":"updating"`) || w.Header().Get("Retry-After") != "3" {
			t.Errorf("%s: %d %s, again after %q", call, w.Code, w.Body, w.Header().Get("Retry-After"))
		}
	}
	if code, body := h.do("GET", "/v0/apps", "admin", nil); code != http.StatusOK {
		t.Errorf("a list meanwhile: %d %v", code, body)
	}
	if code, body := h.do("POST", toolsPath, "admin", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}); code != http.StatusOK || field(body, "result") == nil {
		t.Errorf("an assistant's tools meanwhile: %d %v", code, body)
	}
	// One that had begun is not for its caller to repeat blindly.
	w := httptest.NewRecorder()
	h.server.fail(w, httptest.NewRequest("POST", "/v0/apps/notes/restart", nil), fmt.Errorf("create: %w", format.ErrHeld))
	if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), `"updating"`) || !strings.Contains(w.Body.String(), "A part of it may be done") {
		t.Errorf("one that had begun: %d %s", w.Code, w.Body)
	}
	delete(note.Data, "looking")
	if err := h.kube.Update(context.Background(), note); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/apps/notes/restart", "admin", nil); code != http.StatusAccepted {
		t.Errorf("the same call afterwards: %d %v", code, body)
	}
}
