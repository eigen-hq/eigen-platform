package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// deedsHarness is a cell with something in it for every call that needs a yes.
func deedsHarness(t *testing.T) *harness {
	t.Helper()
	night := metav1.NewTime(time.Date(2026, 11, 18, 2, 0, 0, 0, time.UTC))
	config := func(name, key string, v any) *corev1.ConfigMap {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: map[string]string{key: string(raw)}}
	}
	backup := func(name string, at *metav1.Time) *cellv1.Backup {
		return &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.BackupSpec{App: "notes"}, Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: at}}
	}
	before := metav1.NewTime(night.AddDate(0, 0, -1))
	open := func(name, title string, groups ...string) *cellv1.App {
		a := installed(name, "oidc")
		a.Spec.Title, a.Spec.Access.Groups = title, groups
		return a
	}
	talk := func(name, with, input string, private bool) *cellv1.Task {
		x := askOf(name, with, input, cellv1.RunSucceeded)
		x.CreationTimestamp, x.Status.Private = night, private
		return x
	}
	h := yesHarness(t, backup("notes-6", &before), backup("notes-7", &night), backup("notes-8", nil), open("crm", "CRM", "sales"), open("wiki", "Wiki", "sales", "support"), talk("mine", "admin-user", "How do I share a calendar?", false),
		talk("bens", "ben", "Why does the printer on the second floor not take my file, and who can help me with it today?", false), talk("private", "ben", "What do I earn?", true),
		config(cell.Budget, cell.BudgetKey, Budget{Currency: "USD", Monthly: 50}),
		config(cell.BackupTargetStatus, cell.BackupTargetStatusKey, cell.BackupTarget{Configured: true, Places: []cell.BackupPlace{{Name: "nas", Title: "Office NAS", Where: "10.0.0.4"}, {Name: "attic", Where: "10.0.0.5"}}}))
	mem := h.server.Transcripts.(*store.Memory)
	h.server.Notes, h.server.ContextIndex, h.server.Finds = mem, mem, mem
	who := h.server.Identity.(*fakeIdentity)
	who.users["lea"] = keycloak.User{UID: "uid-lea", Username: "lea", Name: "Lea Winter", Active: true}
	who.users["scanner"] = keycloak.User{UID: "uid-scanner", Username: "scanner", Name: "Receipt scanner", Machine: true, Active: true}
	who.groups["sales"], who.groups["support"] = []string{"ben", "lea"}, []string{"ben"}
	who.structure = map[string]keycloak.Group{"sales": {Name: "sales", Title: "Sales", Kind: "department"}}
	who.factors = map[string]int{"admin-user": 2}

	ctx := context.Background()
	for _, whose := range []store.Scope{{}, {Kind: store.ScopePerson, Name: "uid-ben"}} {
		if _, err := mem.AddNote(ctx, store.Note{Scope: whose, Kind: "fact", Text: "The router's password is hunter2", Writer: "ben"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := mem.AddContextEntry(ctx, store.ContextEntry{Title: "How we book trips", Owner: "admin-user", OwnerID: "uid-admin-user", Readers: []string{"group:sales"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := mem.AddContextEntry(ctx, store.ContextEntry{Title: "What Ben earns", Owner: "ben", OwnerID: "uid-ben", Readers: []string{"user:uid-ben"}}); err != nil {
		t.Fatal(err)
	}
	return h
}

// What a person reads before a yes that nothing takes back is about the thing
// by the name they know, says what becomes of it, and what is gone (E-1035).
// Every operation of the contract that needs a yes is in here.
func TestFinalDeeds(t *testing.T) {
	h := deedsHarness(t)
	ctx := context.Background()
	mem := h.server.Transcripts.(*store.Memory)
	notes, err := mem.Notes(ctx, nil, true)
	if err != nil || len(notes) != 2 {
		t.Fatalf("notes: %v %v", notes, err)
	}
	mail, err := mem.Hold(ctx, store.Quarantined{ID: "mail", ScanFind: cell.ScanFind{Kind: cell.ScanMail, Subject: "Your invoice", Files: []cell.ScannedFile{{SHA256: "a"}}}}, strings.NewReader("x"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	file, err := mem.Hold(ctx, store.Quarantined{ID: "file", App: "notes", ScanFind: cell.ScanFind{Kind: cell.ScanFile, Path: "/files/price list.xlsm", Files: []cell.ScannedFile{{SHA256: "b"}}}}, strings.NewReader("y"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	// Things of which little is known: a mail without a subject, a file whose place was not noted.
	bare, err := mem.Hold(ctx, store.Quarantined{ID: "bare", ScanFind: cell.ScanFind{Kind: cell.ScanMail, Files: []cell.ScannedFile{{Name: "invoice.zip", SHA256: "c"}}}}, strings.NewReader("z"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	loose, err := mem.Hold(ctx, store.Quarantined{ID: "loose", App: "notes", ScanFind: cell.ScanFind{Kind: cell.ScanFile, Files: []cell.ScannedFile{{Name: "in/setup.exe", SHA256: "d"}, {Name: "b", SHA256: "e"}}}}, strings.NewReader("w"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	nameless, err := mem.Hold(ctx, store.Quarantined{ID: "nameless", App: "notes", ScanFind: cell.ScanFind{Kind: cell.ScanFile, Files: []cell.ScannedFile{{SHA256: "f"}}}}, strings.NewReader("v"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	switched, _ := json.Marshal(switchRun{ID: "1", Domain: "mueller.example", People: []switchPerson{{Take: true}}})
	if err := h.server.shared().PutState(ctx, switchState, switched); err != nil {
		t.Fatal(err)
	}

	type call struct {
		op, path, query, body, want string
	}
	calls := []call{
		{op: "setModelsBudget", body: `{"monthly":5000}`, want: "Let all AI together spend up to 5,000 USD a month. Until now it was 50 USD."},
		{op: "setModelsBudget", body: `{"monthly":0}`, want: "Let all AI together spend without a limit. Until now it was 50 USD."},
		{op: "setModelsBudget", body: `{"agents":{"ops":20.5},"ownApps":5}`, want: "Let the Ops agent spend up to 20.50 USD a month. Until now there was no limit. Let the apps each person makes for themselves use AI for up to 5 USD a month. Until now they could not."},
		{op: "setModelsBudget", body: `{"departments":{"sales":30},"apps":{"notes":3}}`, want: "Let the agents working for Sales spend up to 30 USD a month. Until now there was no limit. Let Notes spend up to 3 USD a month. Until now there was no limit."},
		{op: "setModelsBudget", body: `{"monthly":50}`, want: "Leave the budget for AI as it is. Nothing changes."},
		{op: "bookMachine", want: "Ask your host for one more machine. You see what it costs and buy it on your host's page. Until then it costs nothing."},
		{op: "askMachineBudget", want: "Let the platform book machines by itself, up to a limit you set. You set the limit on your host's page. Nothing changes before that."},

		{op: "removeUser", path: "name=lea", want: "Remove Lea Winter. They get in nowhere from now on. After 20 days their account is deleted for good; until then you can restore them."},
		{op: "removeUser", path: "name=ben", query: "now=true&mailbox=true", want: "Delete the account of Ben at once. Nothing restores it. Their mailbox goes with it, with all its mail. 1 app they made for themselves goes at once, for good."},
		{op: "removeUser", path: "name=scanner", want: "Delete the account of the script Receipt scanner. Whatever signs in with it stops working at once. Nothing restores it."},
		{op: "removeUser", path: "name=nobody", want: "Remove nobody. They get in nowhere from now on. After 20 days their account is deleted for good; until then you can restore them."},
		{op: "deleteAssistantFile", path: "name=Offer.pdf", want: "Delete the file “Offer.pdf” of your assistant. It is gone for good, and what your assistant already sent of it stays sent."},
		{op: "forgetAssistantSkill", path: "name=weekly-report", want: "Let your assistant forget how it does “weekly-report”. Nothing brings it back until you show it again."},
		{op: "deleteMyFigure", path: "id=f1", want: "Delete this figure of your assistant. It is gone for good, with everything it learned to do. If your assistant wears it, it looks as before."},
		{op: "deleteMyFigureScene", path: "id=f1&scene=s1", want: "Have the figure of your assistant no longer do this. The film of it is gone for good. Making a new one costs money again."},
		{op: "forgetAssistantNote", path: "id=n1", want: "Let your assistant forget this note. Nothing brings it back until you tell it again."},
		{op: "deleteGroup", path: "name=sales", want: "Remove the department Sales. Its 2 people stay in the company. CRM opens only to admins afterwards. Lea Winter loses Wiki. A new one of this name starts empty."},
		{op: "removeMyPhone", path: "id=phone-0", want: "Take the phone “Phone 0” out of your sign-in. Its codes no longer let you in."},
		{op: "removeMyPhone", path: "id=phone-9", want: "Take a phone out of your sign-in. Its codes no longer let you in."},
		{op: "eraseDevice", path: "id=1", body: `{"name":"LAPTOP-7"}`, want: "Erase the computer LAPTOP-7. Everything on it goes for good as soon as it is online, its person's own files too. Nothing restores them."},
		{op: "removeMyAssistant", want: "Delete your assistant Hermes Agent. What it learned, its schedules and every mail in it go for good."},

		{op: "removeMailbox", path: "name=lea", want: "Delete the mailbox of Lea Winter with all its mail. Nothing restores it, and mail to it bounces from then on."},
		{op: "shareMailbox", path: "name=lea", want: "Turn the mailbox of Lea Winter into a shared one. Its mail stays and new mail keeps arriving. Lea Winter can no longer open it, and nobody reads it until you add people."},
		{op: "removeSharedMailbox", path: "name=info", want: "Delete the shared mailbox info with all its mail. Everyone who reads it loses it at once. Nothing restores it, and mail to it bounces from then on."},
		{op: "restoreMail", body: `{"copy":"backup-20261118T020000Z"}`, want: "Restore everyone's mailbox to how it was on 2026-11-18 02:00 UTC. Mail that came or was sent since then is lost."},
		{op: "restoreMail", body: `{"copy":"yesterday"}`, want: "Restore everyone's mailbox to an earlier night. Mail that came or was sent since then is lost."},
		{op: "switchOver", want: "Switch everyone over to this cell. From then on they work here, and mail to mueller.example arrives here. Each gets an invite in the mailbox they know."},

		{op: "reconnectApp", path: "name=notes", body: `{"accepts":["x"],"reason":"A false alarm."}`, want: "Let Notes back onto the network. The malware check disconnected it, and what it found is still in it. The reason that goes on record: “A false alarm”."},
		{op: "reconnectApp", path: "name=notes", body: `{"accepts":[]}`, want: "Let Notes back onto the network. The malware check had disconnected it."},
		{op: "deleteFind", path: "id=" + mail.ID, want: "Delete the mail “Your invoice” that the malware check stopped. Nobody gets it back after that."},
		{op: "deleteFind", path: "id=" + file.ID, want: "Delete the file “price list.xlsm” that the malware check locked away. Nobody gets it back after that."},
		{op: "deleteFind", path: "id=" + bare.ID, want: "Delete a mail without a subject that the malware check stopped. Nobody gets it back after that."},
		{op: "deleteFind", path: "id=" + loose.ID, want: "Delete the file “setup.exe” that the malware check locked away. Nobody gets it back after that."},
		{op: "deleteFind", path: "id=" + nameless.ID, want: "Delete what the malware check locked away. Nobody gets it back after that."},
		{op: "purgeNote", path: "id=1", want: "Delete the forgotten note of " + notes[0].CreatedAt.UTC().Format(cell.Stamp) + " for good. Nothing restores it."},
		{op: "purgeNote", path: "id=2", want: "Delete a forgotten note for good. Nothing restores it."}, // Ben's own
		{op: "purgeNote", path: "id=9", want: "Delete a forgotten note for good. Nothing restores it."},
		{op: "deleteContextEntry", path: "id=3", want: "Delete “How we book trips” from the company's knowledge. It is gone for good, also for everyone it is shared with."},
		{op: "deleteContextEntry", path: "id=4", want: "Delete an entry of the company's knowledge. It is gone for good, also for everyone it is shared with."},

		{op: "deleteTask", path: "name=mine", want: "Delete the conversation “How do I share a calendar?” from 2026-11-18 02:00 UTC for good. Every word, file and step in it goes, and nothing restores them. What came of it stays as it is."},
		{op: "deleteTask", path: "name=bens", want: "Delete the conversation of Ben “Why does the printer on the second floor not take my file, and who can help me…” from 2026-11-18 02:00 UTC for good. Every word, file and step in it goes, and nothing restores them. What came of it stays as it is."},
		{op: "deleteTask", path: "name=private", want: "Delete a conversation with the agents for good. Every word, file and step in it goes, and nothing restores them. What came of it stays as it is."},

		{op: "removeMachine", path: "name=node-2", want: "Take the machine node-2 out of the cell. What runs on it moves to the other machines first. After that nothing of the cell is on it."},
		{op: "declareGone", path: "name=node-2", want: "Give up the machine node-2 for good. Its apps start again on the other machines. What only it held comes back from the newest backup, and is lost where there is none."},
		{op: "removeLeftover", path: "name=notes", want: "Delete the data that notes left behind when it was removed. It is gone from the cell for good. Its backup of 2026-11-18 02:00 UTC stays."},
		{op: "removeLeftover", path: "name=board", want: "Delete the data that board left behind when it was removed. No backup holds it, so nothing restores it."},
		{op: "releaseBackup", path: "name=notes-7", want: "No longer keep the backup of Notes from 2026-11-18 02:00 UTC. It is deleted for good once it is older than 30 days."},
		{op: "releaseBackup", path: "name=notes-8", want: "No longer keep a backup. It is deleted for good once it is older than 30 days."}, // not done yet
		{op: "removeBackupPlace", path: "name=nas", want: "Stop copying the backups to Office NAS. The copies that are there stay. No new ones come."},
		{op: "removeBackupPlace", path: "name=attic", want: "Stop copying the backups to 10.0.0.5. The copies that are there stay. No new ones come."},
		{op: "setBackupSettings", body: `{"retentionDays":14,"keepCopies":3}`, want: "Keep backups for 14 days, and always the last 3 of each app. Until now it was 30 days, and always the last 3 of each app. What is older than that is deleted for good."},
		{op: "setBackupSettings", body: `{"retentionDays":60,"keepCopies":3}`, want: "Keep backups for 60 days, and always the last 3 of each app. Until now it was 30 days, and always the last 3 of each app."},
		{op: "endCell", body: `{"stays":"data"}`, want: "Stop the whole cell, for everyone. Every app, the sign-in and the mail stop. Nothing is lost: the data stays on the server. One command on the server restores everything, months later too. Keep the server: the data goes with it."},
		{op: "endCell", body: `{"stays":"nothing"}`, want: "Delete the whole cell and everything in it, for good. Lost for good: every app with its files, all accounts, all mail, and every backup and export. Nobody can restore any of this, and neither can we."},
		{op: "endCell", body: `{"stays":"backups"}`, want: "Delete the whole cell from its servers. Lost for good: all data on the servers, and what people did since the last backup. The backups stay. The emergency sheet restores the cell from the backups, on any server. Without the sheet nobody can open them."},
		{op: "startMoveOut", body: `{"domain":"cell.test"}`, want: "Move the whole cell to the new server. Every app, the sign-in and the mail are away from the last step on until the new server is up. Nothing is deleted: this server keeps its data, and you can go back to it."},
		{op: "startMoveOut", body: `{"domain":"cell.test","address":"203.0.113.10"}`, want: "Move the whole cell to the new server at 203.0.113.10. Every app, the sign-in and the mail are away from the last step on until the new server is up. Nothing is deleted: this server keeps its data, and you can go back to it."},
		{op: "deleteExport", path: "folder=cell.test-2026-11-18-020000", want: "Delete the export of 2026-11-18 02:00 UTC. It is gone from the backup storage for good."},
		{op: "deleteExport", path: "folder=old", want: "Delete an export. It is gone from the backup storage for good."},
		{op: "deleteExport", path: "folder=cell.test-2026-11-18-02-00-00", want: "Delete an export. It is gone from the backup storage for good."},
	}
	ops, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	pairs := func(s string) map[string]string {
		out := map[string]string{}
		for p := range strings.SplitSeq(s, "&") {
			if k, v, ok := strings.Cut(p, "="); ok {
				out[k] = v
			}
		}
		return out
	}
	admin := &Caller{Username: "admin-user", ID: "uid-admin-user", Role: RoleAdmin, Groups: []string{GroupAdmins}}
	left := map[string]bool{}
	for id, op := range ops {
		left[id] = op.NeedsYes != ""
	}
	maps.DeleteFunc(left, func(_ string, needs bool) bool { return !needs })
	for _, c := range calls {
		delete(left, c.op)
		p := planOperation{Operation: c.op, Path: pairs(c.path), Query: pairs(c.query)}
		if c.body != "" {
			if err := json.Unmarshal([]byte(c.body), &p.Body); err != nil {
				t.Fatal(err)
			}
		}
		d := h.server.deedOf(ctx, admin, ops[c.op], p)
		if d.whole() != c.want {
			t.Errorf("%s %s %s %s:\n%s\nwant\n%s", c.op, c.path, c.query, c.body, d.whole(), c.want)
		}
		if strings.HasSuffix(d.Says, ".") || d.Means != "" && !strings.HasSuffix(d.Means, ".") {
			t.Errorf("%s: a line without a period, then whole sentences: %q %q", c.op, d.Says, d.Means)
		}
	}
	if len(left) > 0 {
		t.Errorf("no words for the yes to %v: write them in finalDeed, and a line here", slices.Sorted(maps.Keys(left)))
	}

	// Nobody brings mail along: none arrives here.
	switched, _ = json.Marshal(switchRun{ID: "2", Domain: "mueller.example", People: []switchPerson{{Take: true, NoMail: true}}})
	if err := h.server.shared().PutState(ctx, switchState, switched); err != nil {
		t.Fatal(err)
	}
	if d := h.server.finalDeed(ctx, admin, planOperation{Operation: "switchOver"}); strings.Contains(d.Means, "mueller.example") {
		t.Errorf("a switch without mail: %q", d.Means)
	}

	// Whoever may not read what was found or forgotten does not learn it from the question either.
	for id, op := range map[string]string{file.ID: "deleteFind", "1": "purgeNote"} {
		d := h.server.finalDeed(ctx, &Caller{Username: "ben", ID: "uid-ben", Role: RoleViewer}, planOperation{Operation: op, Path: map[string]string{"id": id}})
		if strings.Contains(d.Says, "price list") || strings.Contains(d.Says, "UTC") {
			t.Errorf("%s tells somebody who may not read it: %q", op, d.Says)
		}
	}

	// Their own assistant hears the same words before it may do it.
	code, body := h.do("POST", "/v0/operations/removeUser", "assistant", map[string]any{"path": map[string]any{"name": "lea"}})
	if e, _ := body.(map[string]any); code != http.StatusConflict || !strings.HasPrefix(e["detail"].(string), "Remove Lea Winter. They get in nowhere") {
		t.Errorf("removeUser as an assistant: %d %v", code, body)
	}
}
