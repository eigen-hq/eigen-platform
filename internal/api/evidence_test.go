package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The audit evidence of a period (E-607): a summary of what the platform
// can prove, for admins and agents in an admin's task, and the package as
// a zip whose manifest's hash the action record keeps.
func TestEvidence(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC) // the harness's clock
	at := func(d time.Duration) *metav1.Time { return new(metav1.NewTime(now.Add(-d))) }
	notes := installed("notes", "proxy")
	notes.Spec.Needs.Volumes = []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}}
	notes.Status.RestoreTest = &cellv1.RestoreTest{At: *at(30 * time.Hour), Backup: "notes-1", Passed: false, Message: "the copy did not come up"}
	notes.Status.Vulnerabilities = &cellv1.VulnCheck{At: *at(10 * time.Hour), Counts: cellv1.VulnCounts{Critical: 1, High: 2, Low: 5},
		Fixable: cellv1.VulnCounts{High: 2}, Images: []cellv1.VulnImage{{Image: "a"}, {Image: "b", Unread: "too big"}}}
	change := func(name, by string, decision string, phase cellv1.RunPhase, created time.Duration, patch string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: *at(created)},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(patch)}, Reason: "=HYPERLINK(\"x\")", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user"},
				Approval: cellv1.Approval{Required: true, Decision: decision, By: by, At: at(created - time.Minute)}},
			Status: cellv1.ChangeRequestStatus{Phase: phase, StartedAt: at(created - 2*time.Minute), FinishedAt: at(created - 3*time.Minute)}}
	}
	old := change("notes-old", "admin-user", "Approved", cellv1.RunSucceeded, 40*24*time.Hour, `{"version":"1.1"}`)
	h := newHarness(t, notes, change("notes-a", "admin-user", "Approved", cellv1.RunSucceeded, 3*time.Hour, `{"version":"1.2"}`),
		change("notes-b", cellv1.PolicyUpdates, "Approved", cellv1.RunRolledBack, 2*time.Hour, `{"version":"1.3"}`),
		change("notes-c", "admin-user", "Approved", cellv1.RunSucceeded, time.Hour, `{"needs":{"memory":"1Gi"}}`), old)
	mem := &store.Memory{}
	h.server.Actions = mem
	for _, a := range []store.Action{
		{ActorKind: store.ByOperator, Actor: operator, Action: "backup", Targets: []string{"app/notes", "backup/notes-1"}, Detail: "scheduled", Outcome: store.Succeeded, StartedAt: now.Add(-48 * time.Hour)},
		{ActorKind: store.ByPerson, Actor: "admin-user", Action: "resetSecondFactor", Targets: []string{"user/lea"}, Outcome: store.Succeeded, StartedAt: now.Add(-5 * time.Hour)},
		{ActorKind: store.ByPerson, Actor: "admin-user", Action: "createUser", Targets: []string{"user/old"}, Outcome: store.Succeeded, StartedAt: now.Add(-30 * 24 * time.Hour)},
	} {
		end := a.StartedAt.Add(time.Minute)
		a.EndedAt = &end
		if _, err := mem.RecordAction(context.Background(), a); err != nil {
			t.Fatal(err)
		}
	}
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["lea"] = keycloak.User{Username: "lea", Active: true, Joined: now.Add(-200 * 24 * time.Hour)}
	ident.users["script"] = keycloak.User{Username: "script", Active: true, Machine: true, Groups: []string{GroupAdmins}, Joined: now.Add(-time.Hour)}
	admin := ident.users["admin-user"]
	admin.LastLogin, ident.factors = new(now.Add(-time.Hour)), map[string]int{"admin-user": 1}
	ident.users["admin-user"] = admin
	ident.policy = keycloak.LoginPolicy{SecondFactorRequired: true, PasswordMinLength: 12}
	since := now.Add(-7 * 24 * time.Hour).Format(time.RFC3339)

	code, body := h.do("GET", "/v0/evidence?since="+since, "admin", nil)
	if code != 200 {
		t.Fatalf("summary: %d %v", code, body)
	}
	sections := map[string]map[string]any{}
	for _, s := range body.(map[string]any)["sections"].([]any) {
		sections[field(s, "key").(string)] = s.(map[string]any)
	}
	fact := func(key, label string) float64 {
		for _, f := range sections[key]["facts"].([]any) {
			if field(f, "label") == label {
				return field(f, "count").(float64)
			}
		}
		t.Fatalf("%s has no fact %q", key, label)
		return 0
	}
	// The old change ended before the period; a rule's decision is no person's.
	if fact("changes", "changes in all") != 3 || fact("changes", "approved by a person") != 2 || fact("changes", "decided by a rule") != 1 || fact("changes", "rolled back") != 1 {
		t.Errorf("changes: %v", sections["changes"])
	}
	if fact("audit", "actions in all") != 2 || fact("audit", "security events") != 1 || fact("access", "changes to rights") != 1 {
		t.Errorf("audit or rights: %v %v", sections["audit"], sections["access"])
	}
	gaps := func(key string) string {
		var out []string
		for _, g := range sections[key]["gaps"].([]any) {
			out = append(out, field(g, "text").(string))
		}
		return strings.Join(out, " | ")
	}
	if g := gaps("backups"); sections["backups"]["state"] != "gaps" || !strings.Contains(g, "Notes's last restore test failed.") {
		t.Errorf("backups: %v", sections["backups"])
	}
	// Lea has no second factor and has not signed in for 90 days; the gaps name nobody.
	if g := gaps("access"); !strings.Contains(g, "1 person signs in without a code from the phone (second factor).") || !strings.Contains(g, "1 account unused for 90 days") || strings.Contains(g, "lea") {
		t.Errorf("access gaps: %q", g)
	}
	// An admin service account is no admin person; a rolled back update was not applied, and a setting is no update.
	if fact("access", "with admin rights") != 1 || fact("access", "service accounts with admin rights") != 1 {
		t.Errorf("admins: %v", sections["access"])
	}
	if fact("patches", "updates applied") != 1 || !strings.HasPrefix(sections["patches"]["says"].(string), "1 update applied") {
		t.Errorf("updates: %v", sections["patches"])
	}
	// The nightly scan (E-606): what it found now, and what to fix.
	if g := gaps("vulnerabilities"); sections["vulnerabilities"]["state"] != "gaps" || sections["changes"]["state"] != "covered" ||
		g != "Notes has 2 critical or high holes with a fix. | 1 image of Notes could not be scanned." ||
		fact("vulnerabilities", "apps scanned") != 1 || fact("vulnerabilities", "critical or high") != 3 || fact("vulnerabilities", "images not scanned") != 1 {
		t.Errorf("vulnerabilities: %v", sections["vulnerabilities"])
	}

	// Agents read it in a task of an admin; viewers and auditors do not.
	if code, body := h.do("GET", "/v0/evidence?since="+since, "agent", nil); code != 200 {
		t.Errorf("agent: %d %v", code, body)
	}
	for _, who := range []string{"viewer", "auditor"} {
		if code, _ := h.do("GET", "/v0/evidence?since="+since, who, nil); code != 403 {
			t.Errorf("%s: %d", who, code)
		}
	}
	for q, want := range map[string]string{"": "no start", "?since=2026-01-01": "no time", "?since=2024-01-01T00:00:00Z": "longer than a year", "?since=2026-11-20T00:00:00Z": "ends before",
		"?since=2022-12-31T00:00:00Z&until=2023-06-01T00:00:00Z": "does not go back that far"} {
		if code, body := h.do("GET", "/v0/evidence"+q, "admin", nil); code != 400 || !strings.Contains(field(body, "error").(string), want) {
			t.Errorf("%q: %d %v", q, code, body)
		}
	}

	// The package: every file in the manifest with its hash, and the
	// manifest's hash in the record of the call that made it.
	raw, _ := json.Marshal(map[string]string{"since": since})
	req, _ := http.NewRequest("POST", h.srv.URL+"/v0/evidence", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer admin")
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	h.validate(req, raw, resp, data)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("package: %d %s", resp.StatusCode, data)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[strings.TrimPrefix(f.Name, "evidence-2026-11-12-to-2026-11-19/")] = b
	}
	hash := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	print := strings.TrimPrefix(resp.Header.Get("X-Evidence-Fingerprint"), "sha256:")
	if print != hash(files["manifest.json"]) {
		t.Errorf("fingerprint %s is not the manifest's %s", print, hash(files["manifest.json"]))
	}
	sums := strings.Split(strings.TrimSpace(string(files["SHA256SUMS"])), "\n")
	if len(sums) != 16 || len(files) != 17 {
		t.Errorf("%d sums for %d files: %v", len(sums), len(files), sums)
	}
	for _, line := range sums {
		sum, name, _ := strings.Cut(line, "  ")
		if hash(files[name]) != sum {
			t.Errorf("%s: sum %s, file %s", name, sum, hash(files[name]))
		}
	}
	if !strings.Contains(string(files["summary.html"]), "Notes&#39;s last restore test failed.") || !strings.Contains(string(files["summary.html"]), "by rule: the catalog&#39;s update in the update window") {
		t.Errorf("summary.html: %s", files["summary.html"])
	}
	// A reason that starts a formula stays text in a spreadsheet.
	if vulns, _ := csv.NewReader(bytes.NewReader(files["vulnerabilities.csv"])).ReadAll(); len(vulns) != 2 || vulns[1][5] != "2" || vulns[1][11] != "1" {
		t.Errorf("vulnerabilities.csv: %v", vulns)
	}
	rows, err := csv.NewReader(bytes.NewReader(files["changes.csv"])).ReadAll()
	if err != nil || len(rows) != 4 || rows[1][5] != "'=HYPERLINK(\"x\")" || rows[2][8] != cellv1.PolicyUpdates {
		t.Errorf("changes.csv: %v %v", rows, err)
	}
	log, _ := csv.NewReader(bytes.NewReader(files["audit-log.csv"])).ReadAll()
	if len(log) != 3 {
		t.Errorf("audit-log.csv holds the call that made it, or misses an action: %v", log)
	}
	made, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 1})
	if len(made) != 1 || made[0].Action != "createEvidence" || made[0].Outcome != store.Succeeded || !strings.Contains(made[0].Detail, "fingerprint sha256:"+print) {
		t.Errorf("record: %+v", made)
	}
}

