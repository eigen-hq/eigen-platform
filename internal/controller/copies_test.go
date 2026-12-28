package controller

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func volume(name string, replicas int64, at string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"numberOfReplicas": replicas},
		"status": map[string]any{"currentNodeID": at}}}
	u.SetGroupVersionKind(gvkVolume)
	u.SetNamespace("longhorn-system")
	u.SetName(name)
	return u
}

func machine(name string, ready corev1.ConditionStatus) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{corev1.LabelArchStable: "amd64"}},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: ready}}}}
}

func sized(p *corev1.PersistentVolumeClaim, size string) *corev1.PersistentVolumeClaim {
	p.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(size)}
	p.Status.Phase = corev1.ClaimBound
	return p
}

// The operator keeps two copies of each volume of an app with a second
// copy and one of the others, reports how far the copying is, and waits
// when the app has no second machine to run on. Turned off, it drops the
// copy away from where the volume is in use, and only there.
func TestKeepCopies(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{SecondCopy: new(true)}}
	c := fakeClient(longhornCell(), machine("m1", corev1.ConditionTrue), machine("m2", corev1.ConditionTrue),
		sized(claim("app-notes", "files", "pv-a", nil), "1Gi"), sized(claim("app-notes", "db-1", "pv-b", nil), "2Gi"),
		volume("pv-a", 1, "m1"), volume("pv-b", 2, ""),
		// A claim that names another app's volume binds to nothing.
		claim("app-notes", "stray", "pv-x", nil), volume("pv-x", 1, "m1"),
		replica("pv-a", "m1", ""), replica("pv-b", "m1", ""), replica("pv-b", "m2", ""))
	r := &AppReconciler{Client: c}
	replicas := func(name string) int64 {
		t.Helper()
		v := volume(name, 0, "")
		if err := c.Get(ctx, client.ObjectKeyFromObject(v), v); err != nil {
			t.Fatal(err)
		}
		n, _, _ := unstructured.NestedInt64(v.Object, "spec", "numberOfReplicas")
		return n
	}
	keep := func(want cellv1.DataStatus) {
		t.Helper()
		if err := r.keepCopies(ctx, app); err != nil {
			t.Fatal(err)
		}
		if d := app.Status.Data; d == nil || d.Size.Cmp(want.Size) != 0 || d.Volumes != want.Volumes || d.Copied != want.Copied || d.SecondCopy != want.SecondCopy {
			t.Fatalf("data: %+v, want %+v", d, want)
		}
	}
	size := resource.MustParse("3Gi")
	keep(cellv1.DataStatus{Size: size, Volumes: 2, Copied: 1, SecondCopy: cellv1.CopyCopying})
	if replicas("pv-a") != 2 || replicas("pv-b") != 2 || replicas("pv-x") != 1 {
		t.Fatalf("copies: %d %d %d", replicas("pv-a"), replicas("pv-b"), replicas("pv-x"))
	}
	// An app that runs on arm64 only has no second machine here.
	app.Spec.Architectures = []cellv1.Architecture{"arm64"}
	keep(cellv1.DataStatus{Size: size, Volumes: 2, Copied: 1, SecondCopy: cellv1.CopyWaiting})
	app.Spec.Architectures = nil
	if err := c.Create(ctx, replica("pv-a", "m2", "")); err != nil {
		t.Fatal(err)
	}
	keep(cellv1.DataStatus{Size: size, Volumes: 2, Copied: 2, SecondCopy: cellv1.CopyOn})

	app.Spec.SecondCopy = new(false)
	keep(cellv1.DataStatus{Size: size, Volumes: 2, Copied: 2, SecondCopy: cellv1.CopyOff})
	if replicas("pv-a") != 1 || replicas("pv-b") != 1 {
		t.Fatalf("copies: %d %d", replicas("pv-a"), replicas("pv-b"))
	}
	keep(cellv1.DataStatus{Size: size, Volumes: 2, Copied: 2, SecondCopy: cellv1.CopyOff})
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkReplicaList)
	if err := c.List(ctx, list); err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, rep := range list.Items {
		left = append(left, rep.GetName())
	}
	// pv-b is not in use: Longhorn keeps the copy it prefers.
	slices.Sort(left)
	if !slices.Equal(left, []string{"pv-a-m1", "pv-b-m1", "pv-b-m2"}) {
		t.Errorf("copies left: %v", left)
	}
	// A personal app keeps one copy, whatever its spec says.
	app.Spec.SecondCopy, app.Spec.Owner = new(true), "alice"
	keep(cellv1.DataStatus{Size: size, Volumes: 2, Copied: 1, SecondCopy: cellv1.CopyOff})
	if replicas("pv-a") != 1 {
		t.Errorf("a personal app's copies: %d", replicas("pv-a"))
	}
}

