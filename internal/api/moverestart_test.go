package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// halfMoved is a cell whose API restarted in the middle of a move: ada is
// here, bob not yet; one of ada's two old mails came, beside a new one from
// outside; the app's install is recorded and not decided.
func halfMoved(t *testing.T, change func(*moveShared)) (*harness, *fakeS3, *moveShared) {
	t.Helper()
	const folder = "old.example.org-2026-11-19-110000"
	s3, url := newFakeS3(t)
	notes := installed("notes", "oidc")
	put := func(v any) []byte {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	manifest, err := yaml.Marshal(&cellv1.App{TypeMeta: metav1.TypeMeta{APIVersion: cellv1.GroupVersion.String(), Kind: "App"}, ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: notes.Spec})
	if err != nil {
		t.Fatal(err)
	}
	var mbox bytes.Buffer
	for _, m := range []string{"Subject: one\r\n\r\nfirst\r\n", "Subject: two\r\n\r\nsecond mail\r\n"} {
		if err := stalwart.WriteMbox(&mbox, stalwart.Message{Received: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)}, []byte(m)); err != nil {
			t.Fatal(err)
		}
	}
	s3.buckets[folder] = map[string][]byte{
		"export.json": put(cell.ExportIndex{Format: format.Current, Cell: "old.example.org", Folder: folder, Complete: true,
			Apps: []cellv1.ExportedApp{{Name: "notes", Title: "Notes", Phase: cellv1.RunCompleted}}}),
		"people/people.json":  put([]exportPerson{{Username: "ada", ID: "uid-ada"}, {Username: "bob", ID: "uid-bob", Locked: true}, {Username: "admin-user", ID: "uid-x", Locked: true}}),
		"apps/notes/app.yaml": manifest,
		"mail/mailboxes.json": put([]cell.ExportMailbox{{Username: "ada", Messages: 2, Folders: []cell.ExportMailFolder{{Name: "Inbox", File: "Inbox.mbox", Role: "inbox", Messages: 2}}}}),
		"mail/ada/Inbox.mbox": mbox.Bytes(),
	}
	h := exportCell(t, url,
		&cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "notes-install-1", Labels: map[string]string{cellv1.LabelMovedIn: folder}},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "install", Patch: &apiextensionsv1.JSON{Raw: put(notes.Spec)}}})
	id := h.server.Identity.(*fakeIdentity)
	id.users["ada"] = keycloak.User{UID: "uid-ada", Username: "ada", Active: true}
	id.users["admin-user"] = keycloak.User{UID: "uid-admin", Username: "admin-user", Active: true}
	h.server.Mailboxes = &fakeArchive{fakeMailboxes: &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{"ada": {Name: "ada", Created: time.Now()}}},
		folders: map[string][]stalwart.Folder{"acc-ada": {{ID: "f0", Path: "Inbox", Role: "inbox"}}},
		mail:    map[string][]string{"acc-ada/f0": {"Subject: new here\r\n\r\nfrom outside, today\r\n", "Subject: one\r\n\r\nfirst\r\n"}}}
	step := func(name string, p cellv1.RunPhase) moveStep { return moveStep{Name: name, Phase: string(p), Done: 1} }
	v := &moveShared{Run: &moveRun{Folder: folder, From: "old.example.org", By: "admin-user", Started: h.server.now(), Phase: string(cellv1.RunRunning),
		Steps: []moveStep{step("groups", cellv1.RunCompleted), step("people", cellv1.RunRunning), step("mail", cellv1.RunPending), step("apps", cellv1.RunPending)}},
		Apps: []moveApp{{Name: "notes", Title: "Notes", What: "bring"}}, People: []string{"ada", "bob"}, ByID: "uid-admin", At: time.Now().Add(-2 * moveQuiet)}
	change(v)
	h.server.putMove(*v)
	return h, s3, v
}

