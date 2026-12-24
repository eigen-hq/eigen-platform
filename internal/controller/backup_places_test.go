package controller

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A place is checked like a target and kept without touching the target;
// after a backup the target's folder is mirrored there, again after the
// next backup, and a removed place stops (E-565).
func TestBackupPlace(t *testing.T) {
	ctx := context.Background()
	conf := cell.TargetRequest{Type: "s3", Endpoint: "https://fsn1.your-objectstorage.com", Region: "fsn1", Bucket: "bkt", AccessKey: "AKID", SecretKey: "tsecret"}.Conf()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "prefix": []byte("cell.test"), "rclone.conf": []byte(conf), "root": []byte("bkt/cell.test")}}
	request := func(uid string, data map[string]string) *corev1.Secret {
		d := map[string][]byte{"requester": []byte("ann"), "requestedAt": []byte("2026-12-14T10:00:00Z")}
		for k, v := range data {
			d[k] = []byte(v)
		}
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetRequest, UID: types.UID(uid)}, Data: d}
	}
	place := map[string]string{"type": "s3", "endpoint": "https://hel1.your-objectstorage.com", "region": "hel1", "bucket": "copies",
		"accessKey": "PKID", "secretKey": "psecret", "place": "helsinki", "title": "Second provider"}
	backup := func(name string, done time.Time) *cellv1.Backup {
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.BackupSpec{App: "notes"}}
		b.Status.Phase, b.Status.CompletedAt = cellv1.RunCompleted, &metav1.Time{Time: done}
		return b
	}
	now := time.Date(2026, 12, 14, 10, 0, 30, 0, time.UTC)
	c := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithStatusSubresource(&cellv1.Backup{}).
		WithObjects(target, request("req-1", place), backup("notes-1", now.Add(-7*time.Hour))).Build()
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return now }}
	step := func() cell.BackupTarget {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
		var cm corev1.ConfigMap
		if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: cell.BackupTargetStatus}, &cm); err != nil {
			t.Fatal(err)
		}
		raw := cm.Data[cell.BackupTargetStatusKey]
		if strings.Contains(raw, "psecret") || strings.Contains(raw, "tsecret") {
			t.Fatalf("the status holds a secret key: %s", raw)
		}
		var s cell.BackupTarget
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	job := func() *batchv1.Job {
		t.Helper()
		var j batchv1.Job
		if err := c.Get(ctx, system(placeJobName("helsinki")), &j); err != nil {
			t.Fatal(err)
		}
		return &j
	}

	s := step()
	if s.Check != nil || s.PlaceCheck == nil || s.PlaceCheck.State != cell.CheckRunning || s.PlaceCheck.Place != "helsinki" || s.PlaceCheck.Target != "https://hel1.your-objectstorage.com/copies/cell.test" {
		t.Fatalf("checking: %+v %+v", s.Check, s.PlaceCheck)
	}
	finishCheck(t, c, true, "")
	if s = step(); s.PlaceCheck.State != cell.CheckPassed || s.Check != nil || len(s.Places) != 1 {
		t.Fatalf("passed: %+v %+v %+v", s.Check, s.PlaceCheck, s.Places)
	}
	p := s.Places[0]
	if p.Name != "helsinki" || p.Title != "Second provider" || p.Bucket != "copies" || p.Root != "copies/cell.test" || p.AccessKey != "PKID" || p.By != "ann" || p.Local {
		t.Errorf("place: %+v", p)
	}
	var got corev1.Secret
	if err := c.Get(ctx, client.ObjectKeyFromObject(target), &got); err != nil || string(got.Data["rclone.conf"]) != conf {
		t.Errorf("a place changed the target: %v %q", err, got.Data["rclone.conf"])
	}
	if err := c.Get(ctx, system(cell.BackupPlaces), &got); err != nil || !strings.Contains(string(got.Data["helsinki.conf"]), "secret_access_key = psecret") {
		t.Errorf("place not kept: %v %q", err, got.Data)
	}
	if err := c.Get(ctx, system(cell.BackupTargetRequest), &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Errorf("request left behind: %v", err)
	}

	// The first copy starts on the next look, as a backup has ended.
	s = step()
	j := job()
	env := map[string]string{}
	for _, e := range j.Spec.Template.Spec.Containers[0].Env {
		env[e.Name] = e.Value
	}
	if env["ROOT"] != "bkt/cell.test" || env["PLACE_ROOT"] != "copies/cell.test" || env["REMOVED"] != "copies/cell.test.removed" || env["DAY"] != "2026-12-14" || env["CUT"] != "2026-11-14" {
		t.Errorf("env: %v", env)
	}
	if c := s.Places[0].Copy; c == nil || c.State != cell.CopyRunning || !c.Started.Equal(now) {
		t.Fatalf("copying: %+v", c)
	}
	finishJob(t, c, placeJobName("helsinki"), true, `{"count":12,"bytes":4096}`)
	s = step()
	if c := s.Places[0].Copy; c.State != cell.CopyDone || c.Bytes != 4096 || !c.Current || c.Holds == nil || !c.Holds.Equal(now) {
		t.Fatalf("copied: %+v", c)
	}
	// Nothing new: no second run.
	if s = step(); s.Places[0].Copy.State != cell.CopyDone || job().Labels[labelRun] != strconv.FormatInt(now.UnixMilli(), 10) {
		t.Errorf("ran again without a new backup: %+v", s.Places[0].Copy)
	}

	// A newer backup: the place is behind, then copies again.
	now = now.Add(time.Hour)
	if err := c.Create(ctx, backup("notes-2", now.Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	if s = step(); s.Places[0].Copy.Current {
		t.Errorf("still current after a new backup: %+v", s.Places[0].Copy)
	}
	step()
	if s = step(); s.Places[0].Copy.State != cell.CopyRunning || !s.Places[0].Copy.Started.Equal(now) || s.Places[0].Copy.Bytes != 4096 {
		t.Fatalf("second copy: %+v", s.Places[0].Copy)
	}
	finishJob(t, c, placeJobName("helsinki"), false, "2026/12/14 11:00:05 ERROR : Failed to sync: AccessDenied for PKID\n")
	if s = step(); s.Places[0].Copy.State != cell.CopyFailed || s.Places[0].Copy.Message != cell.StorageCause("Failed to sync: AccessDenied for ***") || s.Places[0].Copy.Copied == nil {
		t.Errorf("failed: %+v", s.Places[0].Copy)
	}

	// The target itself is no place.
	same := map[string]string{"type": "s3", "endpoint": "https://fsn1.your-objectstorage.com", "bucket": "bkt", "accessKey": "AKID", "secretKey": "tsecret", "place": "again"}
	if err := c.Create(ctx, request("req-2", same)); err != nil {
		t.Fatal(err)
	}
	if s = step(); s.PlaceCheck.State != cell.CheckFailed || !strings.Contains(s.PlaceCheck.Message, "Your backups are already there") || len(s.Places) != 1 {
		t.Errorf("the target as a place: %+v %d", s.PlaceCheck, len(s.Places))
	}
	step()

	// Removed: the place and its run go.
	if err := c.Create(ctx, request("req-3", map[string]string{"place": "helsinki", "remove": "true"})); err != nil {
		t.Fatal(err)
	}
	step()
	if s = step(); len(s.Places) != 0 || s.PlaceCheck.State != cell.CheckFailed {
		t.Errorf("removed: %+v %+v", s.Places, s.PlaceCheck)
	}
	if err := c.Get(ctx, system(placeJobName("helsinki")), &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Errorf("run left behind: %v", err)
	}
}

func TestPlaceDue(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { x := now.Add(d); return &x }
	newest := now.Add(-time.Hour)
	for name, tc := range map[string]struct {
		c    *cell.PlaceCopy
		want bool
	}{
		"never":           {nil, true},
		"running":         {&cell.PlaceCopy{State: cell.CopyRunning, Started: now.Add(-3 * time.Hour)}, false},
		"behind":          {&cell.PlaceCopy{State: cell.CopyDone, Started: now.Add(-2 * time.Hour)}, true},
		"current":         {&cell.PlaceCopy{State: cell.CopyDone, Started: now.Add(-30 * time.Minute)}, false},
		"failed just now": {&cell.PlaceCopy{State: cell.CopyFailed, Started: now.Add(-40 * time.Minute), Ended: at(-30 * time.Minute)}, false},
		"failed long ago": {&cell.PlaceCopy{State: cell.CopyFailed, Started: now.Add(-2 * time.Hour), Ended: at(-time.Hour)}, true},
	} {
		if got := placeDue(tc.c, newest, now); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// A copy that starts in the same second as the newest backup ended holds
// it: no backup ran while it started.
func TestPlaceCurrentSameSecond(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	conf := cell.TargetRequest{Type: "s3", Endpoint: "https://fsn1.your-objectstorage.com", Bucket: "bkt", AccessKey: "AKID", SecretKey: "tsecret"}.Conf()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "rclone.conf": []byte(conf), "root": []byte("bkt/cell.test")}}
	meta, _ := json.Marshal(cell.BackupPlace{Root: "copies/cell.test"})
	places := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupPlaces},
		Data: map[string][]byte{"nas.conf": []byte(conf), "nas.json": meta}}
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "notes-1"}, Spec: cellv1.BackupSpec{App: "notes"}}
	b.Status.Phase, b.Status.CompletedAt = cellv1.RunCompleted, &metav1.Time{Time: now}
	c := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(target, places, b).Build()
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return now }}
	step := func() *cell.PlaceCopy {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
		var cm corev1.ConfigMap
		if err := c.Get(ctx, system(cell.BackupTargetStatus), &cm); err != nil {
			t.Fatal(err)
		}
		var s cell.BackupTarget
		if err := json.Unmarshal([]byte(cm.Data[cell.BackupTargetStatusKey]), &s); err != nil || len(s.Places) != 1 {
			t.Fatalf("status: %v %+v", err, s.Places)
		}
		return s.Places[0].Copy
	}
	step()
	finishJob(t, c, placeJobName("nas"), true, `{"bytes":10}`)
	if cp := step(); cp.State != cell.CopyDone || !cp.Current {
		t.Errorf("copied in the backup's second: %+v", cp)
	}
}
