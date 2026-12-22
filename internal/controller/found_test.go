package controller

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The finder's Job prints each app's backups and the manifest its newest
// holds; the operator turns that into the list a new cell shows, newest
// first, and says in plain words why a lost cell's backups do not open
// (E-522).
func TestReadFound(t *testing.T) {
	manifest := "apiVersion: cell.internal/v1alpha1\nkind: App\nmetadata:\n  name: notes\nspec:\n  title: Notes\n"
	log := strings.Join([]string{
		"app notes",
		`snapshots [{"id":"a1","time":"2026-12-10T02:00:05Z","tags":["backup=notes-20261210-020000","keys=recorded"],"summary":{"total_bytes_processed":2048}},` +
			`{"id":"a2","time":"2026-12-11T02:00:05Z","tags":["backup=notes-20261211-020000","keys=recorded","db-backup=b1","bucket=20261211t020000z"],"summary":{"total_bytes_processed":4096}}]`,
		"manifest " + base64.StdEncoding.EncodeToString([]byte(manifest)),
		"app ledger",
		"error Fatal: wrong password or no key found",
		"app empty",
		"error Fatal: repository does not exist: unable to open config file",
		"end",
	}, "\n")
	apps, err := readFound([]byte(log))
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 {
		t.Fatalf("apps %+v", apps)
	}
	n := apps[0]
	if n.Name != "notes" || n.Title != "Notes" || n.Manifest != manifest || len(n.Backups) != 2 {
		t.Fatalf("notes %+v", n)
	}
	if b := n.Backups[0]; b.Name != "notes-20261211-020000" || b.Bytes != 4096 || !b.Keys || !b.Database || !b.Bucket {
		t.Errorf("newest %+v", b)
	}
	if l := apps[1]; l.Name != "ledger" || !strings.Contains(l.Error, "CELL_BACKUP_PASSWORD") {
		t.Errorf("ledger %+v", l)
	}
	if _, err := readFound([]byte("app notes\nsnapshots []\n")); err == nil {
		t.Error("a list cut off read as whole")
	}
}

// A look starts a Job for the apps whose folders hold backups and that do
// not run here, and its log becomes the list.
func TestBackupFinder(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	c := fakeClient(k8s.Scheme(), targetSecret(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}})
	logs := "app ledger\nsnapshots []\nend\n"
	f := &BackupFinder{Client: c, Reader: c, ResticImage: "restic:test", Now: func() time.Time { return now },
		Logs: func(context.Context, string, string, string, bool, int64) ([]byte, error) { return []byte(logs), nil }}
	job := findBackupsJob("restic:test", []string{"ledger", "wiki"})
	if env := job.Spec.Template.Spec.Containers[0].Env; env[0].Value != "ledger wiki" || env[1].Value != gatewayURL {
		t.Errorf("env %v", env)
	}
	// Without a reachable gateway the look says why and keeps nothing.
	if err := f.step(ctx); err != nil {
		t.Fatal(err)
	}
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.FoundBackupsMap}, &cm); err != nil {
		t.Fatal(err)
	}
	var found cell.FoundBackups
	if err := json.Unmarshal([]byte(cm.Data[cell.FoundKey]), &found); err != nil || !strings.Contains(found.Error, "could not be read") {
		t.Fatalf("found %+v %v", found, err)
	}
	// A Job that ended: its log is the list, and it goes.
	if err := c.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := c.Status().Update(ctx, job); err != nil {
		t.Fatal(err)
	}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "find-1", Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}}}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	logs = "app ledger\nsnapshots [{\"id\":\"x\",\"time\":\"2026-12-11T02:00:00Z\",\"tags\":[\"backup=ledger-1\",\"keys=recorded\"]}]\nend\n"
	if err := f.step(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.FoundBackupsMap}, &cm); err != nil {
		t.Fatal(err)
	}
	found = cell.FoundBackups{}
	if err := json.Unmarshal([]byte(cm.Data[cell.FoundKey]), &found); err != nil || found.Error != "" || len(found.Apps) != 1 || found.Apps[0].Backups[0].Name != "ledger-1" {
		t.Fatalf("found %+v %v", found, err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(job), &batchv1.Job{}); err == nil {
		t.Error("the Job stayed")
	}
}
