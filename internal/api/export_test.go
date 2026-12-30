package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// fakeS3 is the exports folder as the backup gateway serves it: a bucket
// per export, objects by key.
type fakeS3 struct {
	mu      sync.Mutex
	buckets map[string]map[string][]byte
	// page, when set, is how many keys a listing page holds; a page after
	// the first then waits until hold is closed.
	page int
	hold chan struct{}
}

func newFakeS3(t *testing.T) (*fakeS3, string) {
	f := &fakeS3{buckets: map[string]map[string][]byte{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	hold := f.hold
	f.mu.Unlock()
	if hold != nil && r.URL.Query().Get("continuation-token") != "" {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	switch {
	case bucket == "":
		var b strings.Builder
		for name := range f.buckets {
			fmt.Fprintf(&b, "<Bucket><Name>%s</Name></Bucket>", name)
		}
		_, _ = fmt.Fprintf(w, "<ListAllMyBucketsResult><Buckets>%s</Buckets></ListAllMyBucketsResult>", b.String())
	case key == "" && r.Method == http.MethodPut:
		if f.buckets[bucket] == nil {
			f.buckets[bucket] = map[string][]byte{}
		}
	case key == "" && r.Method == http.MethodDelete:
		delete(f.buckets, bucket)
	case key == "" && r.Method == http.MethodGet:
		type obj struct {
			Key  string `xml:"Key"`
			Size int    `xml:"Size"`
		}
		var out struct {
			XMLName   xml.Name `xml:"ListBucketResult"`
			Contents  []obj    `xml:"Contents"`
			Truncated bool     `xml:"IsTruncated"`
			Next      string   `xml:"NextContinuationToken"`
		}
		after := r.URL.Query().Get("continuation-token")
		for _, k := range slices.Sorted(maps.Keys(f.buckets[bucket])) {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) && k > after {
				if f.page > 0 && len(out.Contents) == f.page {
					out.Truncated, out.Next = true, out.Contents[len(out.Contents)-1].Key
					break
				}
				out.Contents = append(out.Contents, obj{k, len(f.buckets[bucket][k])})
			}
		}
		_ = xml.NewEncoder(w).Encode(out)
	case r.Method == http.MethodPut:
		raw, _ := io.ReadAll(r.Body)
		if f.buckets[bucket] == nil {
			f.buckets[bucket] = map[string][]byte{}
		}
		f.buckets[bucket][key] = raw
	case r.Method == http.MethodGet:
		v, ok := f.buckets[bucket][key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("<Error><Code>NoSuchKey</Code></Error>"))
			return
		}
		_, _ = w.Write(v)
	case r.Method == http.MethodDelete:
		delete(f.buckets[bucket], key)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (f *fakeS3) get(bucket, key string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.buckets[bucket][key])
}

// fakeArchive is a mail server's folders and messages over fakeMailboxes.
type fakeArchive struct {
	*fakeMailboxes
	folders map[string][]stalwart.Folder
	mail    map[string][]string // account/folder id: messages
}

func (f *fakeArchive) AccountID(_ context.Context, name string) (string, error) {
	return "acc-" + name, nil
}
func (f *fakeArchive) Folders(_ context.Context, account string) ([]stalwart.Folder, error) {
	out := slices.Clone(f.folders[account])
	for i := range out {
		out[i].Total = int64(len(f.mail[account+"/"+out[i].ID]))
	}
	return out, nil
}
func (f *fakeArchive) EachMessage(_ context.Context, account, folder string, fn func(stalwart.Message, []byte) error) error {
	for _, m := range f.mail[account+"/"+folder] {
		if err := fn(stalwart.Message{Received: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC), Keywords: []string{"$seen"}}, []byte(m)); err != nil {
			return err
		}
	}
	return nil
}
func (f *fakeArchive) EnsureFolder(_ context.Context, account, path, role string) (string, error) {
	for _, x := range f.folders[account] {
		if x.Path == path {
			return x.ID, nil
		}
	}
	id := fmt.Sprint("f", len(f.folders[account]))
	f.folders[account] = append(f.folders[account], stalwart.Folder{ID: id, Path: path, Role: role})
	return id, nil
}
func (f *fakeArchive) Held(ctx context.Context, account, folder string) (map[stalwart.MessageKey]int, error) {
	out := map[stalwart.MessageKey]int{}
	return out, f.EachMessage(ctx, account, folder, func(m stalwart.Message, raw []byte) error { out[stalwart.KeyOf(m, raw)]++; return nil })
}
func (f *fakeArchive) Import(_ context.Context, account, folder string, _ stalwart.Message, raw []byte) error {
	f.mail[account+"/"+folder] = append(f.mail[account+"/"+folder], string(raw))
	return nil
}

func ownMailConfig() *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}}
}

// exportCell is a harness with a backup target, the exports key and the
// own mail server, its exports in the fake S3.
func exportCell(t *testing.T, url string, objs ...client.Object) *harness {
	t.Helper()
	target := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus},
		Data: map[string]string{cell.BackupTargetStatusKey: `{"configured":true,"kind":"s3","where":"bucket backups at s3.example.com"}`}}
	key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ExportsKeySecret},
		Data: map[string][]byte{"accessKeyId": []byte(cell.ExportsKeyID), "secretAccessKey": []byte("s")}}
	// Both ship with every cell, without data.
	settings := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupSettings}}
	updates := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}}
	rounds := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Rounds}}
	h := newHarness(t, append([]client.Object{target, key, ownMailConfig(), settings, updates, rounds}, objs...)...)
	h.server.ExportsURL, h.server.Domain = url, "example.org"
	h.server.ContextIndex = &store.Memory{}
	return h
}

