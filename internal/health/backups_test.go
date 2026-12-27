package health

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Each app with a schedule and data warns when its last backup failed,
// when it has none an hour after its install, or when its newest copy is
// older than the schedule allows; a backup that runs holds (E-262).
func TestBackupWarnings(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) metav1.Time { return metav1.NewTime(now.Add(-d)) }
	app := func(name, schedule string, created time.Duration) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: ago(created)}}
		a.Spec.Backup.Schedule = schedule
		a.Spec.Needs.Bucket = true
		return a
	}
	backup := func(name, app string, phase cellv1.RunPhase, created, ended time.Duration) *cellv1.Backup {
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: ago(created)}, Spec: cellv1.BackupSpec{App: app}}
		b.Status.Phase = phase
		if ended >= 0 {
			b.Status.CompletedAt = new(ago(ended))
		}
		if phase == cellv1.RunFailed {
			b.Status.Message = "restic: no answer"
		}
		return b
	}
	retry := func(b *cellv1.Backup) *cellv1.Backup {
		b.Spec.Reason = cellv1.BackupRetry
		return b
	}
	// Its last restore test failed (E-275); fine's passed.
	tested := app("tested", "daily", 48*time.Hour)
	tested.Status.RestoreTest = &cellv1.RestoreTest{At: ago(time.Hour), Backup: "tested-1", Message: "the restore failed: no snapshot"}
	// The backup target damaged its files (E-1064).
	broken := app("broken", "none", 48*time.Hour)
	broken.Status.RestoreTest = &cellv1.RestoreTest{At: ago(time.Hour), Backup: "broken-1", Message: cell.DataNotBack + cell.OfFiles + "Fatal: There were 2 errors"}
	// Its backups could not be tried out for five weeks (E-1051); held's
	// only since last week.
	untested, held := app("untested", "none", 60*24*time.Hour), app("held", "none", 60*24*time.Hour)
	untested.Status.RestoreTest = &cellv1.RestoreTest{At: ago(35 * 24 * time.Hour), Passed: true}
	held.Status.RestoreTest = &cellv1.RestoreTest{At: ago(8 * 24 * time.Hour), Passed: true}
	untested.Status.RestoreTestHeld = &cellv1.RestoreTestHeld{At: ago(time.Hour), Message: "a copy of it needs 10 GiB of disk."}
	held.Status.RestoreTestHeld = untested.Status.RestoreTestHeld
	nodata := app("nodata", "daily", 48*time.Hour)
	nodata.Spec.Needs.Bucket = false
	personal := app("personal", "daily", 48*time.Hour)
	personal.Spec.Owner = "lea"
	objs := []client.Object{
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
			Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3"), "root": []byte("bkt/cell")}},
		app("fine", "daily", 48*time.Hour), backup("fine-1", "fine", cellv1.RunCompleted, 3*time.Hour, 3*time.Hour),
		broken, tested, backup("tested-1", "tested", cellv1.RunCompleted, 3*time.Hour, 3*time.Hour),
		app("failed", "daily", 48*time.Hour), backup("failed-1", "failed", cellv1.RunCompleted, 26*time.Hour, 26*time.Hour),
		backup("failed-2", "failed", cellv1.RunFailed, 2*time.Hour, 2*time.Hour),
		app("late", "hourly", 48*time.Hour), backup("late-1", "late", cellv1.RunCompleted, 3*time.Hour, 3*time.Hour),
		app("none", "weekly", 2*time.Hour),
		app("fresh", "daily", 30*time.Minute),
		app("running", "daily", 48*time.Hour), backup("running-1", "running", cellv1.RunCompleted, 30*time.Hour, 30*time.Hour),
		backup("running-2", "running", cellv1.RunRunning, 20*time.Minute, -1),
		app("stuck", "hourly", 48*time.Hour), backup("stuck-1", "stuck", cellv1.RunRunning, 3*time.Hour, -1),
		app("unscheduled", "none", 48*time.Hour), nodata, personal, untested, held,
		// Failed just now: the operator tries again first (E-265).
		app("justfailed", "daily", 48*time.Hour), backup("justfailed-1", "justfailed", cellv1.RunFailed, 6*time.Minute, 5*time.Minute),
		app("retried", "daily", 48*time.Hour), backup("retried-1", "retried", cellv1.RunFailed, 2*time.Hour, 2*time.Hour),
		retry(backup("retried-2", "retried", cellv1.RunFailed, time.Hour, time.Hour)),
	}
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := cellv1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	c := fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build()
	got := map[string]Result{}
	for _, r := range checkBackups(context.Background(), c, now) {
		got[r.ID] = r
	}
	want := map[string]string{"failed": "the last backup failed: restic: no answer", "late": "the schedule is hourly",
		"none": "no backup yet", "running": "the schedule is daily", "stuck": "no backup yet",
		"justfailed": "the last backup failed: restic", "retried": "also when tried again: restic: no answer"}
	if r := got["restore-test/app-broken"]; !strings.HasSuffix(r.Detail, "failed: the data could not be brought back. The app and its data are fine. The cell makes a new backup now, repairs with it what is damaged at the backup target, and tries it out again within a day Details: volumes: Fatal: There were 2 errors") {
		t.Errorf("damaged at the target: %+v", r)
	}
	if r := got["restore-test/app-tested"]; r.Severity != Warn || !r.Notify || !strings.Contains(r.Detail, "restore test of backup tested-1 failed: the restore failed") {
		t.Errorf("restore test: %+v", r)
	}
	delete(got, "restore-test/app-tested")
	delete(got, "restore-test/app-broken")
	if r := got["restore-test/held-untested"]; !r.Notify || !strings.Contains(r.Detail, "a copy of it needs 10 GiB of disk. The cell tries again") || !strings.Contains(Headline(r), "could not be tried out") {
		t.Errorf("held restore test: %+v", r)
	}
	delete(got, "restore-test/held-untested")
	if len(got) != len(want) {
		t.Errorf("got %v", got)
	}
	for name, detail := range want {
		r := got["backup/app-"+name]
		if r.Layer != App || r.Component != name || r.Severity != Warn || !r.Notify || !strings.Contains(r.Detail, detail) {
			t.Errorf("%s: %+v", name, r)
		}
		if r.Hold != (name == "running" || name == "justfailed") {
			t.Errorf("%s holds: %v", name, r.Hold)
		}
	}

	// What people change does not arrive though the target answers (E-1050):
	// one warning for all of them. Not for a stall within the hour, one the
	// target has not been checked since, or one that is paused.
	db := func(app string, since time.Duration) client.Object {
		u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": map[string]any{"name": "db", "namespace": "app-" + app},
			"spec": map[string]any{"plugins": []any{map[string]any{}}},
			"status": map[string]any{"conditions": []any{map[string]any{"type": "ContinuousArchiving", "status": "False", "message": "exit code 1",
				"lastTransitionTime": ago(since).UTC().Format(time.RFC3339)}}}}}
		return u
	}
	paused := db("late", 3*time.Hour).(*unstructured.Unstructured)
	paused.Object["spec"] = map[string]any{}
	where := cell.DescribeBackupTarget(objs[0].(*corev1.Secret).Data).Where
	for state, want := range map[string]string{cell.CheckPassed: "What people changed in failed, fine since 2026-12-05 09:00 UTC is not saved outside the cell. Details: exit code 1", cell.CheckFailed: ""} {
		raw, err := json.Marshal(cell.BackupTarget{Configured: true, Where: where, Recheck: &cell.BackupCheck{State: state, Target: where, At: ago(100 * time.Minute).Time}})
		if err != nil {
			t.Fatal(err)
		}
		logs := fake.NewClientBuilder().WithScheme(s).WithObjects(append(objs, db("fine", 2*time.Hour), db("failed", 3*time.Hour), db("fresh", 50*time.Minute), db("none", 90*time.Minute), paused,
			&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus}, Data: map[string]string{cell.BackupTargetStatusKey: string(raw)}})...).Build()
		detail := ""
		for _, r := range checkBackups(context.Background(), logs, now) {
			if r.ID == "backup/log" && r.Notify && r.Severity == Warn {
				detail = r.Detail
			}
		}
		if !strings.HasSuffix(detail, want) || (detail == "") != (want == "") {
			t.Errorf("the target's check %s: %q", state, detail)
		}
	}

	// While a target is checked and switched, nothing opens: the apps'
	// first backups on it are still to come.
	raw, err := json.Marshal(cell.BackupTarget{Configured: true, Check: &cell.BackupCheck{State: cell.CheckRunning}})
	if err != nil {
		t.Fatal(err)
	}
	switching := fake.NewClientBuilder().WithScheme(s).WithObjects(append(objs, &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus},
		Data:       map[string]string{cell.BackupTargetStatusKey: string(raw)}})...).Build()
	if rs := checkBackups(context.Background(), switching, now); len(rs) != 1 || rs[0].Severity != OK || rs[0].Keep[0] != "backup/" {
		t.Errorf("while switching: %+v", rs)
	}

	// Without a target the backup-target check warns, not each app.
	none := fake.NewClientBuilder().WithScheme(s).WithObjects(objs[1:]...).Build()
	if rs := checkBackups(context.Background(), none, now); len(rs) != 0 {
		t.Errorf("without a target: %+v", rs)
	}
}

