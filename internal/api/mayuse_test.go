package api

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// While nobody can say who may open an app, because the sign-in does not know
// it yet or does not answer, it is neither forgotten nor told of to whom it is
// none for.
func TestWhileNobodyKnowsWhoMayOpenIt(t *testing.T) {
	h, played := inApps(t, "crm", "service")
	h.asksWaits("crm", "service")
	played.waits = map[string]map[string]string{"crm": {"admin-user": `{"tasks":[{"uid":"4","title":"Berger is waiting","priority":1}]}`}, "service": {"admin-user": `{"tasks":[]}`}}
	ctx, id := t.Context(), h.server.Identity.(*fakeIdentity)
	anna := id.users["admin-user"]
	c := &Caller{ID: anna.UID, Username: anna.Username, Role: RoleAdmin, Groups: anna.Groups}
	// quiet are the apps each place names as silent, asked anew.
	quiet := func(p whom) (inbox, search, tools []string) {
		h.server.rights.forget("", h.server.now())
		_, a, err := h.server.waitsInApps(ctx, p, "")
		if err != nil {
			t.Fatal(err)
		}
		_, b, err := h.server.findInApps(ctx, p, "Weber", func(app string) bool { return app == "crm" }, 5)
		if err != nil {
			t.Fatal(err)
		}
		if _, tools, err = h.server.offersFor(ctx, p); err != nil {
			t.Fatal(err)
		}
		for _, q := range a {
			if !q.untold {
				inbox = append(inbox, q.Title)
			}
		}
		for _, q := range b {
			search = append(search, q.Title)
		}
		return inbox, search, tools
	}
	v, err := h.server.inbox(ctx, c)
	if err != nil || len(v.Items) != 1 {
		t.Fatalf("what waits: %+v %v", v, err)
	}
	knew := v.ids()
	id.starting = map[string]bool{"crm": true}
	h.server.rights.forget("", h.server.now())
	if v, err = h.server.inbox(ctx, c); err != nil || len(v.Items) != 0 || !slices.Equal(v.still(knew), knew) {
		t.Errorf("what she was told is forgotten, so her phone says it again: %+v %v", v, err)
	}
	// Someone from outside, or only in a team of its department, cannot be placed
	// then: they read nothing of it, and still hear nothing twice.
	id.starting, id.mute = nil, map[string]bool{"crm": true}
	if v, err = h.server.inbox(ctx, &Caller{ID: anna.UID, Username: anna.Username, Role: RoleNone, Groups: []string{GroupGuests}}); err != nil || len(v.Unreached) != 0 || !slices.Equal(v.still(knew), knew) {
		t.Errorf("one nobody can place: %+v %v", v, err)
	}
	var crm cellv1.App
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "crm"}, &crm); err != nil {
		t.Fatal(err)
	}
	for _, how := range []string{"not known", "away"} {
		id.starting, id.mute = map[string]bool{"crm": how == "not known"}, map[string]bool{"crm": how == "away"}
		crm.Spec.Owner, crm.Spec.Access.Groups = "", []string{GroupAdmins}
		if err := h.kube.Update(ctx, &crm); err != nil {
			t.Fatal(err)
		}
		if a, b, tools := quiet(whom{ID: anna.UID, Username: anna.Username, Groups: anna.Groups}); len(a) != 1 || len(b) != 1 || len(tools) != 1 {
			t.Errorf("%s: nobody says that the CRM did not answer: inbox %q, search %q, tools %q", how, a, b, tools)
		}
		if a, b, tools := quiet(whom{ID: "uid-cai", Username: "cai", Groups: []string{"sales"}}); len(a)+len(b)+len(tools) != 0 {
			t.Errorf("%s: an app of the admins is told of: inbox %q, search %q, tools %q", how, a, b, tools)
		}
		crm.Spec.Access.Groups = nil
		if err := h.kube.Update(ctx, &crm); err != nil {
			t.Fatal(err)
		}
		if a, b, tools := quiet(whom{ID: "uid-gus", Username: "gus", Groups: []string{GroupGuests}}); len(a)+len(b)+len(tools) != 0 {
			t.Errorf("%s: a guest hears of it: inbox %q, search %q, tools %q", how, a, b, tools)
		}
		crm.Spec.Owner = "lea"
		if err := h.kube.Update(ctx, &crm); err != nil {
			t.Fatal(err)
		}
		if a, b, tools := quiet(whom{ID: anna.UID, Username: anna.Username, Groups: anna.Groups}); len(a)+len(b)+len(tools) != 0 {
			t.Errorf("%s: somebody else's own app is told of: inbox %q, search %q, tools %q", how, a, b, tools)
		}
	}
}