// An export holds every part of the cell in open formats, is complete only
// once the operator wrote every app's, and a second cell in the same
// backup target brings it all in: people with the ids apps know them by,
// their groups, mail, knowledge, settings, and each app as the admin's
// decided install, marked for the operator to fill from the export.
func TestExportAndMoveIn(t *testing.T) {
	ctx := context.Background()
	s3, url := newFakeS3(t)
	notes := installed("notes", "oidc")
	personal := installed("mine", "oidc")
	personal.Spec.Owner = "ada"
	old := exportCell(t, url, notes, personal, adasAssistant())
	id := old.server.Identity.(*fakeIdentity)
	id.users["ada"] = keycloak.User{UID: "uid-ada", Username: "ada", Name: "Ada L", Email: "ada@example.org", Groups: []string{"sales"}, Active: true}
	id.users["bob"] = keycloak.User{UID: "uid-bob", Username: "bob", Name: "Bob", Groups: []string{"sales"}}
	id.groups["sales"] = []string{"ada", "bob"}
	// The host's support account, locked, stays with the host (E-616).
	id.users["support"] = keycloak.User{UID: "uid-support", Username: "support", Name: "Host support", Groups: []string{GroupSupport}}
	id.groups[GroupSupport] = []string{"support"}
	archive := &fakeArchive{fakeMailboxes: &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{"ada": {Name: "ada"}}},
		folders: map[string][]stalwart.Folder{"acc-ada": {{ID: "i", Path: "Inbox", Role: "inbox"}, {ID: "p", Path: "Projects/2026", Role: ""}}},
		mail:    map[string][]string{"acc-ada/i": {"Subject: hi\r\n\r\nFrom the start\r\n"}, "acc-ada/p": {"Subject: plan\r\n\r\nplan\r\n"}}}
	old.server.Mailboxes = archive
	if _, err := old.server.ContextIndex.AddContextEntry(ctx, store.ContextEntry{Title: "Where the keys are", Body: "In the drawer.", Owner: "ada", OwnerID: "uid-ada", Readers: []string{"*"}}); err != nil {
		t.Fatal(err)
	}

	// Two of one title are two entries. The second is for bob and for the
	// admin, who has another account in the new cell.
	admin := id.users["admin-user"]
	admin.UID = "uid-admin-before"
	id.users["admin-user"] = admin
	for body, readers := range map[string][]string{"Monday": {"*"}, "Tuesday": {"user:uid-bob", "user:uid-admin-before"}} {
		if _, err := old.server.ContextIndex.AddContextEntry(ctx, store.ContextEntry{Title: "Meeting notes", Body: body, Owner: "ada", OwnerID: "uid-ada", Readers: readers}); err != nil {
			t.Fatal(err)
		}
	}

	if code, body := old.do("POST", "/v0/exports", "viewer", nil); code != 403 {
		t.Errorf("a viewer exports: %d %v", code, body)
	}
	code, body := old.do("POST", "/v0/exports", "admin", nil)
	if code != 201 {
		t.Fatalf("export: %d %v", code, body)
	}
	folder := field(body, "folder").(string)
	if folder != "example.org-2026-11-19-120000" {
		t.Errorf("folder %s", folder)
	}
	if code, _ := old.do("POST", "/v0/exports", "admin", nil); code != 409 {
		t.Errorf("a second export at once: %d", code)
	}
	if err := old.server.keepExports(ctx); err != nil {
		t.Fatal(err)
	}
	var ex cellv1.Export
	if err := old.kube.Get(ctx, client.ObjectKey{Name: field(body, "name").(string)}, &ex); err != nil {
		t.Fatal(err)
	}
	if ex.Status.Phase != cellv1.RunRunning || len(ex.Status.Parts) != len(exportParts) || s3.get(folder, "export.json") != "" {
		t.Fatalf("before the apps: %+v, export.json %q", ex.Status, s3.get(folder, "export.json"))
	}
	for _, p := range ex.Status.Parts {
		if p.Phase != cellv1.RunCompleted {
			t.Errorf("part %s: %s %s", p.Name, p.Phase, p.Message)
		}
	}
	if csv := s3.get(folder, "people/people.csv"); !strings.Contains(csv, `ada,Ada L,ada@example.org,sales,no,no`) || !strings.Contains(csv, "bob,Bob,,sales,no,yes") {
		t.Errorf("people.csv %q", csv)
	}
	if got := s3.get(folder, "people/people.json") + s3.get(folder, "people/groups.csv"); strings.Contains(got, "support") {
		t.Errorf("the support account went along: %s", got)
	}
	if mbox := s3.get(folder, "mail/ada/Projects/2026.mbox"); !strings.HasPrefix(mbox, "From ") || !strings.Contains(mbox, "Subject: plan") {
		t.Errorf("mbox %q", mbox)
	}
	if md := s3.get(folder, "knowledge/1-where-the-keys-are.md"); !strings.Contains(md, "# Where the keys are") || !strings.Contains(md, "owner: ada") {
		t.Errorf("knowledge %q, %v", md, s3.buckets[folder])
	}
	if y := s3.get(folder, "apps/notes/app.yaml"); !strings.Contains(y, "kind: App") || !strings.Contains(y, "name: notes") || strings.Contains(y, "status") {
		t.Errorf("manifest %q", y)
	}
	if s3.get(folder, "apps/mine/app.yaml") != "" {
		t.Error("a personal app's manifest is in the export")
	}

	// The operator wrote the app's part.
	mika := cellv1.ExportedApp{Name: "assistant-ada", Title: "Mika", Phase: cellv1.RunCompleted, Volumes: []string{"assistant-ada-data"}, Files: 1, Bytes: 10, Seal: "mark"}
	ex.Status.Apps = []cellv1.ExportedApp{{Name: "notes", Title: "Notes", Phase: cellv1.RunCompleted, Volumes: []string{"data"}, Files: 3, Bytes: 4096}, mika}
	ex.Status.AppsDone = true
	if err := old.kube.Status().Update(ctx, &ex); err != nil {
		t.Fatal(err)
	}
	if err := old.server.keepExports(ctx); err != nil {
		t.Fatal(err)
	}
	_ = old.kube.Get(ctx, client.ObjectKey{Name: ex.Name}, &ex)
	if ex.Status.Phase != cellv1.RunFailed || !strings.Contains(ex.Status.Message, "notes") || s3.get(folder, "export.json") != "" {
		t.Errorf("without the app's files in the target: %s %q", ex.Status.Phase, ex.Status.Message)
	}
	// The app's row says the same as the summary, and why.
	if a := ex.Status.Apps; len(a) != 2 || a[1].Phase != cellv1.RunFailed || a[0].Phase != cellv1.RunFailed || a[0].Message != "volume data is not in the backup target" {
		t.Errorf("the app's row: %+v", a)
	}

	// Again, with the files there.
	code, body = old.do("POST", "/v0/exports", "admin", nil)
	if code != 409 {
		t.Errorf("an export the same minute: %d %v", code, body)
	}
	old.server.Now = func() time.Time { return time.Date(2026, 11, 19, 12, 5, 0, 0, time.UTC) }
	code, body = old.do("POST", "/v0/exports", "admin", nil)
	if code != 201 {
		t.Fatalf("export again: %d %v", code, body)
	}
	folder = field(body, "folder").(string)
	s3.buckets[folder] = map[string][]byte{"apps/notes/files/data.owners": []byte(". 1000 1000 755\n"),
		// Encrypted: the assistant's one file and its volume's owners.
		"apps/assistant-ada/files/Hx3/9f": []byte("?"), "apps/assistant-ada/files/k2": []byte("?")}
	if err := old.server.keepExports(ctx); err != nil {
		t.Fatal(err)
	}
	_ = old.kube.Get(ctx, client.ObjectKey{Name: field(body, "name").(string)}, &ex)
	ex.Status.Apps, ex.Status.AppsDone = []cellv1.ExportedApp{{Name: "notes", Title: "Notes", Phase: cellv1.RunCompleted, Volumes: []string{"data"}, Files: 3, Bytes: 4096}, mika}, true
	if err := old.kube.Status().Update(ctx, &ex); err != nil {
		t.Fatal(err)
	}
	if err := old.server.keepExports(ctx); err != nil {
		t.Fatal(err)
	}
	_ = old.kube.Get(ctx, client.ObjectKey{Name: ex.Name}, &ex)
	if ex.Status.Phase != cellv1.RunCompleted || s3.get(folder, "export.json") == "" {
		t.Fatalf("complete: %s %q", ex.Status.Phase, ex.Status.Message)
	}
	readme := s3.get(folder, "README.md")
	for _, want := range []string{"not encrypted", "| Notes | 3 files, 4 KB |", "mine (ada)", "People's assistants are the exception", "Enter the backup key of this cell", "Bring a cell here", "Every person's password"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README lacks %q:\n%s", want, readme)
		}
	}
	if code, body := old.do("GET", "/v0/exports/"+folder, "admin", nil); code != 200 || field(body, "phase") != "Completed" || len(field(body, "left").([]any)) < 3 {
		t.Errorf("get: %d %v", code, body)
	}
	if code, body := old.do("GET", "/v0/exports/"+folder+"/download", "admin", nil); code != 200 {
		t.Errorf("download: %d %v", code, body)
	} else if zr, err := zip.NewReader(strings.NewReader(body.(string)), int64(len(body.(string)))); err != nil || !slices.ContainsFunc(zr.File, func(f *zip.File) bool { return f.Name == folder+"/people/people.csv" }) {
		t.Errorf("zip: %v", err)
	}

	// A browser fetches it with a pass, once, and the address alone opens
	// for nobody (E-850).
	at := old.srv.URL + "/v0/exports/" + folder + "/download"
	take := func(address string, c *http.Cookie) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, address, nil)
		if c != nil {
			req.AddCookie(c)
		}
		resp, err := old.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(raw)
	}
	getPass := func() *http.Cookie {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, at, nil)
		req.Header.Set("Authorization", "Bearer admin")
		resp, err := old.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		cs := resp.Cookies()
		if resp.StatusCode != 204 || len(cs) != 1 || !cs[0].HttpOnly || !cs[0].Secure || cs[0].SameSite != http.SameSiteStrictMode || cs[0].Path != "/v0/exports/"+folder+"/download" || cs[0].MaxAge != 60 {
			t.Fatalf("pass: %d %v", resp.StatusCode, cs)
		}
		return cs[0]
	}
	if code, _ := take(at, nil); code != 401 {
		t.Errorf("the address alone: %d", code)
	}
	p := getPass()
	if code, _ := take(old.srv.URL+"/v0/exports/"+folder, p); code != 401 {
		t.Errorf("a pass opens something else: %d", code)
	}
	if code, body := take(at, p); code != 200 || !strings.HasPrefix(body, "PK") {
		t.Errorf("with the pass: %d", code)
	}
	if code, _ := take(at, p); code != 401 {
		t.Errorf("the pass a second time: %d", code)
	}
	p = getPass()
	if code, _ := take(old.srv.URL+"/v0/exports/another.test-2026-01-01-000000/download", p); code != 401 {
		t.Errorf("a pass of another export: %d", code)
	}
	p = getPass()
	was := old.server.Now
	late := old.server.now().Add(passFor)
	old.server.Now = func() time.Time { return late }
	if code, _ := take(at, p); code != 401 {
		t.Errorf("a pass after its minute: %d", code)
	}
	old.server.Now = was
	if code, _ := old.do("POST", "/v0/exports/"+folder+"/download", "viewer", nil); code != 403 {
		t.Errorf("a viewer gets a pass: %d", code)
	}
	if code, _ := old.do("POST", "/v0/exports/another.test-2026-01-01-000000/download", "admin", nil); code != 404 {
		t.Errorf("a pass for no export: %d", code)
	}

	// The download answers at once and zips the files as the listing comes,
	// a page at a time: a folder of many files lists for minutes.
	s3.mu.Lock()
	s3.page, s3.hold = 2, make(chan struct{})
	want := len(s3.buckets[folder])
	s3.mu.Unlock()
	req, _ := http.NewRequest(http.MethodGet, old.srv.URL+"/v0/exports/"+folder+"/download", nil)
	req.Header.Set("Authorization", "Bearer admin")
	answered := make(chan *http.Response, 1)
	go func() {
		if resp, err := old.srv.Client().Do(req); err == nil {
			answered <- resp
		}
	}()
	select {
	case resp := <-answered:
		close(s3.hold)
		raw, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if zr, zerr := zip.NewReader(bytes.NewReader(raw), int64(len(raw))); err != nil || zerr != nil || len(zr.File) != want {
			t.Errorf("paged download: %v %v, want %d files", err, zerr, want)
		}
	case <-time.After(5 * time.Second):
		close(s3.hold)
		t.Fatal("the download answered only after listing the whole folder")
	}
	s3.mu.Lock()
	s3.page, s3.hold = 0, nil
	s3.mu.Unlock()

	// A new cell in the same backup target.
	fresh := exportCell(t, url)
	fresh.server.Mailboxes = &fakeArchive{fakeMailboxes: &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}, folders: map[string][]stalwart.Folder{}, mail: map[string][]string{}}
	code, body = fresh.do("GET", "/v0/exports", "admin", nil)
	found, _ := field(body, "found").([]any)
	if code != 200 || len(found) != 1 || field(found[0], "folder") != folder || field(found[0], "people") != float64(3) {
		t.Fatalf("found: %d %v", code, body)
	}
	// A folder an export left without export.json is listed for an admin
	// to delete, never as an export to bring in (E-520).
	left := "example.org-2026-12-12-060211"
	s3.mu.Lock()
	s3.buckets[left] = map[string][]byte{"apps/notes/files/data/a.txt": []byte("a")}
	s3.mu.Unlock()
	// The old cell's first export failed: its folder has none either.
	leftovers := func() []string {
		t.Helper()
		code, body := fresh.do("GET", "/v0/exports", "admin", nil)
		if code != 200 || len(field(body, "found").([]any)) != 1 {
			t.Fatalf("leftovers: %d %v", code, body)
		}
		var out []string
		for _, l := range field(body, "leftovers").([]any) {
			out = append(out, field(l, "folder").(string))
		}
		return out
	}
	if l := leftovers(); !slices.Equal(l, []string{"example.org-2026-11-19-120000", left}) {
		t.Fatalf("leftovers: %v", l)
	}
	if code, body := fresh.do("DELETE", "/v0/exports/"+left, "admin", nil); code != 204 {
		t.Fatalf("delete a leftover: %d %v", code, body)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		s3.mu.Lock()
		_, there := s3.buckets[left]
		s3.mu.Unlock()
		if !there {
			break
		}
	}
	if l := leftovers(); slices.Contains(l, left) {
		t.Errorf("the leftover stays: %v", l)
	}
	code, body = fresh.do("POST", "/v0/move-in/check", "admin", map[string]any{"folder": folder})
	if code != 200 || field(nth(field(body, "apps"), 0), "what") != "bring" || field(nth(field(body, "apps"), 1), "sealed") != true || field(body, "people", "new") != float64(2) || field(body, "mail", "messages") != float64(2) {
		t.Fatalf("check: %d %v", code, body)
	}
	if code, body := fresh.do("POST", "/v0/move-in", "admin", map[string]any{"folder": folder}); code != 202 {
		t.Fatalf("move: %d %v", code, body)
	}
	run := waitMoved(t, fresh.server)
	for _, st := range run.Steps {
		if st.Phase != string(cellv1.RunCompleted) {
			t.Errorf("step %s: %s %s", st.Name, st.Phase, st.Message)
		}
	}
	ids := fresh.server.Identity.(*fakeIdentity)
	if u := ids.users["ada"]; u.UID != "uid-ada" || u.Email != "ada@example.org" || !slices.Contains(u.Groups, "sales") {
		t.Errorf("ada came as %+v", u)
	}
	if ids.users["bob"].Active {
		t.Error("bob was locked and came unlocked")
	}
	box := fresh.server.Mailboxes.(*fakeArchive)
	if got := box.mail["acc-ada/f1"]; len(got) != 1 || !strings.Contains(got[0], "Subject: plan") {
		t.Errorf("mail: %v %v", box.folders, box.mail)
	}
	adas := func() (out []string) {
		es, _ := fresh.server.ContextIndex.ContextEntries(ctx, store.ContextQuery{User: "uid-ada", Owners: []string{"uid-ada"}, Limit: 10})
		for _, e := range es {
			out = append(out, e.Owner+": "+e.Body)
		}
		slices.Sort(out)
		return out
	}
	knows := []string{"ada: In the drawer.", "ada: Monday", "ada: Tuesday"}
	if got := adas(); !slices.Equal(got, knows) {
		t.Errorf("knowledge %q, want %q", got, knows)
	}
	for _, who := range []string{"uid-bob", "uid-admin-user"} {
		es, _ := fresh.server.ContextIndex.ContextEntries(ctx, store.ContextQuery{User: who, Principals: []string{"user:" + who}, Limit: 10})
		if len(es) != 1 || es[0].Body != "Tuesday" {
			t.Errorf("%s reads %v, want what was shared with them", who, es)
		}
	}
	var changes cellv1.ChangeRequestList
	if err := fresh.kube.List(ctx, &changes); err != nil || len(changes.Items) != 1 {
		t.Fatalf("changes %v %v", changes.Items, err)
	}
	cr := changes.Items[0]
	if cr.Spec.App != "notes" || cr.Labels[cellv1.LabelMovedIn] != folder || cr.Spec.Approval.Decision != "Approved" || cr.Spec.Approval.By != "admin-user" {
		t.Errorf("install %+v %v", cr.Spec, cr.Labels)
	}
	code, body = fresh.do("GET", "/v0/move-in", "admin", nil)
	if code != 200 || len(field(body, "waiting").([]any)) != 1 {
		t.Errorf("state: %d %v", code, body)
	}
	// ada's address is on this cell's mail domain: she opens that mailbox
	// only once signed in, so she gets a one-time password.
	ids.setMail(keycloak.Mail{})
	if code, body := fresh.do("POST", "/v0/move-in/invites", "admin", nil); code != 200 || field(nth(body, 0), "username") != "ada" || field(nth(body, 0), "mailed") == true || field(nth(body, 0), "link") == nil {
		t.Errorf("invites: %d %v", code, body)
	}
	// A second move adds nothing twice.
	if code, _ := fresh.do("POST", "/v0/move-in", "admin", map[string]any{"folder": folder}); code != 202 {
		t.Fatal(code)
	}
	waitMoved(t, fresh.server)
	if got := box.mail["acc-ada/f1"]; len(got) != 1 {
		t.Errorf("mail twice: %v", got)
	}
	if got := adas(); !slices.Equal(got, knows) {
		t.Errorf("knowledge after the second move %q, want %q", got, knows)
	}
	if code, body := old.do("DELETE", "/v0/exports/"+folder, "admin", nil); code != 204 {
		t.Errorf("delete: %d %v", code, body)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && s3.get(folder, "export.json") != ""; {
		time.Sleep(10 * time.Millisecond)
	}
	if code, _ := old.do("GET", "/v0/exports/"+folder, "admin", nil); code != 404 || s3.get(folder, "export.json") != "" {
		t.Errorf("after delete: %d", code)
	}
}

