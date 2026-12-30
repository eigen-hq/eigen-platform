package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// A backup runs next to the app: a running pod that mounts one of the
// volumes fixes the node; waiting or finished pods and other volumes do not.
func TestClaimNode(t *testing.T) {
	pod := func(name, node, claim string, phase corev1.PodPhase) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "app-notes"},
			Spec: corev1.PodSpec{NodeName: node, Volumes: []corev1.Volume{{Name: "v", VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: claim}}}}},
			Status: corev1.PodStatus{Phase: phase}}
	}
	// The backup waiting on n4 for the volume the app has on n2 is listed first.
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(
		pod("a-backup", "n4", "data", corev1.PodPending), pod("done", "n1", "data", corev1.PodSucceeded),
		pod("other", "n3", "cache", corev1.PodRunning), pod("app", "n2", "data", corev1.PodRunning)).Build()
	node, err := claimNode(context.Background(), c, "app-notes", []string{"data"})
	if err != nil || node != "n2" {
		t.Fatalf("node %q %v", node, err)
	}
	var spec corev1.PodSpec
	onNode(&spec, node)
	if terms := spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms; terms[0].MatchFields[0].Values[0] != "n2" {
		t.Errorf("affinity %+v", terms)
	}
	if node, err := claimNode(context.Background(), c, "app-notes", []string{"logs"}); err != nil || node != "" {
		t.Errorf("unmounted claim: %q %v", node, err)
	}
}

// A backup Job kept on node A, or on no node, is made again for node B once
// the volumes are attached there, but only while none of its pods started,
// and only once the old one and its pods are gone.
func TestStaleJob(t *testing.T) {
	ctx := context.Background()
	job := func(name, node string) *batchv1.Job {
		j := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "app-notes", UID: types.UID(name + "-uid")}}
		onNode(&j.Spec.Template.Spec, node)
		return j
	}
	pod := func(job string, phase corev1.PodPhase) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: job + "-pod", Namespace: "app-notes",
			Labels: map[string]string{"batch.kubernetes.io/controller-uid": job + "-uid"}}, Status: corev1.PodStatus{Phase: phase}}
	}
	propagation := map[string]metav1.DeletionPropagation{}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(
		job("on-a", "a"), pod("on-a", corev1.PodPending), job("old", ""), pod("old", corev1.PodPending),
		job("running", "a"), pod("running", corev1.PodRunning), job("on-b", "b"), pod("on-b", corev1.PodPending)).
		WithInterceptorFuncs(interceptor.Funcs{Delete: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
			var do client.DeleteOptions
			do.ApplyOptions(opts)
			if do.PropagationPolicy != nil {
				propagation[o.GetName()] = *do.PropagationPolicy
			}
			return c.Delete(ctx, o, opts...)
		}}).Build()
	// Without a Reader, as the manager in the app tests runs it.
	r := &BackupReconciler{Client: c}
	for name, want := range map[string]bool{"on-a": true, "old": true, "running": false, "on-b": false} {
		var j batchv1.Job
		if err := c.Get(ctx, types.NamespacedName{Namespace: "app-notes", Name: name}, &j); err != nil {
			t.Fatal(err)
		}
		stale, err := r.staleJob(ctx, &j, "b")
		gone := apierrors.IsNotFound(c.Get(ctx, types.NamespacedName{Namespace: "app-notes", Name: name}, &batchv1.Job{}))
		if err != nil || stale != want || gone != want || (want && propagation[name] != metav1.DeletePropagationForeground) {
			t.Errorf("%s: stale %v, deleted %v (%s), %v; want %v", name, stale, gone, propagation[name], err, want)
		}
	}
	// Still being deleted, its pod started meanwhile: no new one yet.
	deleting := job("deleting", "a")
	deleting.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	if stale, err := r.staleJob(ctx, deleting, "a"); err != nil || !stale {
		t.Errorf("job being deleted: %v %v", stale, err)
	}
	if stale, err := r.staleJob(ctx, job("free", "a"), ""); err != nil || stale {
		t.Errorf("volumes not attached: %v %v", stale, err)
	}
	if got := job("pinned", "b"); pinnedNode(&got.Spec.Template.Spec) != "b" || pinnedNode(&corev1.PodSpec{}) != "" {
		t.Errorf("pinnedNode")
	}
}

