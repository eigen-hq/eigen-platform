package api

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format/formattest"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The JSON the cell keeps in ConfigMaps and Secrets of its system
// namespace and writes into an export keeps its form, or a step in
// internal/format brings an older one along (E-670). A setting that is new
// gets a line here. What only the last look found (a status) is left out:
// it is written anew. The resources and the installer: deploy, TestFormats.
func TestFormats(t *testing.T) {
	t.Parallel()
	var guard mailGuardState
	for kind, v := range map[string]any{
		"ConfigMap/cell-bookings/*":            bookingsKey{},
		"ConfigMap/cell-budget/budget.json":    Budget{},
		"ConfigMap/cell-capabilities/*":        saidJobs{},
		"ConfigMap/cell-database-clients/*":    cell.DatabaseClient{},
		"ConfigMap/cell-devices/settings.json": DeviceSettings{},
		"ConfigMap/cell-machines/*":            cell.Machine{},
		"ConfigMap/cell-mail-guard/held":       guard.Held,
		"ConfigMap/cell-mail-guard/counts":     guard.Counts,
		"ConfigMap/cell-places/places.json":    []cell.Place{},
		"ConfigMap/cell-processing/*":          saidProcessing{},
		"ConfigMap/cell-protection/senders":    cell.Protection{}.Senders,
		"ConfigMap/cell-protection/reputation": cell.Protection{}.Reputation,
		"ConfigMap/cell-sensor/*":              cell.Allowance{},
		"ConfigMap/cell-platform-updates/wish": cell.PlatformUpdateWish{},
		"ConfigMap/cell-platform-updates/run":  cell.PlatformUpdateRun{},
		"ConfigMap/cell-updates/postponed":     map[string]cell.Postponement{},
		"Secret/cell-app-keys/*":               cell.AppKey{},
		"Secret/cell-mail-revoke/revoked":      map[string]mailRevoked{},
		"Secret/cell-mcp-servers/*":            remoteCred{},
		"Secret/cell-remote-agents/*":          remoteCred{},
		"Secret/cell-tool-logins/*":            toolSignin{},
		"Secret/cell-my-tools-*/*":             myTool{},
		"export/export.json":                   cell.ExportIndex{},
		"export/people/people.json":            exportPerson{},
		"export/people/groups.json":            exportGroup{},
		"export/mail/mailboxes.json":           cell.ExportMailbox{},
		"export/knowledge/entries.json":        exportEntry{},
		"export/settings/settings.json":        exportSettingsFile{},
	} {
		formattest.Keep(t, kind, formattest.Type(v))
	}
	// The providers of models: plain text under each one's name.
	formattest.Keep(t, "Secret/"+cell.ModelSettings, formattest.Names(cell.ModelsOrder, cell.ModelsTokensPerHour, cell.ModelsLongContextModel, cell.ModelsLongContextTokens,
		"{}.provider", "{}.model", "{}.fast", "{}.baseUrl", "{}.apiKey"))
}

// An export of format 2, as a cell wrote it on 2026-12-22, comes into every
// later cell. Never change the files in testdata/export-format-2: a step
// in internal/format is what is missing when this fails.
func TestMoveInFromFormat2(t *testing.T) {
	ctx := context.Background()
	s3, url := newFakeS3(t)
	folder := "example.org-2026-11-19-120500"
	files := map[string][]byte{}
	old := os.DirFS("testdata/export-format-2")
	if err := fs.WalkDir(old, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files[p], err = fs.ReadFile(old, p)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s3.buckets[folder] = files

	h := exportCell(t, url)
	box := &fakeArchive{fakeMailboxes: &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}, folders: map[string][]stalwart.Folder{}, mail: map[string][]string{}}
	h.server.Mailboxes = box
	if code, body := h.do("POST", "/v0/move-in", "admin", map[string]any{"folder": folder}); code != 202 {
		t.Fatalf("move: %d %v", code, body)
	}
	for _, st := range waitMoved(t, h.server).Steps {
		if st.Phase != string(cellv1.RunCompleted) {
			t.Errorf("step %s: %s %s", st.Name, st.Phase, st.Message)
		}
	}
	ids := h.server.Identity.(*fakeIdentity)
	if u := ids.users["ada"]; u.UID != "uid-ada" || u.Name != "Ada L" || u.Email != "ada@example.org" || len(u.Groups) != 1 {
		t.Errorf("ada came as %+v", u)
	}
	if ids.users["bob"].Active {
		t.Error("bob was locked and came unlocked")
	}
	if got := box.mail["acc-ada/f1"]; len(got) != 1 || !strings.Contains(got[0], "Subject: plan") {
		t.Errorf("mail: %v %v", box.folders, box.mail)
	}
	if es, _ := h.server.ContextIndex.ContextEntries(ctx, store.ContextQuery{User: "uid-ada", Owners: []string{"uid-ada"}, Limit: 10}); len(es) != 1 || es[0].Body != "In the drawer." {
		t.Errorf("knowledge %v", es)
	}
	var changes cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &changes); err != nil || len(changes.Items) != 1 {
		t.Fatalf("changes %v %v", changes.Items, err)
	}
	next, _, err := changes.Items[0].Spec.Next(nil)
	if err != nil || next.Source.Image == nil || next.Source.Image.Repository != "example/notes" || next.Version != "1.0" || next.Access.Subdomain != "notes" {
		t.Errorf("notes came as %+v, %v", next, err)
	}

	// A newer cell's export says what to do.
	s3.mu.Lock()
	files["export.json"] = []byte(`{"format": 999, "apps": "another form"}`)
	s3.mu.Unlock()
	if code, body := h.do("POST", "/v0/move-in/check", "admin", map[string]any{"folder": folder}); code != 409 || field(body, "code") != "export-too-new" || field(nth(field(body, "next"), 0), "text") == nil {
		t.Errorf("a newer export: %d %v", code, body)
	}
	// One from before the apps' keys came along says so, in no words of ours,
	// is listed as what it is, and still downloads.
	s3.mu.Lock()
	files["export.json"] = []byte(`{"format": 1, "cell": "old.example.org", "completed": "2026-12-12T22:14:00Z", "complete": true, "apps": []}`)
	s3.mu.Unlock()
	code, body := h.do("POST", "/v0/move-in/check", "admin", map[string]any{"folder": folder})
	if code != 409 || field(body, "code") != "export-too-old" || !strings.Contains(field(body, "detail").(string), "12 December 2026") || strings.Contains(fmt.Sprint(field(body, "error"), field(body, "detail")), "format") {
		t.Errorf("an old export: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/exports", "admin", nil); code != 200 || field(nth(field(body, "leftovers"), 0), "state") != "old" {
		t.Errorf("an old export in the list: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/exports/"+folder+"/download", "admin", nil); code != 200 {
		t.Errorf("an old export does not download: %d %v", code, body)
	}
}
