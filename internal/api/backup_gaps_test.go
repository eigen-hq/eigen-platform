package api

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The apps without a working backup, by the rule of the health warnings:
// apps without data and personal apps never show; viewers get no reason,
// an agent only its own app (E-263).
func TestBackupGaps(t *testing.T) {
	// The harness's clock.
	ago := func(d time.Duration) metav1.Time {
		return metav1.NewTime(time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC).Add(-d))
	}
	app := func(name, schedule string, created time.Duration, data bool, owner string) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: ago(created)}}
		a.Spec.Backup.Schedule, a.Spec.Needs.Bucket, a.Spec.Owner = schedule, data, owner
		return a
	}
	backup := func(name, app string, phase cellv1.RunPhase, ended time.Duration, message string) *cellv1.Backup {
		b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: ago(ended + time.Minute)}, Spec: cellv1.BackupSpec{App: app}}
		done := ago(ended)
		b.Status.Phase, b.Status.CompletedAt, b.Status.Message = phase, &done, message
		b.Status.Keys = app != "old"
		return b
	}
	h := newHarness(t, []client.Object{
		app("notes", "", 48*time.Hour, true, ""), backup("notes-1", "notes", cellv1.RunCompleted, 26*time.Hour, ""),
		backup("notes-2", "notes", cellv1.RunFailed, 2*time.Hour, "restic: no answer"),
		app("wiki", "daily", 48*time.Hour, true, ""), backup("wiki-1", "wiki", cellv1.RunCompleted, 3*time.Hour, ""),
		app("chat", "weekly", 2*time.Hour, true, ""),
		// Its copy is there, but without the app's keys (E-501).
		app("old", "daily", 48*time.Hour, true, ""), backup("old-1", "old", cellv1.RunCompleted, 3*time.Hour, ""),
		app("plain", "daily", 48*time.Hour, false, ""),
		app("fresh", "daily", 10*time.Minute, true, ""),
		app("mine", "daily", 48*time.Hour, true, "lea"),
	}...)
	code, body := h.do("GET", "/v0/backup-gaps", "admin", nil)
	list, _ := body.([]any)
	if code != 200 || len(list) != 4 {
		t.Fatalf("admin: %d %v", code, body)
	}
	chat, fresh, notes, old := list[0], list[1], list[2], list[3]
	// Just installed: nothing to warn of, and no copy yet either.
	if field(fresh, "app") != "fresh" || field(fresh, "state") != "new" || field(fresh, "lastCopy") != nil {
		t.Errorf("fresh: %v", fresh)
	}
	if field(old, "app") != "old" || field(old, "state") != "incomplete" || field(old, "lastCopy") == nil {
		t.Errorf("old: %v", old)
	}
	if field(chat, "app") != "chat" || field(chat, "state") != "none" || field(chat, "schedule") != "weekly" || field(chat, "lastCopy") != nil {
		t.Errorf("chat: %v", chat)
	}
	if field(notes, "app") != "notes" || field(notes, "state") != "failed" || field(notes, "schedule") != "daily" ||
		field(notes, "message") != "restic: no answer" || field(notes, "lastCopy") == nil || field(notes, "failedAt") == nil || field(notes, "running") != false {
		t.Errorf("notes: %v", notes)
	}
	if _, body := h.do("GET", "/v0/backup-gaps", "viewer", nil); field(body.([]any)[2], "message") != nil {
		t.Errorf("viewer sees why: %v", body)
	}
	// The harness's agent works on notes.
	if code, body := h.do("GET", "/v0/backup-gaps", "agent", nil); code != 200 || len(body.([]any)) != 1 || field(body.([]any)[0], "app") != "notes" {
		t.Errorf("agent: %d %v", code, body)
	}
}

