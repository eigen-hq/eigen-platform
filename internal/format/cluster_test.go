package format

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/test/apiserver"
)

// crdOf is a CRD of the cell's API whose spec and status have only props.
func crdOf(kind, plural, spec, status string) string {
	return `
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: ` + plural + `.cell.internal}
spec:
  group: cell.internal
  scope: Cluster
  names: {kind: ` + kind + `, listKind: ` + kind + `List, plural: ` + plural + `, singular: ` + strings.ToLower(kind) + `}
  versions:
    - name: v1alpha1
      served: true
      storage: true
      subresources: {status: {}}
      schema:
        openAPIV3Schema:
          type: object
          properties:
            apiVersion: {type: string}
            kind: {type: string}
            metadata: {type: object}
            spec: ` + spec + `
            status: ` + status + `
`
}

const (
	oldApp = `{type: object, x-kubernetes-validations: [{rule: "self == oldSelf", message: "never changes"}], properties: {db: {type: string}, size: {type: integer}}}`
	newApp = `{type: object, required: [database], properties: {database: {type: string}, size: {type: integer}}}`
	oldSt  = `{type: object, properties: {state: {type: string}}}`
	newSt  = `{type: object, properties: {phase: {type: string}}}`
)

// bring is an update that has to work, and tells whether people wait for the
// API of the release.
func bring(t *testing.T, c client.Client, steps [][]Change) bool {
	t.Helper()
	waits, err := update(context.Background(), c, steps, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	return waits
}

// An update from one format to the next against a real API server: with
// the CRDs of the release before in place, whose rules forbid the change.
func TestUpdateCluster(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./internal/format runs this)")
	}
	env := &envtest.Environment{}
	t.Cleanup(func() { _ = env.Stop() })
	cfg, err := apiserver.Start(env)
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.NewWithWatch(cfg, client.Options{Scheme: scheme.Scheme})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: systemNamespace}}))
	config := func() map[string]string {
		var cm corev1.ConfigMap
		must(c.Get(ctx, client.ObjectKey{Namespace: systemNamespace, Name: noted}, &cm))
		return cm.Data
	}
	// The installer's job works with these rights and past these policies.
	var job client.WithWatch
	{
		for _, f := range []string{"format.yaml", "change-approval.yaml"} {
			raw, err := os.ReadFile("../../deploy/base/" + f)
			must(err)
			for doc := range strings.SplitSeq(string(raw), "\n---\n") {
				o := &unstructured.Unstructured{}
				must(yaml.Unmarshal([]byte(doc), &o.Object))
				if o.GetKind() != "Job" {
					must(c.Create(ctx, o))
				}
			}
		}
		as := rest.CopyConfig(cfg)
		as.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:cell-system:cell-format", Groups: []string{"system:serviceaccounts", "system:authenticated"}}
		job, err = client.NewWithWatch(as, client.Options{Scheme: scheme.Scheme})
		must(err)
	}
	// Three at once, as for a cell whose data lay there for months (E-1431):
	// what one names, a later one names again, and no release's CRD knows the
	// name between.
	steps := [][]Change{
		{Rename("App", "spec.db", "spec.store"), Rename("ConfigMap/cell-budget/budget.json", "month", "permonth")},
		{Rename("App", "spec.store", "spec.database"), Rename("App", "status.state", "status.phase")},
		{Rename("ConfigMap/cell-budget/budget.json", "permonth", "monthly")},
	}

	// A new cell notes the format and nothing else.
	bring(t, job, steps)
	if d := config(); d[formatKey] != "5" || len(d) != 1 {
		t.Fatalf("new cell: %v", d)
	}
	must(c.Delete(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: noted}}))

	// The installer's way of applying CRDs, over what an update left.
	admin, err := env.AddUser(envtest.User{Name: "installer", Groups: []string{"system:masters"}}, nil)
	must(err)
	kubeconfig, err := admin.KubeConfig()
	must(err)
	dir := t.TempDir()
	must(os.WriteFile(filepath.Join(dir, "config"), kubeconfig, 0o600))
	crds := func(spec, status string) {
		t.Helper()
		must(os.WriteFile(filepath.Join(dir, "crd.yaml"), []byte(crdOf("App", "apps", spec, status)), 0o600))
		out, err := exec.Command(filepath.Join(os.Getenv("KUBEBUILDER_ASSETS"), "kubectl"), "--kubeconfig", filepath.Join(dir, "config"),
			"apply", "--server-side", "--force-conflicts", "-f", filepath.Join(dir, "crd.yaml")).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		out, err = exec.Command(filepath.Join(os.Getenv("KUBEBUILDER_ASSETS"), "kubectl"), "--kubeconfig", filepath.Join(dir, "config"),
			"wait", "--for=condition=Established", "crd/apps.cell.internal").CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	app := func() *unstructured.Unstructured {
		o := &unstructured.Unstructured{}
		o.SetAPIVersion("cell.internal/v1alpha1")
		o.SetKind("App")
		o.SetName("wiki")
		return o
	}
	crds(oldApp, oldSt)
	change := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"app": "wiki", "action": "update",
		"requester": map[string]any{"kind": "Human", "name": "ada"}, "approval": map[string]any{"required": true}, "patch": map[string]any{"db": "mysql"}}}}
	change.SetAPIVersion("cell.internal/v1alpha1")
	change.SetKind("ChangeRequest")
	change.SetName("wiki-1")
	real := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(filepath.Join(os.Getenv("KUBEBUILDER_ASSETS"), "kubectl"), append([]string{"--kubeconfig", filepath.Join(dir, "config")}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	real("apply", "--server-side", "-f", "../../deploy/crd/cell.internal_changerequests.yaml")
	real("wait", "--for=condition=Established", "crd/changerequests.cell.internal")
	o := app()
	must(yaml.Unmarshal([]byte(`{spec: {db: postgres, size: 3}}`), &o.Object))
	o.SetAPIVersion("cell.internal/v1alpha1")
	o.SetKind("App")
	o.SetName("wiki")
	for i := 0; ; i++ {
		err := c.Create(ctx, o)
		if err == nil {
			break
		}
		if i > 50 || !apierrors.IsNotFound(err) {
			t.Fatal(err)
		}
	}
	o.Object["status"] = map[string]any{"state": "Running"}
	must(c.Status().Update(ctx, o))
	must(c.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: "cell-budget"},
		Data: map[string]string{"budget.json": `{"month":5}`}}))

	check := func(when, field, value, statusField string, budget string) {
		t.Helper()
		var got *unstructured.Unstructured
		for range 100 { // until the API server knows the CRD
			got = app()
			must(c.Get(ctx, client.ObjectKeyFromObject(got), got))
			if v, _, _ := unstructured.NestedString(got.Object, "spec", field); v == value {
				break
			}
		}
		spec, _, _ := unstructured.NestedMap(got.Object, "spec")
		status, _, _ := unstructured.NestedMap(got.Object, "status")
		if len(spec) != 2 || spec[field] != value || spec["size"] != int64(3) || len(status) != 1 || status[statusField] != "Running" {
			t.Errorf("%s: spec %v, status %v", when, spec, status)
		}
		if got.GetUID() != o.GetUID() {
			t.Errorf("%s: another object", when)
		}
		var cm corev1.ConfigMap
		must(c.Get(ctx, client.ObjectKey{Namespace: systemNamespace, Name: "cell-budget"}, &cm))
		if cm.Data["budget.json"] != budget {
			t.Errorf("%s: budget %s", when, cm.Data["budget.json"])
		}
	}

	must(c.Create(ctx, change))

	// Up, then the release's CRDs.
	bring(t, job, steps)
	crds(newApp, newSt)
	check("after the update", "database", "postgres", "phase", `{"monthly":5}`)
	real("apply", "--server-side", "--force-conflicts", "-f", "../../deploy/crd/cell.internal_changerequests.yaml")
	must(c.Get(ctx, client.ObjectKeyFromObject(change), change))
	if p, _, _ := unstructured.NestedMap(change.Object, "spec", "patch"); len(p) != 1 || p["database"] != "mysql" {
		t.Errorf("a change that waits for its approval: patch %v", p)
	}
	if d := config(); d[formatKey] != "5" || d[beforeKey] != "2" || d[runningKey] != "" {
		t.Errorf("after the update: %v", d)
	}
	crd := &unstructured.Unstructured{}
	crd.SetGroupVersionKind(crdKind)
	must(c.Get(ctx, client.ObjectKey{Name: "apps.cell.internal"}, crd))
	if raw, _ := yaml.Marshal(crd.Object["spec"]); strings.Contains(string(raw), "preserve-unknown") {
		t.Error("the CRD stays open after the installer applied the release's")
	}
	rv := app()
	must(c.Get(ctx, client.ObjectKeyFromObject(rv), rv))
	bring(t, job, steps)
	again := app()
	must(c.Get(ctx, client.ObjectKeyFromObject(again), again))
	if rv.GetResourceVersion() != again.GetResourceVersion() {
		t.Error("an update without a new format wrote the app")
	}

	// The update failed: the release before brings its data back.
	bring(t, job, nil)
	crds(oldApp, oldSt)
	check("after going back", "db", "postgres", "state", `{"month":5}`)
	if d := config(); d[formatKey] != "2" {
		t.Errorf("after going back: %v", d)
	}

	// A run cut off in the middle goes on from the originals, whatever is
	// written by then.
	bring(t, job, steps)
	d := config()
	d[formatKey], d[runningKey] = "2", "5"
	must(c.Update(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: noted}, Data: d}))
	bring(t, job, steps)
	crds(newApp, newSt)
	check("after a run that was cut off", "database", "postgres", "phase", `{"monthly":5}`)

	// Too new for the release, with no way back it could read.
	must(c.Update(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: noted}, Data: map[string]string{formatKey: "9", beforeKey: "8"}}))
	if _, err := update(ctx, job, steps, t.Logf); err == nil || !strings.Contains(err.Error(), "install the newer release") {
		t.Errorf("data of a newer release: %v", err)
	}

	whoGoesOn(t, c, job)
}