// The record keeps each restore test, once, though the app keeps only its
// last (E-607).
func TestRecordRestoreTests(t *testing.T) {
	notes := installed("notes", "proxy")
	test := cellv1.RestoreTest{At: metav1.NewTime(time.Date(2026, 11, 18, 3, 0, 0, 0, time.UTC)), Backup: "notes-1", Passed: true, Message: "the copy came up healthy"}
	notes.Status.RestoreTest = &test
	h := newHarness(t, notes)
	mem := &store.Memory{}
	h.server.Actions = mem
	for range 2 {
		if err := h.server.recordRuns(context.Background(), map[string]bool{}); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := mem.Actions(context.Background(), store.ActionFilter{KeyPrefix: "rtest/", Limit: 10})
	if len(all) != 1 || all[0].Action != "restoreTest" || all[0].Outcome != store.Succeeded || all[0].Detail != "" ||
		strings.Join(all[0].Targets, " ") != "app/notes backup/notes-1" || !all[0].StartedAt.Equal(test.At.Time) {
		t.Errorf("restore tests: %+v", all)
	}
}

// The days of a period are the company's, as the times beside them are: one
// that starts at midnight there does not start the day before.
func TestEvidenceDaysAreTheCompanys(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	e := evidencePack{Since: time.Date(2026, 9, 27, 0, 0, 0, 0, berlin).UTC(), Until: time.Date(2026, 12, 26, 0, 55, 0, 0, berlin).UTC(), zone: berlin}
	for lang, want := range map[string][]string{
		"de": {"vom 27. September 2026 bis zum 26. Dezember 2026", "27. September 2026, 00:00 Uhr</b> bis <b>26. Dezember 2026, 00:55 Uhr"},
		"":   {"27 September 2026 to 26 December 2026", "2026-09-27 00:00 CEST (2026-09-26 22:00 UTC)"},
	} {
		e.lang = lang
		page, err := e.html()
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range want {
			if !strings.Contains(string(page), w) {
				t.Errorf("%q does not say %q:\n%.3000s", lang, w, page[bytes.Index(page, []byte("<h1>")):])
			}
		}
	}
}