// The mailboxes warn once no upload of the server's copy worked for more
// than a day, counted from the first upload (E-276).
func TestMailBackupWarning(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	server := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMailApp}}
	check := func(since time.Duration, st cell.MailBackup) []Result {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailBackupStatus,
			CreationTimestamp: metav1.NewTime(now.Add(-since))}, Data: st.Data()}
		return checkMailBackup(context.Background(), fake.NewClientBuilder().WithObjects(server, cm).Build(), now)
	}
	if rs := check(10*time.Hour, cell.MailBackup{}); len(rs) != 0 {
		t.Errorf("first day: %+v", rs)
	}
	if rs := check(30*time.Hour, cell.MailBackup{}); len(rs) != 1 || rs[0].ID != "backup/mail" {
		t.Errorf("never uploaded: %+v", rs)
	}
	if rs := check(90*time.Hour, cell.MailBackup{At: now.Add(-20 * time.Hour), Error: "s3: unreachable"}); len(rs) != 0 {
		t.Errorf("one failed upload: %+v", rs)
	}
	rs := check(90*time.Hour, cell.MailBackup{At: now.Add(-30 * time.Hour), Error: "s3: unreachable"})
	if len(rs) != 1 || !strings.Contains(rs[0].Detail, "s3: unreachable") || !rs[0].Notify {
		t.Errorf("failed for a day: %+v", rs)
	}
	rs = check(90*time.Hour, cell.MailBackup{At: now.Add(-20 * time.Hour), Damage: "pack 9d contains 2 errors"})
	if len(rs) != 1 || rs[0].ID != "backup/mail-damaged" || !rs[0].Notify || !strings.HasSuffix(rs[0].Detail, "a whole new copy there. Details: pack 9d contains 2 errors") {
		t.Errorf("damaged copies: %+v", rs)
	}
	if rs := checkMailBackup(context.Background(), fake.NewClientBuilder().WithObjects(server).Build(), now); len(rs) != 0 {
		t.Errorf("no target: %+v", rs)
	}
}

