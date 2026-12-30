package controller

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A cell never writes among another cell's backups, which its key does not
// open (E-1784): where the folder it is sent to holds some, it takes one of its
// own beside it, for the target and for a copy elsewhere, and says so.
func TestBackupsBesideAnotherCells(t *testing.T) {
	ctx := context.Background()
	const named = "old/acme"
	own, err := cell.BackupFolder(named, "pw")
	if err != nil || own != named+"-"+own[len(own)-6:] {
		t.Fatalf("own folder: %q %v", own, err)
	}
	conf := cell.TargetRequest{Type: "s3", Endpoint: "https://fsn1.your-objectstorage.com", Region: "fsn1", Bucket: "bkt", AccessKey: "AKID", SecretKey: "s3cr3t"}.Conf()
	for _, tc := range []struct {
		name, place string
		data        map[string]string
	}{
		{"object storage", "", map[string]string{"endpoint": "https://hel1.your-objectstorage.com", "region": "hel1", "bucket": "new", "accessKey": "NEW", "secretKey": "n3w"}},
		{"a storage box", "", map[string]string{"type": "sftp", "host": "box.example", "user": "u1", "password": "b0x", "knownHosts": "box.example ssh-ed25519 AAAA"}},
		{"set once more after a move, no folder named", "", map[string]string{"endpoint": "https://fsn1.your-objectstorage.com", "region": "fsn1", "bucket": "bkt", "accessKey": "NEW", "secretKey": "n3w", "prefix": ""}},
		{"a copy elsewhere", "helsinki", map[string]string{"endpoint": "https://hel1.your-objectstorage.com", "region": "hel1", "bucket": "copies", "accessKey": "NEW", "secretKey": "n3w", "place": "helsinki"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
				Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "prefix": []byte("first"), "rclone.conf": []byte(conf), "root": []byte("bkt/first")}}
			req := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetRequest, UID: types.UID("req-1")},
				Data: map[string][]byte{"requester": []byte("ann"), "requestedAt": []byte("2026-12-30T10:00:00Z"), "prefix": []byte("old/acme")}}
			for k, v := range tc.data {
				req.Data[k] = []byte(v)
			}
			had := "bkt/first"
			if len(req.Data["prefix"]) == 0 {
				had = "bkt/" + named
				target.Data["prefix"], target.Data["root"] = []byte(named), []byte(had)
			}
			c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, req,
				&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: backupGateway}}).Build()
			r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return time.Date(2026, 12, 30, 10, 0, 30, 0, time.UTC) }}
			step := func() cell.BackupCheck {
				t.Helper()
				if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
					t.Fatal(err)
				}
				var cm corev1.ConfigMap
				if err := c.Get(ctx, system(cell.BackupTargetStatus), &cm); err != nil {
					t.Fatal(err)
				}
				var s cell.BackupTarget
				if err := json.Unmarshal([]byte(cm.Data[cell.BackupTargetStatusKey]), &s); err != nil {
					t.Fatal(err)
				}
				if tc.place != "" {
					return *s.PlaceCheck
				}
				return *s.Check
			}
			root := func() string {
				t.Helper()
				var j batchv1.Job
				if err := c.Get(ctx, system(checkJobName), &j); err != nil {
					t.Fatal(err)
				}
				for _, e := range j.Spec.Template.Spec.Containers[0].Env {
					if e.Name == "ROOT" {
						return e.Value
					}
				}
				return ""
			}
			step()
			if got := root(); !strings.HasSuffix(got, "old/acme") {
				t.Fatalf("looks first at %q", got)
			}
			finishCheck(t, c, true, folderTaken+"\n")
			for range 3 { // the Job of the folder it was sent to goes, one for its own comes
				if ch := step(); ch.State != cell.CheckRunning {
					t.Fatalf("another cell's folder: %+v", ch)
				}
			}
			if got := root(); !strings.HasSuffix(got, own) {
				t.Fatalf("looks then at %q, want %s", got, own)
			}
			var kept corev1.Secret
			if err := c.Get(ctx, system(cell.BackupTargetSecret), &kept); err != nil || string(kept.Data["root"]) != had {
				t.Fatalf("switched before its own folder passed: %q %v", kept.Data["root"], err)
			}
			finishCheck(t, c, true, "")
			ch := step()
			if tc.place == "" {
				for range 3 { // the gateway restarts, once, with the folder that passed
					if ch = step(); ch.State != cell.CheckRunning || !strings.HasSuffix(ch.Target, own) {
						t.Fatalf("while the gateway restarts: %+v", ch)
					}
				}
				rollOut(t, c)
				ch = step()
			}
			want := "The folder " + named + " is in use already. What is in it stays as it is, and this cell uses " + own + "."
			if ch.State != cell.CheckPassed || !strings.HasSuffix(ch.Target, own) || ch.Message != want {
				t.Errorf("done: %+v, want %q", ch, want)
			}
			if tc.place != "" {
				if err := c.Get(ctx, system(cell.BackupPlaces), &kept); err != nil || !strings.Contains(string(kept.Data[placeKey(tc.place, "json")]), own) {
					t.Errorf("the place: %q %v", kept.Data, err)
				}
				return
			}
			if err := c.Get(ctx, system(cell.BackupTargetSecret), &kept); err != nil || !strings.HasSuffix(string(kept.Data["root"]), own) || string(kept.Data["prefix"]) != own {
				t.Errorf("the target: root %q, prefix %q, %v", kept.Data["root"], kept.Data["prefix"], err)
			}
		})
	}
}

// A cell without a folder in its settings takes one named after its domain and
// its key, never the domain alone (E-1784).
func TestFirstBackupFolder(t *testing.T) {
	ctx := context.Background()
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "acme.example"}}).Build()
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test"}
	req := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetRequest, UID: "req-1"},
		Data: map[string][]byte{"endpoint": []byte("https://s3.example.com"), "bucket": []byte("bkt"), "accessKey": []byte("AKID"), "secretKey": []byte("s3cr3t"), "requestedAt": []byte("2026-12-30T10:00:00Z")}}
	if err := c.Create(ctx, req); err != nil {
		t.Fatal(err)
	}
	ch, _, err := r.check(ctx, &corev1.Secret{Data: map[string][]byte{"password": []byte("cell-key-one")}}, req)
	if err != nil || ch.Target != "https://s3.example.com/bkt/acme.example-98a6ef" {
		t.Errorf("checks %+v, %v", ch, err)
	}
}