// An admin's target is checked by a Job and used only once the Job could
// write to it; a failed check leaves the target as it was. The status
// tells both, without a secret.
func TestBackupTargetCheck(t *testing.T) {
	ctx := context.Background()
	request := func(uid, secretKey string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetRequest, UID: types.UID(uid)},
			Data: map[string][]byte{"endpoint": []byte("https://fsn1.your-objectstorage.com"), "region": []byte("fsn1"), "bucket": []byte("bkt"),
				"accessKey": []byte("AKID"), "secretKey": []byte(secretKey), "requester": []byte("ann"), "requestedAt": []byte("2026-11-25T10:00:00.5Z")}}
	}
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "prefix": []byte("cell.test"), "rclone.conf": nil, "root": nil}}
	gateway := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: backupGateway}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, gateway, request("req-1", "s3cr3t")).Build()
	now := time.Date(2026, 11, 25, 10, 0, 30, 0, time.UTC)
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return now }}
	answered := "" // the request the status answers; the installer tells its own result by it
	step := func() cell.BackupTarget {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
		var cm corev1.ConfigMap
		if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: cell.BackupTargetStatus}, &cm); err != nil {
			t.Fatal(err)
		}
		answered = cm.Data[cell.BackupTargetStatusRequestKey]
		raw := cm.Data[cell.BackupTargetStatusKey]
		if strings.Contains(raw, "s3cr3t") || strings.Contains(raw, "wrong") {
			t.Fatalf("the status holds a secret key: %s", raw)
		}
		var s cell.BackupTarget
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	finish := func(ok bool, message string) {
		t.Helper()
		finishCheck(t, c, ok, message)
	}

	s := step()
	if s.Configured || s.Check == nil || s.Check.State != cell.CheckRunning || s.Check.By != "ann" ||
		!s.Check.At.Equal(time.Date(2026, 11, 25, 10, 0, 0, 5e8, time.UTC)) || s.Check.Target != "https://fsn1.your-objectstorage.com/bkt/cell.test" {
		t.Fatalf("checking: %+v %+v", s, s.Check)
	}
	finish(true, "")
	// The target is switched, but the check holds the gateway's lock until
	// the gateway runs it.
	if s = step(); s.Check.State != cell.CheckRunning || !strings.Contains(s.Check.Message, "restarts") || !s.Configured {
		t.Fatalf("restarting: %+v %+v", s, s.Check)
	}
	rollOut(t, c)
	s = step()
	if !s.Configured || s.Kind != "s3" || s.Bucket != "bkt" || s.Region != "fsn1" || s.AccessKey != "AKID" || s.Check.State != cell.CheckPassed || !s.Check.At.Equal(now) {
		t.Fatalf("passed: %+v %+v", s, s.Check)
	}
	if answered != "req-1" {
		t.Errorf("passed answers %q", answered)
	}
	var got corev1.Secret
	if err := c.Get(ctx, client.ObjectKeyFromObject(target), &got); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got.Data["rclone.conf"]), "\nsecret_access_key = s3cr3t\n") || string(got.Data["root"]) != "bkt/cell.test" ||
		string(got.Data["password"]) != "pw" || string(got.Data["gatewayKey"]) != "gk" {
		t.Errorf("target: %q", got.Data)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(gateway), gateway); err != nil || gateway.Spec.Template.Annotations[annotationTarget] == "" {
		t.Errorf("gateway not restarted: %v %v", err, gateway.Spec.Template.Annotations)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: cell.BackupTargetRequest}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Errorf("request left behind: %v", err)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: checkJobName}, &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Errorf("job left behind: %v", err)
	}

	// Right after, the cache may still hold the request: that starts no
	// second check.
	stale := request("req-1", "s3cr3t")
	cached := interceptor.NewClient(c, interceptor.Funcs{Get: func(ctx context.Context, w client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if key.Name == cell.BackupTargetRequest {
			stale.DeepCopyInto(o.(*corev1.Secret))
			return nil
		}
		return w.Get(ctx, key, o, opts...)
	}})
	r.Client = cached
	if s := step(); s.Check.State != cell.CheckPassed {
		t.Errorf("stale cache: %+v", s.Check)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: checkJobName}, &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Errorf("stale cache started a job: %v", err)
	}
	r.Client = c

	// A wrong key: the check fails with rclone's reason, the target stays.
	if err := c.Create(ctx, request("req-2", "wrong")); err != nil {
		t.Fatal(err)
	}
	step()
	finish(false, "2026/11/25 10:00:05 NOTICE: Config file not found\n2026/11/25 10:00:06 CRITICAL: Failed to rcat: InvalidAccessKeyId: AKID wrong is unknown\n")
	s = step()
	if s.Check.State != cell.CheckFailed || !strings.HasPrefix(s.Check.Message, "It does not accept the access key") || !strings.HasSuffix(s.Check.Message, " Details: Failed to rcat: InvalidAccessKeyId: *** *** is unknown") || !s.Configured {
		t.Fatalf("failed: %+v %+v", s, s.Check)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(target), &got); err != nil || !strings.Contains(string(got.Data["rclone.conf"]), "s3cr3t") {
		t.Errorf("a failed check changed the target: %v %q", err, got.Data["rclone.conf"])
	}
	// Another reconcile keeps the result.
	if s = step(); s.Check.State != cell.CheckFailed || answered != "req-2" {
		t.Errorf("result lost: %+v %q", s.Check, answered)
	}
	// A check whose request went away ends instead of running forever.
	if err := c.Create(ctx, request("req-3", "s3cr3t")); err != nil {
		t.Fatal(err)
	}
	step()
	if err := c.Delete(ctx, request("req-3", "")); err != nil {
		t.Fatal(err)
	}
	if s = step(); s.Check.State != cell.CheckFailed || !strings.Contains(s.Check.Message, "stopped halfway") || answered != "req-3" {
		t.Errorf("orphaned check: %+v %q", s.Check, answered)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: checkJobName}, &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Errorf("orphaned check's job left behind: %v", err)
	}

	// Plain http only on a private network, asked for on purpose (E-68):
	// whoever wrote the request, a refused one starts no Job.
	plain := func(uid, endpoint, private string) *corev1.Secret {
		q := request(uid, "s3cr3t")
		q.Data["endpoint"], q.Data["privateNetwork"] = []byte(endpoint), []byte(private)
		return q
	}
	for i, q := range []*corev1.Secret{plain("req-4", "http://10.0.0.5:9000", ""), plain("req-5", "http://minio.lan:9000", "true")} {
		if err := c.Create(ctx, q); err != nil {
			t.Fatal(err)
		}
		if s = step(); s.Check.State != cell.CheckFailed || !strings.Contains(s.Check.Message, "http") {
			t.Errorf("plain http %d: %+v", i, s.Check)
		}
		if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: checkJobName}, &batchv1.Job{}); !apierrors.IsNotFound(err) {
			t.Errorf("plain http %d started a check: %v", i, err)
		}
	}
	// A bucket that deletes by itself is no place for backups, however well it
	// takes them (E-1064).
	r.Rule = func(_ context.Context, conf, root string) *s3.Rule {
		if !strings.Contains(conf, "s3cr3t") || root != "bkt/cell.test" {
			t.Errorf("asked for the rules of %q", root)
		}
		return &s3.Rule{Days: 30}
	}
	if err := c.Create(ctx, request("req-rule", "s3cr3t")); err != nil {
		t.Fatal(err)
	}
	step()
	finish(true, "")
	if s = step(); s.Check.State != cell.CheckFailed || !strings.HasPrefix(s.Check.Message, "This bucket deletes every file 30 days after it was written, by a rule of its own. ") || answered != "req-rule" {
		t.Errorf("a bucket that deletes: %+v", s.Check)
	}
	r.Rule = nil
	if err := c.Create(ctx, plain("req-6", "http://10.0.0.5:9000", "true")); err != nil {
		t.Fatal(err)
	}
	if s = step(); s.Check.State != cell.CheckRunning {
		t.Errorf("private http: %+v", s.Check)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: checkJobName}, &batchv1.Job{}); err != nil {
		t.Errorf("private http started no check: %v", err)
	}
}

