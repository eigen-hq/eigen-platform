package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// unpacked posts to path as who, reading lang, and answers the files of the
// zip that comes back, or the status and the body of a refusal.
func (h *harness) unpacked(path, who, lang string) (map[string]string, int, string) {
	h.t.Helper()
	req, _ := http.NewRequest("POST", h.srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+who)
	req.Header.Set("Accept-Language", lang)
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	h.validate(req, nil, resp, data)
	if resp.StatusCode != 200 {
		return nil, resp.StatusCode, string(data)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		h.t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			h.t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		files[f.Name] = string(b)
	}
	return files, 200, ""
}

// Everyone gets all the platform keeps about them and nothing of others; an
// admin gets it only for somebody who cannot take it any more, without what
// only that person may read (E-1261, GDPR Art. 15 and 20).
func TestWhatIsKeptAboutAPerson(t *testing.T) {
	h, mem := talkHarness(t)
	ctx, now := t.Context(), h.server.now()
	h.server.Notes, h.server.ContextIndex, h.server.Devices, h.server.Usage, h.server.Attachments = mem, mem, mem, mem, mem
	who := h.server.Identity.(*fakeIdentity)
	who.users["none-user"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Name: "Mia Kern", Email: "mia@example.com", Active: true, Joined: now.AddDate(-1, 0, 0)}
	who.users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Name: "Ben Falk", Active: true}
	who.signIns = []keycloak.SignIn{{At: now, Client: "notes", UserID: "uid-none-user", Address: "203.0.113.9"}, {At: now, Client: "notes", UserID: "uid-ben", Address: "198.51.100.77"}}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	private := askOf("alone", "none-user", "What do I earn?", cellv1.RunSucceeded)
	private.Status.Private = true
	must(h.kube.Create(ctx, private))
	must(mem.PutAttachment(ctx, store.Attachment{ID: "f1", Uploader: "uid-none-user", Name: "../../pay slip.pdf", MediaType: "application/pdf", At: time.Now()}, []byte("PAYSLIP"), 1<<20))
	_, err := mem.BindAttachments(ctx, "uid-alone", "uid-none-user", []string{"f1"})
	must(err)
	must(mem.Append(ctx, "uid-alone", 0, []json.RawMessage{
		json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"What do I <b>earn</b>?"},{"mediaType":"application/pdf","attachment":"f1","name":"../../pay slip.pdf"}]}`),
		json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"NOTE-TO-MODEL"}]}`),
		json.RawMessage(`{"type":"function_call","callId":"1","name":"readApp","arguments":"{}"}`),
		json.RawMessage(`{"type":"function_call_output","callId":"1","output":"BENS-SALARY"}`),
		json.RawMessage(`{"type":"function_call","callId":"2","name":"answer","arguments":"{\"summary\":\"It says so on the slip.\"}"}`)}))
	for id, name := range map[string]string{"uid-none-user": "MIAS", "uid-ben": "BENS"} {
		_, err := mem.AddNote(ctx, store.Note{Scope: store.PersonScope(id), Kind: store.KindFact, Text: name + "-NOTE", WriterKind: store.ByAgent, Writer: opsAccount})
		must(err)
		_, err = mem.AddContextEntry(ctx, store.ContextEntry{Title: name + "-OWN", Body: "x", Owner: name, OwnerID: id})
		must(err)
		_, err = mem.AddContextEntry(ctx, store.ContextEntry{Title: name + "-SHARED", Body: "x", Owner: name, OwnerID: id, Readers: []string{store.ReadersAll}})
		must(err)
		must(mem.Rate(ctx, store.Rating{Task: "uid-alone", Seq: 4, PersonID: id, Person: name, Comment: name + "-RATING"}))
	}
	for _, a := range []store.Action{{Actor: "none-user", Action: "createNote", Detail: "MIA-DID"}, {Actor: "admin-user", Action: "updateUser", Targets: []string{"user/none-user"}},
		{Actor: "admin-user", Action: "setLeave", Targets: []string{"user/none-user"}}, {Actor: "ben", Action: "deleteGroup", Targets: []string{"group/BENS-GROUP"}}} {
		a.ActorKind, a.StartedAt = store.ByPerson, now.Add(-time.Hour)
		_, err := h.server.Actions.StartAction(ctx, a)
		must(err)
	}
	// One go does several things: what it did to others, and when their access
	// ends, stays out of it too.
	for _, x := range []struct {
		action, detail string
		parts          []store.Part
	}{
		{"runPlan", "leaves on 2026-12-29", []store.Part{{Action: "setLeave", Targets: []string{"user/none-user"}}}},
		{"approveProposal", "leaves on 2026-12-29", []store.Part{{Action: "setLeave", Targets: []string{"user/ben"}},
			{Action: partJoins, Targets: []string{"group/JOINED", "user/none-user"}}}},
		{"undoAction", "took back the change of when Mia Kern leaves", nil},
	} {
		id, err := h.server.Actions.StartAction(ctx, store.Action{ActorKind: store.ByPerson, Actor: "admin-user", Action: x.action, StartedAt: now.Add(-time.Hour)})
		must(err)
		must(h.server.Actions.KeepParts(ctx, id, 0, x.parts))
		must(h.server.Actions.EndAction(ctx, id, now, store.Succeeded, x.detail, []string{"user/none-user", "user/ben"}))
	}

	mia, last := who.users["none-user"], now.AddDate(0, 0, -3)
	mia.LastLogin = &last
	mia.Companies = []cell.OtherCompany{{Name: "MIAS-SECOND-JOB", Domain: "job.example"}}
	who.users["none-user"] = mia

	files, code, said := h.unpacked("/v0/me/data", "none", "de")
	if code != 200 {
		t.Fatalf("own: %d %s", code, said)
	}
	data, page := files["your-data.json"], files["your-data.html"]
	for _, has := range []string{"mia@example.com", "203.0.113.9", "I am in hospital on Monday", "MIAS-NOTE", "MIAS-OWN", "MIAS-SECOND-JOB", "MIAS-SHARED", "MIAS-RATING", "It says so on the slip.", `"past"`, "readApp", "updateUser", "group/JOINED", `"lastSignIn"`} {
		if !strings.Contains(data, has) {
			t.Errorf("their data lacks %s", has)
		}
	}
	for _, not := range []string{"BENS", "198.51.100.77", "setLeave", "uid-ben", "user/ben", "leaves on", "Kern leaves"} {
		if strings.Contains(data, not) {
			t.Errorf("their data holds %s", not)
		}
	}
	// The page speaks their language, and nothing in it runs or leaves the folder.
	for _, has := range []string{`lang="de"`, "Was über Mia Kern gespeichert ist", "Deine Gespräche mit den Agenten", `href="conversations/alone.html"`, "What do I &lt;b&gt;earn"} {
		if !strings.Contains(page, has) {
			t.Errorf("the page lacks %s", has)
		}
	}
	if strings.Contains(page, `href="conversations/child.html"`) || files["conversations/alone/1-1-pay slip.pdf"] != "PAYSLIP" || !strings.Contains(files["conversations/alone.html"], "Neues von der Plattform") {
		t.Errorf("conversations: %v", files["conversations/alone.html"])
	}

	// While they can sign in, nobody takes it for them; support and apps never do.
	for path, want := range map[string]int{"/v0/users/none-user/data": 409, "/v0/users/nobody/data": 404} {
		if _, code, said := h.unpacked(path, "admin", "en"); code != want {
			t.Errorf("%s: %d %s", path, code, said)
		}
	}
	if _, code, _ := h.unpacked("/v0/users/ben/data", "none", "en"); code != 403 {
		t.Errorf("somebody else's: %d", code)
	}

	u := who.users["none-user"]
	u.Active = false
	who.users["none-user"] = u
	files, code, said = h.unpacked("/v0/users/none-user/data", "admin", "en")
	if code != 200 {
		t.Fatalf("of somebody locked out: %d %s", code, said)
	}
	all := ""
	for name, body := range files {
		all += name + body
	}
	for _, has := range []string{"I am in hospital on Monday", "MIAS-SHARED", "left out: 3", "setLeave"} {
		if !strings.Contains(all, has) {
			t.Errorf("the admin's package lacks %s", has)
		}
	}
	for _, not := range []string{"MIAS-NOTE", "MIAS-OWN", "MIAS-SECOND-JOB", "MIAS-RATING", "earn", "PAYSLIP", "BENS"} {
		if strings.Contains(all, not) {
			t.Errorf("the admin's package holds %s", not)
		}
	}
	if reads, err := mem.ReadsOf(ctx, []string{"uid-talk", "uid-alone"}); err != nil || len(reads) != 1 || reads[0].Task != "uid-talk" {
		t.Errorf("who looked: %+v %v", reads, err)
	}
}