func TestExportReadable(t *testing.T) {
	for in, want := range map[string]string{"Inbox": "Inbox.mbox", "Projects/2026": "Projects/2026.mbox", "a:b/../c": "a_b/_/c.mbox", " ": "_.mbox"} {
		if got := folderFile(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	var b bytes.Buffer
	b.WriteString(exportReadme(&cell.ExportIndex{Cell: "example.org", Complete: false, Completed: time.Now()}, "f"))
	if !strings.Contains(b.String(), "not complete") {
		t.Error("an incomplete export's README does not say so")
	}
}

// A part of the cell's own that hung says which limit stopped it (E-520).
func TestPartFailure(t *testing.T) {
	err := fmt.Errorf("put people/people.csv: %w", os.ErrDeadlineExceeded)
	want := "The export of the people stopped after 12 minutes: the copy to the backup target made no progress for 10 minutes. The rest of the export goes on without it. Export again, or ask Ops. Details: put people/people.csv: i/o timeout."
	if got := partFailure("people", 12*time.Minute, err); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if got := partFailure("mail", time.Minute, errors.New("mail server: 503")); got != "mail server: 503" {
		t.Errorf("another failure: %q", got)
	}
}

// What the new server lacks does not keep an app out (E-1862, E-1863): a site
// and trusted machines the lost cell had are let go and said, a program the
// cell built comes from its copy, and what cannot run here says why.
func TestMoveInPlaces(t *testing.T) {
	at := time.Date(2026, 12, 30, 2, 0, 0, 0, time.UTC)
	digest := "sha256:" + strings.Repeat("a", 64)
	found := cell.FoundBackups{Checked: at}
	programs := map[string]string{}
	for name, set := range map[string]func(*cellv1.AppSpec){
		"sited": func(s *cellv1.AppSpec) { s.Placement = cellv1.Placement{Site: "berlin", Sensitive: true} },
		"arm":   func(s *cellv1.AppSpec) { s.Architectures = []cellv1.Architecture{"arm64"} },
		"built": func(s *cellv1.AppSpec) {
			s.Source.Image = &cellv1.ImageSource{Repository: cell.AppRegistry + "/apps/built"}
			s.Digests = map[string]cellv1.Digest{s.Version: cellv1.Digest(digest)}
			programs["built"] = `{"images":["apps/built@` + digest + `"],"kept":true}`
		},
		"fresh": func(s *cellv1.AppSpec) {
			s.Source.Image = &cellv1.ImageSource{Repository: cell.AppRegistry + "/apps/fresh"}
			s.Digests = map[string]cellv1.Digest{s.Version: cellv1.Digest(digest)}
		},
	} {
		app := installed(name, "oidc")
		set(&app.Spec)
		raw, err := cell.AppManifest(app)
		if err != nil {
			t.Fatal(err)
		}
		found.Apps = append(found.Apps, cell.FoundApp{Name: name, Manifest: string(raw), Backups: []cell.FoundBackup{{Name: name + "-1", At: at, Keys: true}}})
	}
	raw, _ := json.Marshal(found)
	config := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	h := newHarness(t, config(cell.FoundBackupsMap, map[string]string{cell.FoundKey: string(raw)}), config(cell.ProgramsMap, programs),
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "one", Labels: map[string]string{corev1.LabelArchStable: "amd64"}}})
	code, body := h.do("POST", "/v0/move-in/check", "admin", map[string]any{"backups": true})
	if code != 200 {
		t.Fatalf("check: %d %v", code, body)
	}
	want := map[string][2]string{"sited": {"bring", "in berlin and you marked as trusted"}, "arm": {"skip", "arm64"}, "built": {"bring", ""}, "fresh": {"skip", "on its way"}}
	for _, a := range field(body, "apps").([]any) {
		m := a.(map[string]any)
		why, _ := m["why"].(string)
		if w := want[m["name"].(string)]; m["what"] != w[0] || !strings.Contains(why, w[1]) || w[1] == "" && why != "" {
			t.Errorf("%s: %v %q, want %v", m["name"], m["what"], why, w)
		}
	}
	asked := func(ago time.Duration) string { return h.server.now().Add(-ago).UTC().Format(time.RFC3339) }
	if ready, err := h.server.programsKnown(context.Background(), &found, asked(time.Minute)); err != nil || ready {
		t.Errorf("starts by itself before a program is there: %v %v", ready, err)
	}
	// A copy that failed once comes with the next try; nothing waits for good.
	fresh := installed("fresh", "oidc")
	fresh.Spec.Source.Image, fresh.Spec.Digests = &cellv1.ImageSource{Repository: cell.AppRegistry + "/apps/fresh"}, map[string]cellv1.Digest{fresh.Spec.Version: cellv1.Digest(digest)}
	for _, c := range []struct {
		p    cell.Program
		ago  time.Duration
		want bool
	}{{cell.Program{Error: "timeout"}, time.Minute, false}, {cell.Program{Error: "timeout"}, 2 * programsRetry, true}, {cell.Program{Missing: true, Error: "not there"}, time.Minute, true}, {cell.Program{Kept: true}, time.Minute, true}} {
		c.p.Images = cell.Programs(fresh)
		raw, _ := json.Marshal(c.p)
		known := maps.Clone(programs)
		known["fresh"] = string(raw)
		h := newHarness(t, config(cell.ProgramsMap, known))
		if ready, err := h.server.programsKnown(context.Background(), &found, asked(c.ago)); err != nil || ready != c.want {
			t.Errorf("%+v after %s: ready %v %v", c.p, c.ago, ready, err)
		}
	}
	if code, body := h.do("POST", "/v0/move-in", "admin", map[string]any{"backups": true}); code != 202 {
		t.Fatalf("move: %d %v", code, body)
	}
	waitMoved(t, h.server)
	var changes cellv1.ChangeRequestList
	if err := h.kube.List(context.Background(), &changes); err != nil || len(changes.Items) != 2 {
		t.Fatalf("changes %v %v", changes.Items, err)
	}
	for _, cr := range changes.Items {
		if strings.Contains(string(cr.Spec.Patch.Raw), "berlin") {
			t.Errorf("%s waits for a machine in Berlin: %s", cr.Spec.App, cr.Spec.Patch.Raw)
		}
	}
}