// The target in use is checked again every hour, and within minutes
// after a failed check; the result tells why, without a secret (E-262).
func TestBackupTargetRecheck(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3\naccess_key_id = AKID\nsecret_access_key = s3cr3t"), "root": []byte("bkt/cell.test")}}
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	// A restore the outage broke halfway: tried again once a check passed.
	down := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "wren-restore"}, Spec: cellv1.RestoreSpec{App: "wren", Backup: "old"},
		Status: cellv1.RestoreStatus{Phase: cellv1.RunFailed, Step: stepDatabase, CompletedAt: ptr(metav1.NewTime(now))}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wren"}}, down).Build()
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return now }}
	step := func() (*cell.BackupCheck, time.Duration) {
		t.Helper()
		res, err := r.Reconcile(ctx, ctrl.Request{})
		if err != nil {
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
		return s.Recheck, res.RequeueAfter
	}
	jobs := func() int {
		var list batchv1.JobList
		if err := c.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		return len(list.Items)
	}

	if rc, after := step(); rc != nil || after != 5*time.Second || jobs() != 1 {
		t.Fatalf("first recheck: %+v %v %d jobs", rc, after, jobs())
	}
	var job batchv1.Job
	if err := c.Get(ctx, system(recheckJobName), &job); err != nil || job.Spec.Template.Spec.Volumes[0].Secret.SecretName != cell.BackupTargetSecret {
		t.Fatalf("recheck job: %v %+v", err, job.Spec.Template.Spec.Volumes)
	}
	finishJob(t, c, recheckJobName, false, "2026/12/05 10:00:05 CRITICAL: Failed to rcat: AccessDenied for AKID\n")
	rc, after := step()
	if rc == nil || rc.State != cell.CheckFailed || rc.Message != cell.StorageCause("Failed to rcat: AccessDenied for ***") || rc.Target != cell.DescribeBackupTarget(target.Data).Where ||
		rc.By != "the cell" || after != recheckAgain || jobs() != 0 {
		t.Fatalf("failed recheck: %+v %v %d jobs", rc, after, jobs())
	}
	// Not due yet: nothing runs, the failure stays.
	now = now.Add(5 * time.Minute)
	if rc, after = step(); rc.State != cell.CheckFailed || after != 5*time.Minute || jobs() != 0 {
		t.Fatalf("waiting: %+v %v", rc, after)
	}
	// Due again: while it runs, the failure stays.
	now = now.Add(6 * time.Minute)
	if rc, _ = step(); rc.State != cell.CheckFailed || jobs() != 1 {
		t.Fatalf("again: %+v %d jobs", rc, jobs())
	}
	again := client.ObjectKey{Name: "wren-restore-again-1"}
	if err := c.Get(ctx, again, &cellv1.Restore{}); !apierrors.IsNotFound(err) {
		t.Errorf("restored again while the target is away: %v", err)
	}
	finishJob(t, c, recheckJobName, true, "")
	if s := confSecrets("[target]\ntype = smb\npass = " + cell.Obscure("hunter2")); !slices.Contains(s, "hunter2") {
		t.Errorf("secrets of the conf: %q", s)
	}
	if rc, after = step(); rc.State != cell.CheckPassed || !rc.At.Equal(now) || after != recheckAgain || jobs() != 0 {
		t.Fatalf("passed: %+v %v", rc, after)
	}
	if err := c.Get(ctx, again, &cellv1.Restore{}); err != nil {
		t.Errorf("not restored again: %v", err)
	}
	// It has an hour now, unless a database waits for it (E-1050).
	now = now.Add(20 * time.Minute)
	if rc, after = step(); after != recheckAgain || jobs() != 0 {
		t.Fatalf("20 minutes after it passed: %+v %v %d jobs", rc, after, jobs())
	}
	if err := c.Create(ctx, pausedDatabase("app-wiki", now)); err != nil {
		t.Fatal(err)
	}
	if step(); jobs() != 1 {
		t.Fatal("a database paused, and the target is not checked")
	}
	finishJob(t, c, recheckJobName, true, "")
	now = now.Add(time.Minute)
	r.Rule = func(context.Context, string, string) *s3.Rule { return &s3.Rule{} }
	if rc, _ = step(); rc.State != cell.CheckPassed || rc.Deletes != "deletes every file at once" {
		t.Errorf("a rule somebody set later: %+v", rc)
	}
	now = now.Add(20 * time.Minute)
	if rc, _ = step(); rc.State != cell.CheckPassed || jobs() != 0 {
		t.Errorf("checked again though it passed since the pause: %+v, %d jobs", rc, jobs())
	}
}

