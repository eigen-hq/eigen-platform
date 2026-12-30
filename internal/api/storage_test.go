package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func longhornVolume(name, ns, claim string, size, copies int64) *unstructured.Unstructured {
	v := &unstructured.Unstructured{Object: map[string]any{
		"spec":   map[string]any{"numberOfReplicas": copies},
		"status": map[string]any{"actualSize": size, "kubernetesStatus": map[string]any{"namespace": ns, "pvcName": claim}}}}
	v.SetAPIVersion("longhorn.io/v1beta2")
	v.SetKind("Volume")
	v.SetNamespace("longhorn-system")
	v.SetName(name)
	return v
}

// longhornNode is a machine whose disk carries these copies.
func longhornNode(name string, copies ...string) *unstructured.Unstructured {
	held := map[string]any{}
	for _, c := range copies {
		held[c] = int64(1)
	}
	n := &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{"diskStatus": map[string]any{"disk-1": map[string]any{"scheduledReplica": held}}}}}
	n.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "Node"})
	n.SetName(name)
	n.SetNamespace("longhorn-system")
	return n
}

// What each app takes on the disks, its database apart, every copy
// counted; and the data a removed app left, with its newest backup
// (E-564). Deleting that data is a change an admin approves.
func TestStorage(t *testing.T) {
	db := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "db-1", Namespace: "app-notes", Labels: map[string]string{"cnpg.io/cluster": "db"}},
		Spec: corev1.PodSpec{Volumes: []corev1.Volume{{Name: "pgdata", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "db-1"}}}}}}
	done := metav1.NewTime(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC))
	backup := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "wiki-1"}, Spec: cellv1.BackupSpec{App: "wiki"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &done}}
	job := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "room", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	mika := installed("mika", "oidc")
	mika.Spec.Owner, mika.Spec.Assistant = "tilda", &cellv1.AssistantSettings{}
	retained := map[string]string{cellv1.LabelRetained: "true"}
	h := newHarness(t, installed("notes", "oidc"), db, backup, job,
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-notes", Labels: retained}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-wiki", Labels: retained}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-gallery", Labels: retained}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-test-copy", Labels: map[string]string{cellv1.LabelRetained: "true", cellv1.LabelRestoreTest: "x"}}},
		longhornVolume("pvc-e", "app-test-copy", "data", 1<<30, 1),
		longhornVolume("pvc-a", "app-notes", "data", 3<<30, 2),
		longhornVolume("pvc-b", "app-notes", "db-1", 1<<30, 1),
		longhornVolume("pvc-c", "app-wiki", "data", 5<<30, 1),
		longhornVolume("pvc-d", "cell-system", "cell-db-1", 1<<30, 1),
		mika, longhornVolume("pvc-f", "app-mika", "data", 2<<30, 1),
		longhornNode("m1", "pvc-a-r-11111111", "pvc-d-r-11111111", "pvc-f-r-11111111"), longhornNode("m2", "pvc-a-r-22222222", "pvc-b-r-11111111"))

	code, body := h.do("GET", "/v0/storage", "viewer", nil)
	app, left := nth(field(body, "apps"), 0), nth(field(body, "leftovers"), 0)
	if code != 200 || field(body, "measured") != true || field(app, "app") != "notes" || field(app, "files") != float64(6<<30) || field(app, "database") != float64(1<<30) ||
		field(left, "app") != "wiki" || field(left, "size") != float64(5<<30) || field(left, "backup") != "2026-12-01T03:00:00Z" || len(field(body, "apps").([]any)) != 1 || len(field(body, "leftovers").([]any)) != 1 {
		t.Errorf("storage: %d %v", code, body)
	}
	// Each copy where it lies, the database where it lies; assistants as one sum.
	on := func(v any) string { return fmt.Sprint(field(v, "on")) }
	if want := fmt.Sprintf("[map[bytes:%v machine:m1] map[bytes:%v machine:m2]]", float64(3<<30), float64(4<<30)); on(app) != want {
		t.Errorf("where it lies: %s, want %s", on(app), want)
	}
	if want := fmt.Sprintf("[map[bytes:%v machine:m1]]", float64(2<<30)); on(field(body, "assistants")) != want {
		t.Errorf("the assistants: %v", field(body, "assistants"))
	}

	if code, _ := h.do("DELETE", "/v0/leftovers/notes", "admin", nil); code != 409 {
		t.Errorf("the data of an installed app: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/leftovers/other", "admin", nil); code != 404 {
		t.Errorf("no data left: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/leftovers/wiki", "viewer", nil); code != 403 {
		t.Errorf("a viewer: %d", code)
	}
	code, body = h.do("DELETE", "/v0/leftovers/wiki", "admin", nil)
	if code != 202 || field(body, "app") != "wiki" || field(body, "deleteData") != true || field(body, "phase") != nil && field(body, "phase") != "" {
		t.Errorf("an admin deletes it: %d %v", code, body)
	}
	// One that kept its files in a bucket only has no volume here.
	if code, body := h.do("DELETE", "/v0/leftovers/gallery", "admin", nil); code != 202 || field(body, "app") != "gallery" {
		t.Errorf("an admin deletes what lies in a bucket: %d %v", code, body)
	}
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: field(body, "name").(string)}, &cr); err != nil || !cr.Spec.Approval.Required || cr.Spec.Action != "remove" || cr.Spec.Risk != "high" ||
		cr.Labels[cellv1.LabelLeftover] != "true" || !strings.HasSuffix(cr.Spec.Reason, "its newest backup, of 2026-12-01 03:00 UTC, stays") {
		t.Errorf("the change: %+v %v %v", cr.Spec, cr.Labels, err)
	}
	// The confirm on the page is the approval; a viewer decides nothing.
	if code, body := h.do("POST", "/v0/changes/"+cr.Name+"/approve", "admin", map[string]any{"revision": ""}); code != 200 || field(body, "approval", "decision") != "Approved" {
		t.Errorf("the admin approves it at once: %d %v", code, body)
	}
	// An agent on a task about the cell proposes it; one about an app does not.
	h.agentTask = "room"
	if code, body := h.do("DELETE", "/v0/leftovers/wiki", "agent", nil); code != 202 || field(body, "approval", "by") != nil {
		t.Errorf("the cell's agent proposes it: %d %v", code, body)
	}
	h.agentTask = agentWork
	if code, _ := h.do("DELETE", "/v0/leftovers/wiki", "agent", nil); code != 403 {
		t.Errorf("an app's agent: %d", code)
	}
	// An agent on a task about an app reads that app's room only.
	if code, body := h.do("GET", "/v0/storage", "agent", nil); code != 200 || len(field(body, "apps").([]any)) != 1 || len(field(body, "leftovers").([]any)) != 0 {
		t.Errorf("an app's agent reads: %d %v", code, body)
	}

	// A copy removed on the page is approved with the request (E-692).
	if code, body = h.do("DELETE", "/v0/apps/notes?deleteData=true", "admin", nil); code != 202 || field(body, "approval", "by") != "admin-user" {
		t.Fatalf("a removal: %d %v", code, body)
	}

	// A right missing is said, not taken for a cell without Longhorn.
	h = newHarnessWith(t, interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
		if u, ok := list.(*unstructured.UnstructuredList); ok && u.GetKind() == "VolumeList" {
			return apierrors.NewForbidden(schema.GroupResource{Group: "longhorn.io", Resource: "volumes"}, "", errors.New("no right"))
		}
		return c.List(ctx, list, opts...)
	}}, installed("notes", "oidc"))
	if code, _ := h.do("GET", "/v0/storage", "viewer", nil); code != 500 {
		t.Errorf("a refused read: %d", code)
	}

	// Without Longhorn nothing is measured.
	h = newHarnessWith(t, interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
		if u, ok := list.(*unstructured.UnstructuredList); ok && u.GetKind() == "VolumeList" {
			return errors.New("no matches for kind Volume")
		}
		return c.List(ctx, list, opts...)
	}}, installed("notes", "oidc"))
	if code, body := h.do("GET", "/v0/storage", "viewer", nil); code != 200 || field(body, "measured") != false || len(field(body, "apps").([]any)) != 0 {
		t.Errorf("without Longhorn: %d %v", code, body)
	}
}

