package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// What the cell built itself lies in the backup target too, and a lost cell's
// comes back into the registry before its app does (E-1863).
func TestProgramsKept(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	board := []byte(`{"schemaVersion":2}`)
	built := func(name, digest string) *cellv1.App {
		return &cellv1.App{TypeMeta: metav1.TypeMeta{APIVersion: cellv1.GroupVersion.String(), Kind: "App"}, ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Version: "1", Digests: map[string]cellv1.Digest{"1": cellv1.Digest(digest)},
			Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: cell.AppRegistry + "/apps/" + name}}}}
	}
	lost := built("lost", oci.Digest([]byte("lost")))
	manifest, err := cell.AppManifest(lost)
	if err != nil {
		t.Fatal(err)
	}
	found, _ := json.Marshal(cell.FoundBackups{Apps: []cell.FoundApp{{Name: "lost", Manifest: string(manifest)}}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/apps/board/manifests/"+oci.Digest(board) {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(board)
	}))
	defer srv.Close()
	c := fakeClient(targetSecret(), built("board", oci.Digest(board)),
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "ghcr.io/x/wiki"}}}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.FoundBackupsMap}, Data: map[string]string{cell.FoundKey: string(found)}})
	k := &ProgramsKeeper{Client: c, Reader: c, Registry: &oci.Registry{URL: srv.URL}, ResticImage: "restic:test", SourceImage: "platform:test", Now: func() time.Time { return now }}
	pass := func() {
		t.Helper()
		if err := k.step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	job := func() *batchv1.Job {
		t.Helper()
		var j batchv1.Job
		if err := c.Get(ctx, system(programsJob), &j); err != nil {
			t.Fatal(err)
		}
		return &j
	}
	end := func(j *batchv1.Job, said string) {
		t.Helper()
		j.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
		if err := c.Status().Update(ctx, j); err != nil {
			t.Fatal(err)
		}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "p-" + j.Labels[cellv1.LabelApp], Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(j.UID)}},
			Status: corev1.PodStatus{Phase: corev1.PodSucceeded, ContainerStatuses: []corev1.ContainerStatus{{State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: said}}}}}}
		if err := c.Create(ctx, pod); err != nil {
			t.Fatal(err)
		}
		pass()
		if err := c.Delete(ctx, pod); err != nil {
			t.Fatal(err)
		}
	}
	read := func(a *cellv1.App) (cell.Program, bool) {
		var cm corev1.ConfigMap
		if err := c.Get(ctx, system(cell.ProgramsMap), &cm); err != nil {
			t.Fatal(err)
		}
		return cell.ReadProgram(cm.Data, a)
	}

	pass() // notes the target
	pass()
	j := job()
	if s := j.Spec.Template.Spec; j.Labels[cellv1.LabelApp] != "board" || s.InitContainers[0].Name != "keep" || !slices.Contains(s.InitContainers[0].Command, "apps/board@"+oci.Digest(board)) || s.Containers[0].Name != "restic" {
		t.Fatalf("what runs here is saved first: %+v", j)
	}
	end(j, "")
	if p, ok := read(built("board", oci.Digest(board))); !ok || !p.Kept {
		t.Fatalf("board: %+v %v", p, ok)
	}
	// Another version of it is not kept yet.
	if _, ok := read(built("board", oci.Digest([]byte("next")))); ok {
		t.Error("the copy of one version stands for another")
	}
	pass()
	j = job()
	if s := j.Spec.Template.Spec; j.Labels[cellv1.LabelApp] != "lost" || s.InitContainers[0].Name != "restic" || s.Containers[0].Name != "put" {
		t.Fatalf("the lost cell's comes back: %+v", j)
	}
	end(j, "none")
	if p, ok := read(lost); !ok || p.Kept || !strings.Contains(p.Error, "does not hold") {
		t.Fatalf("lost: %+v %v", p, ok)
	}
	pass()
	if err := c.Get(ctx, system(programsJob), &batchv1.Job{}); err == nil {
		t.Error("it goes on although nothing changed")
	}
	now = now.Add(time.Hour)
	pass()
	end(job(), `{"digest":"x"}`)
	if p, _ := read(lost); !p.Kept {
		t.Errorf("lost, tried again: %+v", p)
	}
	// Another place for backups holds none of them.
	s := targetSecret()
	if err := c.Get(ctx, system(cell.BackupTargetSecret), s); err != nil {
		t.Fatal(err)
	}
	s.Data["rclone.conf"] = append(s.Data["rclone.conf"], '\n')
	if err := c.Update(ctx, s); err != nil {
		t.Fatal(err)
	}
	pass()
	if _, ok := read(lost); ok {
		t.Error("the copies count for the new place")
	}
}