// The naming service's zone warns once no copy worked for more than a day,
// counted from the first copy; its Jobs are the state (E-443).
func TestNamesBackupWarning(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	job := func(name string, age time.Duration, ok bool) *batchv1.Job {
		j := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name,
			Labels: map[string]string{"app.kubernetes.io/name": cell.NamesBackupJob}, CreationTimestamp: metav1.NewTime(now.Add(-age))}}
		if ok {
			j.Status.Succeeded, j.Status.CompletionTime = 1, &metav1.Time{Time: now.Add(-age + time.Minute)}
		} else {
			j.Status.Failed = 1
		}
		return j
	}
	check := func(jobs ...client.Object) []Result {
		return checkNamesBackup(context.Background(), fake.NewClientBuilder().WithObjects(jobs...).Build(), now)
	}
	if rs := check(); len(rs) != 0 {
		t.Errorf("no naming service or no target: %+v", rs)
	}
	if rs := check(job("a", 10*time.Hour, false)); len(rs) != 0 {
		t.Errorf("first day: %+v", rs)
	}
	if rs := check(job("a", 30*time.Hour, false), job("b", time.Hour, false)); len(rs) != 1 || !rs[0].Notify || !strings.Contains(rs[0].Detail, "Job") {
		t.Errorf("never copied: %+v", rs)
	}
	if rs := check(job("a", 30*time.Hour, true), job("b", 2*time.Hour, true), job("c", time.Hour, false)); len(rs) != 0 {
		t.Errorf("copied today: %+v", rs)
	}
	if rs := check(job("a", 50*time.Hour, true), job("b", 25*time.Hour, false)); len(rs) != 1 || rs[0].ID != "backup/names" {
		t.Errorf("no copy for two days: %+v", rs)
	}
}