// Nobody has to ask for a second copy (E-1673): it comes with the second
// machine where a disk has room for it beside what other apps still copy,
// stays while a machine is down, and goes with the last place for it. What
// a person dropped stays dropped.
func TestSecondCopyByItself(t *testing.T) {
	ctx := context.Background()
	holding := func(name, ns string, copies, size int64) *unstructured.Unstructured {
		v := volume(name, copies, "m1")
		v.Object["status"].(map[string]any)["actualSize"] = size * giB
		v.Object["status"].(map[string]any)["kubernetesStatus"] = map[string]any{"namespace": ns}
		return v
	}
	one, two := machine("m1", corev1.ConditionTrue), machine("m2", corev1.ConditionTrue)
	far := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MachinesConfig}, Data: map[string]string{"m1": `{"site":"fra"}`}}
	for name, c := range map[string]struct {
		app    cellv1.App
		asks   int64 // what other volumes on m2 ask for, of 140 GiB it may promise
		free   int64 // on m2, a quarter of its 100 GiB is never given away
		copies int64 // the volume asks for before
		others int64 // what another app still copies
		more   []client.Object
		want   int64
		is     string
	}{
		"one machine":                {free: 90, copies: 1, want: 1, is: cellv1.CopyOff},
		"a second one":               {free: 90, copies: 1, more: []client.Object{two}, want: 2, is: cellv1.CopyCopying},
		"no room there":              {free: 30, copies: 1, more: []client.Object{two}, want: 1, is: cellv1.CopyOff},
		"nothing left for a new app": {free: 90, asks: 100, copies: 1, more: []client.Object{two}, want: 1, is: cellv1.CopyOff},
		"a part found no disk":       {free: 90, asks: 135, copies: 2, more: []client.Object{two}, want: 1, is: cellv1.CopyOff},
		"what is placed stays":       {free: 90, asks: 135, copies: 2, more: []client.Object{two, replica("pv-a", "m2", "")}, want: 2, is: cellv1.CopyOn},
		"no more to promise":         {free: 90, asks: 135, copies: 1, more: []client.Object{two}, want: 1, is: cellv1.CopyOff},
		"room another app takes":     {free: 40, copies: 1, others: 10, more: []client.Object{two}, want: 1, is: cellv1.CopyOff},
		"a machine is down":          {free: 90, copies: 2, more: []client.Object{machine("m2", corev1.ConditionUnknown)}, want: 2, is: cellv1.CopyWaiting},
		"down before it began":       {free: 90, copies: 1, more: []client.Object{machine("m2", corev1.ConditionUnknown)}, want: 1, is: cellv1.CopyOff},
		"the other machine is gone":  {free: 90, copies: 2, want: 1, is: cellv1.CopyOff},
		"held in one place":          {app: cellv1.App{Spec: cellv1.AppSpec{Placement: cellv1.Placement{Site: "fra"}}}, free: 90, copies: 1, more: []client.Object{two, far}, want: 1, is: cellv1.CopyOff},
		"turned off":                 {app: cellv1.App{Spec: cellv1.AppSpec{SecondCopy: new(false)}}, free: 90, copies: 1, more: []client.Object{two}, want: 1, is: cellv1.CopyOff},
		"dropped before it was so":   {app: cellv1.App{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{cellv1.AnnotationChosen: `["secondCopy"]`}}}, free: 90, copies: 1, more: []client.Object{two}, want: 1, is: cellv1.CopyOff},
		"asked for, no room":         {app: cellv1.App{Spec: cellv1.AppSpec{SecondCopy: new(true)}}, free: 30, copies: 1, more: []client.Object{two}, want: 1, is: cellv1.CopyWaiting},
		"a copy to try something on": {app: cellv1.App{Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: "wiki"}}}, free: 90, copies: 1, more: []client.Object{two}, want: 1, is: cellv1.CopyOff},
	} {
		v := holding("pv-a", "app-notes", c.copies, 10)
		v.Object["spec"].(map[string]any)["size"] = fmt.Sprint(10 * giB)
		objects := append([]client.Object{longhornCell(), one.DeepCopy(), sized(claim("app-notes", "files", "pv-a", nil), "10Gi"), v, replica("pv-a", "m1", ""),
			longhornNode("m1", 100*giB, 90*giB, 0), longhornNode("m2", 100*giB, c.free*giB, c.asks*giB)}, c.more...)
		if c.others > 0 {
			objects = append(objects, holding("pv-o", "app-other", 2, c.others), replica("pv-o", "m1", ""))
		}
		for i := range objects {
			objects[i] = objects[i].DeepCopyObject().(client.Object)
		}
		app := &c.app
		app.Name = "notes"
		cl := fakeClient(objects...)
		if err := (&AppReconciler{Client: cl}).keepCopies(ctx, app); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := cl.Get(ctx, client.ObjectKeyFromObject(v), v); err != nil {
			t.Fatal(err)
		}
		if n, _, _ := unstructured.NestedInt64(v.Object, "spec", "numberOfReplicas"); n != c.want || app.Status.Data.SecondCopy != c.is {
			t.Errorf("%s: %d copies, %s; want %d, %s", name, n, app.Status.Data.SecondCopy, c.want, c.is)
		}
	}
}

