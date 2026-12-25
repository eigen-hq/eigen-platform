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

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// The keeper deletes an old build with its source, and none that an app runs,
// a change may bring back, a backup of a removed app needs or that is new.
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
		return &cellv1.ChangeRequest{ObjectMeta: meta(name, days), Spec: cellv1.ChangeRequestSpec{App: "shop", Action: "update"},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: raw}}}
	}
	// The shop runs its second build again, and its last change took the third
	// away. The wiki is gone with a backup left, two more without.
	objs := []client.Object{
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: spec("shop-b")}, change("shop-u", 3, "shop-c"),
		&cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b"}, Spec: cellv1.BackupSpec{App: "wiki"}}, deploy("wiki", 1, 90), deploy("gone", 1, 90), deploy("left", 1, 90),
	}
	for i := 1; i <= 10; i++ {
		objs = append(objs, deploy("shop", i, 100-i))
	}
	for i := range lastBuilds - 1 {
		objs = append(objs, change(fmt.Sprintf("shop-c%d", i), 1, "shop-b"))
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
		case r.Method == http.MethodDelete && path != "apps/shop/manifests/shop-d":
			deleted = append(deleted, path)
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	k := &ImageKeeper{Client: fake.NewClientBuilder().WithScheme(healthScheme()).WithObjects(objs...).Build(), Registry: &oci.Registry{URL: srv.URL, User: oci.Keeper, Password: "pw"}}
	if err := k.Pass(context.Background(), now); err == nil {
		t.Error("the registry refused, and no error")
	}
	down = false
	if err := k.Pass(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	slices.Sort(deleted)
	if want := []string{"apps/left/manifests/left-a", "apps/shop/manifests/shop-a", "apps/shop/manifests/shop-e", "sources/shop-a/manifests/shop-a", "sources/shop-a/manifests/shop-a-upload-x"}; !slices.Equal(deleted, want) {
		t.Errorf("deleted %v, want %v", deleted, want)
	}
}