// The room for files as the API tells it, and an admin's own limit
// (E-642).
func TestFileRoom(t *testing.T) {
	const gb = int64(1) << 30
	status := `{"diskSize":1073741824000,"diskFree":966367641600,"machine":"m1","volume":-1,"buckets":{"app-notes-abc123":2147483648,"app-wiki-abc123":1073741824}}`
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.FilesConfig}, Data: map[string]string{cell.FilesStatusKey: status}}
	h := newHarness(t, installed("notes", "oidc"), cm,
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-notes"}},
		longhornVolume("pvc-a", "app-notes", "data", gb, 1))
	code, body := h.do("GET", "/v0/storage", "viewer", nil)
	if code != 200 || field(body, "files", "limit") != float64(500*gb) || field(body, "files", "used") != float64(3*gb) || field(body, "files", "own") != false ||
		field(nth(field(body, "apps"), 0), "files") != float64(3*gb) || field(nth(field(body, "files", "apps"), 0), "app") != "notes" {
		t.Errorf("storage: %d %v", code, body)
	}
	for role, want := range map[string]int{"viewer": 403, "agent": 403} {
		if code, _ := h.do("PUT", "/v0/storage/files", role, map[string]any{"limit": 100 * gb}); code != want {
			t.Errorf("%s sets it: %d", role, code)
		}
	}
	for _, n := range []int64{1, 900 * gb} {
		if code, body := h.do("PUT", "/v0/storage/files", "admin", map[string]any{"limit": n}); code != 400 {
			t.Errorf("limit %d: %d %v", n, code, body)
		}
	}
	if code, body := h.do("PUT", "/v0/storage/files", "admin", map[string]any{"limit": 600 * gb}); code != 200 || field(body, "limit") != float64(600*gb) || field(body, "own") != true {
		t.Errorf("an own limit: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/storage/files", "admin", map[string]any{"limit": 0}); code != 200 || field(body, "limit") != float64(500*gb) || field(body, "own") != false {
		t.Errorf("back to the rule: %d %v", code, body)
	}
}