// goOn is two passes of goOnMoving, a beat apart.
func goOn(t *testing.T, s *Server) error {
	t.Helper()
	if err := s.goOnMoving(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s.goOnMoving(context.Background())
}

// A move goes on by itself after a restart of the API, from the step it
// stood in, and brings nothing twice (E-631).
func TestMoveGoesOnAfterRestart(t *testing.T) {
	ctx := context.Background()
	h, _, _ := halfMoved(t, func(*moveShared) {})
	if run, _, err := h.server.moveNow(ctx); err != nil || run.Ended != nil || !strings.Contains(run.current().Message, "goes on by itself") {
		t.Errorf("before it goes on: %+v %v", run, err)
	}
	if err := goOn(t, h.server); err != nil {
		t.Fatal(err)
	}
	run, people, err := h.server.moveNow(ctx)
	if err != nil || run.Ended == nil || run.Phase != string(cellv1.RunCompleted) || run.Resumed != 1 || !slices.Equal(people, []string{"ada", "bob"}) {
		t.Fatalf("after: %+v %v %v", run, people, err)
	}
	for i, want := range []moveStep{{Name: "groups", Done: 1}, {Name: "people", Done: 2, Total: 2}, {Name: "mail", Done: 2, Total: 2}, {Name: "apps", Done: 1, Total: 1}} {
		want.Phase = string(cellv1.RunCompleted)
		if run.Steps[i] != want {
			t.Errorf("step %+v, want %+v", run.Steps[i], want)
		}
	}
	id := h.server.Identity.(*fakeIdentity)
	if id.made != 1 || id.users["bob"].Active || id.users["bob"].UID != "uid-bob" {
		t.Errorf("people: %d made, bob %+v", id.made, id.users["bob"])
	}
	if !id.users["admin-user"].Active {
		t.Error("the move locked the admin who was here before it")
	}
	if got := h.server.Mailboxes.(*fakeArchive).mail["acc-ada/f0"]; len(got) != 3 || !strings.Contains(got[2], "Subject: two") {
		t.Errorf("mail: %q", got)
	}
	if o, err := h.server.mailboxOwners(ctx); err != nil || !strings.HasSuffix(o["ada"], " uid-ada") {
		t.Errorf("whose mailbox: %v %v", o, err)
	}
	var changes cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &changes); err != nil || len(changes.Items) != 1 || changes.Items[0].Spec.Approval.Decision != "Approved" || changes.Items[0].Spec.Approval.By != "admin-user" {
		t.Errorf("installs: %+v %v", changes.Items, err)
	}
	// The same export again: what ada deleted since stays deleted.
	h.server.Mailboxes.(*fakeArchive).mail["acc-ada/f0"] = nil
	if code, body := h.do("POST", "/v0/move-in", "admin", map[string]any{"folder": run.Folder}); code != 202 {
		t.Fatalf("again: %d %v", code, body)
	}
	if run := waitMoved(t, h.server); run.Resumed != 0 || len(h.server.Mailboxes.(*fakeArchive).mail["acc-ada/f0"]) != 0 {
		t.Errorf("again: %+v", run)
	}
}

// meanwhile does something else as soon as a mail is brought in.
type meanwhile struct {
	*fakeArchive
	do func()
}

func (m *meanwhile) Import(ctx context.Context, account, folder string, msg stalwart.Message, raw []byte) error {
	if m.do != nil {
		m.do()
		m.do = nil
	}
	return m.fakeArchive.Import(ctx, account, folder, msg, raw)
}

// An update that looks at the cell's data in the middle of a move does not end
// it: what the move writes waits, and then it goes on (E-1580). One that failed
// there would stay so; only one that stands still is taken up by the next API.
func TestMoveWaitsForAnUpdate(t *testing.T) {
	ctx := context.Background()
	h, _, v := halfMoved(t, func(v *moveShared) { v.Run.Ended = new(time.Now()) })
	h.writesAsKept(t)
	looks, note := make(chan error, 1), updateLooks()
	h.server.Mailboxes = &meanwhile{fakeArchive: h.server.Mailboxes.(*fakeArchive), do: func() { looks <- h.kube.Create(ctx, note) }}
	// Somebody started it, and has their answer long before.
	if code, body := h.do("POST", "/v0/move-in", "admin", map[string]any{"folder": v.Run.Folder}); code != http.StatusAccepted {
		t.Fatalf("the move did not start: %d %v", code, body)
	}
	if err := <-looks; err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if run, _, err := h.server.moveNow(ctx); err != nil || run.Ended != nil {
		t.Errorf("the update ended the move: %+v %v", run, err)
	}
	if err := h.kube.Delete(ctx, note); err != nil {
		t.Fatal(err)
	}
	for _, st := range waitMoved(t, h.server).Steps {
		if (st.Name == "mail" || st.Name == "apps") && st.Phase != string(cellv1.RunCompleted) {
			t.Errorf("after the update: %+v", st)
		}
	}
}

