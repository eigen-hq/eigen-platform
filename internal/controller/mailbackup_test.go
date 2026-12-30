package controller

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The mail server's nightly copy goes into the backup target each day an
// hour after the server wrote it, and an hour after an upload that failed
// (E-276); at night where the company is (E-426).
func TestMailBackup(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "rclone.conf": []byte("[target]\n")}}
	server := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMailApp}}
	c := fakeClient(target, server, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.SettingsBackup},
		Data: map[string]string{cell.SettingsFrom: cell.SettingsNone}})
	now := time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC)
	m := &MailBackup{Client: c, ResticImage: "restic", Now: func() time.Time { return now }}
	run := func() {
		t.Helper()
		if err := m.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	jobs := func() []batchv1.Job {
		t.Helper()
		var list batchv1.JobList
		if err := c.List(ctx, &list, client.InNamespace(cell.SystemNamespace)); err != nil {
			t.Fatal(err)
		}
		return list.Items
	}
	status := func() cell.MailBackup {
		t.Helper()
		var cm corev1.ConfigMap
		if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailBackupStatus}, &cm); err != nil {
			t.Fatal(err)
		}
		return cell.ReadMailBackup(cm.Data)
	}
	end := func(job *batchv1.Job, ok bool, msg string) {
		t.Helper()
		cond, code := batchv1.JobComplete, int32(0)
		if !ok {
			cond, code = batchv1.JobFailed, 1
		}
		job.Status.Conditions = []batchv1.JobCondition{{Type: cond, Status: corev1.ConditionTrue}}
		if err := c.Status().Update(ctx, job); err != nil {
			t.Fatal(err)
		}
		// The fake client gives Jobs no UID: one pod at a time.
		if err := c.DeleteAllOf(ctx, &corev1.Pod{}, client.InNamespace(cell.SystemNamespace)); err != nil {
			t.Fatal(err)
		}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: cell.SystemNamespace,
			Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "upload",
				State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Message: msg}}}}}}
		if err := c.Create(ctx, pod); err != nil {
			t.Fatal(err)
		}
	}

	// The first upload starts at once, finds no copy yet and waits for the
	// next day's.
	run() // there was no lost cell
	run()
	run()
	if js := jobs(); len(js) != 1 || js[0].Spec.Template.Spec.Volumes[0].PersistentVolumeClaim.ClaimName != "mail-store" {
		t.Fatalf("first: %+v", js)
	}
	var secret corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailBackupSecret}, &secret); err != nil ||
		string(secret.Data["AWS_SECRET_ACCESS_KEY"]) != (&backupTarget{GatewayKey: "gk"}).appSecret(mailBackupKey) {
		t.Fatalf("secret: %v %v", err, secret.Data)
	}
	end(&jobs()[0], true, "")
	run()
	if st := status(); st.Error != "" || !st.At.IsZero() || !st.Done.Equal(now) || len(jobs()) != 1 {
		t.Fatalf("no copy yet: %+v %d", st, len(jobs()))
	}

	// The next day after 03:30: the copy goes out.
	now = time.Date(2026, 12, 6, 3, 40, 0, 0, time.UTC)
	run()
	js := jobs()
	if len(js) != 2 {
		t.Fatalf("next day: %d jobs", len(js))
	}
	job := js[0]
	if job.Name == mailBackupJobName(time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC)) {
		job = js[1]
	}
	// The message names the copy, then the copies the target holds.
	end(&job, true, "backup-20261206T023000Z\nbackup-20261206T023000Z\nbackup-20261205T023000Z\n")
	run()
	if st := status(); st.Copy != "backup-20261206T023000Z" || !st.At.Equal(now) || st.Error != "" ||
		!slices.Equal(st.Copies, []string{"backup-20261206T023000Z", "backup-20261205T023000Z"}) {
		t.Fatalf("uploaded: %+v", st)
	}
	now = now.Add(20 * time.Hour)
	run()
	if len(jobs()) != 2 {
		t.Fatal("twice in a day")
	}

	// A failed upload is tried again an hour later; the error stays until
	// one works.
	now = time.Date(2026, 12, 7, 3, 35, 0, 0, time.UTC)
	run()
	failed := mailBackupJobName(now)
	var j batchv1.Job
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: failed}, &j); err != nil {
		t.Fatal(err)
	}
	end(&j, false, "s3: unreachable")
	run()
	if st := status(); st.Error == "" || st.Copy != "backup-20261206T023000Z" || len(st.Copies) != 2 {
		t.Fatalf("failed: %+v", st)
	}
	now = now.Add(30 * time.Minute)
	run()
	if len(jobs()) != 3 {
		t.Fatal("tried again too soon")
	}
	now = now.Add(31 * time.Minute)
	run()
	if len(jobs()) != 4 {
		t.Fatal("not tried again")
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailBackupJobName(now)}, &j); err != nil {
		t.Fatal(err)
	}
	// A copy that went up counts, also when the older ones there could not
	// be cleared: that is tried again within the hour (E-1051).
	end(&j, true, "backup-20261207T023000Z\nbackup-20261207T023000Z\ncleanup failed: exit 11: locked by PID 7\n")
	run()
	if st := status(); st.Copy != "backup-20261207T023000Z" || !st.At.Equal(now) || len(st.Copies) != 1 || !strings.HasSuffix(st.Error, " Details: exit 11: locked by PID 7") {
		t.Fatalf("not cleaned up: %+v", st)
	}
	now = now.Add(61 * time.Minute)
	run()
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailBackupJobName(now)}, &j); err != nil {
		t.Fatal(err)
	}
	end(&j, true, "backup-20261207T023000Z\n")
	run()

	// In New York the upload waits for 03:30 there, 08:30 UTC (E-426).
	if err := c.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates},
		Data: map[string]string{"timeZone": "America/New_York"}}); err != nil {
		t.Fatal(err)
	}
	now = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC) // 04:00 there: that night's copy is due
	run()
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailBackupJobName(now)}, &j); err != nil {
		t.Fatal(err)
	}
	end(&j, true, "backup-20261207T073000Z\n")
	run()
	now = time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)
	run()
	if len(jobs()) != 6 {
		t.Fatal("uploaded at 03:30 UTC, not 03:30 in New York")
	}
	now = time.Date(2026, 12, 8, 8, 40, 0, 0, time.UTC)
	run()
	if len(jobs()) != 7 {
		t.Fatal("not uploaded at 03:40 in New York")
	}

	// Once a week a part of the copies is read back; one that was damaged
	// again each night until it is whole (E-1051).
	var was cell.MailBackup
	for _, night := range []struct {
		days       int
		part, says string
		want       cell.MailBackup
	}{
		{0, "1/20", "\nread back: pack 9d contains 2 errors", cell.MailBackup{Damage: "pack 9d contains 2 errors"}},
		{1, "1/20", "\nread back: ok\n", cell.MailBackup{Part: 1}},
		{1, "", "", cell.MailBackup{Part: 1}},
		// The target went away meanwhile: neither whole nor damaged.
		{6, "2/20", "", cell.MailBackup{Part: 1}},
		{1, "2/20", "\nread back: ok\n", cell.MailBackup{Part: 2}},
	} {
		now, was = now.AddDate(0, 0, night.days), status()
		run()
		if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailBackupJobName(now)}, &j); err != nil {
			t.Fatal(err)
		}
		env := j.Spec.Template.Spec.Containers[0].Env
		if i := slices.IndexFunc(env, func(e corev1.EnvVar) bool { return e.Name == "PART" }); env[i].Value != night.part {
			t.Errorf("%s reads back %q, want %q", now, env[i].Value, night.part)
		}
		// The night after damage it is mended first (E-1064).
		if got := jobEnv(&j); (got["MEND"] == "1") != (night.want.Damage == "" && was.Damage != "") || got["READ"] != "--read-data-subset="+night.part {
			t.Errorf("%s: mends %q, reads %q", now, got["MEND"], got["READ"])
		}
		name := now.Format(cell.MailCopyName)
		end(&j, true, name+"\n"+name+night.says)
		run()
		if st := status(); st.Copy != name || st.Error != "" || st.Part != night.want.Part || st.Damage != night.want.Damage || (night.says != "") != st.Read.Equal(now) {
			t.Errorf("%s: %+v", now, st)
		}
	}
}