// A new cell set up with a lost cell's backup target lists the apps whose
// backups lie there by date and size, and brings them back with one move:
// each installed from the manifest its newest backup holds and restored
// from the newest backup with its keys (E-522). What app backups do not
// hold is listed with what to do; an app whose backups lack keys stays.
func TestMoveInFromBackups(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC)
	notes, err := cell.AppManifest(installed("notes", "oidc"))
	if err != nil {
		t.Fatal(err)
	}
	found := cell.FoundBackups{Checked: at.Add(time.Hour), Apps: []cell.FoundApp{
		{Name: "notes", Title: "Notes", Manifest: string(notes), Backups: []cell.FoundBackup{
			{Name: "notes-20261211-020000", At: at, Bytes: 3 << 20, Keys: true, Database: true},
			{Name: "notes-20261210-020000", At: at.Add(-24 * time.Hour), Bytes: 2 << 20, Keys: true}}},
		{Name: "ledger", Backups: []cell.FoundBackup{{Name: "ledger-20261211-020000", At: at, Bytes: 1 << 20}}},
		// No manifest: the catalog's app of the name does not stand in, as
		// it could be a person's own app.
		{Name: "bookstack", Backups: []cell.FoundBackup{{Name: "bookstack-20261211-020000", At: at, Bytes: 1 << 20, Keys: true}}},
	}}
	raw, _ := json.Marshal(found)
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.FoundBackupsMap},
		Data: map[string]string{cell.FoundKey: string(raw)}}
	h := newHarness(t, cm)
	h.server.Now = func() time.Time { return at.Add(2 * time.Hour) }
	code, body := h.do("GET", "/v0/move-in/backups", "admin", nil)
	if code != 200 || len(field(body, "apps").([]any)) != 3 || field(body, "bytes") != float64(5<<20) || field(body, "looking") != false {
		t.Fatalf("found: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/move-in/backups", "viewer", nil); code != 403 {
		t.Errorf("a viewer reads the lost cell's backups: %d", code)
	}
	if code, body := h.do("POST", "/v0/move-in/backups", "admin", nil); code != 202 || field(body, "looking") != true {
		t.Errorf("look again: %d %v", code, body)
	}
	code, body = h.do("POST", "/v0/move-in/check", "admin", map[string]any{"backups": true})
	if code != 200 {
		t.Fatalf("check: %d %v", code, body)
	}
	apps := field(body, "apps").([]any)
	if field(apps[0], "what") != "bring" || field(apps[0], "backup") != "notes-20261211-020000" || field(apps[0], "data") != true {
		t.Errorf("notes: %v", apps[0])
	}
	if field(apps[1], "what") != "skip" || !strings.Contains(field(apps[1], "why").(string), "keys") {
		t.Errorf("ledger: %v", apps[1])
	}
	if field(apps[2], "what") != "skip" || !strings.Contains(field(apps[2], "why").(string), "install it again") {
		t.Errorf("bookstack: %v", apps[2])
	}
	if left := field(body, "left").([]any); len(left) == 0 || field(left[0], "what") != "People and groups" {
		t.Errorf("left: %v", left)
	}
	// Its accounts came back with the install (E-871): nobody is to be added.
	for settings, want := range map[bool]string{true: "DNS records", false: "The cell's settings, DNS records"} {
		var what []string
		for _, l := range backupsLeft(true, settings) {
			what = append(what, l.What)
		}
		if got := strings.Join(what, ", "); got != want {
			t.Errorf("people are here, settings %v: left %s, want %s", settings, got, want)
		}
	}
	if code, body := h.do("POST", "/v0/move-in", "admin", map[string]any{"backups": true}); code != 202 {
		t.Fatalf("move: %d %v", code, body)
	}
	run := waitMoved(t, h.server)
	if len(run.Steps) != 1 || run.Steps[0].Name != "apps" || run.Steps[0].Phase != string(cellv1.RunCompleted) {
		t.Errorf("steps %+v", run.Steps)
	}
	var changes cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &changes); err != nil || len(changes.Items) != 1 {
		t.Fatalf("changes %v %v", changes.Items, err)
	}
	cr := changes.Items[0]
	if cr.Spec.App != "notes" || cr.Labels[cellv1.LabelMovedIn] != cell.MovedInBackups || cr.Annotations[cellv1.AnnotationMovedInBackup] != "notes-20261211-020000" {
		t.Errorf("install %+v %v %v", cr.Spec, cr.Labels, cr.Annotations)
	}
	// Each app as connected steps: the install, then its restore, then open.
	code, body = h.do("GET", "/v0/move-in", "admin", nil)
	if a := nth(field(body, "apps"), 0); code != 200 || field(a, "name") != "notes" || field(a, "step") != "install" || field(a, "change") != cr.Name {
		t.Errorf("progress: %d %v", code, body)
	}
	cr.Status.Phase = cellv1.RunSucceeded
	if err := h.kube.Update(ctx, &cr); err != nil {
		t.Fatal(err)
	}
	rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "notes-in", Labels: map[string]string{cellv1.LabelMovedIn: cell.MovedInBackups}},
		Spec: cellv1.RestoreSpec{App: "notes", Backup: "notes-20261211-020000"}}
	if err := h.kube.Create(ctx, rs); err != nil {
		t.Fatal(err)
	}
	rs.Status.Phase, rs.Status.Step = cellv1.RunRunning, "volumes"
	if err := h.kube.Update(ctx, rs); err != nil {
		t.Fatal(err)
	}
	if _, body := h.do("GET", "/v0/move-in", "admin", nil); field(nth(field(body, "apps"), 0), "step") != "files" {
		t.Errorf("while its files come: %v", body)
	}
	rs.Status.Phase = cellv1.RunCompleted
	if err := h.kube.Update(ctx, rs); err != nil {
		t.Fatal(err)
	}
	if _, body := h.do("GET", "/v0/move-in", "admin", nil); field(nth(field(body, "apps"), 0), "step") != "open" || field(nth(field(body, "apps"), 0), "phase") != "Succeeded" {
		t.Errorf("once it runs: %v", body)
	}
	// An app that runs here again is not lost any more.
	if err := h.kube.Create(ctx, installed("notes", "oidc")); err != nil {
		t.Fatal(err)
	}
	if _, body := h.do("GET", "/v0/move-in/backups", "admin", nil); len(field(body, "apps").([]any)) != 2 || field(nth(field(body, "apps"), 0), "name") == "notes" {
		t.Errorf("after the move: %v", body)
	}
}

