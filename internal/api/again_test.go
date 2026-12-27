package api

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// signedIn has everybody who calls from now on signed in that long ago, in one
// browser.
func (h *harness) signedIn(ago time.Duration) {
	if h.asSignedIn == nil {
		h.asSignedIn = h.server.Authenticate
	}
	auth := h.asSignedIn
	h.server.Authenticate = func(ctx context.Context, token string) (*Caller, error) {
		c, err := auth(ctx, token)
		if err != nil {
			return nil, err
		}
		as := *c
		as.SignedIn, as.Session = h.server.now().Add(-ago), "browser-1"
		return &as, nil
	}
}

// wantsSignIn tells whether an answer asks for a new sign-in, and for one how
// recent.
func wantsSignIn(code int, body any) bool {
	return code == http.StatusUnauthorized && field(body, "code") == codeSignInAgain
}

// Which operations want a sign-in from the same day or the last hour follows
// from what the contract says of them. The ones named here are read by a
// person: a mark that goes missing shows.
func TestWhatWantsASignInAgain(t *testing.T) {
	ops, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]time.Duration{
		"removeUser": lately, "removeMailbox": lately, "releaseBackup": lately, "eraseDevice": lately, "bookMachine": lately, "setBackupSettings": lately,
		"setAccess": today, "createUser": today, "changeGroupMembers": today, "resetSecondFactor": today, "startDeploy": today, "setLoginPolicy": today,
		"setBackupTarget": today, "setModels": today, "setMyAppKey": today, "addDatabaseClient": today, "createUserToken": today, "replacePassword": today, "createMyData": today,
		"startExportDownload": today, "downloadExport": today, "setMyMailAddress": today, "updateUser": today, "grantSupport": today, "newAdminPassword": today,
		// Judged by what they hold, or nobody loses anything by them.
		"approveProposal": 0, "approveChange": 0, "updateApp": 0, "installApp": 0, "removeApp": 0, "runPlan": 0, "setGroupStructure": 0, "deleteTask": 0, "deleteContextEntry": 0, "createEvidence": 0,
		"switchOnAssistant": 0, // the sign-in asks for the password itself
		// What a day is made of, and what only keeps somebody out.
		"createTask": 0, "replyTask": 0, "restartApp": 0, "createGroup": 0, "lockUser": 0, "endSessions": 0, "loseMyDevice": 0, "signOutAssistants": 0, "listUsers": 0, "listInbox": 0,
	} {
		if op := ops[id]; op == nil {
			t.Errorf("there is no operation %s", id)
		} else if got := op.within(); got != want {
			t.Errorf("%s wants a sign-in from the last %v, want %v", id, got, want)
		}
	}
	for id, op := range ops {
		if op.Fresh != nil && *op.Fresh == (op.NeedsYes != "" || op.Opens || len(op.enter) > 0 || op.ForPerson && op.Method != http.MethodGet) {
			t.Errorf("%s: x-fresh says what its other marks say already", id)
		}
	}
}