// The upload leaves only its copy on the mail server's volume, also when
// the target lets no older copy go: they would fill it night by night. A
// part read back is damaged only when restic says so, twice.
func TestMailBackupScript(t *testing.T) {
	const locked, copies = "{ echo locked >&2; exit 11; }", "backup-2\nbackup-20261207T023000Z\n"
	for _, c := range []struct{ forget, check, part, want string }{
		{"exit 0", "exit 1", "", copies},
		{locked, "exit 0", "3/20", copies + "cleanup failed: exit 11: locked\nread back: ok\n"},
		{"exit 0", "[ -e $0.once ] || { : > $0.once; echo 'Fatal: repository contains errors' >&2; exit 1; }", "3/20", copies + "read back: ok\n"},
		{"exit 0", "echo 'pack 9d is damaged\nFatal: repository contains errors' >&2; exit 1", "3/20", copies + "read back: pack 9d is damaged\nFatal: repository contains errors\n"},
		{"exit 0", "echo 'Fatal: unable to open config file' >&2; exit 1", "3/20", copies},
	} {
		dir := t.TempDir()
		for _, d := range []string{"data/backup/backup-1", "data/backup/backup-2", "tmp"} {
			if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		stub := "#!/bin/sh\ncase $1 in\nforget) " + c.forget + " ;;\ncheck) " + c.check + " ;;\nsnapshots) echo '[{\"paths\":[\"/data/backup/backup-20261207T023000Z\"]}]' ;;\nesac\n"
		if err := os.WriteFile(filepath.Join(dir, "restic"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("sh", "-c", strings.NewReplacer("/data/", dir+"/data/", "/tmp/", dir+"/tmp/", "/dev/termination-log", dir+"/out").Replace(mailBackupScript))
		cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "KEEP_DAYS=30", "KEEP_COPIES=3", "PART=" + c.part}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		left, _ := filepath.Glob(filepath.Join(dir, "data/backup/*"))
		out, _ := os.ReadFile(filepath.Join(dir, "out"))
		if len(left) != 1 || filepath.Base(left[0]) != "backup-2" || string(out) != c.want {
			t.Errorf("forget %q, check %q: on the volume %v, message %q", c.forget, c.check, left, out)
		}
	}
}

// A new cell takes a lost one's mailboxes before it uploads a copy of its own,
// which would be the newest then (E-1861).
func TestMailComesBack(t *testing.T) {
	ctx := context.Background()
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "rclone.conf": []byte("[target]\n")}}
	settings := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.SettingsBackup}}
	c := fakeClient(target, settings, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMailApp}})
	folders := []string{"wiki"}
	m := &MailBackup{Client: c, ResticImage: "restic", Now: func() time.Time { return time.Date(2026, 12, 5, 14, 0, 0, 0, time.UTC) },
		Folders: func(context.Context, *backupTarget) ([]string, error) { return folders, nil }}
	run := func() (*cellv1.ChangeRequest, int, string) {
		t.Helper()
		if err := m.Run(ctx); err != nil {
			t.Fatal(err)
		}
		var jobs batchv1.JobList
		if err := c.List(ctx, &jobs); err != nil {
			t.Fatal(err)
		}
		var cm corev1.ConfigMap
		if err := c.Get(ctx, system(cell.MailBackupStatus), &cm); client.IgnoreNotFound(err) != nil {
			t.Fatal(err)
		}
		cr := &cellv1.ChangeRequest{}
		if c.Get(ctx, client.ObjectKey{Name: mailBack}, cr) != nil {
			cr = nil
		}
		return cr, len(jobs.Items), cell.ReadMailBackup(cm.Data).Back
	}
	if cr, jobs, back := run(); cr != nil || jobs != 0 || back != "" {
		t.Fatalf("before the settings are decided: %v %d %q", cr, jobs, back)
	}
	settings.Data = map[string]string{cell.SettingsFrom: "20261223T020000Z"}
	folders = append(folders, cell.MailBackupKey)
	if err := c.Update(ctx, settings); err != nil {
		t.Fatal(err)
	}
	run()
	cr, jobs, back := run()
	if cr == nil || cr.Spec.Backup != cell.NewestMailCopy || cr.Spec.Approval.By != cellv1.PolicyReturn || jobs != 0 || back != "" {
		t.Fatalf("the lost cell's mail: %+v %d %q", cr, jobs, back)
	}
	// One that fails is tried again before a copy of its own goes out.
	at := metav1.NewTime(m.Now())
	cr.Status.Phase, cr.Status.FinishedAt = cellv1.RunFailed, &at
	if err := c.Status().Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	if _, jobs, back := run(); jobs != 0 || back != "" {
		t.Fatalf("right after it failed: %d %q", jobs, back)
	}
	later := at.Add(mailBackAgain)
	m.Now = func() time.Time { return later }
	run()
	if err := c.Get(ctx, client.ObjectKey{Name: mailBack + "-2"}, cr); err != nil {
		t.Fatalf("no second try: %v", err)
	}
	cr.Status.Phase = cellv1.RunSucceeded
	if err := c.Status().Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	if _, jobs, back := run(); jobs != 0 || back != mailBack+"-2" {
		t.Fatalf("once it is back: %d %q", jobs, back)
	}
	if _, jobs, _ := run(); jobs != 1 {
		t.Fatalf("then its own copies go out: %d", jobs)
	}
}