// A moved cell's settings come only where the settings page would take
// them: what is out of range stays as this cell has it, and the step says
// so; the rest comes.
func TestMoveSettingsChecksRanges(t *testing.T) {
	ctx := context.Background()
	settings := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupSettings},
		Data: map[string]string{cell.RetentionKey: "30", cell.KeepCopiesKey: "3"}}
	updates := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}}
	h := newHarness(t, settings, updates)
	h.server.moving.run = &moveRun{Steps: []moveStep{{Name: "settings"}}}
	src := &moveSource{settings: &exportSettingsFile{Backups: BackupSettings{RetentionDays: 100000, KeepCopies: 3}, Every: "weekly",
		Updates: cell.UpdateWindow{Start: 2, Hours: 4, TimeZone: "Europe/Berlin", SourceUpdates: cell.SourceWait}}}
	err := h.server.moveSettings(ctx, src, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "number of days") || !strings.Contains(err.Error(), "export schedule") {
		t.Errorf("the step says %v", err)
	}
	if err := h.kube.Get(ctx, client.ObjectKeyFromObject(settings), settings); err != nil {
		t.Fatal(err)
	}
	if settings.Data[cell.RetentionKey] != "30" || settings.Data[exportEveryKey] != "" {
		t.Errorf("backup settings %v", settings.Data)
	}
	if err := h.kube.Get(ctx, client.ObjectKeyFromObject(updates), updates); err != nil || updates.Data["start"] != "2" {
		t.Errorf("the update window did not come: %v %v", updates.Data, err)
	}
}

