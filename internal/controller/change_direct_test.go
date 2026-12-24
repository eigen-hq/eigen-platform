package controller

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Direct access runs once in a pod of its own beside the app (E-536): it
// waits for that pod, reads with secrets withheld, edits a file in place
// only where each old text occurs once, starts a crashed container again
// after a write and goes on to the health check; SQL runs as the app's
// role, a read in a read-only transaction.
func TestDirect(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", Generation: 4}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{
		Volumes:  []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/var/www/html"}},
		Database: &cellv1.Database{Engine: "postgres"},
	}}}
	change := func(name string, d cellv1.ChangeDirect) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionDirect, Reason: "it does not start", Direct: &d},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, Backup: "notes-pre", StartedAt: &metav1.Time{Time: time.Now()}}}
	}
	// The app's own pod holds the volume on its machine.
	holder := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-1", Namespace: "app-notes", Labels: map[string]string{cellv1.LabelApp: "notes"}},
		Spec:   corev1.PodSpec{NodeName: "m2", Volumes: []corev1.Volume{{Name: "d", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data"}}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	running := func(cr *cellv1.ChangeRequest) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: cr.Name + "-pod", Namespace: "app-notes", Labels: map[string]string{"batch.kubernetes.io/job-name": jobName("direct", cr.Name)}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "direct", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}}
	}
	file := "/var/www/html/config/config.php"
	read := change("read", cellv1.ChangeDirect{Kind: cellv1.DirectRead, Path: file})
	edit := change("edit", cellv1.ChangeDirect{Kind: cellv1.DirectEdit, Path: file, Edits: []cellv1.FileEdit{{Old: "'debug' => true;", New: "'debug' => true,"}}})
	twice := change("twice", cellv1.ChangeDirect{Kind: cellv1.DirectEdit, Path: file, Edits: []cellv1.FileEdit{{Old: "=>", New: "="}}})
	query := change("query", cellv1.ChangeDirect{Kind: cellv1.DirectQuery, SQL: "select count(*) from pages"})
	waits := change("waits", cellv1.ChangeDirect{Kind: cellv1.DirectList, Path: "/var/www/html"})
	crashing := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "notes-0", Namespace: "app-notes", Labels: map[string]string{cellv1.LabelApp: "notes"}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "app", State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}}}
	c := fakeClient(k8s.Scheme(), read, edit, twice, query, waits, running(read), running(edit), running(twice), running(query), crashing, holder)
	var ran [][]string
	content := "<?php\n$CONFIG = array (\n  'dbpassword' => 'hunter2hunter2',\n  'debug' => true;\n);\n"
	r := &ChangeReconciler{Client: c, Command: func(_ context.Context, ns, pod, container string, argv []string, _ int64) ([]byte, error) {
		if ns != "app-notes" || container != "direct" {
			t.Errorf("ran in %s/%s/%s", ns, pod, container)
		}
		ran = append(ran, argv)
		switch argv[0] {
		case "head":
			return []byte(content), nil
		case "psql":
			return []byte(" count \n-------\n     0\n"), nil
		}
		return []byte("wrote 80 bytes\n"), nil
	}}
	run := func(cr *cellv1.ChangeRequest) (phase cellv1.RunPhase, msg string) {
		t.Helper()
		if err := c.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
			t.Fatal(err)
		}
		set := func(_ context.Context, _ cellv1.RunPhase, m string, _ time.Duration) (ctrl.Result, error) {
			msg = m
			return ctrl.Result{}, nil
		}
		end := func(_ context.Context, p cellv1.RunPhase, m string) (ctrl.Result, error) {
			phase, msg = p, m
			return ctrl.Result{}, nil
		}
		if _, err := r.direct(ctx, cr, app, set, end); err != nil {
			t.Fatal(err)
		}
		return phase, msg
	}

	if phase, msg := run(read); phase != cellv1.RunSucceeded || !strings.Contains(read.Status.Output, "<withheld>") || strings.Contains(read.Status.Output, "hunter2") ||
		!slices.Equal(ran[0], []string{"head", "-c", "32769", "/v/config/config.php"}) {
		t.Errorf("a read: %s %q, output %q, ran %v", phase, msg, read.Status.Output, ran)
	}
	var job batchv1.Job
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-notes", Name: jobName("direct", "read")}, &job); !apierrors.IsNotFound(err) {
		t.Errorf("the read's pod stays: %v", err)
	}
	if phase, msg := run(edit); phase != "" || edit.Status.PreviousSpec == nil || edit.Status.AppliedGeneration != 4 ||
		!slices.Equal(ran[len(ran)-1][3:], []string{"/v/config/config.php", strings.Replace(content, "true;", "true,", 1)}) {
		t.Errorf("an edit goes on to the health check: %s %q, ran %v", phase, msg, ran[len(ran)-1])
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(crashing), &corev1.Pod{}); !apierrors.IsNotFound(err) {
		t.Errorf("the crashed container waits out its back-off: %v", err)
	}
	n := len(ran)
	if phase, msg := run(twice); phase != cellv1.RunFailed || !strings.Contains(msg, "occurs 2 times") || !strings.Contains(msg, "Nothing changed") || len(ran) != n+1 {
		t.Errorf("an old text that is not unique: %s %q, ran %v", phase, msg, ran[n:])
	}
	if phase, msg := run(query); phase != cellv1.RunSucceeded || !slices.Equal(ran[len(ran)-1], []string{"psql", "-X", "-v", "ON_ERROR_STOP=1", "-1", "-c", "select count(*) from pages"}) {
		t.Errorf("a query: %s %q, ran %v", phase, msg, ran[len(ran)-1])
	}
	j, _, _ := directJob(query, app)
	env := map[string]string{}
	for _, e := range j.Spec.Template.Spec.Containers[0].Env {
		env[e.Name] = e.Value
		if e.ValueFrom != nil {
			env[e.Name] = e.ValueFrom.SecretKeyRef.Name + "/" + e.ValueFrom.SecretKeyRef.Key
		}
	}
	if env["PGUSER"] != "db-credentials/username" || !strings.Contains(env["PGOPTIONS"], "default_transaction_read_only=on") {
		t.Errorf("a query runs as the app's role, read-only: %v", env)
	}
	if j, _, _ := directJob(edit, app); j.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim.ReadOnly || j.Spec.Template.Spec.Containers[0].VolumeMounts[0].ReadOnly {
		t.Error("an edit mounts the volume read-only")
	}
	if j, _, _ := directJob(read, app); !j.Spec.Template.Spec.Volumes[0].PersistentVolumeClaim.ReadOnly {
		t.Error("a read mounts the volume to write")
	}
	n = len(ran)
	if phase, msg := run(waits); phase != "" || msg != "starting the direct access" || len(ran) != n || waits.Status.AppliedAt != nil {
		t.Errorf("before its pod runs: %s %q", phase, msg)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-notes", Name: jobName("direct", "waits")}, &job); err != nil || pinnedNode(&job.Spec.Template.Spec) != "m2" {
		t.Errorf("the access pod is not kept where the volume is: %v %q", err, pinnedNode(&job.Spec.Template.Spec))
	}
}

