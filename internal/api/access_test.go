package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An admin gives an app to one person without a group for them (E-1137): the
// platform keeps a group of the app's own, and shows the people instead.
func TestAccessOneByOne(t *testing.T) {
	notes, board := installed("notes", "oidc"), installed("board", "oidc")
	notes.Spec.Access.Groups, board.Spec.Title = []string{"finance"}, "Board"
	h := newHarness(t, notes, board, installed("wiki", "none"))
	id := h.server.Identity.(*fakeIdentity)
	id.groups["finance"], id.groups["wiki-users"], id.groups[GroupAgents] = []string{"dan"}, []string{"dan"}, []string{"agent-ops"}
	for _, u := range []keycloak.User{{Username: "piet", Name: "Piet Krause"}, {Username: "ute", Name: "Ute Sommer"}, {Username: "tom", Name: "Tom Tax", Groups: []string{GroupGuests}}} {
		u.Active, u.UID = true, "uid-"+u.Username
		id.users[u.Username] = u
	}
	set := func(app string, body map[string]any, want int) any {
		t.Helper()
		code, got := h.do("PUT", "/v0/apps/"+app+"/access", "admin", body)
		if code != want {
			t.Fatalf("%s %v: %d %v", app, body, code, got)
		}
		return got
	}
	runs := func(app string, groups ...string) {
		t.Helper()
		var a cellv1.App
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: app}, &a); err != nil {
			t.Fatal(err)
		}
		a.Spec.Access.Groups = groups
		if err := h.kube.Update(context.Background(), &a); err != nil {
			t.Fatal(err)
		}
		var changes cellv1.ChangeRequestList
		if err := h.kube.List(context.Background(), &changes); err != nil {
			t.Fatal(err)
		}
		for i := range changes.Items {
			if cr := &changes.Items[i]; cr.Spec.App == app {
				cr.Status.Phase = cellv1.RunSucceeded
				if err := h.kube.Update(context.Background(), cr); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	people := func(add, remove []string) map[string]any {
		return map[string]any{"people": map[string]any{"add": append([]string{}, add...), "remove": append([]string{}, remove...)}}
	}
	patch := func(change any) string {
		var p struct {
			Access struct{ Groups []string }
		}
		raw, _ := json.Marshal(field(change, "patch"))
		_ = json.Unmarshal(raw, &p)
		return strings.Join(p.Access.Groups, " ")
	}

	// The first one closes nothing and needs a change of the app; nobody made
	// a group.
	if got := patch(set("notes", people([]string{"piet"}, nil), 202)); got != "finance notes-users" {
		t.Errorf("groups: %q", got)
	}
	if g := id.structure["notes-users"]; g.App != "notes" || !slices.Equal(id.groups["notes-users"], []string{"piet"}) {
		t.Errorf("the app's own group: %+v %v", g, id.groups["notes-users"])
	}
	// The next one needs none, and nobody is lost while the first still runs.
	if v := set("notes", people([]string{"ute"}, nil), 200); fmt.Sprint(field(v, "people")) != "[piet ute]" || fmt.Sprint(field(v, "groups")) != "[finance notes-users]" {
		t.Errorf("after the second: %v", v)
	}
	runs("notes", "finance", "notes-users")
	if _, v := h.do("GET", "/v0/apps/notes/access", "admin", nil); fmt.Sprint(field(v, "people")) != "[piet ute]" {
		t.Errorf("once it ran: %v", v)
	}
	if _, v := h.do("GET", "/v0/apps/notes/access", "viewer", nil); field(v, "people") != nil {
		t.Errorf("a viewer reads who: %v", v)
	}
	// Clients tell the company's groups from the rest, and read names.
	_, list := h.do("GET", "/v0/groups", "admin", nil)
	for _, g := range list.([]any) {
		says := fmt.Sprint(field(g, "name"), " ", field(g, "platform"), " ", field(g, "app"), " ", field(g, "title"))
		if want := map[string]string{"finance": "finance <nil> <nil> finance", GroupAgents: GroupAgents + " true <nil> " + GroupAgents, "notes-users": "notes-users <nil> notes Piet Krause, Ute Sommer"}[field(g, "name").(string)]; want != "" && want != says {
			t.Errorf("group: %s, want %s", says, want)
		}
	}
	// The last one takes the group along, and never opens the app to everyone.
	set("notes", people(nil, []string{"ute"}), 200)
	if got := patch(set("notes", people(nil, []string{"piet"}), 202)); got != "finance" {
		t.Errorf("without single people: %q", got)
	}
	runs("notes", "notes-users")
	id.groups["notes-users"] = []string{"piet"}
	if v := set("notes", people(nil, []string{"piet"}), 200); fmt.Sprint(field(v, "groups")) != "[notes-users]" || field(v, "people") != nil {
		t.Errorf("nobody opens it: %v", v)
	}
	// A list of groups is the whole list: single people go with it.
	if got := patch(set("notes", map[string]any{"groups": []string{"finance"}}, 202)); got != "finance" {
		t.Errorf("only finance: %q", got)
	}

	// Everyone opens board: one more changes nothing, only them is said so.
	if v := set("board", people([]string{"piet"}, nil), 409); field(v, "code") != "open-to-everyone" || !strings.Contains(field(v, "detail").(string), "Piet Krause") {
		t.Errorf("open to all: %v", v)
	}
	alone := people([]string{"piet"}, nil)
	alone["groups"] = []string{}
	if got := patch(set("board", alone, 202)); got != "board-users" {
		t.Errorf("only piet: %q", got)
	}
	// Who is unknown, from outside or on both lists changes nothing, nor does
	// an app without a sign-in.
	set("notes", people([]string{"nobody"}, nil), 404)
	set("notes", people([]string{"tom"}, nil), 409)
	set("notes", people([]string{"ute"}, []string{"ute"}), 400)
	set("wiki", alone, 400)
	if len(id.groups["notes-users"]) != 0 || id.structure["wiki-users-2"].Name != "" {
		t.Errorf("changed all the same: %v", id.groups)
	}
	// A name the company took is not the app's.
	if g, there := freeGroup("wiki", "Wiki", []keycloak.Group{{Name: "wiki-users"}}, nil); there || g.Name != "wiki-users-2" || g.Title != "Wiki users 2" {
		t.Errorf("free: %+v", g)
	}
}