// A cell with its name from the naming service warns once that took no
// address for more than a day, counted from the first try (E-449).
func TestNamesAddressWarning(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	check := func(since time.Duration, data map[string]string) []Result {
		return checkNamesAddress(context.Background(), fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.NamesAddressStatus, CreationTimestamp: metav1.NewTime(now.Add(-since))}, Data: data}).Build(), now)
	}
	at := func(age time.Duration) string { return now.Add(-age).Format(time.RFC3339) }
	if rs := checkNamesAddress(context.Background(), fake.NewClientBuilder().Build(), now); len(rs) != 0 {
		t.Errorf("never tried: %+v", rs)
	}
	if rs := check(90*time.Hour, map[string]string{"at": at(25 * time.Hour), "error": "away"}); len(rs) != 0 {
		t.Errorf("taken a day ago: %+v", rs)
	}
	if rs := check(90*time.Hour, map[string]string{"at": at(27 * time.Hour), "error": "away"}); len(rs) != 1 || !rs[0].Notify || !strings.HasSuffix(rs[0].Detail, "; away") {
		t.Errorf("not taken for more than a day: %+v", rs)
	}
	if rs := check(2*time.Hour, map[string]string{"error": "away"}); len(rs) != 0 {
		t.Errorf("first day: %+v", rs)
	}
	if rs := check(27*time.Hour, map[string]string{"error": "away"}); len(rs) != 1 {
		t.Errorf("never taken: %+v", rs)
	}
	// The cell moved to another server (E-632).
	if rs := check(90*time.Hour, map[string]string{"at": at(25 * time.Hour), cell.NamesHeld: at(time.Hour)}); len(rs) != 1 || rs[0].ID != "names/held" || !rs[0].Notify || !strings.Contains(rs[0].Detail, "2026-12-10 11:00 UTC") {
		t.Errorf("another server holds the name: %+v", rs)
	}
}

// A cell that puts outside mail off for its move says so once a day has
// passed (E-630).
func TestMailPauseWarning(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	check := func(data map[string]string) []Result {
		return checkMailPause(context.Background(), fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: data}).Build(), now)
	}
	at := func(age time.Duration) map[string]string {
		return map[string]string{cell.OwnMailPaused: now.Add(-age).Format(time.RFC3339)}
	}
	if rs := append(check(nil), check(at(23*time.Hour))...); len(rs) != 0 {
		t.Errorf("takes mail, or moves today: %+v", rs)
	}
	if rs := check(at(25 * time.Hour)); len(rs) != 1 || !rs[0].Notify || !strings.Contains(rs[0].Detail, "2026-12-21 11:00 UTC") {
		t.Errorf("paused for a day: %+v", rs)
	}
}

