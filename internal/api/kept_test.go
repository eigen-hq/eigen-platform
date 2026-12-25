package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// TestKept keeps the platform's objects in memory against a real API server
// (E-585): a list right after a write shows it, dry runs pass, lists come by
// name, and an event stream tells only what moves.
func TestKept(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./internal/api RUN=TestKept runs this)")
	}
	env := &envtest.Environment{CRDDirectoryPaths: []string{"../../deploy/crd"}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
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
}