// The lists of apps then: who works in one reads that it is being changed,
// and nobody brings in a second one or asks for what cannot be given now.
func TestListsWhileNobodyKnowsWhoMayOpenIt(t *testing.T) {
	app := func(name, title string, groups ...string) *cellv1.App {
		a := installed(name, "oidc")
		a.Spec.Title, a.Spec.Access.Groups, a.Spec.MCP = title, groups, &cellv1.MCP{Path: "/mcp"}
		return a
	}
	notes, trial, stuck := app("notes-lea", "Lea's notes"), app("trial", "Secret trial"), app("stuck", "Stuck")
	notes.Spec.Owner, trial.Spec.CopyOf = "lea", &cellv1.CopyOf{App: "vikunja"}
	// Until its setup is done it is the admins' alone, whoever it is for later.
	wizard := app("wizard", "Secret wizard")
	wizard.Spec.Access.Auth.Mode, wizard.Spec.FirstSignIn = "none", &cellv1.FirstSignIn{Way: "wizard", Pending: true}
	stuck.Status.Phase, stuck.Status.URL, stuck.Status.Conditions = cellv1.PhaseNeedsAttention, "", nil
	h := newRequests(t, notes, trial, stuck, wizard)
	boards := app("vikunja", "Boards", "sales")
	e, err := h.server.catalogEntry("office") // it does the job of what is asked for below
	if err != nil {
		t.Fatal(err)
	}
	boards.Spec.Source = e.Spec.Source
	withUID(boards)
	if err := h.kube.Create(t.Context(), boards); err != nil {
		t.Fatal(err)
	}
	id := field(h.as("person:ana", "POST", "/v0/me/requests", map[string]any{"kind": "app", "product": "Kaneo"}, 201), "id").(string)
	h.id.starting = map[string]bool{"vikunja": true, "notes-lea": true, "trial": true, "stuck": true, cell.SetupClient("wizard"): true}
	h.id.structure = map[string]keycloak.Group{"sales": {Name: "sales", Kind: keycloak.KindDepartment}, "north": {Name: "north", Kind: keycloak.KindTeam, Parent: "sales"}}
	h.id.groups["north"] = []string{"dan"}
	h.id.users["lena"] = keycloak.User{UID: "uid-lena", Username: "lena", Active: true, Groups: []string{GroupGuests}}
	if err := h.id.LetIn(t.Context(), "vikunja", nil, nil, "lena"); err != nil {
		t.Fatal(err)
	}
	h.id.users["dan"] = keycloak.User{UID: "uid-dan", Username: "dan", Active: true, Groups: []string{"north"}}
	h.id.users["gus"] = keycloak.User{UID: "uid-gus", Username: "gus", Active: true, Groups: []string{GroupGuests}}
	for _, q := range []struct{ who, path, want string }{
		{"ana", "/v0/me/apps", "updating"}, // she is in the group
		{"dan", "/v0/me/apps", "updating"}, // his team is
		{"gus", "/v0/me/apps", ""},
		{"lena", "/v0/me/apps", "updating"}, // from outside, let in to it
		{"cai", "/v0/me/apps", ""},
		{"cai", "/v0/me/apps?for=Vikunja", "updating"},
		{"ana", "/v0/me/software?for=Vikunja", "open"},
		{"cai", "/v0/me/software?for=Vikunja", "closed"},
	} {
		body := h.as("person:"+q.who, "GET", q.path, nil, 200)
		list, _ := body.([]any)
		if list == nil {
			list, _ = field(body, "items").([]any)
		}
		got := ""
		for _, it := range list {
			if field(it, "name") == "vikunja" {
				got = field(it, "state").(string)
				if url := field(it, "url"); q.who == "cai" && (url != nil || q.want == "updating" && field(it, "closed") != true) {
					t.Errorf("%s %s: closed to them, and yet: %v", q.who, q.path, it)
				}
				if field(it, "ask") != nil {
					t.Errorf("%s %s: they are sent to ask for what cannot be given now: %v", q.who, q.path, it)
				}
			} else if s := fmt.Sprint(it); strings.Contains(s, "Lea's") || strings.Contains(s, "Secret") {
				t.Errorf("%s %s tells of %v", q.who, q.path, it)
			}
		}
		if got != q.want {
			t.Errorf("%s %s: Boards is %q, want %q", q.who, q.path, got, q.want)
		}
	}
	for _, q := range []struct {
		app, want string
		code      int
	}{{"vikunja", "vikunja does not open right now", 409}, {"notes-lea", "There is no such app", 404}, {"trial", "There is no such app", 404}, {"stuck", "Its setup stopped halfway", 409}} {
		if code, body := h.do("POST", "/v0/me/requests", "person:cai", map[string]any{"kind": "access", "app": q.app}); code != q.code || !strings.Contains(fmt.Sprint(body), q.want) {
			t.Errorf("asking for %s: %d %v", q.app, code, body)
		}
		if _, body := h.do("GET", "/v0/apps/"+q.app+"/tools", "person:cai", nil); strings.Contains(fmt.Sprint(body), "Lea's") || strings.Contains(fmt.Sprint(body), "Secret") {
			t.Errorf("the tools of %s tell what it is called: %v", q.app, body)
		}
	}
	// An agent finds what the person it works for finds.
	talk := pendingTask("talk")
	talk.UID = "uid-talk"
	talk.Spec = cellv1.TaskSpec{Kind: "ask", Input: "hello", Requester: cellv1.Requester{Kind: "Human", Name: "ana", ID: "uid-ana"}}
	talk.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	if err := h.kube.Create(t.Context(), talk); err != nil {
		t.Fatal(err)
	}
	h.agentTask = "talk"
	if body := h.as("agent", "GET", "/v0/me/apps", nil, 200); !strings.Contains(fmt.Sprint(body), "Boards") {
		t.Errorf("her agent does not find it: %v", body)
	}
	// The admins' list of requests is about other apps, and stays.
	h.as("admin", "GET", "/v0/requests?waits=true", nil, 200)
	h.as("admin", "GET", "/v0/requests/"+id, nil, 200)
	// What is kept about somebody names the app: it may hold something.
	for who, want := range map[string]bool{"ana": true, "cai": false} {
		u := h.id.users[who]
		if _, opens, err := h.server.personApps(t.Context(), &u); err != nil || slices.Contains(opens, "Boards") != want {
			t.Errorf("the apps %s works in: %q %v", who, opens, err)
		}
	}
}