// A completed backup says which parts of the app it has, by name and never
// by value (E-501).
func TestBackupHolds(t *testing.T) {
	full := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "notes-2"}, Spec: cellv1.BackupSpec{App: "notes"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, Claims: []string{"data"}, Dump: "mariadb", Bucket: true, Keys: true}}
	old := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "notes-1"}, Spec: cellv1.BackupSpec{App: "notes"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, Claims: []string{"data"}}}
	failed := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "notes-0"}, Spec: cellv1.BackupSpec{App: "notes"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunFailed, Database: &cellv1.DatabaseBackup{ServerName: "s"}}}
	h := newHarness(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}}, full, old, failed)
	_, body := h.do("GET", "/v0/backups", "admin", nil)
	got := map[string]string{}
	for _, b := range body.([]any) {
		got[field(b, "name").(string)] = fmt.Sprint(field(b, "holds"))
	}
	if want := map[string]string{"notes-2": "[files database bucket keys]", "notes-1": "[files]", "notes-0": "<nil>"}; !maps.Equal(got, want) {
		t.Errorf("holds %v, want %v", got, want)
	}
}

// An agent starts a backup of the app its task is about, no other (E-265).
func TestAgentStartsBackup(t *testing.T) {
	h := newHarness(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}}, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}})
	if code, body := h.do("POST", "/v0/apps/notes/backups", "agent", nil); code != 201 {
		t.Errorf("own app: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/wiki/backups", "agent", nil); code != 403 {
		t.Errorf("another app: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/apps/notes/backups", "viewer", nil); code != 403 {
		t.Errorf("viewer: %d", code)
	}
}

// One request backs up every app, or the apps named, at once; apps the
// platform keeps no backups of are skipped with the reason, and the batch
// lists the result per app (E-401). An agent backs up only its task's app.
func TestBackupBatch(t *testing.T) {
	app := func(name string, edit func(*cellv1.App)) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}}
		a.Spec.Needs.Bucket = true
		if edit != nil {
			edit(a)
		}
		return a
	}
	h := newHarness(t, app("notes", nil), app("wiki", nil), app("mine", func(a *cellv1.App) { a.Spec.Owner = "lea" }),
		app("assistant-lea", func(a *cellv1.App) { a.Spec.Owner, a.Spec.Assistant = "lea", &cellv1.AssistantSettings{} }),
		app("plain", func(a *cellv1.App) { a.Spec.Needs.Bucket = false }),
		app("wiki-copy", func(a *cellv1.App) { a.Spec.CopyOf = &cellv1.CopyOf{App: "wiki", Backup: "wiki-1"} }),
		app("wiki-rtest", func(a *cellv1.App) {
			a.Labels = map[string]string{cellv1.LabelRestoreTest: "wiki"}
			a.Spec.CopyOf = &cellv1.CopyOf{App: "wiki", Backup: "wiki-1"}
		}))
	mem := &store.Memory{}
	h.server.Actions = mem
	// on is what the record says the last call backed up: no app is every app.
	on := func() []string {
		last, _ := mem.Actions(t.Context(), store.ActionFilter{Limit: 1})
		return slices.DeleteFunc(last[0].Targets, func(t string) bool { return !strings.HasPrefix(t, "app/") })
	}
	code, body := h.do("POST", "/v0/backups", "admin", map[string]any{})
	if code != 201 {
		t.Fatalf("all: %d %v", code, body)
	}
	if got := on(); len(got) != 0 {
		t.Errorf("all, on record: %v", got)
	}
	batch, _ := field(body, "batch").(string)
	started, _ := field(body, "backups").([]any)
	skipped, _ := field(body, "skipped").([]any)
	if batch == "" || len(started) != 3 || field(started[0], "app") != "assistant-lea" || field(started[1], "app") != "notes" || field(started[2], "app") != "wiki" ||
		field(started[0], "batch") != batch || field(started[0], "reason") != "manual, by admin-user, all apps at once" {
		t.Errorf("started: %v", body)
	}
	if len(skipped) != 3 || field(skipped[0], "app") != "mine" || field(skipped[1], "app") != "plain" || field(skipped[2], "app") != "wiki-copy" ||
		field(skipped[1], "reason") != "it keeps no data" {
		t.Errorf("skipped (the restore test's copy not even named): %v", skipped)
	}
	if code, body := h.do("GET", "/v0/backups?batch="+batch, "viewer", nil); code != 200 || len(body.([]any)) != 3 {
		t.Errorf("the batch: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/backups?batch=other", "viewer", nil); code != 200 || len(body.([]any)) != 0 {
		t.Errorf("another batch: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/backups", "admin", map[string]any{"apps": []string{"wiki", "nope"}}); code != 404 {
		t.Errorf("an unknown app: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/backups", "viewer", map[string]any{}); code != 403 {
		t.Errorf("viewer: %d", code)
	}
	// The same second again: each app is skipped, nothing is lost.
	if code, body := h.do("POST", "/v0/backups", "admin", map[string]any{"apps": []string{"notes"}}); code != 201 ||
		field(field(body, "skipped").([]any)[0], "reason") != "a backup of it started this second already" {
		t.Errorf("same second: %d %v", code, body)
	}
	h.server.Now = func() time.Time { return time.Now().Add(time.Minute) }
	if code, body := h.do("POST", "/v0/backups", "admin", map[string]any{"apps": []string{"notes"}}); code != 201 || !slices.Equal(on(), []string{"app/notes"}) {
		t.Errorf("one app, on record: %d %v %v", code, body, on())
	}
	// The harness's agent works on notes.
	h = newHarness(t, app("notes", nil), app("wiki", nil))
	if code, body := h.do("POST", "/v0/backups", "agent", map[string]any{"apps": []string{"wiki"}}); code != 403 {
		t.Errorf("agent, another app: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/backups", "agent", map[string]any{}); code != 201 || len(field(body, "backups").([]any)) != 1 ||
		field(field(body, "backups").([]any)[0], "app") != "notes" {
		t.Errorf("agent: %d %v", code, body)
	}
}

// A completed backup is kept beyond the retention until an admin releases
// it; an agent on the app's task may keep it, not release it. A backup that
// did not complete, one on the former target and one of a removed app are
// not kept (E-403).
func TestKeepBackup(t *testing.T) {
	backup := func(name, app string, phase cellv1.RunPhase, labels map[string]string) *cellv1.Backup {
		return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels}, Spec: cellv1.BackupSpec{App: app},
			Status: cellv1.BackupStatus{Phase: phase, VolumesSnapshot: "s-" + name}}
	}
	h := newHarness(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}}, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}},
		backup("notes-1", "notes", cellv1.RunCompleted, nil), backup("notes-2", "notes", cellv1.RunFailed, nil),
		backup("notes-0", "notes", cellv1.RunCompleted, map[string]string{cellv1.LabelFormerTarget: "true"}),
		backup("wiki-1", "wiki", cellv1.RunCompleted, nil), backup("gone-1", "gone", cellv1.RunCompleted, nil))
	keep := func(name, role, method string) (int, any) {
		return h.do(method, "/v0/backups/"+name+"/keep", role, nil)
	}
	if code, body := keep("notes-1", "agent", "PUT"); code != 200 || field(body, "keep") != true || field(body, "kept") != nil {
		t.Errorf("agent keeps: %d %v", code, body)
	}
	if code, body := keep("wiki-1", "agent", "PUT"); code != 403 {
		t.Errorf("agent, another app: %d %v", code, body)
	}
	if code, body := keep("notes-1", "agent", "DELETE"); code != 403 {
		t.Errorf("agent releases: %d %v", code, body)
	}
	if code, _ := keep("wiki-1", "viewer", "PUT"); code != 403 {
		t.Errorf("viewer: %d", code)
	}
	for name, want := range map[string]string{
		"notes-2": "This backup was not finished",
		"notes-0": "This backup lies in the place you used before",
		"gone-1":  "gone was removed",
		"none":    "This backup is not there any more",
	} {
		if code, body := keep(name, "admin", "PUT"); (code != 409 && code != 404) || field(body, "error") != want {
			t.Errorf("%s: %d %v", name, code, body)
		}
	}
	if code, body := keep("notes-1", "admin", "DELETE"); code != 200 || field(body, "keep") != nil {
		t.Errorf("admin releases: %d %v", code, body)
	}
	var b cellv1.Backup
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "notes-1"}, &b); err != nil || b.Spec.Keep {
		t.Errorf("released: %v %v", b.Spec, err)
	}
}
