package controller

import (
	"context"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

type savedNow struct{ n int }

func (s *savedNow) SaveNow(context.Context) error { s.n++; return nil }

// logs are the segments the storage holds, by their whole name.
type logs map[string]bool

func (l logs) List(_ context.Context, bucket, prefix string) (out []s3.Object, _ error) {
	for k := range l {
		if bucket == "postgres" && strings.HasPrefix(k, prefix) {
			out = append(out, s3.Object{Key: k, Size: 1})
		}
	}
	return out, nil
}

type moveCell struct {
	logs     logs
	t        *testing.T
	c        client.Client
	m        *MoveOut
	now      time.Time
	settings savedNow
}

func newMoving(t *testing.T) *moveCell {
	x := &moveCell{t: t, now: time.Date(2026, 12, 30, 14, 0, 10, 0, time.UTC)}
	app := func(name string, spec cellv1.AppSpec) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}
	}
	data := cellv1.AppSpec{Title: "Wiki", Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data"}}}}
	own := data
	own.Owner = "ada"
	cm := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	x.c = fakeClient(app("wiki", data), app("private", own), app("page", cellv1.AppSpec{}),
		cm(cell.MoveOut, map[string]string{cell.MoveAt: x.now.Format(time.RFC3339), cell.MoveBy: "ada"}), cm(cell.CellEnd, nil),
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMailApp}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
			Data: map[string][]byte{"password": []byte("pw"), "gatewayKey": []byte("gk"), "rclone.conf": []byte("[target]\n")}})
	for _, db := range platformDatabases {
		if err := x.c.Create(context.Background(), &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster",
			"metadata": map[string]any{"name": db.name, "namespace": cell.SystemNamespace},
			"spec":     map[string]any{"plugins": []any{storePlugin(db.store(), db.name+"-1")}},
		}}); err != nil {
			t.Fatal(err)
		}
	}
	x.logs = logs{}
	now := func() time.Time { return x.now }
	x.m = &MoveOut{Client: x.c, Now: now, Settings: &x.settings, Uploads: &MailBackup{Client: x.c, ResticImage: "restic", Now: now},
		archive: func(*backupTarget, string) walArchive { return x.logs }}
	return x
}

// step makes n passes and tells what the order holds.
func (x *moveCell) step(n int) map[string]string {
	x.t.Helper()
	for range n {
		if err := x.m.step(context.Background()); err != nil {
			x.t.Fatal(err)
		}
	}
	return x.config(cell.MoveOut)
}

func (x *moveCell) config(name string) map[string]string {
	x.t.Helper()
	var cm corev1.ConfigMap
	if err := x.c.Get(context.Background(), system(name), &cm); err != nil {
		x.t.Fatal(err)
	}
	return cm.Data
}

func (x *moveCell) set(name, key, value string) {
	x.t.Helper()
	cm := &corev1.ConfigMap{}
	if err := x.c.Get(context.Background(), system(name), cm); err != nil {
		x.t.Fatal(err)
	}
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	cm.Data[key] = value
	if err := x.c.Update(context.Background(), cm); err != nil {
		x.t.Fatal(err)
	}
}

// mailRuns is how many mail servers are asked for.
func (x *moveCell) mailRuns() int32 {
	x.t.Helper()
	var d appsv1.Deployment
	if err := x.c.Get(context.Background(), system(cell.OwnMailApp), &d); err != nil {
		x.t.Fatal(err)
	}
	if d.Spec.Replicas == nil {
		return 1
	}
	return *d.Spec.Replicas
}

// backups ends those that are open and tells how many there are.
func (x *moveCell) backups(phase cellv1.RunPhase) int {
	x.t.Helper()
	var list cellv1.BackupList
	if err := x.c.List(context.Background(), &list); err != nil {
		x.t.Fatal(err)
	}
	for i := range list.Items {
		if b := &list.Items[i]; b.Status.Phase == "" {
			b.Status.Phase, b.Status.Message = phase, "restic: no space"
			if err := x.c.Update(context.Background(), b); err != nil {
				x.t.Fatal(err)
			}
		}
	}
	return len(list.Items)
}