// A failed hourly check of the target in use warns IT, once it failed
// again; one of a target the cell moved away from does not (E-262).
func TestBackupTargetRecheckWarning(t *testing.T) {
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3"), "root": []byte("bkt/cell")}}
	where := cell.DescribeBackupTarget(secret.Data).Where
	recheck := func(c cell.BackupCheck) *corev1.ConfigMap {
		raw, err := json.Marshal(cell.BackupTarget{Configured: true, Recheck: &c})
		if err != nil {
			t.Fatal(err)
		}
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus},
			Data: map[string]string{cell.BackupTargetStatusKey: string(raw)}}
	}
	status := func(target string) *corev1.ConfigMap {
		return recheck(cell.BackupCheck{State: cell.CheckFailed, Message: "It takes nothing. Details: AccessDenied", Target: target})
	}
	r := CheckBackupTarget(context.Background(), fake.NewClientBuilder().WithObjects(secret, status(where)).Build())
	if r.Severity != Warn || !r.Notify || r.Grace != 15*time.Minute || r.Detail != "the hourly check failed: It takes nothing. No new backup is made until it works again. Details: AccessDenied" {
		t.Errorf("failed recheck: %+v", r)
	}
	// It says since when nothing new is saved, and what paused for it (E-1050).
	s := runtime.NewScheme()
	if err := cellv1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	objs := []client.Object{secret, status(where), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Title: "Wiki"}}}
	for i, phase := range []cellv1.RunPhase{cellv1.RunCompleted, cellv1.RunCompleted, cellv1.RunFailed} {
		objs = append(objs, &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b-" + string(phase) + strconv.Itoa(i)},
			Status: cellv1.BackupStatus{Phase: phase, CompletedAt: new(metav1.Date(2026, 12, 20+i, 3, 0, 0, 0, time.UTC))}})
	}
	for ns, name := range map[string]string{"app-wiki": "db", cell.SystemNamespace: "identity-db"} {
		objs = append(objs, &unstructured.Unstructured{Object: map[string]any{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
			"metadata": map[string]any{"name": name, "namespace": ns, "annotations": map[string]any{cell.ArchivePaused: "2026-12-23T01:00:00Z"}}}})
	}
	r = CheckBackupTarget(context.Background(), fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build())
	for _, want := range []string{"the newest is from 2026-12-21 03:00 UTC. To keep running", "each change in Wiki and the accounts for it"} {
		if !strings.Contains(r.Detail, want) {
			t.Errorf("%q lacks %q", r.Detail, want)
		}
	}
	if r.Level != 1 {
		t.Errorf("a target that also stopped the archives is worse: %d", r.Level)
	}
	if r := CheckBackupTarget(context.Background(), fake.NewClientBuilder().WithObjects(secret, status("elsewhere")).Build()); r.Severity != OK {
		t.Errorf("recheck of another target: %+v", r)
	}
	// It takes the backups, and a rule there deletes them (E-1064).
	r = CheckBackupTarget(context.Background(), fake.NewClientBuilder().WithObjects(secret,
		recheck(cell.BackupCheck{State: cell.CheckPassed, Deletes: "deletes every file 30 days after it was written", Target: where})).Build())
	if r.ID != "backup-target/rule" || r.Severity != Warn || !r.Notify || !strings.HasPrefix(r.Detail, "The bucket deletes every file 30 days after it was written, by a rule of its own.") ||
		Headline(r) != "The place for the backups deletes them by itself" || !strings.Contains(Matters(r.ID), "a rule at the provider") {
		t.Errorf("a bucket that deletes: %+v %q %q", r, Headline(r), Matters(r.ID))
	}
}

// Going back that failed too is a warning; one that worked is none.
func TestPlatformUpdateWarning(t *testing.T) {
	for state, want := range map[string]int{cell.PlatformUpdated: 0, cell.PlatformWentBack: 0, cell.PlatformStuck: 1} {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.PlatformUpdates},
			Data: map[string]string{"result": `{"version":"v0.7.0","from":"v0.6.0","state":"` + state + `","error":"no space","at":"2026-12-22T01:00:00Z"}`}}
		got := checkPlatformUpdate(context.Background(), fake.NewClientBuilder().WithObjects(cm).Build())
		if len(got) != want || want == 1 && (!got[0].Notify || !strings.Contains(got[0].Detail, "no space")) {
			t.Errorf("%s: %+v", state, got)
		}
	}
	if got := checkPlatformUpdate(context.Background(), fake.NewClientBuilder().Build()); len(got) != 0 {
		t.Errorf("without the ConfigMap: %+v", got)
	}
	// One that does not even begin, night after night, is one too, with what
	// to do about it (E-1052); not while an admin holds the version.
	disk, timer := "this machine has only 3 GB free on its disk, an update needs 6 GB", "the first machine did not take it up: "+cell.PlatformNoTimer
	for _, c := range []struct {
		errors []string
		wish   string
		want   string
	}{
		{[]string{disk, disk}, "", ""},
		{[]string{disk, disk, timer}, "", "3 times in a row. The last one, to v0.7.0: " + disk + ". Everything runs on v0.6.0 as before, and it tries again every night. Free room"},
		{[]string{timer, timer, timer, disk}, "", "4 times in a row. The last one, to v0.7.0: " + timer + ". Everything runs on v0.6.0 as before, and it tries again every night. Switch it on"},
		{[]string{"could not download cell-v0.7.0.tar.gz of release v0.7.0", disk, disk}, "", "has to reach github.com"},
		{[]string{disk, disk, disk}, `{"hold":true}`, ""},
		// One that began and hangs says so, not that its timer is off (E-1244).
		{[]string{cell.PlatformHangs, disk, disk}, "", "did not finish, 3 times in a row. The last one, to v0.7.0: " + cell.PlatformHangs + ". It is stopped after 6 hours"},
	} {
		var st cell.PlatformUpdateState
		for _, e := range c.errors {
			st.History = append(st.History, cell.PlatformUpdateResult{Version: "v0.7.0", From: "v0.6.0", State: cell.PlatformNotLoaded, Error: e})
		}
		st.History = append(st.History, cell.PlatformUpdateResult{Version: "v0.6.0", From: "v0.5.0", State: cell.PlatformUpdated})
		raw, err := json.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.PlatformUpdates}, Data: map[string]string{"state": string(raw), "wish": c.wish}}
		got := checkPlatformUpdate(context.Background(), fake.NewClientBuilder().WithObjects(cm).Build())
		if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || !got[0].Notify || !strings.Contains(got[0].Detail, c.want)) {
			t.Errorf("%v %s: %+v", c.errors, c.wish, got)
		}
	}
}