// A cell whose folder another one took over makes no more backups there and
// says why (E-1785); once it holds the folder again, it goes on. Each time the
// gateway starts anew, as it keeps what it opened before.
func TestAnotherCellHoldsTheFolder(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3"), "root": []byte("bkt/cell.test"), "gatewayKey": []byte("gk")}}
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target,
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: backupGateway}}).Build()
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return now }}
	var last *cell.BackupCheck
	look := func(says string) (cell.BackupCheck, string) {
		t.Helper()
		now = now.Add(2 * time.Hour)
		if _, _, err := r.recheck(ctx, target, last); err != nil {
			t.Fatal(err)
		}
		var job batchv1.Job
		if err := c.Get(ctx, system(recheckJobName), &job); err != nil {
			t.Fatal(err)
		}
		env := map[string]string{}
		for _, e := range job.Spec.Template.Spec.Containers[0].Env {
			env[e.Name] = e.Value
		}
		h := sha256.Sum256([]byte("holder:gk"))
		if mark := hex.EncodeToString(h[:])[:16]; env["MARK"] != mark || env["OBJECT"] != "."+recheckJobName+"-"+mark || (env["TAKE"] != "") != (target.Annotations[annotationTakes] != "") {
			t.Fatalf("the hourly look takes the folder unasked, or by another mark than the gateway's: %v", env)
		}
		finishJob(t, c, recheckJobName, true, says)
		var err error
		if last, _, err = r.recheck(ctx, target, last); err != nil {
			t.Fatal(err)
		}
		var gw appsv1.Deployment
		if err := c.Get(ctx, system(backupGateway), &gw); err != nil {
			t.Fatal(err)
		}
		return *last, gw.Spec.Template.Annotations[annotationFolder]
	}
	if ch, gw := look(""); ch.State != cell.CheckPassed || gw != "" {
		t.Errorf("its own folder: %+v, gateway %q", ch, gw)
	}
	ch, other := look("held 2026-12-05T11:30:00Z\n")
	if ch.State != cell.CheckFailed || !strings.Contains(ch.Message, "since 2026-12-05 11:30 UTC") || !strings.HasPrefix(other, folderOthers) {
		t.Errorf("another cell's: %+v, gateway %q", ch, other)
	}
	if ch, gw := look(""); ch.State != cell.CheckPassed || gw == "" || gw == other {
		t.Errorf("its own again: %+v, gateway %q, before %q", ch, gw, other)
	}
	// Where the installer could not take the folder, the next look does, once.
	if _, other = look("held 2026-12-05T11:30:00Z\n"); !strings.HasPrefix(other, folderOthers) {
		t.Fatalf("gateway %q", other)
	}
	last.State = cell.CheckPassed
	target.Annotations = map[string]string{annotationTakes: "true"}
	if err := c.Update(ctx, target); err != nil {
		t.Fatal(err)
	}
	if ch, gw := look(folderTook + "\n"); ch.State != cell.CheckPassed || strings.HasPrefix(gw, folderOthers) || target.Annotations[annotationTakes] != "" {
		t.Errorf("taken for the installer: %+v, gateway %q, %v", ch, gw, target.Annotations)
	}
}

// Who sets the target again on the cell that only reads takes the folder back:
// it is in use once the gateway writes again (E-1785).
func TestTheSameTargetAgainTakesTheFolder(t *testing.T) {
	ctx := context.Background()
	q := cell.TargetRequest{Type: "s3", Endpoint: "https://s3.example.com", Region: "eu", Bucket: "bkt", AccessKey: "AKID", SecretKey: "s3cr3t"}
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "prefix": []byte("acme"), "rclone.conf": []byte(q.Conf()), "root": []byte("bkt/acme")}}
	req := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetRequest, UID: "req-1"},
		Data: map[string][]byte{"requester": []byte("ann"), "requestedAt": []byte("2026-12-30T10:00:00Z"), "endpoint": []byte(q.Endpoint), "region": []byte(q.Region), "bucket": []byte(q.Bucket), "accessKey": []byte(q.AccessKey), "secretKey": []byte(q.SecretKey)}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, req,
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: backupGateway}}).Build()
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return time.Date(2026, 12, 30, 10, 0, 30, 0, time.UTC) }}
	step := func() *cell.BackupCheck {
		t.Helper()
		ch, _, err := r.check(ctx, target, req)
		if err != nil {
			t.Fatal(err)
		}
		return ch
	}
	step()
	finishCheck(t, c, true, folderTook+"\n")
	for range 2 {
		if ch := step(); ch.State != cell.CheckRunning {
			t.Fatalf("in use before the gateway writes again: %+v", ch)
		}
	}
	rollOut(t, c)
	if ch := step(); ch.State != cell.CheckPassed {
		t.Errorf("after the gateway started anew: %+v", ch)
	}
}

// The archive to go on from is the one written to last: a cell that took its
// folder back goes on with an older one than the cell in between (E-1785).
func TestLastWrittenArchive(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 5, h, 0, 0, 0, time.UTC) }
	old, between := "crypt-20260101t000000", "crypt-20261201t000000"
	objs := []s3.Object{{Key: old + "/base/1/backup.info", Changed: at(1)}, {Key: between + "/base/2/backup.info", Changed: at(5)}, {Key: old + "/wals/9.gz", Changed: at(9)}}
	if got := lastWritten([]string{between, old}, objs); got[0] != old {
		t.Errorf("goes on from %v", got)
	}
	if got := lastWritten([]string{old, between}, nil); got[0] != between {
		t.Errorf("without times, from %v", got)
	}
}

// An app that a restore left stopped halfway, with the target away for the
// rollback too, gets its way back again after each check of the target that
// passed since, a few times (E-1051). An app somebody works on, one that
// runs and a copy get none, and a try that finds the data back leaves it.
func TestBringBack(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	var objs []client.Object
	restore := func(app, name, backup string, phase cellv1.RunPhase, step string, end time.Time) {
		objs = append(objs, &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.RestoreSpec{App: app, Backup: backup, Change: "up"},
			Status: cellv1.RestoreStatus{Phase: phase, Step: step, CompletedAt: ptr(metav1.NewTime(end))}})
	}
	for _, name := range []string{"wren", "busy", "fine", "copy"} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}}
		restore(name, name+"-restore", "old", cellv1.RunFailed, stepDatabase, at)
		switch name {
		case "busy":
			app.Annotations = map[string]string{lockKey: "change/other"}
		case "fine":
			restore(name, name+"-rollback", name+"-pre", cellv1.RunCompleted, stepStart, at.Add(time.Minute))
		case "copy":
			app.Spec.CopyOf = &cellv1.CopyOf{}
		}
		objs = append(objs, app)
	}
	restore("wren", "wren-rollback", "wren-pre", cellv1.RunFailed, stepLookup, at.Add(time.Minute))
	// Somebody's own try, of a backup the target does not have.
	objs = append(objs, &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "wren-typo"}, Spec: cellv1.RestoreSpec{App: "wren", Backup: "gone"},
		Status: cellv1.RestoreStatus{Phase: cellv1.RunFailed, Step: stepLookup, CompletedAt: ptr(metav1.NewTime(at.Add(2 * time.Minute)))}})
	c := fakeClient(objs...)
	r := &BackupTargetReconciler{Client: c}
	again := func(passed time.Time) (names []string) {
		t.Helper()
		if err := r.bringBack(ctx, passed); err != nil {
			t.Fatal(err)
		}
		var all cellv1.RestoreList
		if err := c.List(ctx, &all); err != nil {
			t.Fatal(err)
		}
		for _, rs := range all.Items {
			if rs.Labels[labelAgain] == "" {
				continue
			}
			if names = append(names, rs.Name); rs.Spec.App != "wren" || rs.Spec.Backup != "wren-pre" || rs.Spec.Change != "" {
				t.Errorf("tries %+v", rs.Spec)
			}
			if rs.Status.Phase == "" {
				rs.Status.Phase, rs.Status.Step, rs.Status.CompletedAt = cellv1.RunFailed, stepVolumes, ptr(metav1.NewTime(passed.Add(time.Minute)))
				if err := c.Status().Update(ctx, &rs); err != nil {
					t.Fatal(err)
				}
			}
		}
		return names
	}
	if got := again(at); len(got) != 0 {
		t.Fatalf("tried after a check from before the failure: %v", got)
	}
	for i := 1; i <= againMost+1; i++ {
		// The operator may look twice at one check.
		passed := at.Add(time.Duration(i) * time.Hour)
		again(passed)
		if got := again(passed); len(got) != min(i, againMost) {
			t.Fatalf("after check %d: %v", i, got)
		}
	}

	rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "fine-restore-again-1", Labels: map[string]string{labelAgain: "1"}}, Spec: cellv1.RestoreSpec{App: "fine"}}
	fine := &cellv1.App{}
	if err := errors.Join(c.Create(ctx, rs), c.Get(ctx, client.ObjectKey{Name: "fine"}, fine)); err != nil {
		t.Fatal(err)
	}
	fine.Spec.Needs.Bucket = true
	fine.Status.Conditions = []metav1.Condition{{Type: condWorkload}}
	p := &restorePass{RestoreReconciler: &RestoreReconciler{Client: c}, rs: rs, app: fine, holder: "Restore/" + rs.Name, noBackup: true}
	if _, err := p.begin(ctx); err != nil || rs.Status.Phase != cellv1.RunCompleted || rs.Status.Step != "" {
		t.Errorf("a try over data that is back: %+v %v", rs.Status, err)
	}
}