// A JSON file's secrets go by its keys, also a value over lines; one with
// none keeps its layout, so an edit can quote it (E-536).
func TestDirectWithheld(t *testing.T) {
	secret := "{\n  \"tokens\": [\n    \"abc\",\n    \"def\"\n  ]\n}\n"
	if got := directWithheld(secret); strings.Contains(got, "abc") {
		t.Errorf("a secret over lines: %q", got)
	}
	plain := "{\n  \"debug\": true,\n  \"name\": \"wiki\"\n}\n"
	if got := directWithheld(plain); got != plain {
		t.Errorf("a JSON file without secrets: %q", got)
	}
}

// SQL in a MariaDB or MySQL runs from the operator itself, as the app's own
// login over the server's own TLS, without a pod (E-603): a read ends with
// its rows, a read that would write says to send a write, a write goes on
// to the health check, and a failing one says what stays.
func TestDirectMySQL(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki", Generation: 2}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "mariadb"}}}}
	bare := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "bare"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "mysql"}}}}
	change := func(name, a string, d cellv1.ChangeDirect) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: a, Action: actionDirect, Reason: "the wiki shows no pages", Direct: &d},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, Backup: "wiki-pre", StartedAt: &metav1.Time{Time: time.Now()}}}
	}
	read := change("read", "wiki", cellv1.ChangeDirect{Kind: cellv1.DirectQuery, SQL: "select count(*) from pages"})
	writes := change("writes", "wiki", cellv1.ChangeDirect{Kind: cellv1.DirectQuery, SQL: "delete from pages"})
	write := change("write", "wiki", cellv1.ChangeDirect{Kind: cellv1.DirectSQL, SQL: "update settings set value = 'Wiki' where setting_key = 'app-name'"})
	fails := change("fails", "wiki", cellv1.ChangeDirect{Kind: cellv1.DirectSQL, SQL: "update nope set x = 1"})
	far := change("far", "wiki", cellv1.ChangeDirect{Kind: cellv1.DirectSQL, SQL: "update far set x = 1"})
	unset := change("unset", "bare", cellv1.ChangeDirect{Kind: cellv1.DirectQuery, SQL: "select 1"})
	crt, key, err := serverCert(mysqlName)
	if err != nil {
		t.Fatal(err)
	}
	c := fakeClient(k8s.Scheme(), read, writes, write, fails, far, unset,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: mysqlName}, Data: map[string][]byte{"username": []byte("wiki"), "password": []byte("pw")}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: mysqlTLS}, Data: map[string][]byte{corev1.TLSCertKey: []byte(crt), corev1.TLSPrivateKeyKey: []byte(key)}})
	type call struct {
		user, addr, db, limit, text string
		tls, write                  bool
	}
	var calls []call
	r := &ChangeReconciler{Client: c, SQL: func(_ context.Context, cfg *mysql.Config, limit, text string, write bool) (string, error) {
		calls = append(calls, call{cfg.User, cfg.Addr, cfg.DBName, limit, text, cfg.TLS != nil, write})
		switch text {
		case "delete from pages":
			return "", &mysql.MySQLError{Number: 1792, Message: "Cannot execute statement in a READ ONLY transaction"}
		case "update far set x = 1":
			return "", &directStop{"it could not reach the database: dial tcp: i/o timeout"}
		case "update nope set x = 1":
			return "", &mysql.MySQLError{Number: 1146, Message: "Table 'wiki.nope' doesn't exist"}
		}
		if write {
			return "ran: 1 rows changed\n", nil
		}
		return " count(*)\n----------\n 0\n(1 row)\n", nil
	}}
	run := func(cr *cellv1.ChangeRequest, a *cellv1.App) (phase cellv1.RunPhase, msg string) {
		t.Helper()
		if err := c.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
			t.Fatal(err)
		}
		set := func(_ context.Context, _ cellv1.RunPhase, m string, _ time.Duration) (ctrl.Result, error) {
			msg = m
			return ctrl.Result{}, nil
		}
		end := func(_ context.Context, p cellv1.RunPhase, m string) (ctrl.Result, error) {
			phase, msg = p, m
			return ctrl.Result{}, nil
		}
		if _, err := r.direct(ctx, cr, a, set, end); err != nil {
			t.Fatal(err)
		}
		return phase, msg
	}

	if phase, msg := run(read, app); phase != cellv1.RunSucceeded || read.Status.Output != " count(*)\n----------\n 0\n(1 row)\n" || read.Status.AppliedAt == nil ||
		len(calls) != 1 || calls[0] != (call{"wiki", "cell-mysql.app-wiki.svc.cluster.local:3306", "wiki", engineOf(app).limit, "select count(*) from pages", true, false}) {
		t.Errorf("a read: %s %q, output %q, calls %+v", phase, msg, read.Status.Output, calls)
	}
	var jobs batchv1.JobList
	if err := c.List(ctx, &jobs); err != nil || len(jobs.Items) != 0 {
		t.Errorf("a pod for SQL in MariaDB: %v %d", err, len(jobs.Items))
	}
	if phase, msg := run(writes, app); phase != cellv1.RunFailed || !strings.Contains(msg, "a read only reads") || !strings.Contains(msg, "Nothing changed") ||
		!strings.Contains(msg, "write: true") || !strings.Contains(writes.Status.Output, "READ ONLY") {
		t.Errorf("a read that writes: %s %q, output %q", phase, msg, writes.Status.Output)
	}
	if phase, msg := run(write, app); phase != "" || write.Status.PreviousSpec == nil || !calls[len(calls)-1].write || write.Status.Output != "ran: 1 rows changed\n" {
		t.Errorf("a write goes on to the health check: %s %q, calls %+v", phase, msg, calls[len(calls)-1])
	}
	if phase, msg := run(fails, app); phase != cellv1.RunFailed || !strings.Contains(msg, "the database refused it") || !strings.Contains(msg, "Backup wiki-pre holds it") ||
		!strings.Contains(msg, "doesn't exist") {
		t.Errorf("a failing write: %s %q", phase, msg)
	}
	if phase, msg := run(far, app); phase != cellv1.RunFailed || !strings.Contains(msg, "could not reach the database") || !strings.Contains(msg, "Nothing changed") || strings.Contains(msg, "restore it") {
		t.Errorf("a write that never reached the database: %s %q", phase, msg)
	}
	n := len(calls)
	if phase, msg := run(unset, bare); phase != cellv1.RunFailed || !strings.Contains(msg, "not set up yet") || len(calls) != n || unset.Status.AppliedAt != nil {
		t.Errorf("a database without its login: %s %q", phase, msg)
	}
}
