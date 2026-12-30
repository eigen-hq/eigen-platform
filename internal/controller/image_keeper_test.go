package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// The keeper deletes an old build with its source, and none that an app runs,
// a change may bring back, a removed app that can come back needs or that is
// new.
func TestImageKeeper(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	digest := func(name string) string { return fmt.Sprintf("sha256:%064x", name) }
	meta := func(name string, days int) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(now.Add(-time.Duration(days)*24*time.Hour - time.Hour))}
	}
	deploy := func(app string, n, days int) *cellv1.Deploy {
		name := fmt.Sprintf("%s-%c", app, 'a'-1+n)
		return &cellv1.Deploy{ObjectMeta: meta(name, days), Spec: cellv1.DeploySpec{Start: &cellv1.DeployStart{Name: app}},
			Status: cellv1.DeployStatus{Stage: cellv1.DeployReady, Image: "apps.cell.internal/apps/" + app + ":" + name + "@" + digest(name)}}
	}
	spec := func(build string) cellv1.AppSpec {
		return cellv1.AppSpec{Version: "1", Digests: map[string]cellv1.Digest{"1": cellv1.Digest(digest(build))}}
	}
	change := func(name string, days int, before string) *cellv1.ChangeRequest {
		raw, _ := json.Marshal(spec(before))
		m := meta(name, days)
		return &cellv1.ChangeRequest{ObjectMeta: m, Spec: cellv1.ChangeRequestSpec{App: "shop", Action: "update"},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: raw}, BaseGeneration: 4, AppliedGeneration: 4, AppliedAt: &m.CreationTimestamp}}
	}
	removed := func(app string, days int) *cellv1.ChangeRequest {
		m := meta(app+"-remove", days)
		return &cellv1.ChangeRequest{ObjectMeta: m, Spec: cellv1.ChangeRequestSpec{App: app, Action: "remove"}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, FinishedAt: &m.CreationTimestamp}}
	}
	// The shop runs its second build again, and the last change of what it
	// runs took the third away; since then it got more room and a few
	// restarts. The wiki is gone with a backup left, one more a while ago, one
	// lately, and one left its data.
	undone := change("shop-u", 3, "")
	// Its build stands in a file of the app and nowhere else.
	file := spec("")
	file.Source.Image = &cellv1.ImageSource{Files: []cellv1.File{{Path: "/compose.yaml", Content: longer("image: shop@" + digest("shop-c"))}}}
	undone.Status.PreviousSpec.Raw, _ = json.Marshal(file)
	undone.Status.AppliedGeneration = 5
	room := change("shop-room", 2, "shop-b")
	room.Status.AppliedGeneration = 6
	room.Spec.Patch = &apiextensionsv1.JSON{Raw: []byte(`{"needs":{"volumes":[{"name":"data","size":"2Gi"}]}}`)}
	small := spec("shop-b")
	small.Needs.Volumes = []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}
	room.Status.PreviousSpec.Raw, _ = json.Marshal(small)
	objs := []client.Object{
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: spec("shop-b")}, undone, room,
		&cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b"}, Spec: cellv1.BackupSpec{App: "wiki"}}, deploy("wiki", 1, 90), deploy("gone", 1, 90), deploy("left", 1, 90),
		removed("left", 40), deploy("lately", 1, 90), removed("lately", 20), deploy("data", 1, 90), removed("data", 80),
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-data", Labels: map[string]string{cellv1.LabelRetained: "true"}}},
	}
	for i := 1; i <= 10; i++ {
		objs = append(objs, deploy("shop", i, 100-i))
	}
	// Two more that count as no build: one failed, one made the last again.
	failed, again := deploy("shop", 11, 89), deploy("shop", 12, 88)
	failed.Status.Stage, again.Status.Image = cellv1.DeployFailed, "apps.cell.internal/apps/shop:shop-l@"+digest("shop-j")
	objs = append(objs, failed, again)
	for i := range lastBuilds {
		objs = append(objs, change(fmt.Sprintf("restart-%d", i), 1, "shop-b"))
	}
	objs = append(objs, change("shop-old", 90, "shop-a"))
	// One nobody started, one that runs, one that takes the first one's files.
	never := deploy("never", 1, 40)
	never.Spec.Start, never.Status = nil, cellv1.DeployStatus{Stage: cellv1.DeployCancelled}
	runs := deploy("runs", 1, 40)
	runs.Status.Stage = cellv1.DeployBuild
	runs.Spec.Input.From = "gone-a"
	fresh := deploy("fresh", 1, 0)
	objs = append(objs, never, runs, fresh)
	// One that failed five days ago is still on the person's list, with its
	// files. The stack runs images of others, some of its deploys the same one,
	// so all they have here is their source.
	tried := deploy("tried", 1, 5)
	tried.Status = cellv1.DeployStatus{Stage: cellv1.DeployFailed}
	objs = append(objs, tried, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "stack"}, Spec: spec("node")})
	for i := 1; i <= lastBuilds+2; i++ {
		d := deploy("stack", i, 60-i)
		d.Status.Image = ""
		if i%2 == 0 {
			d.Status.Image = "docker.io/library/node:22-alpine@" + digest("node")
		}
		objs = append(objs, d)
	}

	var deleted []string
	down := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "keeper" || p != "pw" || down {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/v2/")
		switch repo, list := strings.CutSuffix(path, "/tags/list"); {
		case list && repo == "sources/shop-a":
			_, _ = fmt.Fprint(w, `{"tags": ["shop-a", "shop-a-upload-x"]}`)
		case list && (strings.HasPrefix(repo, "sources/stack-") || repo == "sources/tried-a"):
			_, _ = fmt.Fprint(w, `{"tags": ["s"]}`)
		case r.Method == http.MethodDelete && strings.HasPrefix(path, "apps/stack/"):
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodDelete && path != "apps/shop/manifests/shop-d":
			deleted = append(deleted, path)
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	kube := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(objs...).Build()
	k := &ImageKeeper{Client: cached(kube), Reader: kube, Registry: &oci.Registry{URL: srv.URL, User: oci.Keeper, Password: "pw"}}
	if err := k.Pass(context.Background(), now); err == nil {
		t.Error("the registry refused, and no error")
	}
	down = false
	if err := k.Pass(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	slices.Sort(deleted)
	if want := []string{"apps/left/manifests/left-a", "apps/shop/manifests/shop-a", "apps/shop/manifests/shop-e", "sources/shop-a/manifests/shop-a", "sources/shop-a/manifests/shop-a-upload-x", "sources/stack-a/manifests/s", "sources/stack-b/manifests/s"}; !slices.Equal(deleted, want) {
		t.Errorf("deleted %v, want %v", deleted, want)
	}
}