// The check Job reads the target's conf and SSH files from the request
// secret, holds no secret itself, and leaves its failure where the
// operator can read it.
func TestCheckJob(t *testing.T) {
	job := checkJob(checkJobName, cell.BackupTargetRequest, "rclone:test", `bkt/cell.test`)
	spec := job.Spec.Template.Spec
	ctr := spec.Containers[0]
	if *job.Spec.BackoffLimit != 0 || job.Spec.ActiveDeadlineSeconds == nil || ctr.TerminationMessagePolicy != corev1.TerminationMessageFallbackToLogsOnError ||
		ctr.Command[0] != "sh" || strings.Contains(ctr.Command[2], "bk/") {
		t.Errorf("job: %+v", job.Spec)
	}
	for _, e := range ctr.Env {
		if e.ValueFrom != nil || (e.Name == "RCLONE_CONFIG" && e.Value != "/target/rclone.conf") {
			t.Errorf("env %s: %+v", e.Name, e)
		}
	}
	files := map[string]string{}
	for _, v := range spec.Volumes {
		if v.Secret == nil || v.Secret.SecretName != cell.BackupTargetRequest || *v.Secret.DefaultMode != 0o400 || *v.Secret.Optional != (v.Name == "ssh") {
			t.Errorf("volume %+v", v)
			continue
		}
		for _, m := range ctr.VolumeMounts {
			if m.Name != v.Name || !m.ReadOnly {
				continue
			}
			for _, it := range v.Secret.Items {
				files[it.Key] = m.MountPath + "/" + it.Path
			}
		}
	}
	if len(files) != 3 || files["rclone.conf"] != "/target/rclone.conf" || files["knownHosts"] != cell.KnownHostsFile || files["privateKey"] != cell.SSHKeyFile {
		t.Errorf("files: %v", files)
	}
	// Only a check of a new place holds the backup key, which tells another
	// cell's backups from the cell's (E-1784).
	lookForOthers(job, false)
	spec = job.Spec.Template.Spec
	if own := spec.Volumes[2]; own.Secret.SecretName != cell.BackupTargetSecret || len(own.Secret.Items) != 1 || own.Secret.Items[0].Key != "password" || *own.Secret.DefaultMode != 0o400 ||
		spec.Containers[0].VolumeMounts[2].MountPath != "/own" || !spec.Containers[0].VolumeMounts[2].ReadOnly {
		t.Errorf("the key: %+v %+v", spec.Volumes, spec.Containers[0].VolumeMounts)
	}
	// A copy takes its folder over whole, so there it looks for anything.
	place := checkJob(checkJobName, "s", "img", "bkt/x")
	lookForOthers(place, true)
	if e := place.Spec.Template.Spec.Containers[0].Env; e[len(e)-1].Name != "COPY" {
		t.Errorf("a place is looked into as a target: %+v", e)
	}
	// A bucket of the cell's own is made first (E-1327), where the store has regions in the one asked for.
	makeBucket(job, cell.TargetRequest{Bucket: "bkt", Region: "fsn1"})
	env := map[string]string{}
	for _, e := range job.Spec.Template.Spec.Containers[0].Env {
		env[e.Name] = e.Value
	}
	if env["MAKE"] != "bkt" || env["RCLONE_CONFIG_TARGET_LOCATION_CONSTRAINT"] != "fsn1" || !strings.Contains(ctr.Command[2], `rclone mkdir "target:$MAKE"`) {
		t.Errorf("makes no bucket: %v", env)
	}
	failed := &batchv1.Job{Status: batchv1.JobStatus{Conditions: []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonDeadlineExceeded}}}}
	if m := checkMessage(failed, ""); !strings.HasPrefix(m, "It does not answer.") {
		t.Errorf("deadline: %q", m)
	}
}

