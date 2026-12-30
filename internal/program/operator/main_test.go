package operator

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr/funcr"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	toolscache "k8s.io/client-go/tools/cache"
	fcache "k8s.io/client-go/tools/cache/testing"
	ctrl "sigs.k8s.io/controller-runtime"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/controller"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// kinds maps every kind without asking an API server.
type kinds struct{ meta.RESTMapper }

func (kinds) RESTMapping(gk schema.GroupKind, versions ...string) (*meta.RESTMapping, error) {
	gvk := gk.WithVersion(append(versions, "v1")[0])
	plural, _ := meta.UnsafeGuessKindToResource(gvk)
	m := &meta.RESTMapping{Resource: plural, GroupVersionKind: gvk, Scope: meta.RESTScopeNamespace}
	if gk.Group == cellv1.GroupVersion.Group || gk.Kind == "Node" {
		m.Scope = meta.RESTScopeRoot
	}
	return m, nil
}

// The operator starts in a cell with years of history: each of its
// controllers begins to work once all that is there went past it, and gives
// up after two minutes, the whole program with it (2026-12-25, the test cell:
// one full read of the tasks for each app that was ever removed).
func TestStartsInAGrownCell(t *testing.T) {
	const changes, tasks, backups = 6000, 2000, 2000
	at := metav1.NewTime(time.Now().Add(-240 * time.Hour))
	says := strings.Repeat("What it did and why, in words a person reads. ", 80)
	made := func(name string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, UID: types.UID("uid-" + name), CreationTimestamp: at}
	}
	files := apiextensionsv1.JSON{Raw: []byte(`{"source":{"image":{"files":[{"path":"/skills.md","content":"` + strings.Repeat(says, 40) + `"}]}}}`)}
	history := map[string]*fcache.FakeControllerSource{"ChangeRequest": fcache.NewFakeControllerSource(), "Task": fcache.NewFakeControllerSource(), "Backup": fcache.NewFakeControllerSource()}
	for i := range changes {
		cr := &cellv1.ChangeRequest{ObjectMeta: made(fmt.Sprintf("change-%d", i)), Spec: cellv1.ChangeRequestSpec{App: fmt.Sprintf("app-%d", i/8), Action: []string{"install", "update", "restart", "remove"}[i%4], Reason: says},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, StartedAt: &at, AppliedAt: &at, FinishedAt: &at}}
		if i%100 == 0 {
			// The update of a person's assistant.
			cr.Spec.Patch, cr.Status.PreviousSpec = &files, &files
		}
		history["ChangeRequest"].Add(cr)
	}
	for i := range tasks {
		history["Task"].Add(&cellv1.Task{ObjectMeta: made(fmt.Sprintf("task-%d", i)), Spec: cellv1.TaskSpec{Kind: "ask", App: fmt.Sprintf("app-%d", i)},
			Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, StartedAt: &at, FinishedAt: &at, Result: says}})
	}
	for i := range backups {
		history["Backup"].Add(&cellv1.Backup{ObjectMeta: made(fmt.Sprintf("backup-%d", i)), Spec: cellv1.BackupSpec{App: fmt.Sprintf("app-%d", i%40)},
			Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &at}})
	}

	// The API server past the caches: it has the tasks, which take it a
	// moment, and nothing else.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/tasks") {
			time.Sleep(100 * time.Millisecond)
			_, _ = fmt.Fprintf(w, `{"kind":"TaskList","apiVersion":%q,"metadata":{},"items":[]}`, cellv1.GroupVersion)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`)
	}))
	defer server.Close()

	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := cellv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	// Each controller says what it waits for, and then that it begins to work.
	type step struct{ controller, says string }
	steps := make(chan step, 1000)
	opts := controller.ManagerOptions(scheme)
	opts.MapperProvider = func(*rest.Config, *http.Client) (meta.RESTMapper, error) { return kinds{}, nil }
	opts.Controller.CacheSyncTimeout = 20 * time.Second
	opts.Logger = funcr.NewJSON(func(line string) {
		var l struct{ Controller, Msg string }
		if json.Unmarshal([]byte(line), &l) == nil && (l.Msg == "Starting EventSource" || l.Msg == "Starting workers") {
			steps <- step{l.Controller, l.Msg}
		}
	}, funcr.Options{})
	opts.Cache.NewInformer = func(_ toolscache.ListerWatcher, o runtime.Object, resync time.Duration, by toolscache.Indexers) toolscache.SharedIndexInformer {
		kind := strings.TrimPrefix(fmt.Sprintf("%T", o), "*v1alpha1.")
		if u, ok := o.(*unstructured.Unstructured); ok {
			kind = u.GetKind()
		}
		source := history[kind]
		if source == nil {
			source = fcache.NewFakeControllerSource()
		}
		return toolscache.NewSharedIndexInformer(source, o, resync, by)
	}
	mgr, err := ctrl.NewManager(&rest.Config{Host: server.URL}, opts)
	if err != nil {
		t.Fatal(err)
	}
	s := &settings{builder: &controller.Builder{Registry: &oci.Registry{}}}
	if err := setUp(mgr, s, &keycloak.Client{BaseURL: server.URL, HTTP: server.Client()}, pods{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	start := time.Now()
	go func() { ended <- mgr.Start(ctx) }()
	waits, work := map[string]bool{}, 0
	for work == 0 || len(waits) > 0 {
		select {
		case s := <-steps:
			if s.says == "Starting workers" {
				work++
				delete(waits, s.controller)
			} else {
				waits[s.controller] = true
			}
		case err := <-ended:
			t.Fatalf("the operator ended after %s while %v waited: %v", time.Since(start), slices.Sorted(maps.Keys(waits)), err)
		}
	}
	t.Logf("%d controllers at work after %s", work, time.Since(start))
	// It holds what the past was about, not every file an update brought: with
	// those the test cell's operator ran into its limit (2026-12-30).
	var held cellv1.ChangeRequestList
	if err := mgr.GetClient().List(ctx, &held); err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, cr := range held.Items {
		if cr.Spec.Patch != nil {
			sum += len(cr.Spec.Patch.Raw) + len(cr.Status.PreviousSpec.Raw)
		}
	}
	if len(held.Items) != changes || sum == 0 || sum > changes*len(files.Raw)/1000 {
		t.Errorf("%d changes hold %d bytes of manifests, each of %d came with %d", len(held.Items), sum, changes/100, 2*len(files.Raw))
	}
	cancel()
	<-ended
}