// A second copy waits while the other machine's disk would be more than three
// quarters full with it: Longhorn itself stops only at 95 % (E-1053).
func TestSecondCopyWaitsForDisk(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{SecondCopy: new(true)}}
	a, b := volume("pv-a", 1, "m1"), volume("pv-b", 1, "m1")
	for _, v := range []*unstructured.Unstructured{a, b} {
		if err := unstructured.SetNestedField(v.Object, 6*giB, "status", "actualSize"); err != nil {
			t.Fatal(err)
		}
	}
	other := longhornNode("m2", 100*giB, 34*giB, 0)
	c := fakeClient(longhornCell(), machine("m1", corev1.ConditionTrue), machine("m2", corev1.ConditionTrue),
		sized(claim("app-notes", "files", "pv-a", nil), "10Gi"), sized(claim("app-notes", "db-1", "pv-b", nil), "10Gi"),
		a, b, replica("pv-a", "m1", ""), replica("pv-b", "m1", ""), longhornNode("m1", 100*giB, 90*giB, 0), other)
	r := &AppReconciler{Client: c}
	// 9 GiB are free above the last quarter: one volume of 6 fits, not both,
	// also on the next pass, while Longhorn still builds the first copy.
	for _, step := range []struct {
		free         int64
		pvA, pvB     int64
		copyStandsAt string
	}{{34, 1, 2, cellv1.CopyWaiting}, {34, 1, 2, cellv1.CopyWaiting}, {44, 2, 2, cellv1.CopyCopying}} {
		if err := c.Get(ctx, client.ObjectKeyFromObject(other), other); err != nil {
			t.Fatal(err)
		}
		if err := unstructured.SetNestedField(other.Object, step.free*giB, "status", "diskStatus", "d", "storageAvailable"); err != nil {
			t.Fatal(err)
		}
		if err := c.Update(ctx, other); err != nil {
			t.Fatal(err)
		}
		if err := r.keepCopies(ctx, app); err != nil {
			t.Fatal(err)
		}
		for v, want := range map[*unstructured.Unstructured]int64{a: step.pvA, b: step.pvB} {
			if err := c.Get(ctx, client.ObjectKeyFromObject(v), v); err != nil {
				t.Fatal(err)
			}
			if n, _, _ := unstructured.NestedInt64(v.Object, "spec", "numberOfReplicas"); n != want {
				t.Errorf("%d GiB free: %s asks for %d copies, want %d", step.free, v.GetName(), n, want)
			}
		}
		if s := app.Status.Data.SecondCopy; s != step.copyStandsAt {
			t.Errorf("%d GiB free: the second copy is %s, want %s", step.free, s, step.copyStandsAt)
		}
	}
}