// A passed check waits with the switch while a backup runs: that backup
// would write half to each target.
func TestBackupTargetSwitchWaitsForRuns(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "prefix": []byte("cell.test"), "rclone.conf": []byte("[old]\n")}}
	req := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetRequest, UID: "req-1"},
		Data: map[string][]byte{"endpoint": []byte("https://s3.test"), "region": []byte("us-east-1"), "bucket": []byte("bkt"),
			"accessKey": []byte("AKID"), "secretKey": []byte("sk"), "requester": []byte("ann"), "requestedAt": []byte("2026-11-25T10:00:00Z")}}
	running := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "notes-1"}, Spec: cellv1.BackupSpec{App: "notes", Keep: true},
		Status: cellv1.BackupStatus{Phase: cellv1.RunRunning}}
	gateway := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: backupGateway}}
	notes := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}}
	notes.Spec.Needs.Volumes = []cellv1.Volume{{Name: "data"}}
	plain := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "plain"}}
	lock := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: gatewayLock}, Data: map[string]string{lockUsers: `["backup/notes-1"]`}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, req, running, gateway, notes, plain, lock).WithStatusSubresource(&cellv1.Backup{}).Build()
	now := time.Date(2026, 11, 25, 10, 5, 0, 0, time.UTC)
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test", Now: func() time.Time { return now }}
	reconcileStatus := func() cell.BackupCheck {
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
		return *s.Check
	}
	reconcileStatus() // creates the job
	var job batchv1.Job
	if err := c.Get(ctx, system(checkJobName), &job); err != nil {
		t.Fatal(err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := c.Status().Update(ctx, &job); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "check",
		Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}}}}}); err != nil {
		t.Fatal(err)
	}

	if ch := reconcileStatus(); ch.State != cell.CheckRunning || !strings.Contains(ch.Message, "backup notes-1") {
		t.Fatalf("while a backup runs: %+v", ch)
	}
	// New runs wait for the switch, for an hour: then a run that lasts holds up
	// the switch alone (E-1243).
	if why, err := acquireGateway(ctx, c, c, "backup/later"); err != nil || why != waitingForSwitch {
		t.Fatalf("a new run: %q %v", why, err)
	}
	now = now.Add(switchWithin)
	for range 2 {
		if ch := reconcileStatus(); ch.State != cell.CheckRunning || !strings.Contains(ch.Message, "backup notes-1") {
			t.Fatalf("while a backup runs for long: %+v", ch)
		}
		if why, err := acquireGateway(ctx, c, c, "backup/later"); err != nil || why != "" {
			t.Fatalf("a new run after an hour: %q %v", why, err)
		}
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(target), target); err != nil || string(target.Data["rclone.conf"]) != "[old]\n" {
		t.Fatalf("switched while a backup runs: %v %q", err, target.Data["rclone.conf"])
	}
	running.Status.Phase = cellv1.RunCompleted
	if err := c.Status().Update(ctx, running); err != nil {
		t.Fatal(err)
	}
	if ch := reconcileStatus(); ch.State != cell.CheckRunning || !strings.Contains(ch.Message, "restarts") {
		t.Fatalf("after the backup: %+v", ch)
	}
	rollOut(t, c)
	if ch := reconcileStatus(); ch.State != cell.CheckPassed {
		t.Fatalf("after the restart: %+v", ch)
	}
	// The new target restores only once each app has a backup there.
	var backups cellv1.BackupList
	if err := c.List(ctx, &backups); err != nil {
		t.Fatal(err)
	}
	var first []string
	for _, b := range backups.Items {
		if b.Spec.Reason == "first backup to the new backup target" {
			first = append(first, b.Name)
		}
	}
	if len(first) != 1 || first[0] != "notes-target-req-1" {
		t.Fatalf("first backups at the new target: %v", first)
	}
	// The backups before stay on the former target, a keep with them
	// (E-403); those at the new one do not.
	for _, b := range backups.Items {
		if former := b.Labels[cellv1.LabelFormerTarget] == "true"; former != (b.Name == "notes-1") {
			t.Errorf("%s: former target %v", b.Name, former)
		}
	}
}

// A backup that still waits when its app goes is forgotten: the change that
// removes the app made one, and a failed one is a false alarm (story C3).
func TestBackupThatWaitsGoesWithItsApp(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "rclone.conf": []byte("[target]\ntype = local\n")}}
	going := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill", DeletionTimestamp: &metav1.Time{Time: time.Now()}, Finalizers: []string{"held"}}}
	waiting := func(name, app string) *cellv1.Backup {
		return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name, Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: app}, Status: cellv1.BackupStatus{Phase: cellv1.RunPending}}
	}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, going, waiting("quill-1", "quill"), waiting("gone-1", "gone")).WithStatusSubresource(&cellv1.Backup{}).Build()
	r := &BackupReconciler{Client: c, Reader: c}
	for _, name := range []string{"quill-1", "gone-1"} {
		for range 2 {
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: name}}); err != nil {
				t.Fatal(err)
			}
		}
		var b cellv1.Backup
		if err := c.Get(ctx, client.ObjectKey{Name: name}, &b); !apierrors.IsNotFound(err) {
			t.Errorf("%s stays: %v %s %q", name, err, b.Status.Phase, b.Status.Message)
		}
	}
}

// A backup does not start while the target switches, holds the gateway's
// lock while it runs and lets go when it ends.
func TestBackupWaitsForTargetSwitch(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "rclone.conf": []byte("[target]\ntype = local\n")}}
	lock := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: gatewayLock}, Data: map[string]string{lockSwitching: "req-1"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill"}}
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "quill-1", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "quill"}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, lock, app, b).WithStatusSubresource(&cellv1.Backup{}).Build()
	r := &BackupReconciler{Client: c, Reader: c}
	phase := func() (cellv1.RunPhase, string) {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)}); err != nil {
			t.Fatal(err)
		}
		var got cellv1.Backup
		if err := c.Get(ctx, client.ObjectKeyFromObject(b), &got); err != nil {
			t.Fatal(err)
		}
		return got.Status.Phase, got.Status.Message
	}
	if p, m := phase(); p != cellv1.RunPending || m != waitingForSwitch || users(t, c) != "[]" {
		t.Errorf("while switching: %s %q, users %s", p, m, users(t, c))
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(lock), lock); err != nil {
		t.Fatal(err)
	}
	lock.Data[lockSwitching] = ""
	if err := c.Update(ctx, lock); err != nil {
		t.Fatal(err)
	}
	if p, _ := phase(); p != cellv1.RunRunning || users(t, c) != `["backup/quill-1"]` {
		t.Errorf("after the switch: %s, users %s", p, users(t, c))
	}
	var got cellv1.Backup
	if err := c.Get(ctx, client.ObjectKeyFromObject(b), &got); err != nil {
		t.Fatal(err)
	}
	got.Status.Phase = cellv1.RunCompleted
	if err := c.Status().Update(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if phase(); users(t, c) != "[]" {
		t.Errorf("ended backup still listed: %s", users(t, c))
	}
}

