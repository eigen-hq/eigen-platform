package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

func nov(d, h, m int) metav1.Time {
	return metav1.NewTime(time.Date(2026, 11, d, h, m, 0, 0, time.UTC))
}

// baseBackup is a completed backup of notes with a base backup in archive.
func baseBackup(name, archive string, done metav1.Time) *cellv1.Backup {
	return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: done}, Spec: cellv1.BackupSpec{App: "notes"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &done, Database: &cellv1.DatabaseBackup{ServerName: archive, BackupID: name}}}
}

// databaseApps are notes on PostgreSQL, whose database was restored once
// (archive a, retired, then b), a wiki on PostgreSQL and a MariaDB app.
func databaseApps() []*cellv1.App {
	notes := installed("notes", "oidc")
	notes.CreationTimestamp = nov(1, 0, 0)
	notes.Spec.Needs.Database = &cellv1.Database{Engine: "postgres", Size: resource.MustParse("1Gi")}
	notes.Status.Archives = []cellv1.Archive{{Name: "crypt-a"}, {Name: "crypt-b"}}
	wiki := installed("wiki", "oidc")
	wiki.CreationTimestamp = nov(1, 0, 0)
	wiki.Spec.Needs.Database = &cellv1.Database{Engine: "postgres", Size: resource.MustParse("1Gi")}
	maria := installed("maria", "none")
	maria.Spec.Needs.Database = &cellv1.Database{Engine: "mariadb", Size: resource.MustParse("2Gi")}
	return []*cellv1.App{notes, wiki, maria}
}

// A restore to a minute (E-534) starts from the newest base backup that
// ended by then, in an archive that reaches the minute; it is a restore
// change that waits for a person, also when an agent proposes it.
func TestRestoreDatabase(t *testing.T) {
	apps := databaseApps()
	h := newHarness(t, apps[0], apps[1], apps[2],
		baseBackup("notes-1", "crypt-a", nov(10, 3, 0)), baseBackup("notes-2", "crypt-a", nov(11, 3, 0)),
		baseBackup("notes-3", "crypt-b", nov(12, 3, 0)))

	// In the archive the database writes to, until now; seconds dropped.
	code, body := h.do("POST", "/v0/apps/notes/database/restore", "agent", map[string]any{"at": "2026-11-15T14:04:30Z"})
	if code != 202 || field(body, "action") != "restore" || field(body, "restores") != "notes-3" || field(body, "at") != "2026-11-15T14:04:00Z" ||
		field(body, "risk") != "high" || field(body, "approval", "decision") != nil {
		t.Fatalf("restore to a minute: %d %v", code, body)
	}
	if !strings.Contains(field(body, "reason").(string), "2026-11-15 14:04 UTC") {
		t.Errorf("reason: %v", field(body, "reason"))
	}
	// In an earlier archive, up to its newest base backup.
	if code, body = h.do("POST", "/v0/apps/notes/database/restore", "admin", map[string]any{"at": "2026-11-10T20:00:00Z"}); code != 202 || field(body, "restores") != "notes-1" {
		t.Errorf("earlier archive: %d %v", code, body)
	}
	if code, body = h.do("POST", "/v0/apps/notes/database/restore", "admin", map[string]any{"at": "2026-11-11T03:00:00Z"}); code != 202 || field(body, "restores") != "notes-2" {
		t.Errorf("end of the earlier archive: %d %v", code, body)
	}
	// Between the restore and the next backup, before the first and in
	// the future, nothing reaches.
	for _, at := range []string{"2026-11-11T12:00:00Z", "2026-11-09T12:00:00Z"} {
		code, body = h.do("POST", "/v0/apps/notes/database/restore", "admin", map[string]any{"at": at})
		if code != 409 || field(body, "code") != "outside-window" || !strings.Contains(field(body, "detail").(string), "2026-11-10 03:00 UTC to 2026-11-11 03:00 UTC, and 2026-11-12 03:00 UTC to now") {
			t.Errorf("%s: %d %v", at, code, body)
		}
	}
	// One that paused (E-1050) reaches its newest base backup, not now.
	paused := databaseApps()[0]
	paused.Status.Archives[1].Paused = &metav1.Time{Time: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)}
	code, body = newHarness(t, paused, baseBackup("notes-3", "crypt-b", nov(12, 3, 0)), baseBackup("notes-4", "crypt-b", nov(13, 3, 0))).
		do("POST", "/v0/apps/notes/database/restore", "admin", map[string]any{"at": "2026-11-15T14:04:30Z"})
	if code != 409 || !strings.Contains(field(body, "detail").(string), "2026-11-12 03:00 UTC to 2026-11-13 03:00 UTC:") {
		t.Errorf("paused: %d %v", code, body)
	}
	for _, req := range []map[string]any{{"at": "2026-11-20T00:00:00Z"}, {}} {
		if code, _ = h.do("POST", "/v0/apps/notes/database/restore", "admin", req); code != 400 {
			t.Errorf("%v: %d", req, code)
		}
	}
	code, body = h.do("POST", "/v0/apps/wiki/database/restore", "admin", map[string]any{"at": "2026-11-15T14:04:00Z"})
	if code != 409 || field(body, "code") != "outside-window" || len(field(body, "next").([]any)) == 0 {
		t.Errorf("no base backup: %d %v", code, body)
	}
	if code, body = h.do("POST", "/v0/apps/maria/database/restore", "admin", map[string]any{"at": "2026-11-15T14:04:00Z"}); code != 409 || field(body, "code") != "no-point-in-time" {
		t.Errorf("mariadb: %d %v", code, body)
	}
}