// The operator has the rights the second copy needs, and only where it
// needs them: Longhorn's volumes and replicas, and the pods of its apps.
func TestSecondCopyRights(t *testing.T) {
	ctx := context.Background()
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-copies"}}); err != nil {
		t.Fatal(err)
	}
	if err := k8s.Create(ctx, &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Namespace: "app-copies", Name: "cell-operator"},
		RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "cell-operator-app"},
		Subjects: []rbacv1.Subject{{Kind: "ServiceAccount", Name: "cell-operator", Namespace: cell.SystemNamespace}}}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []authorizationv1.ResourceAttributes{
		{Namespace: "longhorn-system", Verb: "patch", Group: "longhorn.io", Resource: "volumes"},
		{Namespace: "longhorn-system", Verb: "delete", Group: "longhorn.io", Resource: "replicas"},
		{Namespace: "app-copies", Verb: "delete", Resource: "pods"},
	} {
		eventually(t, func() error {
			if ok, err := allowed(ctx, operatorAccount, a); err != nil || ok {
				return err
			}
			return fmt.Errorf("the operator may not %s %s in %s", a.Verb, a.Resource, a.Namespace)
		})
	}
	if err := denied(ctx, operatorAccount, []authorizationv1.ResourceAttributes{
		{Namespace: "kube-system", Verb: "delete", Resource: "pods"},
		{Namespace: "longhorn-system", Verb: "delete", Group: "longhorn.io", Resource: "volumes"},
	}); err != nil {
		t.Error(err)
	}
}

// The checker moves the evicted pods of an app with a second copy off a
// machine that is down, at once, when each of their volumes has a good copy
// elsewhere; it leaves all other pods to Kubernetes.
func TestMoveCopied(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	pod := func(ns, name, node, claim string, deleting time.Duration) *corev1.Pod {
		p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, Finalizers: []string{"test"}},
			Spec: corev1.PodSpec{NodeName: node, Volumes: []corev1.Volume{{Name: "data",
				VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: claim}}}}}}
		if deleting != 0 {
			p.DeletionTimestamp = &metav1.Time{Time: now.Add(deleting)}
		}
		return p
	}
	base := fakeClient(machine("m1", corev1.ConditionTrue), machine("m2", corev1.ConditionUnknown),
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{SecondCopy: new(true)}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{SecondCopy: new(false)}},
		claim("app-notes", "files", "pv-a", nil), claim("app-notes", "db-1", "pv-c", nil), claim("app-wiki", "files", "pv-b", nil),
		replica("pv-a", "m1", ""), replica("pv-a", "m2", ""), replica("pv-c", "m2", ""), replica("pv-c", "m1", "2026-12-04T09:00:00Z"),
		replica("pv-b", "m1", ""), replica("pv-b", "m2", ""),
		pod("app-notes", "web", "m2", "files", -time.Minute),
		pod("app-notes", "db-1", "m2", "db-1", -time.Minute),   // its only good copy is on m2
		pod("app-notes", "worker", "m2", "files", time.Minute), // still in its grace period
		pod("app-notes", "cron", "m1", "files", -time.Minute),  // its machine is up
		pod("app-notes", "fresh", "m2", "files", 0),            // not evicted
		pod("app-wiki", "web", "m2", "files", -time.Minute))    // no second copy
	var deleted []string
	c := interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{Delete: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
		d := &client.DeleteOptions{}
		d.ApplyOptions(opts)
		if d.GracePeriodSeconds != nil && *d.GracePeriodSeconds == 0 {
			deleted = append(deleted, o.GetNamespace()+"/"+o.GetName())
		}
		return c.Delete(ctx, o, opts...)
	}})
	h := &HealthChecker{Client: c, Reader: c}
	if err := h.moveCopied(ctx, cell.Config{Storage: "longhorn"}, now); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(deleted, []string{"app-notes/web"}) {
		t.Errorf("force-deleted: %v", deleted)
	}
}