// A change holds the gateway's lock from its start: it does not start
// while the target switches.
func TestChangeWaitsForTargetSwitch(t *testing.T) {
	ctx := context.Background()
	lock := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: gatewayLock}, Data: map[string]string{lockSwitching: "req-1"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quill"}}
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "quill-up", Finalizers: []string{changeFinalizer}},
		Spec: cellv1.ChangeRequestSpec{App: "quill", Action: actionUpdate}}
	c := fakeClient(lock, app, cr)
	r := &ChangeReconciler{Client: c, Reader: c}
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cr)}); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil || cr.Status.Phase != cellv1.RunPending || cr.Status.Message != waitingForSwitch {
		t.Errorf("change while switching: %v %s %q", err, cr.Status.Phase, cr.Status.Message)
	}
}

// The switch waits for every listed user that still runs, drops the ones
// left behind, holds the lock until the gateway restarted, then opens it.
func TestSwitchWaitsForEveryUser(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "prefix": []byte("cell.test")}}
	req := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetRequest, UID: "req-9"},
		Data: map[string][]byte{"endpoint": []byte("https://s3.test"), "bucket": []byte("bkt"), "accessKey": []byte("AKID"), "secretKey": []byte("sk"),
			"requester": []byte("ann"), "requestedAt": []byte("2026-11-25T10:00:00Z")}}
	lock := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: gatewayLock},
		Data: map[string]string{lockUsers: `["backup/b","backup/gone","change/cr","restore/done","restore/rs"]`}}
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b"}, Status: cellv1.BackupStatus{Phase: cellv1.RunRunning}}
	rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "rs"}, Status: cellv1.RestoreStatus{Phase: cellv1.RunPending}}
	done := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "done"}, Status: cellv1.RestoreStatus{Phase: cellv1.RunCompleted}}
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "cr"}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning}}
	gateway := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: backupGateway}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, req, lock, b, rs, done, cr, gateway).
		WithStatusSubresource(&cellv1.Backup{}, &cellv1.Restore{}, &cellv1.ChangeRequest{}).Build()
	r := &BackupTargetReconciler{Client: c, Reader: c, RcloneImage: "rclone:test",
		Now: func() time.Time { return time.Date(2026, 11, 25, 10, 5, 0, 0, time.UTC) }}
	step := func() {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
	}
	step()
	passJob(t, c)
	step()
	// The switch closes the lock at once and waits for the runs inside.
	if got := users(t, c); got != `["backup/b","change/cr","restore/rs"]` || switching(t, c) != "req-9" {
		t.Fatalf("users while they run: %s, switching %q", got, switching(t, c))
	}
	if why, err := acquireGateway(ctx, c, c, "backup/late"); err != nil || why != waitingForSwitch {
		t.Errorf("a run started while the switch waits: %q %v", why, err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(target), target); err != nil || len(target.Data["rclone.conf"]) != 0 {
		t.Fatalf("switched while users run: %v", err)
	}
	b.Status.Phase, rs.Status.Phase, cr.Status.Phase = cellv1.RunCompleted, cellv1.RunFailed, cellv1.RunRolledBack
	for _, o := range []client.Object{b, rs, cr} {
		if err := c.Status().Update(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	step()
	if switching(t, c) != "req-9" {
		t.Fatalf("switch did not take the lock: %q", switching(t, c))
	}
	if why, err := acquireGateway(ctx, c, c, "backup/new"); err != nil || why != waitingForSwitch {
		t.Errorf("a run acquired during the switch: %q %v", why, err)
	}
	step() // the gateway has not restarted yet
	if switching(t, c) != "req-9" {
		t.Fatalf("lock opened before the restart")
	}
	rollOut(t, c)
	step()
	if switching(t, c) != "" || users(t, c) != "[]" {
		t.Errorf("lock after the switch: %q %s", switching(t, c), users(t, c))
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(target), target); err != nil || !strings.Contains(string(target.Data["rclone.conf"]), "endpoint = https://s3.test") {
		t.Errorf("target not switched: %v", err)
	}
}

// Of two sides writing the lock from the same read, one gets a conflict
// and retries; a switching left by a request that is gone is cleared.
func TestGatewayLockConflictsAndStaleSwitch(t *testing.T) {
	ctx := context.Background()
	c := fake.NewClientBuilder().WithScheme(newScheme()).Build()
	a, err := readLock(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := readLock(ctx, c)
	a.users = []string{"backup/a"}
	if err := a.write(ctx, c); err != nil {
		t.Fatal(err)
	}
	b.switching = "req-1"
	if err := b.write(ctx, c); !apierrors.IsAlreadyExists(err) {
		t.Errorf("second create: %v", err)
	}
	old, _ := readLock(ctx, c)
	stale := old.cm.DeepCopy()
	if why, err := acquireGateway(ctx, c, c, "restore/r"); err != nil || why != "" {
		t.Fatal(why, err)
	}
	old.switching = "req-1"
	if err := old.write(ctx, c); !apierrors.IsConflict(err) {
		t.Errorf("switch from a stale read: %v", err)
	}
	staleReader := interceptor.NewClient(c, interceptor.Funcs{Get: func(ctx context.Context, w client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if key.Name == gatewayLock {
			stale.DeepCopyInto(o.(*corev1.ConfigMap))
			return nil
		}
		return w.Get(ctx, key, o, opts...)
	}})
	if _, err := acquireGateway(ctx, c, staleReader, "change/x"); !apierrors.IsConflict(err) {
		t.Errorf("acquire from a stale read: %v", err)
	}
	if got := users(t, c); got != `["backup/a","restore/r"]` {
		t.Errorf("users: %s", got)
	}

	// A switch whose request went away.
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret}, Data: map[string][]byte{"password": []byte("pw")}}
	if err := c.Create(ctx, target); err != nil {
		t.Fatal(err)
	}
	cur, _ := readLock(ctx, c)
	cur.switching = "gone"
	if err := cur.write(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, err := (&BackupTargetReconciler{Client: c, Reader: c}).Reconcile(ctx, ctrl.Request{}); err != nil {
		t.Fatal(err)
	}
	if switching(t, c) != "" || users(t, c) != `["backup/a","restore/r"]` {
		t.Errorf("stale switch kept: %q %s", switching(t, c), users(t, c))
	}
}

func readLockData(t *testing.T, c client.Client) map[string]string {
	t.Helper()
	var cm corev1.ConfigMap
	if err := c.Get(context.Background(), system(gatewayLock), &cm); err != nil && !apierrors.IsNotFound(err) {
		t.Fatal(err)
	}
	return cm.Data
}

func users(t *testing.T, c client.Client) string {
	t.Helper()
	if u := readLockData(t, c)[lockUsers]; u != "" {
		return u
	}
	return "[]"
}

func switching(t *testing.T, c client.Client) string {
	t.Helper()
	return readLockData(t, c)[lockSwitching]
}

// passJob lets the check Job pass, as the Job controller and kubelet would.
func passJob(t *testing.T, c client.Client) {
	t.Helper()
	ctx := context.Background()
	var job batchv1.Job
	if err := c.Get(ctx, system(checkJobName), &job); err != nil {
		t.Fatal(err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := c.Status().Update(ctx, &job); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "check-" + job.Name,
		Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{}}}}}}); err != nil {
		t.Fatal(err)
	}
}