// The archive of a platform database counts once the target holds a base
// backup of it: changes alone bring nothing back (E-871).
func TestCheckArchive(t *testing.T) {
	const archive = "crypt-20261223t045130"
	check := func(window map[string]any, conditions ...any) Result {
		t.Helper()
		db := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": map[string]any{"name": "identity-db", "namespace": cell.SystemNamespace},
			"spec":   map[string]any{"plugins": []any{map[string]any{"name": "barman-cloud.cloudnative-pg.io", "parameters": map[string]any{"serverName": archive}}}},
			"status": map[string]any{"conditions": conditions}}}
		store := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "barmancloud.cnpg.io/v1", "kind": "ObjectStore", "metadata": map[string]any{"name": "identity-db-backup", "namespace": cell.SystemNamespace},
			"status": map[string]any{"serverRecoveryWindow": window}}}
		rs := checkAccountsBackup(context.Background(), fake.NewClientBuilder().WithObjects(db, store).Build())
		if len(rs) != 1 || rs[0].ID != "identity-db-backup" || rs[0].Grace != time.Hour {
			t.Fatalf("results %+v", rs)
		}
		return rs[0]
	}
	is := func(kind, status, message string) any {
		return map[string]any{"type": kind, "status": status, "message": message}
	}
	held := map[string]any{archive: map[string]any{"firstRecoverabilityPoint": "2026-12-23T04:55:00Z"}}
	archives := is("ContinuousArchiving", "True", "")
	for name, c := range map[string]struct {
		got    Result
		sev    Severity
		detail string
	}{
		"works":              {check(held, archives, is("LastBackupSucceeded", "True", "")), OK, "are archived"},
		"no base backup":     {check(nil, archives), Warn, "holds no full copy of the accounts and passwords yet"},
		"another archive's":  {check(map[string]any{"crypt-1": held[archive]}, archives), Warn, "holds no full copy"},
		"the first failed":   {check(nil, archives, is("LastBackupSucceeded", "False", "no plugin")), Warn, "could not be brought back: no plugin"},
		"a later one failed": {check(held, archives, is("LastBackupSucceeded", "False", "full")), Warn, "the last base backup of the accounts and passwords failed: full"},
		"no archive":         {check(held, is("ContinuousArchiving", "False", "denied")), Warn, "do not reach the backup target: denied"},
	} {
		if c.got.Severity != c.sev || !strings.Contains(c.got.Detail, c.detail) || c.got.Notify != (c.sev == Warn) {
			t.Errorf("%s: %+v", name, c.got)
		}
	}
	// One without an archive has no target yet, or paused (E-1050).
	db := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": map[string]any{"name": "identity-db", "namespace": cell.SystemNamespace}}}
	if rs := checkAccountsBackup(context.Background(), fake.NewClientBuilder().WithObjects(db).Build()); len(rs) != 0 {
		t.Errorf("without a target: %+v", rs)
	}
	db.SetAnnotations(map[string]string{cell.ArchivePaused: "2026-12-23T01:00:00Z"})
	if rs := checkAccountsBackup(context.Background(), fake.NewClientBuilder().WithObjects(db).Build()); len(rs) != 1 || rs[0].Severity != Warn || !rs[0].Notify ||
		!strings.Contains(rs[0].Detail, "the accounts and passwords are not saved outside the cell since 2026-12-23 01:00 UTC") {
		t.Errorf("paused: %+v", rs)
	}
}

