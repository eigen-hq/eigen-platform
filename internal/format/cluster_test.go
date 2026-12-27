package format

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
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
	c, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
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
	var job client.Client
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
		job, err = client.New(as, client.Options{Scheme: scheme.Scheme})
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
	must(update(ctx, job, steps, t.Logf))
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
	must(update(ctx, job, steps, t.Logf))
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
	must(update(ctx, job, steps, t.Logf))
	again := app()
	must(c.Get(ctx, client.ObjectKeyFromObject(again), again))
	if rv.GetResourceVersion() != again.GetResourceVersion() {
		t.Error("an update without a new format wrote the app")
	}

	// The update failed: the release before brings its data back.
	must(update(ctx, job, nil, t.Logf))
	crds(oldApp, oldSt)
	check("after going back", "db", "postgres", "state", `{"month":5}`)
	if d := config(); d[formatKey] != "2" {
		t.Errorf("after going back: %v", d)
	}

	// A run cut off in the middle goes on from the originals, whatever is
	// written by then.
	must(update(ctx, job, steps, t.Logf))
	d := config()
	d[formatKey], d[runningKey] = "2", "5"
	must(c.Update(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: noted}, Data: d}))
	must(update(ctx, job, steps, t.Logf))
	crds(newApp, newSt)
	check("after a run that was cut off", "database", "postgres", "phase", `{"monthly":5}`)

	// Too new for the release, with no way back it could read.
	must(c.Update(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: systemNamespace, Name: noted}, Data: map[string]string{formatKey: "9", beforeKey: "8"}}))
	if err := update(ctx, job, steps, t.Logf); err == nil || !strings.Contains(err.Error(), "install the newer release") {
		t.Errorf("data of a newer release: %v", err)
	}
}