// What an admin says about a machine reaches its Node as labels, and the
// entry of a machine whose Node is gone goes (E-351).
func TestLabelMachines(t *testing.T) {
	ctx := context.Background()
	n1 := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "n1", Labels: map[string]string{cell.LabelTrusted: "true"}}}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MachinesConfig},
		Data: map[string]string{"n1": `{"site":"fra"}`, "old": `{"trusted":true}`}}
	c := fakeClient(n1, cm)
	h := &HealthChecker{Client: c, Reader: c}
	if err := h.labelMachines(ctx, cell.Config{Storage: "local-path"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(n1), n1); err != nil {
		t.Fatal(err)
	}
	if l := n1.Labels; l[cell.LabelSite] != "fra" || l[corev1.LabelTopologyZone] != "fra" || l[cell.LabelTrusted] != "" {
		t.Errorf("labels: %v", l)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(cm), cm); err != nil {
		t.Fatal(err)
	}
	if _, ok := cm.Data["old"]; ok || cm.Data["n1"] == "" {
		t.Errorf("entries: %v", cm.Data)
	}
}

// One change that turns the second copy off and moves the app off the
// machine its volume is still attached to keeps the copy on the allowed
// machine: the surplus copy goes only on a later pass.
func TestKeepCopiesMovedAndOff(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{Placement: cellv1.Placement{Sensitive: true}}}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MachinesConfig},
		Data: map[string]string{"m2": `{"trusted":true}`}}
	v := volume("pv-a", 1, "m1")
	if err := unstructured.SetNestedStringSlice(v.Object, []string{trustedTag}, "spec", "nodeSelector"); err != nil {
		t.Fatal(err)
	}
	c := fakeClient(longhornCell(), cm, machine("m1", corev1.ConditionTrue), machine("m2", corev1.ConditionTrue),
		sized(claim("app-notes", "files", "pv-a", nil), "1Gi"), v, replica("pv-a", "m1", ""), replica("pv-a", "m2", ""))
	r := &AppReconciler{Client: c}
	for range 2 {
		if err := r.keepCopies(ctx, app); err != nil {
			t.Fatal(err)
		}
	}
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkReplicaList)
	if err := c.List(ctx, list); err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, rep := range list.Items {
		left = append(left, rep.GetName())
	}
	if !slices.Equal(left, []string{"pv-a-m2"}) {
		t.Errorf("copies left: %v", left)
	}
}

// A pod the kubelet stopped for room goes once its warning cleared; a
// recent one, a Job's and one outside the cell's namespaces stay (E-611).
func TestSweepEvicted(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	evicted := func(ns, name, kind string, ago time.Duration) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, UID: types.UID(name),
			OwnerReferences: []metav1.OwnerReference{{Kind: kind, Name: "x", UID: "x", Controller: ptr(true)}}},
			Status: corev1.PodStatus{Phase: corev1.PodFailed, Reason: "Evicted",
				Conditions: []corev1.PodCondition{{Type: corev1.DisruptionTarget, LastTransitionTime: metav1.NewTime(now.Add(-ago))}}}}
	}
	c := fakeClient(
		evicted("app-notes", "old", "ReplicaSet", 2*time.Hour),
		evicted("cell-system", "speech", "ReplicaSet", 3*time.Hour),
		evicted("app-notes", "recent", "ReplicaSet", 10*time.Minute),
		evicted("app-notes", "backup", "Job", 2*time.Hour),
		evicted("cell-build", "build", "ReplicaSet", 2*time.Hour))
	h := &HealthChecker{Client: c, Reader: c}
	if err := h.sweepEvicted(ctx, now); err != nil {
		t.Fatal(err)
	}
	var left corev1.PodList
	if err := c.List(ctx, &left); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range left.Items {
		names = append(names, p.Name)
	}
	slices.Sort(names)
	if want := []string{"backup", "build", "recent"}; !slices.Equal(names, want) {
		t.Errorf("left %v, want %v", names, want)
	}
}