// waitMoved waits for the move under way to end, as every API pod sees it.
func waitMoved(t *testing.T, s *Server) *moveRun {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		run, _, err := s.moveNow(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if run != nil && run.Ended != nil {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatalf("the move did not end: %+v", run)
		}
	}
}

// One app that fails every time does not push the last complete export out of
// the backup target, nor fill it with a copy a day.
func TestExportsDue(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	made := func(name string, days int, phase cellv1.RunPhase) cellv1.Export {
		return cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(now.AddDate(0, 0, -days))},
			Spec: cellv1.ExportSpec{Reason: health.ScheduledExport}, Status: cellv1.ExportStatus{Phase: phase}}
	}
	const ok, no = cellv1.RunCompleted, cellv1.RunFailed
	byHand := made("by-hand", 400, ok)
	byHand.Spec.Reason = ""
	for name, c := range map[string]struct {
		all   []cellv1.Export
		start bool
		gone  string
	}{
		"the first":                    {nil, true, ""},
		"not due":                      {[]cellv1.Export{made("a", 10, ok), byHand}, false, ""},
		"due":                          {[]cellv1.Export{made("a", 32, ok)}, true, ""},
		"more than four":               {[]cellv1.Export{made("a", 1, ok), made("b", 32, ok), made("c", 63, ok), made("d", 94, ok), made("e", 125, ok)}, false, "e"},
		"four failed after a complete": {[]cellv1.Export{made("a", 2, no), made("b", 3, no), made("c", 4, no), made("d", 5, no), made("e", 40, ok)}, false, "d"},
		"failed today":                 {[]cellv1.Export{made("a", 0, no), made("b", 32, ok)}, false, ""},
		"failed yesterday":             {[]cellv1.Export{made("a", 1, no), made("b", 32, ok)}, true, ""},
		"tried enough":                 {[]cellv1.Export{made("a", 5, no), made("b", 6, no), made("c", 7, no)}, false, ""},
		"tried enough, the next month": {[]cellv1.Export{made("a", 32, no), made("b", 33, no), made("c", 34, no)}, true, ""},
		"failed, then a complete one":  {[]cellv1.Export{made("a", 1, ok), made("b", 2, no), made("c", 32, ok)}, false, "b"},
	} {
		start, gone := exportsDue(c.all, 1, now)
		var names []string
		for _, e := range gone {
			names = append(names, e.Name)
		}
		if start != c.start || strings.Join(names, " ") != c.gone {
			t.Errorf("%s: start %v, gone %v, want %v %q", name, start, names, c.start, c.gone)
		}
	}
}