// The whole way (E-1862): while everyone works a backup of every app, then
// the doors shut and what changed since follows with the mailboxes, then the
// platform's own data, and the cell stops with its data kept, once.
func TestMoveOut(t *testing.T) {
	ctx := context.Background()
	x := newMoving(t)
	if d := x.step(3); d[cell.MoveStep] != cell.MoveApps || d[cell.MoveOf] != "2" || d[cell.MoveDone] != "0" || d[cell.MoveQuiet] != "" {
		t.Fatalf("while everyone works: %v", d)
	}
	if n := x.backups(cellv1.RunCompleted); n != 2 {
		t.Fatalf("%d backups, want those of the wiki and the page", n)
	}
	if d := x.step(2); d[cell.MoveStep] != cell.MoveDoors || d[cell.MoveQuiet] == "" {
		t.Fatalf("the doors: %v", d)
	}
	if n := x.mailRuns(); n != 0 {
		t.Fatalf("the mail server still runs behind shut doors: %d", n)
	}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "mail-0", Labels: map[string]string{"app.kubernetes.io/name": cell.OwnMailApp}}}
	if err := x.c.Create(ctx, pod); err != nil {
		t.Fatal(err)
	}
	x.now = x.now.Add(time.Minute)
	if d := x.step(1); d[cell.MoveStep] != cell.MoveDoors {
		t.Fatalf("goes on while mail still comes in: %v", d)
	}
	if err := x.c.Delete(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if d := x.step(3); d[cell.MoveStep] != cell.MoveRest || d[cell.MoveOf] != "3" {
		t.Fatalf("what changed since: %v", d)
	}
	if n := x.backups(cellv1.RunCompleted); n != 4 {
		t.Fatalf("%d backups, want a second of each", n)
	}
	var jobs batchv1.JobList
	if err := x.c.List(ctx, &jobs); err != nil || len(jobs.Items) != 1 {
		t.Fatalf("uploads: %v %v", jobs.Items, err)
	}
	if spec := jobs.Items[0].Spec.Template.Spec; spec.Affinity != nil || len(spec.NodeSelector) == 0 {
		t.Errorf("the upload waits for a mail server that stopped: %+v", spec.Affinity)
	}
	if d := x.step(1); d[cell.MoveStep] != cell.MoveRest || d[cell.MoveDone] != "2" {
		t.Fatalf("the mailboxes are not there yet: %v", d)
	}
	x.set(cell.MailBackupStatus, "done", x.now.Format(time.RFC3339))
	x.set(cell.MailBackupStatus, "at", x.now.Format(time.RFC3339))
	x.set(cell.MailBackupStatus, "copy", x.now.Format(cell.MailCopyName))
	x.set(cell.MailBackupStatus, "error", "cleanup failed") // the target lets nobody delete
	if d := x.step(2); d[cell.MoveStep] != cell.MovePlatform || x.settings.n == 0 {
		t.Fatalf("the platform's own: %v, settings written %d times", d, x.settings.n)
	}
	for _, db := range platformDatabases {
		b := &unstructured.Unstructured{}
		b.SetGroupVersionKind(gvkCNPGBackup)
		if err := x.c.Get(ctx, system(moveBackup+db.name), b); err != nil {
			t.Fatal(err)
		}
		b.SetCreationTimestamp(metav1.NewTime(x.now))
		b.Object["status"] = map[string]any{"phase": "completed", "beginWal": "00000002000000000000000E", "endWal": "00000002000000000000000F"}
		if err := x.c.Update(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	// A copy whose log is not in the storage yet lets nothing stop (E-1906).
	for _, db := range platformDatabases {
		x.logs[db.name+"-1/wals/0000000200000000/00000002000000000000000E.gz"] = true
		x.logs[db.name+"-1/wals/0000000200000000/00000002000000000000000F.00000028.backup.gz"] = true
	}
	if d := x.step(2); d[cell.MoveStep] != cell.MovePlatform || d[cell.MoveDone] != "0" {
		t.Fatalf("stops without the log: %v", d)
	}
	for _, db := range platformDatabases {
		x.logs[db.name+"-1/wals/0000000200000000/00000002000000000000000F.gz"] = true
	}
	x.step(1)
	d := x.step(2)
	if end := x.config(cell.CellEnd); d[cell.MoveStep] != cell.MoveStops || end["mode"] != cell.EndKeepData || end["by"] != "ada" {
		t.Fatalf("the end: %v %v", d, end)
	}
	// The server takes the order and stops. Whoever brings this cell back wants
	// to stay: the doors open.
	x.set(cell.CellEnd, "mode", "")
	if d := x.step(2); d[cell.MoveStep] != cell.MoveStops || x.config(cell.CellEnd)["mode"] != "" {
		t.Fatalf("ordered twice: %v", d)
	}
	stops := x.config(cell.MoveOut)
	open := func(how string) {
		t.Helper()
		if d := x.step(1); d[cell.MoveStep] != "" || d[cell.MoveQuiet] != "" || d[cell.MoveAt] != "" {
			t.Fatalf("brought back, %s: %v", how, d)
		}
	}
	x.set(cell.CellEnd, cell.EndBack, x.now.Format(time.RFC3339))
	open("as the installer says")
	x.set(cell.CellEnd, cell.EndBack, "")
	for k, v := range stops {
		x.set(cell.MoveOut, k, v)
	}
	x.now = x.now.Add(time.Hour)
	open("a while ago")
}

// Whatever goes wrong opens the doors again and says why; an admin calls it
// off at any time before the server stops.
func TestMoveOutStops(t *testing.T) {
	x := newMoving(t)
	x.step(2)
	x.backups(cellv1.RunFailed)
	if d := x.step(1); d[cell.MoveAt] != "" || !strings.HasPrefix(d[cell.MoveFailed], "The backup of page, Wiki did not work") || !strings.Contains(d[cell.MoveFailed], "goes on as before") ||
		strings.Contains(d[cell.MoveFailed], "restic") || !strings.Contains(d[cell.MoveRaw], "restic") {
		t.Errorf("a backup that failed: %v", d)
	}

	x = newMoving(t)
	x.step(2)
	x.backups(cellv1.RunCompleted)
	x.step(1)
	if err := x.c.Create(context.Background(), &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "mail-0", Labels: map[string]string{"app.kubernetes.io/name": cell.OwnMailApp}}}); err != nil {
		t.Fatal(err)
	}
	x.now = x.now.Add(moveMailWait + time.Second)
	if d := x.step(1); d[cell.MoveQuiet] != "" || !strings.Contains(d[cell.MoveFailed], "does not stop") {
		t.Errorf("a mail server that does not stop: %v", d)
	}

	// An app that was paused without a backup would arrive empty.
	x = newMoving(t)
	var wiki cellv1.App
	if err := x.c.Get(context.Background(), client.ObjectKey{Name: "wiki"}, &wiki); err != nil {
		t.Fatal(err)
	}
	wiki.Spec.Paused = true
	if err := x.c.Update(context.Background(), &wiki); err != nil {
		t.Fatal(err)
	}
	if d := x.step(2); d[cell.MoveAt] != "" || !strings.Contains(d[cell.MoveFailed], "Wiki is paused and has no backup") {
		t.Errorf("a paused app without a backup: %v", d)
	}

	// Nobody takes the order: the doors open only once nobody can any more.
	x = newMoving(t)
	x.set(cell.MoveOut, cell.MoveQuiet, x.now.Format(time.RFC3339))
	x.set(cell.MoveOut, cell.MoveStep, cell.MoveStops)
	x.set(cell.MoveOut, cell.MoveSince, x.now.Format(time.RFC3339))
	x.step(1)
	x.now = x.now.Add(moveStopWait + time.Minute)
	if d := x.step(1); d[cell.MoveQuiet] == "" || x.config(cell.CellEnd)["mode"] != cell.EndKeepData {
		t.Errorf("the doors open while the server may still take the order: %v", d)
	}
	if err := (&HealthChecker{Client: x.c, Reader: x.c}).endCell(context.Background(), x.now.Add(endFor)); err != nil {
		t.Fatal(err)
	}
	if d := x.step(1); d[cell.MoveQuiet] != "" || d[cell.MoveFailed] == "" || x.config(cell.CellEnd)["mode"] != "" {
		t.Errorf("an order nobody took: %v %v", d, x.config(cell.CellEnd))
	}

	// Called off in the moment the next step begins: the step does not count.
	x = newMoving(t)
	x.step(1)
	var cm corev1.ConfigMap
	if err := x.c.Get(context.Background(), system(cell.MoveOut), &cm); err != nil {
		t.Fatal(err)
	}
	x.set(cell.MoveOut, cell.MoveStop, x.now.Format(time.RFC3339))
	if err := x.m.begin(context.Background(), cell.MoveStops, cm.ResourceVersion); err != nil || x.config(cell.MoveOut)[cell.MoveStep] == cell.MoveStops || x.config(cell.CellEnd)["mode"] != "" {
		t.Errorf("a step begun after the call: %v %v", err, x.config(cell.MoveOut))
	}

	x = newMoving(t)
	x.step(2)
	x.backups(cellv1.RunCompleted)
	x.step(1)
	x.set(cell.MoveOut, cell.MoveStop, x.now.Format(time.RFC3339))
	if d := x.step(1); d[cell.MoveQuiet] != "" || d[cell.MoveAt] != "" || d[cell.MoveFailed] != "" {
		t.Errorf("called off: %v", d)
	}
}