// Somebody stays signed in for weeks. What does lasting harm asks who sits
// there, everything else goes on; a call that was asked again goes through as
// it was once they signed in (E-1142).
func TestDelicateStepsAskWhoItIs(t *testing.T) {
	notes, wiki := installed("notes", "oidc"), installed("wiki", "oidc")
	notes.Spec.Access.Groups = []string{"staff"}
	own := installed("own", "oidc")
	own.Spec.Owner = "admin-user"
	h := newHarness(t, notes, wiki, own)
	h.haveGroups("staff", "marketing", GroupAdmins)
	people := h.server.Identity.(*fakeIdentity)
	people.users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Name: "Vera", Active: true}
	people.structure = map[string]keycloak.Group{"staff": {Name: "staff", Kind: keycloak.KindDepartment}}
	patch := func(p map[string]any) map[string]any { return map[string]any{"patch": p} }
	groups := func(names ...string) map[string]any {
		return patch(map[string]any{"access": map[string]any{"groups": names}})
	}
	removes := func(call map[string]any) map[string]any {
		call["operation"] = "removeApp"
		return map[string]any{"steps": []any{map[string]any{"operation": call}}}
	}
	for _, c := range []struct {
		name, method, path string
		body               any
		within             time.Duration
	}{
		{"who opens an app", "PUT", "/v0/apps/notes/access", map[string]any{"groups": []string{"staff", "marketing"}}, today},
		{"the same as a patch", "PATCH", "/v0/apps/notes", groups("staff", "marketing"), today},
		{"an app for fewer people", "PATCH", "/v0/apps/notes", groups("staff"), 0},
		{"another setting", "PATCH", "/v0/apps/notes", patch(map[string]any{"title": "Our notes"}), 0},
		{"a way out for an app", "PATCH", "/v0/apps/notes", patch(map[string]any{"needs": map[string]any{"internet": true}}), today},
		{"a restart", "POST", "/v0/apps/notes/restart", map[string]any{}, 0},
		{"a removal that keeps the data", "DELETE", "/v0/apps/wiki", nil, 0},
		{"a removal with the data", "DELETE", "/v0/apps/wiki?deleteData=true", nil, lately},
		{"a colleague", "POST", "/v0/users", map[string]any{"username": "piet", "name": "Piet"}, today},
		{"one more admin", "POST", "/v0/users", map[string]any{"username": "eve", "name": "Eve", "groups": []string{GroupAdmins}}, lately},
		{"in a group", "PATCH", "/v0/groups/marketing/members", map[string]any{"add": []string{"viewer-user"}}, today},
		{"among the admins", "PATCH", "/v0/groups/" + GroupAdmins + "/members", map[string]any{"add": []string{"viewer-user"}}, lately},
		{"among the admins, written another way", "PATCH", "/v0/groups/Cell-Admins/members", map[string]any{"add": []string{"viewer-user"}}, lately},
		{"part of a department", "PATCH", "/v0/groups/marketing", map[string]any{"kind": "team", "parent": "staff"}, today},
		{"another name for a group", "PATCH", "/v0/groups/marketing", map[string]any{"title": "Marketing"}, 0},
		{"a department of its own", "PATCH", "/v0/groups/marketing", map[string]any{"kind": "department"}, 0},
		{"out of the admins", "PATCH", "/v0/groups/" + GroupAdmins + "/members", map[string]any{"remove": []string{"viewer-user"}}, today},
		{"a plan with a colleague", "POST", "/v0/plans", map[string]any{"steps": []any{map[string]any{"person": map[string]any{"username": "ida", "name": "Ida"}}}}, today},
		{"a plan with a group", "POST", "/v0/plans", map[string]any{"steps": []any{map[string]any{"group": map[string]any{"name": "sales", "title": "Sales"}}}}, 0},
		{"a plan with a team of a department", "POST", "/v0/plans", map[string]any{"steps": []any{map[string]any{"group": map[string]any{"name": "sales", "title": "Sales", "kind": "team", "parent": "staff"}}}}, today},
		{"a plan without a group", "POST", "/v0/plans", map[string]any{"steps": []any{map[string]any{"group": map[string]any{"name": "marketing", "remove": true}}}}, lately},
		{"a plan that removes an app with its data", "POST", "/v0/plans", removes(map[string]any{"path": map[string]any{"name": "wiki"}, "query": map[string]any{"deleteData": "true"}}), lately},
		{"a plan that removes somebody's own app", "POST", "/v0/plans", removes(map[string]any{"path": map[string]any{"name": "own"}}), lately},
	} {
		for _, ago := range []time.Duration{30 * time.Minute, 2 * time.Hour, 13 * time.Hour, 6 * 24 * time.Hour} {
			if c.within == 0 && ago != 13*time.Hour || c.within != 0 && ago <= c.within {
				continue // these go through, which would change the next one's cell
			}
			h.signedIn(ago)
			code, body := h.do(c.method, c.path, "admin", c.body)
			if asks := wantsSignIn(code, body); asks != (c.within != 0) {
				t.Errorf("%s, signed in %v ago: %d %v", c.name, ago, code, body)
			}
		}
	}
	// Nothing of it was done, and the same call goes through after a sign-in.
	for _, name := range []string{"piet", "eve", "ida"} {
		if _, there := people.users[name]; there {
			t.Errorf("%s has an account", name)
		}
	}
	h.signedIn(time.Minute)
	if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": "eve", "name": "Eve", "groups": []string{GroupAdmins}}); code != http.StatusCreated {
		t.Errorf("after a sign-in: %d %v", code, body)
	}
	// Somebody's assistant and the agents are not asked: they wait for a yes.
	h.signedIn(300 * 24 * time.Hour)
	if code, body := h.do("POST", "/v0/operations/createUser", "assistant", map[string]any{"body": map[string]any{"username": "kim", "name": "Kim"}}); code != http.StatusCreated {
		t.Errorf("an assistant: %d %v", code, body)
	}
}

