package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// A second copy nobody asked for gives its room to what needs it (E-1675): a
// new volume, one that grows, and what a disk keeps for the next app. The
// smallest go first, each app whole; what somebody asked for stays. Whoever asks
// for room is told of it before.
func TestMakeWay(t *testing.T) {
	ctx := context.Background()
	// app runs on m1, with its copy on m2.
	app := func(name string, asked *bool, sizes ...int64) []client.Object {
		out := []client.Object{&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{SecondCopy: asked}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}}
		for i, size := range sizes {
			pv := fmt.Sprintf("pv-%s-%d", name, i)
			v := volume(pv, 2, "m1")
			v.Object["spec"].(map[string]any)["size"] = fmt.Sprint(size * giB)
			v.Object["status"].(map[string]any)["actualSize"] = giB
			v.Object["status"].(map[string]any)["kubernetesStatus"] = map[string]any{"namespace": "app-" + name, "pvcName": "files"}
			out = append(out, v, replica(pv, "m1", ""), replica(pv, "m2", ""))
		}
		return out
	}
	fresh := volume("pv-new", 1, "")
	fresh.Object["spec"].(map[string]any)["size"] = fmt.Sprint(20 * giB)
	grows := app("grows", new(true), 10)
	grows[0].(*cellv1.App).Status.Phase = cellv1.PhaseUpdating
	stopped := app("wiki", nil, 10)
	stopped[1].(*unstructured.Unstructured).Object["status"].(map[string]any)["currentNodeID"] = ""
	// Of 140 GiB each disk may promise, 17.5 stay for the next app.
	for name, c := range map[string]struct {
		objects []client.Object
		asks    int64 // what is promised on m2 (and all of m1)
		free    int64 // on m2 of 100 GiB
		gone    []string
		spare   int64 // GiB m2 would still give
	}{
		"room enough":                       {objects: slices.Concat(app("wiki", nil, 10), app("chat", nil, 5)), asks: 100, free: 90, spare: 15},
		"the smallest that are enough":      {objects: slices.Concat(app("wiki", nil, 10), app("chat", nil, 5), app("shop", nil, 30)), asks: 133, free: 90, gone: []string{"wiki", "chat"}, spare: 30},
		"none that the others do without":   {objects: slices.Concat(app("wiki", nil, 10), app("chat", nil, 5), app("shop", nil, 30)), asks: 130, free: 90, gone: []string{"wiki"}, spare: 35},
		"the largest where it takes it":     {objects: slices.Concat(app("wiki", nil, 3), app("chat", nil, 2), app("shop", nil, 30)), asks: 135, free: 90, gone: []string{"shop"}, spare: 5},
		"all there are":                     {objects: slices.Concat(app("wiki", nil, 6), app("chat", nil, 5)), asks: 131, free: 90, gone: []string{"wiki", "chat"}},
		"an app goes whole":                 {objects: slices.Concat(app("wiki", nil, 5, 5)), asks: 124, free: 90, gone: []string{"wiki"}},
		"asked for, it stays":               {objects: slices.Concat(app("wiki", new(true), 10)), asks: 140, free: 90},
		"one that does not run stays":       {objects: stopped, asks: 140, free: 90},
		"while a machine is away all stay":  {objects: slices.Concat(app("wiki", nil, 10), []client.Object{machine("m1", corev1.ConditionUnknown)}), asks: 140, free: 90},
		"a new volume finds no disk":        {objects: slices.Concat(app("wiki", nil, 10), []client.Object{fresh}), asks: 125, free: 90, gone: []string{"wiki"}},
		"one it would not help":             {objects: slices.Concat(app("wiki", nil, 1), []client.Object{fresh}), asks: 122, free: 90, spare: 1},
		"a volume is to grow":               {objects: slices.Concat(app("wiki", nil, 10), grows, []client.Object{sized(claim("app-grows", "files", "pv-grows-0", nil), "35Gi")}), asks: 120, free: 90, gone: []string{"wiki"}},
		"the disk is filling":               {objects: slices.Concat(app("wiki", nil, 10)), asks: 60, free: 12, gone: []string{"wiki"}},
		"three quarters full is no trouble": {objects: slices.Concat(app("wiki", nil, 10)), asks: 60, free: 20, spare: 10},
	} {
		objects := append([]client.Object{longhornNode("m1", 100*giB, 90*giB, 140*giB), longhornNode("m2", 100*giB, c.free*giB, c.asks*giB)}, c.objects...)
		for i := range objects {
			objects[i] = objects[i].DeepCopyObject().(client.Object)
		}
		cl := fakeClient(objects...)
		if err := (&HealthChecker{Client: cl, Reader: cl}).makeWay(ctx, cell.Config{Storage: "longhorn"}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		placed, err := placedCopies(ctx, cl)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range c.objects {
			v, ok := o.(*unstructured.Unstructured)
			if !ok || v.GetKind() != "Volume" || v.GetName() == "pv-new" {
				continue
			}
			got := v.DeepCopy()
			if err := cl.Get(ctx, client.ObjectKeyFromObject(v), got); err != nil {
				t.Fatal(err)
			}
			want := int64(2)
			if slices.ContainsFunc(c.gone, func(a string) bool {
				ns, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "namespace")
				return ns == "app-"+a
			}) {
				want = 1
			}
			n, _, _ := unstructured.NestedInt64(got.Object, "spec", "numberOfReplicas")
			if n != want || int64(len(placed[v.GetName()])) != want || placed[v.GetName()]["m1"] == nil {
				t.Errorf("%s: %s asks for %d copies and has %d, want %d", name, v.GetName(), n, len(placed[v.GetName()]), want)
			}
		}
		disks, _, err := health.Disks(ctx, cl)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range disks {
			if want := (140 - c.asks + c.spare) * giB; d.Machine == "m2" && d.Promise != want {
				raw, _ := json.Marshal(d)
				t.Errorf("%s: m2 takes %d GiB, want %d: %s", name, d.Promise/giB, want/giB, raw)
			}
		}
	}
}