// What another pod still runs is left alone; what cannot go on ends and
// says why; what may work later stays.
func TestMoveThatDoesNotGoOn(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		change func(*moveShared)
		s3     func(*fakeS3)
		ended  bool
		says   string
	}{
		"another pod runs it": {change: func(v *moveShared) { v.At = time.Now() }},
		"the third restart":   {change: func(v *moveShared) { v.Run.Resumed = moveResumes }, ended: true, says: "restarted 4 times"},
		"the export is gone":  {change: func(*moveShared) {}, s3: func(f *fakeS3) { clear(f.buckets) }, ended: true, says: "This export is not there. Its folder"},
	} {
		h, s3, _ := halfMoved(t, c.change)
		if c.s3 != nil {
			c.s3(s3)
		}
		if err := goOn(t, h.server); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		run, _, err := h.server.moveNow(ctx)
		if err != nil || (run.Ended != nil) != c.ended || !strings.Contains(run.Steps[1].Message, c.says) || h.server.Identity.(*fakeIdentity).made != 0 {
			t.Errorf("%s: %+v %v", name, run, err)
		}
		if c.ended {
			continue // a new one would hold the lock while the next case runs
		}
		if code, _ := h.do("POST", "/v0/move-in", "admin", map[string]any{"folder": run.Folder}); code != 409 {
			t.Errorf("%s: a second one starts: %d", name, code)
		}
	}
	h, _, _ := halfMoved(t, func(*moveShared) {})
	h.server.ExportsURL = "http://127.0.0.1:1"
	if err := goOn(t, h.server); err == nil {
		t.Error("no error without the backup target")
	}
	if run, _, _ := h.server.moveNow(ctx); run.Ended != nil || run.Resumed != 0 || !strings.Contains(run.current().Message, "goes on once this works again") {
		t.Errorf("without the backup target: %+v", run)
	}
}

// The final export has mail from outside wait at its senders, says so where
// an admin looks, and one tap takes mail again (E-630).
func TestMailPause(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	_, url := newFakeS3(t)
	h := exportCell(t, url)
	box := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.Mailboxes = box
	paused := func() string {
		cm := &corev1.ConfigMap{}
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, cm); err != nil {
			t.Fatal(err)
		}
		return cm.Data[cell.OwnMailPaused]
	}
	// A routine export pauses nothing.
	if code, body := h.do("POST", "/v0/exports", "admin", nil); code != 201 || paused() != "" {
		t.Fatalf("routine: %d %v %q", code, body, paused())
	}
	var all cellv1.ExportList
	if err := h.kube.List(ctx, &all); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Delete(ctx, &all.Items[0]); err != nil {
		t.Fatal(err)
	}
	h.server.Now = func() time.Time { return time.Date(2026, 11, 19, 12, 5, 0, 0, time.UTC) }
	box.deaf = true
	if code, body := h.do("POST", "/v0/exports", "admin", map[string]any{"final": true}); code != http.StatusBadGateway || paused() != "" || box.later == stalwart.LaterAll {
		t.Errorf("a server that takes mail all the same: %d %v %q", code, body, paused())
	}
	box.deaf = false
	if code, body := h.do("POST", "/v0/exports", "admin", map[string]any{"final": true}); code != 201 || paused() != "2026-11-19T12:05:00Z" || box.later != stalwart.LaterAll {
		t.Fatalf("final: %d %v %q", code, body, paused())
	}
	item := func() any {
		code, body := h.do("GET", "/v0/inbox", "admin", nil)
		if code != 200 {
			t.Fatalf("inbox: %d %v", code, body)
		}
		for _, it := range field(body, "items").([]any) {
			if field(it, "id") == "mail-pause" {
				return it
			}
		}
		return nil
	}
	if it := item(); it == nil || field(nth(field(it, "actions"), 0), "label") != "Take mail again" {
		t.Errorf("inbox item %v", it)
	}
	if code, _ := h.do("DELETE", "/v0/mail/pause", "viewer", nil); code != 403 {
		t.Errorf("a viewer: %d", code)
	}
	if code, body := h.do("DELETE", "/v0/mail/pause", "admin", nil); code != 204 || paused() != "" || box.later == stalwart.LaterAll || item() != nil {
		t.Errorf("undo: %d %v %q", code, body, paused())
	}
}