// Undoing a change does what the old state did: one that opens the app again
// asks who sits there, one that closes it goes on (E-1142).
func TestAnUndoAsksWhoItIs(t *testing.T) {
	for _, c := range []struct {
		name        string
		before, now []string
		asks        bool
	}{
		{"opens the app again", []string{"staff", "marketing"}, []string{"staff"}, true},
		{"closes it again", []string{"staff"}, []string{"staff", "marketing"}, false},
	} {
		app := installed("notes", "oidc")
		app.Generation, app.UID, app.Spec.Access.Groups = 3, "notes-1", c.now
		before := installed("notes", "oidc").Spec
		before.Access.Groups = c.before
		prev, err := json.Marshal(before)
		if err != nil {
			t.Fatal(err)
		}
		h := newHarness(t, app, &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "done"},
			Spec:   cellv1.ChangeRequestSpec{App: "notes", Action: "update"},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: prev}, AppliedGeneration: 3, AppUID: "notes-1"}})
		h.haveGroups("staff", "marketing")
		h.signedIn(13 * time.Hour)
		code, body := h.do("POST", "/v0/changes/done/undo", "admin", nil)
		if wantsSignIn(code, body) != c.asks || !c.asks && code != http.StatusAccepted {
			t.Errorf("an undo that %s: %d %v", c.name, code, body)
		}
		if !c.asks {
			continue
		}
		var all cellv1.ChangeRequestList
		if err := h.kube.List(t.Context(), &all); err != nil || len(all.Items) != 1 {
			t.Errorf("something came of it: %d changes, %v", len(all.Items), err)
		}
		h.signedIn(time.Hour)
		if code, body := h.do("POST", "/v0/changes/done/undo", "admin", nil); code != http.StatusAccepted {
			t.Errorf("after a sign-in: %d %v", code, body)
		}
	}
}

// A yes to what waits is asked about like the step itself, whoever proposed it
// and however it is given: with the button or in words.
func TestAYesAsksWhoItIs(t *testing.T) {
	notes := installed("notes", "oidc")
	notes.Spec.Title, notes.Spec.Access.Groups = "Notes", []string{"staff"}
	talk := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "talk", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: "Who can open Notes?", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	h := newHarness(t, notes, talk)
	h.haveGroups("staff", "marketing")
	h.agentTask = "talk"
	propose := func(patch map[string]any) string {
		t.Helper()
		code, body := h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": patch, "reason": "it helps"})
		if code != http.StatusAccepted || field(body, "approval", "decision") != nil {
			t.Fatalf("the change does not wait: %d %v", code, body)
		}
		return field(body, "name").(string)
	}
	opens := propose(map[string]any{"access": map[string]any{"groups": []string{"staff", "marketing"}}})
	h.signedIn(13 * time.Hour)
	if code, body := h.approve(opens, "admin"); !wantsSignIn(code, body) {
		t.Errorf("the button: %d %v", code, body)
	}
	h.answered("talk", cellv1.RunSucceeded)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": "Yes, do it"}); !wantsSignIn(code, body) {
		t.Errorf("a typed yes: %d %v", code, body)
	}
	if cr := h.change(opens); cr.Spec.Approval.Decision != "" || h.taskNow("talk").Status.Reply != nil {
		t.Errorf("something came of it: %+v", cr.Spec.Approval)
	}
	h.signedIn(time.Hour)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": "Yes, do it"}); code != http.StatusOK || h.change(opens).Spec.Approval.Decision != "Approved" {
		t.Errorf("a typed yes after a sign-in: %d %v", code, body)
	}
}

// change is change name as it is now.
func (h *harness) change(name string) *cellv1.ChangeRequest {
	h.t.Helper()
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(h.t.Context(), client.ObjectKey{Name: name}, &cr); err != nil {
		h.t.Fatal(err)
	}
	return &cr
}