// Every app's database with its size, growth over 30 days and the spans a
// restore reaches, the one growing most first (E-534).
func TestListDatabases(t *testing.T) {
	apps := databaseApps()
	h := newHarness(t, apps[0], apps[1], apps[2], installed("plain", "none"),
		baseBackup("notes-1", "crypt-a", nov(10, 3, 0)), baseBackup("notes-2", "crypt-a", nov(11, 3, 0)),
		baseBackup("notes-3", "crypt-b", nov(12, 3, 0)))
	sizes := &store.Memory{}
	h.server.Traffic = sizes
	at := func(d, hour int) time.Time { return time.Date(2026, 11, d, hour, 0, 0, 0, time.UTC) }
	if err := sizes.RecordDatabaseSizes(context.Background(), []store.DatabaseSize{
		{App: "notes", Bytes: 9, At: time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)}, // an earlier installation's
		{App: "notes", Bytes: 1000, At: at(5, 10)},
		{App: "notes", Bytes: 1500, At: at(18, 10)},
		{App: "notes", Bytes: 2000, At: at(19, 11)},
		{App: "wiki", Bytes: 300, At: at(19, 11)},
	}); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("GET", "/v0/databases", "admin", nil)
	list, _ := body.([]any)
	if code != 200 || len(list) != 3 {
		t.Fatalf("%d %v", code, body)
	}
	notes, maria, wiki := list[0], list[1], list[2]
	if field(notes, "app") != "notes" || field(notes, "size") != 2000.0 || field(notes, "growth") != 1000.0 ||
		field(notes, "growthSince") != "2026-11-05T10:00:00Z" || field(notes, "sizeAt") != "2026-11-19T11:00:00Z" {
		t.Errorf("notes: %v", notes)
	}
	spans := field(notes, "restore").([]any)
	if len(spans) != 2 || field(spans[0], "from") != "2026-11-10T03:00:00Z" || field(spans[0], "to") != "2026-11-11T03:00:00Z" || field(spans[0], "now") != false ||
		field(spans[1], "from") != "2026-11-12T03:00:00Z" || field(spans[1], "now") != true {
		t.Errorf("spans: %v", spans)
	}
	if field(maria, "app") != "maria" || field(maria, "engine") != "mariadb" || field(maria, "size") != nil || field(maria, "room") != "2Gi" || len(field(maria, "restore").([]any)) != 0 {
		t.Errorf("maria: %v", maria)
	}
	if field(wiki, "size") != 300.0 || field(wiki, "growth") != nil {
		t.Errorf("wiki: %v", wiki)
	}
	// An agent on a task about notes reads notes' alone.
	if code, body = h.do("GET", "/v0/databases", "agent", nil); code != 200 || len(body.([]any)) != 1 || field(nth(body, 0), "app") != "notes" {
		t.Errorf("agent: %d %v", code, body)
	}
}