// slowIdentity takes something else in while it is asked who may open an app.
type slowIdentity struct {
	*fakeIdentity
	during func()
}

func (f *slowIdentity) CheckAccess(ctx context.Context, app, username string) (bool, error) {
	ok, err := f.fakeIdentity.CheckAccess(ctx, app, username)
	f.during()
	return ok, err
}

// Access taken away while the sign-in is asked counts at once: the answer from
// before is not kept.
func TestAccessTakenWhileAsked(t *testing.T) {
	h := newRequests(t, installed("vikunja", "oidc"))
	who := [2]string{"ana", "vikunja"}
	h.id.access[who] = true
	h.server.Identity = &slowIdentity{h.id, func() {
		h.id.access[who] = false
		h.server.accessChanged(context.Background(), "ana")
	}}
	h.as("person:ana", "GET", "/v0/me/apps", nil, 200)
	if list, _ := h.as("person:ana", "GET", "/v0/me/apps", nil, 200).([]any); len(list) != 0 {
		t.Errorf("she still opens it: %v", list)
	}
}

// The apps that take their people from the cell hear of each change of who may
// open them (E-1459), and of nothing else: for that they are asked for
// everybody, and anyone may sign out as often as they like.
func TestWhatTheAppsHearOf(t *testing.T) {
	told := 0
	h := newHarnessWith(t, interceptor.Funcs{Patch: func(ctx context.Context, c client.WithWatch, o client.Object, p client.Patch, opts ...client.PatchOption) error {
		if o.GetName() == cell.People {
			told++
		}
		return c.Patch(ctx, o, p, opts...)
	}}, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.People}})
	for _, c := range []struct {
		method, path, who string
		body              map[string]any
		hear              bool
	}{
		{"POST", "/v0/users", "admin", map[string]any{"username": "bob", "name": "Bob", "password": "hunter2hunter2"}, true},
		{"POST", "/v0/groups", "admin", map[string]any{"name": "sales"}, false},
		{"PATCH", "/v0/groups/sales/members", "admin", map[string]any{"add": []string{"bob"}}, true},
		{"POST", "/v0/users/bob/lock", "admin", nil, true},
		{"POST", "/v0/users/bob/unlock", "admin", nil, true},
		{"DELETE", "/v0/users/bob/sessions", "admin", nil, false},
		{"DELETE", "/v0/me/sessions", "admin", nil, false},
		{"DELETE", "/v0/me/assistants", "none", nil, false},
		{"DELETE", "/v0/users/bob", "admin", nil, true},
	} {
		told = 0
		if code, body := h.do(c.method, c.path, c.who, c.body); code/100 != 2 {
			t.Fatal(c.method, c.path, code, body)
		}
		if told > 0 != c.hear {
			t.Errorf("%s %s: the apps heard %d times, want it %v", c.method, c.path, told, c.hear)
		}
	}
}