// What somebody tells an agent is the yes to it, but not from a device that
// was signed in long ago and may be in other hands: then what gives rights
// waits, and what does not goes on (E-690, E-1142).
func TestWordsFromAnOldSignIn(t *testing.T) {
	notes := installed("notes", "oidc")
	notes.Spec.Title, notes.Spec.Access.Groups = "Notes", []string{"staff"}
	h := newHarness(t, notes)
	h.haveGroups("staff", "marketing", "sales")
	say := func(ago time.Duration, words string) {
		t.Helper()
		h.signedIn(ago)
		code, body := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "ask", "input": words})
		if code != http.StatusCreated {
			t.Fatalf("%s: %d %v", words, code, body)
		}
		h.agentTask, h.asked = field(body, "name").(string), words
		task := h.taskNow(h.agentTask)
		task.Status.Phase, task.Status.Assignee = cellv1.RunRunning, opsAccount
		if err := h.kube.Status().Update(t.Context(), task); err != nil {
			t.Fatal(err)
		}
	}
	opened := func() (by, why any) {
		t.Helper()
		code, body := h.do("PATCH", "/v0/apps/notes", "agent", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{"staff", "marketing"}}}})
		if code != http.StatusAccepted {
			t.Fatalf("open Notes: %d %v", code, body)
		}
		if err := h.kube.Delete(t.Context(), h.change(field(body, "name").(string))); err != nil {
			t.Fatal(err)
		}
		return field(body, "approval", "by"), field(body, "whyYou")
	}
	say(2*time.Hour, "Please open Notes to Marketing.")
	if by, why := opened(); by != cellv1.PolicyAutonomy {
		t.Errorf("asked for the same day: by %v, %v", by, why)
	}
	say(13*time.Hour, "Please open Notes to Marketing.")
	if by, why := opened(); by != nil || !strings.Contains(why.(string), "earlier day") {
		t.Errorf("asked for with an old sign-in: by %v, %v", by, why)
	}
	// Any step of a plan alike, while one that opens nothing goes on.
	plan := func(step map[string]any) (int, any) {
		return h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{step}})
	}
	say(13*time.Hour, "Please make an account for Piet Vries, piet.")
	if code, body := plan(map[string]any{"person": map[string]any{"username": "piet", "name": "Piet Vries"}}); code != http.StatusAccepted {
		t.Errorf("an account asked for with an old sign-in: %d %v", code, body)
	}
	say(13*time.Hour, "Please make a group Purchasing.")
	if code, body := plan(map[string]any{"group": map[string]any{"name": "purchasing", "title": "Purchasing"}}); code != http.StatusOK {
		t.Errorf("a group asked for with an old sign-in: %d %v", code, body)
	}
	// Each message counts by itself, and all that came after what they asked
	// for: a new sign-in makes old words no younger.
	say(time.Hour, "Please open Notes to Marketing.")
	task := h.taskNow(h.agentTask)
	now := h.server.now()
	for i, m := range []struct {
		ago  time.Duration
		text string
	}{{13 * time.Hour, "And open Notes to Sales as well."}, {time.Hour, "Thanks. What else is there to do?"}} {
		if !keepSaid(t.Context(), task, &Caller{ID: "uid-admin-user", Username: "admin-user", Role: RoleAdmin, SignedIn: now.Add(-m.ago)}, m.text, now.Add(time.Duration(i)*time.Second)) {
			t.Fatal("the words do not count")
		}
	}
	if err := h.kube.Status().Update(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	for words, want := range map[string]time.Duration{"open notes to marketing": 13 * time.Hour, "open notes to sales": 13 * time.Hour, "what else is there to do": time.Hour} {
		sent, _, err := h.server.sent(t.Context(), task.Name)
		if err != nil {
			t.Fatal(err)
		}
		if got := ageOf(sent, words); got < want || got > want+time.Minute {
			t.Errorf("%q is from a sign-in %v before, want %v", words, got, want)
		}
	}
}