// The platform's databases say in plain words that they stopped full (E-1050).
func TestStoppedFullIsSaid(t *testing.T) {
	var objs []client.Object
	for _, name := range []string{"cell-db", "identity-db"} {
		objs = append(objs, &unstructured.Unstructured{Object: map[string]any{"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": map[string]any{"name": name, "namespace": cell.SystemNamespace},
			"status": map[string]any{"phase": "Not enough disk space", "conditions": []any{map[string]any{"type": "Ready", "status": "False", "message": "Cluster Is Not Ready"}}}}})
	}
	c := fake.NewClientBuilder().WithObjects(objs...).Build()
	for _, r := range []Result{checkPlatformDB(context.Background(), c)[0],
		checkReady(context.Background(), c, "identity-db", schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"}, cell.SystemNamespace, "identity-db")} {
		if r.Severity != Fail || !strings.HasSuffix(r.Detail, ": it ran out of room and stopped; it gets more and starts again by itself") {
			t.Errorf("%+v", r)
		}
	}
}

// What began and does not end is told (E-1243): updates and the tests of the
// backups wait for it, and nothing else says so.
func TestRunsWithoutAnEnd(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	s := runtime.NewScheme()
	if err := cellv1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	since := func(d time.Duration) *metav1.Time { at := metav1.NewTime(now.Add(-d)); return &at }
	got := func(phase cellv1.RunPhase, d time.Duration) []Result {
		return checkRuns(context.Background(), fake.NewClientBuilder().WithScheme(s).WithObjects(
			&cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "wiki-r"}, Spec: cellv1.RestoreSpec{App: "wiki"},
				Status: cellv1.RestoreStatus{Phase: phase, StartedAt: since(d), Message: "waiting for the app to stop"}}).Build(), now)
	}
	if r := got(cellv1.RunRunning, 20*time.Hour); len(r) != 0 {
		t.Errorf("a long copy: %+v", r)
	}
	if r := got(cellv1.RunCompleted, 48*time.Hour); len(r) != 0 {
		t.Errorf("one that ended: %+v", r)
	}
	r := got(cellv1.RunRunning, 48*time.Hour)
	if len(r) != 1 || !r[0].Notify || !strings.Contains(r[0].Detail, "restore wiki-r of wiki since 2026-12-23 12:00 UTC (waiting for the app to stop)") ||
		Headline(r[0]) != "Something the cell began does not end" || Matters(r[0].ID) == "" {
		t.Errorf("a restore without an end: %+v", r)
	}
}

// The admins hear of it once the exports by the schedule fail one after the
// other, with what is missing.
func TestExportsThatFail(t *testing.T) {
	s := runtime.NewScheme()
	if err := cellv1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	b := fake.NewClientBuilder().WithScheme(s).Build()
	add := func(name string, day int, phase cellv1.RunPhase) {
		if err := b.Create(t.Context(), &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(time.Date(2026, 12, day, 12, 0, 0, 0, time.UTC))},
			Spec: cellv1.ExportSpec{Reason: ScheduledExport}, Status: cellv1.ExportStatus{Phase: phase, Apps: []cellv1.ExportedApp{{Name: "wiki", Title: "Wiki", Phase: phase, Message: "the disk is full"}}}}); err != nil {
			t.Fatal(err)
		}
	}
	add("a", 1, cellv1.RunCompleted)
	add("b", 2, cellv1.RunFailed)
	add("c", 3, cellv1.RunFailed)
	if r := checkExports(t.Context(), b); len(r) != 0 {
		t.Errorf("two tries: %+v", r)
	}
	add("d", 4, cellv1.RunFailed)
	r := checkExports(t.Context(), b)
	if len(r) != 1 || !r[0].Notify || !strings.Contains(r[0].Detail, "Wiki (the disk is full). The last complete one is of 2026-12-01 12:00 UTC and stays") ||
		Headline(r[0]) != "The regular exports stay incomplete" || Matters(r[0].ID) == "" {
		t.Errorf("three tries: %+v", r)
	}
}