// finishCheck ends the check Job as the Job controller and kubelet would.
func finishCheck(t *testing.T, c client.Client, ok bool, message string) {
	t.Helper()
	finishJob(t, c, checkJobName, ok, message)
}

func finishJob(t *testing.T, c client.Client, name string, ok bool, message string) {
	t.Helper()
	ctx := context.Background()
	var job batchv1.Job
	if err := c.Get(ctx, system(name), &job); err != nil {
		t.Fatal(err)
	}
	cond, code := batchv1.JobComplete, int32(0)
	if !ok {
		cond, code = batchv1.JobFailed, 1
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: cond, Status: corev1.ConditionTrue}}
	if err := c.Status().Update(ctx, &job); err != nil {
		t.Fatal(err)
	}
	// The fake client collects no garbage: the earlier Job's pod goes by hand.
	_ = c.Delete(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "check"}})
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "check",
		Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "rclone",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Message: message}}}}}}
	if err := c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
}

// rollOut finishes the gateway's rollout, as the Deployment controller would.
func rollOut(t *testing.T, c client.Client) {
	t.Helper()
	ctx := context.Background()
	var gw appsv1.Deployment
	if err := c.Get(ctx, system(backupGateway), &gw); err != nil {
		t.Fatal(err)
	}
	gw.Status = appsv1.DeploymentStatus{ObservedGeneration: gw.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
	if err := c.Status().Update(ctx, &gw); err != nil {
		t.Fatal(err)
	}
}

// A switch that closed the lock while a change holds it lets that change's
// own backup and rollback in, else each would wait for the other forever;
// also for a change whose name is too long for a label.
func TestSwitchAdmitsRunsOfHoldingChange(t *testing.T) {
	ctx := context.Background()
	long := "update-notes-" + strings.Repeat("x", 70)
	lock := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: gatewayLock},
		Data: map[string]string{lockUsers: `["change/` + long + `"]`, lockSwitching: "req-1"}}
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: long}, Spec: cellv1.ChangeRequestSpec{App: "notes"}}
	cr.Status.Backup, cr.Status.Restore = "cr-pre", "cr-back"
	other := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "other"}, Spec: cellv1.ChangeRequestSpec{App: "notes"}}
	other.Status.Backup = "other-pre"
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(lock, cr, other).
		WithStatusSubresource(&cellv1.ChangeRequest{}).Build()
	for _, tc := range []struct{ user, want string }{
		{"backup/other-pre", waitingForSwitch}, // its change is not inside
		{"backup/cr-x", waitingForSwitch},      // no change's own
		{"restore/cr-pre", waitingForSwitch},   // the backup's name, as a restore
		{"backup/cr-pre", ""},
		{"restore/cr-back", ""},
	} {
		if why, err := acquireGateway(ctx, c, c, tc.user); err != nil || why != tc.want {
			t.Errorf("%s: %q %v, want %q", tc.user, why, err, tc.want)
		}
	}
	if got := users(t, c); got != `["backup/cr-pre","change/`+long+`","restore/cr-back"]` {
		t.Errorf("users: %s", got)
	}
}

// A personal app keeps no backups: a new target backs up the company's
// apps only, and a backup asked for anyway fails instead of waiting for an
// archive that never comes (E-189).
func TestPersonalAppsKeepNoBackups(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "rclone.conf": []byte("[target]\ntype = local\n")}}
	data := cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data"}}}
	company := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: data}}
	personal := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "memo"}, Spec: cellv1.AppSpec{Owner: "ada", Needs: data}}
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "memo-1", Finalizers: []string{backupFinalizer}}, Spec: cellv1.BackupSpec{App: "memo"}}
	c := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(target, company, personal, b).WithStatusSubresource(&cellv1.Backup{}).Build()
	if err := (&BackupTargetReconciler{Client: c}).backUpAll(ctx, "req-1"); err != nil {
		t.Fatal(err)
	}
	var list cellv1.BackupList
	if err := c.List(ctx, &list); err != nil {
		t.Fatal(err)
	}
	for _, got := range list.Items {
		if got.Spec.App == "memo" && got.Name != "memo-1" {
			t.Errorf("a new target backs up personal app memo: %s", got.Name)
		}
	}
	if len(list.Items) != 2 {
		t.Errorf("backups after a new target: %d, want wiki's and memo-1", len(list.Items))
	}
	r := &BackupReconciler{Client: c, Reader: c}
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(b)}); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(b), b); err != nil {
		t.Fatal(err)
	}
	if b.Status.Phase != cellv1.RunFailed {
		t.Errorf("backup of a personal app: %s %q", b.Status.Phase, b.Status.Message)
	}
}