// whoGoesOn looks at the programs that write the data while an update is at
// it (E-1580): people are in the console and on the start page meanwhile, and
// both come from the API.
func whoGoesOn(t *testing.T, c, job client.WithWatch) {
	ctx, end := context.WithCancel(context.Background())
	defer end()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	defer func(s, l time.Duration) { settle, lastCalls = s, l }(settle, lastCalls)
	settle, lastCalls = 10*time.Millisecond, 500*time.Millisecond
	note := func(data map[string]string) {
		t.Helper()
		must(client.IgnoreNotFound(c.Delete(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: noted}})))
		if data != nil {
			must(c.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: noted}, Data: data}))
		}
	}
	noted := func() map[string]string {
		t.Helper()
		var cm corev1.ConfigMap
		must(c.Get(ctx, client.ObjectKey{Namespace: systemNamespace, Name: noted}, &cm))
		return cm.Data
	}
	labels := func(name string) client.MatchingLabels { return client.MatchingLabels{"app.kubernetes.io/name": name} }
	runs := func(name string) bool {
		t.Helper()
		var pods corev1.PodList
		must(c.List(ctx, &pods, client.InNamespace(systemNamespace), labels(name)))
		return slices.ContainsFunc(pods.Items, func(p corev1.Pod) bool { return p.Status.Phase != corev1.PodFailed })
	}
	// Each has a Deployment and a pod on a machine, and the API one more that
	// ended there long ago, of a release before this one. Nothing here takes a
	// pod away with its Deployment but gone, as a cluster and its machine do: at
	// once, unless the pod still answers somebody, who then has five minutes.
	runsX := []corev1.Container{{Name: "x", Image: "x"}}
	pod := func(name, of string, waits bool) *corev1.Pod {
		p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: name, Labels: labels(of)},
			Spec: corev1.PodSpec{NodeName: "m1", TerminationGracePeriodSeconds: new(int64(320)), Containers: runsX}}
		if waits {
			p.Annotations = map[string]string{waitsAnnotation: "true"}
		}
		must(c.Create(ctx, p))
		return p
	}
	start := func(name string, waits bool) {
		must(c.Create(ctx, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: name}, Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: labels(name)}, Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels(name)}, Spec: corev1.PodSpec{Containers: runsX}}}}))
		pod(name, name, waits)
	}
	var busy atomic.Bool
	gone := func(name string) {
		var d appsv1.Deployment
		var pods corev1.PodList // first, since one comes after its Deployment
		if c.List(ctx, &pods, client.InNamespace(systemNamespace), labels(name)) != nil || !apierrors.IsNotFound(c.Get(ctx, client.ObjectKey{Namespace: systemNamespace, Name: name}, &d)) {
			return
		}
		for i := range pods.Items {
			if g := pods.Items[i].DeletionGracePeriodSeconds; busy.Load() && (g == nil || *g > 1) {
				_ = c.Delete(ctx, &pods.Items[i])
			} else {
				_ = c.Delete(ctx, &pods.Items[i], client.GracePeriodSeconds(0))
			}
		}
	}
	go func() {
		for ctx.Err() == nil {
			gone(operator)
			gone(platformAPI)
			time.Sleep(20 * time.Millisecond)
		}
	}()
	// What is noted and who still runs at the first look and at the first change.
	type moment struct {
		looking       string
		operator, api bool
	}
	var looked, wrote *moment
	now := func() *moment { return &moment{noted()[lookingKey], runs(operator), runs(platformAPI)} }
	notes := &unstructured.Unstructured{}
	var late bool // a write the API had begun lands only when it is told to end
	watched := interceptor.NewClient(job, interceptor.Funcs{
		Delete: func(ctx context.Context, w client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
			if _, ok := o.(*appsv1.Deployment); ok && o.GetName() == platformAPI && late {
				must(c.Get(ctx, client.ObjectKeyFromObject(notes), notes))
				must(unstructured.SetNestedField(notes.Object, "mysql", "spec", "database"))
				must(c.Update(ctx, notes))
			}
			return w.Delete(ctx, o, opts...)
		},
		List: func(ctx context.Context, w client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if u, ok := list.(*unstructured.UnstructuredList); ok && u.GetKind() == "AppList" && looked == nil {
				looked = now()
			}
			return w.List(ctx, list, opts...)
		},
		Update: func(ctx context.Context, w client.WithWatch, o client.Object, opts ...client.UpdateOption) error {
			if o.GetObjectKind().GroupVersionKind().Kind == "App" && wrote == nil {
				wrote = now()
			}
			return w.Update(ctx, o, opts...)
		},
	})
	nothing := [][]Change{{Rename("App", "spec.nobody", "spec.has")}}
	something := [][]Change{{Rename("App", "spec.database", "spec.store")}}
	bricks := [][]Change{{Drop(Base, "Deployment/cell-system/cell-old")}}
	up := map[string]string{formatKey: "3", beforeKey: "2"}
	for _, step := range []struct {
		name          string
		steps         [][]Change
		waits         bool // the API keeps its writes back
		busy, late    bool
		looked, wrote *moment
		operator, api bool // who runs afterwards
		next          bool // whether people wait for the API of the release
		noted         map[string]string
	}{
		{"nothing changes: only the operator goes, and people notice nothing", nothing, true, false, false, &moment{"3", false, true}, nil, false, true, true, up},
		{"something changes: nobody runs who would misread it", something, true, false, false, &moment{"3", false, true}, &moment{"", false, false}, false, false, true, up},
		{"a write that took longer counts", something, true, false, true, &moment{"3", false, true}, &moment{"", false, false}, false, false, true, up},
		{"an API that would write on goes before anybody looks", nothing, false, false, false, &moment{"", false, false}, nil, false, false, true, up},
		{"a download holds nobody up for more than its last calls", something, true, true, false, &moment{"3", false, true}, &moment{"", false, false}, false, false, true, up},
		{"a release that only drops parts stops nobody, and nothing waits", bricks, true, false, false, nil, nil, true, true, false, map[string]string{formatKey: "3", beforeKey: "2", sinceKey: "2"}},
	} {
		notes = &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"database": "postgres"}}}
		notes.SetAPIVersion("cell.internal/v1alpha1")
		notes.SetKind("App")
		notes.SetName("notes")
		must(c.Create(ctx, notes))
		note(map[string]string{formatKey: "2"})
		start(operator, false)
		start(platformAPI, step.waits)
		over := pod("ended", platformAPI, false)
		over.Status.Phase = corev1.PodFailed
		must(c.Status().Update(ctx, over))
		looked, wrote, late = nil, nil, step.late
		busy.Store(step.busy)
		if next := bring(t, watched, step.steps); next != step.next {
			t.Errorf("%s: people wait for the API: %v", step.name, next)
		}
		late = false
		if !reflect.DeepEqual(looked, step.looked) || !reflect.DeepEqual(wrote, step.wrote) {
			t.Errorf("%s: at the first look %+v, at the first change %+v", step.name, looked, wrote)
		}
		if op, api := runs(operator), runs(platformAPI); op != step.operator || api != step.api {
			t.Errorf("%s: afterwards the operator runs %v, the API %v", step.name, op, api)
		}
		if d := noted(); !maps.Equal(d, step.noted) {
			t.Errorf("%s: %v", step.name, d)
		}
		// The update fails later on: the release before finds its data again,
		// also where nothing had changed.
		busy.Store(false)
		if next := bring(t, job, nil); !next {
			t.Errorf("%s, and back: nobody waits for the API that was ended", step.name)
		}
		database := "postgres"
		if step.late {
			database = "mysql"
		}
		must(c.Get(ctx, client.ObjectKeyFromObject(notes), notes))
		if spec, _, _ := unstructured.NestedMap(notes.Object, "spec"); noted()[formatKey] != "2" || len(noted()) != 1 || len(spec) != 1 || spec["database"] != database {
			t.Errorf("%s, and back: %v, %v", step.name, noted(), spec)
		}
		must(c.Delete(ctx, notes))
	}

	// An update that ended while it looked: the release before, installed
	// again, takes the note away, or its API would never write again.
	note(map[string]string{formatKey: "2", beforeKey: "2", lookingKey: "3"})
	bring(t, job, nil)
	if d := noted(); !maps.Equal(d, map[string]string{formatKey: "2", beforeKey: "2"}) {
		t.Errorf("after an update that ended while it looked: %v", d)
	}

	// What the API asks before it writes.
	mine, next := strconv.Itoa(Current), strconv.Itoa(Current+1)
	for _, at := range []struct {
		data map[string]string
		held bool
	}{
		{nil, false},
		{map[string]string{formatKey: mine}, false},
		{map[string]string{formatKey: mine, beforeKey: "2"}, false},
		{map[string]string{formatKey: mine, sinceKey: "2"}, false},
		{map[string]string{formatKey: next, beforeKey: mine, sinceKey: mine}, false},
		{map[string]string{formatKey: strconv.Itoa(Current - 1)}, true},
		{map[string]string{formatKey: mine, lookingKey: next}, true},
		{map[string]string{formatKey: mine, beforeKey: mine, runningKey: next}, true},
		{map[string]string{formatKey: next, beforeKey: mine}, true},
	} {
		note(at.data)
		if err := Held(ctx, c); at.held != errors.Is(err, ErrHeld) || !at.held && err != nil {
			t.Errorf("%v: %v", at.data, err)
		}
	}
}