// An app acts for the person who works in it. For a delicate step it sends
// them to the page that asks, and once they were there the same call goes
// through, though the app still holds the token from before.
func TestAnAppAsksWhoItIs(t *testing.T) {
	hr := installed("hr", "oidc")
	hr.Spec.Access.PlatformAPI = []string{"createUser"}
	h := newHarness(t, hr)
	h.server.Console = &Console{Host: "console.cell.example", Start: &StartPage{Host: "start.cell.example"}}
	h.signedIn(13 * time.Hour)
	piet := map[string]any{"username": "piet", "name": "Piet"}
	code, body := h.do("POST", "/v0/users", "app:hr", piet)
	raw, _ := json.Marshal(field(body, "next"))
	if !wantsSignIn(code, body) || !strings.Contains(string(raw), "https://start.cell.example"+againPage) {
		t.Fatalf("an app: %d %v", code, body)
	}
	// They confirm it on that page, in the same browser.
	h.signedIn(time.Minute)
	if code, body := h.do("GET", "/v0/whoami", "admin", nil); code != http.StatusOK {
		t.Fatalf("whoami: %d %v", code, body)
	}
	h.signedIn(13 * time.Hour)
	if code, body := h.do("POST", "/v0/users", "app:hr", piet); code != http.StatusCreated {
		t.Errorf("the same call after it: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": "ida", "name": "Ida"}); !wantsSignIn(code, body) {
		t.Errorf("another page keeps its own sign-in: %d %v", code, body)
	}
}

// A token that does not say when somebody signed in is no fresh sign-in for
// ever (E-1495): the session behind it tells, or the token's own age where it
// has none. What signs in anew each time, or stands until its person takes it
// back, is asked nothing.
func TestSignInWithoutATime(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	admins, looked := []string{GroupAdmins}, 0
	var info map[string]any
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(info)
	}))
	defer identity.Close()
	began := map[string]time.Time{"now": now.Add(-time.Minute), "morning": now.Add(-3 * time.Hour), "last-week": now.Add(-8 * 24 * time.Hour)}
	s := &Server{Now: func() time.Time { return now }}
	for name, c := range map[string]struct {
		claims map[string]any
		since  error
		// recently and today: whether what takes such a sign-in goes through.
		recently, today, looks bool
	}{
		"with the password just now":          {map[string]any{"azp": "cell-api", "sid": "now"}, nil, true, true, true},
		"renewed since the morning":           {map[string]any{"azp": "cell-api", "sid": "morning"}, nil, false, true, true},
		"renewed for over a week":             {map[string]any{"azp": "cell-api", "sid": "last-week"}, nil, false, false, true},
		"a session nobody knows":              {map[string]any{"azp": "cell-api", "sid": "other"}, nil, false, false, true},
		"no session, issued now":              {map[string]any{"azp": "cell-api"}, nil, true, true, false},
		"no session, no time at all":          {map[string]any{"azp": "cell-api", "iat": 0}, nil, false, false, false},
		"the browser says it":                 {map[string]any{"azp": "cell-console", "sid": "morning", "auth_time": now.Unix()}, nil, true, true, false},
		"an app for them":                     {map[string]any{"azp": "crm", "scope": keycloak.PlatformScope, "sid": "morning"}, nil, false, true, true},
		"an agent":                            {map[string]any{"azp": "cell-api", "sid": "last-week", "groups": []string{cell.AgentGroup}}, nil, true, true, false},
		"their assistant":                     {map[string]any{"azp": keycloak.AssistantPrefix + "x1", "sid": "last-week"}, nil, true, true, false},
		"while the identity does not tell it": {map[string]any{"azp": "cell-api", "sid": "now"}, errors.New("no answer"), false, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			info = map[string]any{"active": true, "typ": "Bearer", "sub": "u1", "preferred_username": "anna", "groups": admins, "exp": now.Add(time.Minute).Unix(), "iat": now.Unix(), "aud": keycloak.PlatformClient}
			maps.Copy(info, c.claims)
			looked = 0
			tokens := &Tokens{Introspect: identity.URL, ClientIDs: []string{"cell-api", "cell-console"}, HTTP: identity.Client(), TTL: 30 * time.Second, Now: s.Now,
				Since: func(_ context.Context, id, client, sid string) (time.Time, error) {
					if looked++; id != "u1" || client != info["azp"] {
						t.Errorf("asks for %q of %q", id, client)
					}
					return began[sid], c.since
				}}
			who, err := tokens.Check(t.Context(), "token")
			if (looked > 0) != c.looks {
				t.Errorf("looked %d times", looked)
			}
			if c.since != nil {
				if !errors.Is(err, keycloak.ErrAway) {
					t.Errorf("let in as %+v, %v", who, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if a, b := s.recent(t.Context(), who, lately) == nil, s.recent(t.Context(), who, today) == nil; a != c.recently || b != c.today {
				t.Errorf("signed in at %v: goes on within the hour %v, within the day %v", who.SignedIn, a, b)
			}
		})
	}
}