// The last copy before a move is the store itself, and the restore puts it in
// the place of the new server's (E-1862).
func TestMailStoreMovesAsItLies(t *testing.T) {
	dir := t.TempDir()
	const name = "backup-20261230T140000Z"
	write := func(p, s string) {
		t.Helper()
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(script string, env ...string) {
		t.Helper()
		cmd := exec.Command("sh", "-c", strings.NewReplacer("/var/lib/stalwart", dir+"/data", "/usr/local/bin/stalwart", "false", "/data/", dir+"/data/", "/tmp/", dir+"/tmp/", "/dev/termination-log", dir+"/out").Replace(script))
		cmd.Env = append([]string{"PATH=" + dir + ":/usr/bin:/bin"}, env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			said, _ := os.ReadFile(filepath.Join(dir, "out"))
			t.Fatalf("%v: %s %s", err, out, said)
		}
	}
	write("restic", "#!/bin/sh\nexit 0\n")
	write("tmp/x", "")
	write("data/db/000012.sst", "mail")
	write("data/db/CURRENT", "MANIFEST-1")
	write("data/backup/backup-20261229T023000Z/x", "older")
	run(mailBackupScript, "STORE="+name, "KEEP_DAYS=30", "KEEP_COPIES=3", "PART=")
	if err := os.Rename(filepath.Join(dir, "data/backup", name), filepath.Join(dir, "data", "copy")); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Join(dir, "data/backup")); len(left) != 0 {
		t.Errorf("older copies stay on the volume: %v", left)
	}
	// The new server has a store of its own by then.
	if err := os.RemoveAll(filepath.Join(dir, "data/db")); err != nil {
		t.Fatal(err)
	}
	write("data/db/000001.sst", "new")
	if err := os.MkdirAll(filepath.Join(dir, "data/restore"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "data/copy"), filepath.Join(dir, "data/restore/newest")); err != nil {
		t.Fatal(err)
	}
	run(mailRestoreScript, "COPY=newest")
	files := func(d string) (out []string) {
		found, _ := os.ReadDir(filepath.Join(dir, d))
		for _, f := range found {
			out = append(out, f.Name())
		}
		return out
	}
	if got := files("data/db"); !slices.Equal(got, []string{"000012.sst", "CURRENT"}) {
		t.Errorf("the store after the move: %v", got)
	}
	if got := files("data/db-pre"); !slices.Equal(got, []string{"000001.sst"}) {
		t.Errorf("the one to go back to: %v", got)
	}
}
