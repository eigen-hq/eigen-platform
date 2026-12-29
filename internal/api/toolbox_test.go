package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
	"github.com/eigen-hq/eigen-platform/test/apptools"
)

// playedApps are apps with tools behind the gateway's listener for the API.
type playedApps struct {
	mu    sync.Mutex
	down  map[string]bool
	fresh map[string]bool // the gateway does not know them yet
	away  map[string]bool // they turn everyone away
	// waits is what an app's listWaiting answers, by person; hangs holds its
	// answer back until it is closed.
	waits map[string]map[string]string
	hangs map[string]chan struct{}
	// finds is what an app's tool answers for the words it is asked for, by
	// "app tool words"; sought is what they were asked for.
	finds  map[string]string
	sought []string
	asked  []string // app method tool for whom
	with   []string // the token of each of asked
}

// inApps has the four apps of a company's daily work, with the tools they
// really have, and notes with one.
func inApps(t *testing.T, names ...string) (*harness, *playedApps) {
	t.Helper()
	var objs []*cellv1.App
	access := map[[2]string]bool{}
	for _, name := range names {
		a := installed(name, "oidc")
		a.Spec.Title = map[string]string{"crm": "Eigen CRM", "erp": "Eigen ERP", "hr": "Eigen HR", "service": "Eigen Service", "notes": "Notes"}[name]
		a.Spec.UsedFor = map[string]string{"crm": "customers and deals", "erp": "quotes, invoices and expenses", "hr": "people, leave and working time", "service": "requests of customers"}[name]
		a.Spec.MCP = &cellv1.MCP{Path: "/mcp"}
		a.Status.MCPEndpoint = "http://" + name + ".app-" + name + ".svc.cluster.local:80/mcp"
		objs = append(objs, a)
		for _, who := range []string{"admin-user", "none-user"} {
			access[[2]string{who, name}] = true
		}
	}
	h := newHarness(t, cellConfigWith("example-apps.com"))
	for _, a := range objs {
		withUID(a)
		if err := h.kube.Create(context.Background(), a); err != nil {
			t.Fatal(err)
		}
	}
	h.server.Identity.(*fakeIdentity).access = access
	p := &playedApps{down: map[string]bool{}}
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app := strings.Split(r.URL.Path, "/")[2]
		var in struct {
			Method string
			Params struct {
				Name      string
				Arguments json.RawMessage
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		p.mu.Lock()
		hang := p.hangs[app]
		p.mu.Unlock()
		if hang != nil && in.Params.Name != "" {
			<-hang
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.asked = append(p.asked, strings.TrimSpace(app+" "+in.Method+" "+in.Params.Name))
		p.with = append(p.with, r.Header.Get("Authorization"))
		onlyWaits := strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "+app+"/waiting-")
		if onlyWaits && in.Method == "tools/call" && in.Params.Name != "listWaiting" {
			http.Error(w, "not with this token", http.StatusUnauthorized)
			return
		}
		if p.fresh[app] {
			http.Error(w, "route not found", http.StatusNotFound)
			return
		}
		if p.away[app] {
			http.Error(w, "no access here right now", http.StatusForbidden)
			return
		}
		if p.down[app] {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var result any
		switch in.Method {
		case "initialize":
			result = map[string]any{"instructions": strings.Repeat("A name is looked up first. ", 40)}
		case "tools/list":
			tools := apptools.Of(app)
			if tools == nil {
				tools = []json.RawMessage{json.RawMessage(`{"name":"find_note","title":"Find a note","description":"Finds notes by their words.","inputSchema":{"type":"object","properties":{"words":{"type":"string"}},"required":["words"]},"annotations":{"readOnlyHint":true}}`)}
			}
			if onlyWaits {
				tools = slices.DeleteFunc(slices.Clone(tools), func(t json.RawMessage) bool { return !strings.Contains(string(t), `"listWaiting"`) })
			}
			result = map[string]any{"tools": tools}
		case "tools/call":
			if in.Params.Name == "gone" {
				result = map[string]any{"isError": true}
				break
			}
			if says, ok := p.waits[app][r.Header.Get(cell.UserHeader)]; ok && in.Params.Name == "listWaiting" {
				result = map[string]any{"content": []any{map[string]any{"type": "text", "text": says}}}
				break
			}
			if p.finds != nil {
				var args map[string]any
				_ = json.Unmarshal(in.Params.Arguments, &args)
				for _, by := range []string{"q", "text", "words"} {
					if words, ok := args[by].(string); ok {
						key := app + " " + in.Params.Name + " " + words
						p.sought = append(p.sought, key)
						result = map[string]any{"content": []any{map[string]any{"type": "text", "text": cmp.Or(p.finds[key], `{"found":[],"total":0}`)}}}
					}
				}
				break
			}
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": in.Params.Name + string(in.Params.Arguments)}, map[string]any{"type": "image", "data": "AA==", "mimeType": "image/png"}},
				"structuredContent": map[string]any{"for": r.Header.Get(cell.UserHeader)}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
	t.Cleanup(gw.Close)
	h.server.AppTools = gw.URL
	h.server.Exchange = fakeExchange{}
	h.lastSaid(time.Now())
	return h, p
}

// Few tools of apps are an assistant's own (E-1204).
func TestAssistantInApps(t *testing.T) {
	h, played := inApps(t, "notes")
	mem := &store.Memory{}
	h.server.Actions, h.server.Traffic = mem, mem
	own, _ := h.toolsOf("none")
	if note := own["notes_find_note"]; note == nil || field(note, "title") != "Find a note" || field(note, "annotations", "readOnlyHint") != true || own["callAppTool"] != nil || own["readAppTool"] != nil {
		t.Fatalf("the tools: %v", slices.Sorted(maps.Keys(own)))
	}
	if hello, _ := field(h.mcp("none", "initialize", map[string]any{"protocolVersion": "2025-11-25"}), "instructions").(string); !strings.Contains(hello, "[notes] Notes: A name is looked up first.") {
		t.Errorf("the hello: %s", hello)
	}
	// The app's answer as it is, pictures with it.
	for _, name := range []string{"notes_find_note", "readAppTool", "callAppTool"} {
		args := map[string]any{"words": "paint"}
		if name != "notes_find_note" {
			args = map[string]any{"name": "notes", "tool": "find_note", "arguments": args}
		}
		out := h.mcp("none", "tools/call", map[string]any{"name": name, "arguments": args})
		if field(nth(field(out, "content"), 0), "text") != `find_note{"words":"paint"}` || field(nth(field(out, "content"), 1), "type") != "image" || field(out, "structuredContent", "for") != "none-user" || field(out, "isError") != nil {
			t.Errorf("%s: %v", name, out)
		}
	}
	// A date in it, or in what was asked for, comes with its day of the week
	// (E-1612), in a part of its own.
	for _, name := range []string{"notes_find_note", "readAppTool", "callAppTool"} {
		today := h.server.now()
		args := map[string]any{"words": today.AddDate(0, 0, 2).Format("2006-01-02")}
		if name != "notes_find_note" {
			args = map[string]any{"name": "notes", "tool": "find_note", "arguments": args}
		}
		out := h.mcp("none", "tools/call", map[string]any{"name": name, "arguments": args})
		if days, _ := field(nth(field(out, "content"), 2), "text").(string); !strings.Contains(days, today.AddDate(0, 0, 2).Format("2006-01-02 Monday")) || !strings.Contains(days, today.AddDate(0, 0, 1).Format("2006-01-02 Monday, tomorrow")) || !strings.HasPrefix(fmt.Sprint(field(nth(field(out, "content"), 0), "text")), "find_note{") {
			t.Errorf("%s, its days: %v", name, out)
		}
	}
	// Whom nobody at the company is comes back, and the app says so late or
	// never (E-1649): the platform knows it before the mail goes.
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{"ann": {}}, aliases: map[string][]string{"ann": {"sales"}}}
	mail := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{"domain": "acme.example", "address": "203.0.113.9", "selector": "s", "dkim": "k"}}
	if err := h.kube.Create(t.Context(), mail); err != nil {
		t.Fatal(err)
	}
	for to, nobody := range map[string]string{"Ann <ann@acme.example>, sales@ACME.example": "", "jonas@acme.example": "knows no jonas@acme.example:", "jonas@other.example": ""} {
		for _, name := range []string{"notes_find_note", "callAppTool"} {
			args := map[string]any{"words": to}
			if name == "callAppTool" {
				args = map[string]any{"name": "notes", "tool": "find_note", "arguments": args}
			}
			said := fmt.Sprint(h.mcp("none", "tools/call", map[string]any{"name": name, "arguments": args}))
			if got := strings.Contains(said, "mail server knows no"); got != (nobody != "") || !strings.Contains(said, nobody) {
				t.Errorf("%s to %s: %s", name, to, said)
			}
		}
	}
	if err := h.kube.Delete(t.Context(), mail); err != nil {
		t.Fatal(err)
	}
	if says, refused := h.useTool("none", "notes_gone", nil); !refused || !strings.Contains(says, "Notes has no tool gone") {
		t.Errorf("a tool that is gone: %s", says)
	}
	// Work in an app is as on its pages: counted, not on record.
	h.useTool("assistant", "notes_find_note", map[string]any{"words": "paint"})
	if all, _ := mem.Actions(context.Background(), store.ActionFilter{Limit: 10}); len(all) != 0 {
		t.Errorf("on record: %+v", all)
	}
	ts, _ := mem.TrafficSince(context.Background(), h.server.now().Add(-time.Hour))
	if len(ts) != 1 || ts[0].Source != "person/admin-user" || ts[0].Target != "app/notes" || ts[0].N != 1 {
		t.Errorf("counted: %+v", ts)
	}
	// Once for each of them, and once more for a tool it may have got since.
	asked := func() int {
		return len(slices.DeleteFunc(slices.Clone(played.asked), func(s string) bool { return s != "notes tools/list" }))
	}
	if n := asked(); n != 2 {
		t.Errorf("the app was asked %d times what it offers: %v", n, played.asked)
	}
	now := h.server.now().Add(time.Minute)
	h.server.Now = func() time.Time { return now }
	says, refused := h.useTool("none", "readAppTool", map[string]any{"name": "notes", "tool": "finds"})
	if !refused || !strings.Contains(says, "Take one it has: ") || !strings.Contains(says, "find_note") || asked() != 3 {
		t.Errorf("a tool it does not have, asked %d times: %s", asked(), says)
	}
	if says, refused := h.useTool("none", "readAppTool", map[string]any{"name": "notes", "tool": "notes_find_note", "arguments": map[string]any{"words": "x"}}); refused || says != `find_note{"words":"x"}` {
		t.Errorf("a tool with its app before it: %s", says)
	}
	if says, refused := h.useTool("none", "readOperation", map[string]any{"operation": "notes find_note", "words": "x"}); refused || says != `find_note{"words":"x"}` {
		t.Errorf("a tool as if it were an operation: %s", says)
	}
	// One the gateway does not know yet is there with the next try, and so is
	// one that had not heard yet that they may open it (E-1459).
	now = now.Add(offersKept)
	for want, set := range map[string]*map[string]bool{"Notes is not ready for this yet": &played.fresh, "Notes turned none-user away": &played.away} {
		h.server.toolOffers, *set = offerCache{}, map[string]bool{"notes": true}
		if says, refused := h.useTool("none", "readAppTool", map[string]any{"name": "notes", "tool": "find_note", "arguments": map[string]any{"words": "x"}}); !refused || !strings.Contains(says, want) {
			t.Errorf("%s: %s", want, says)
		}
		*set = nil
		if says, refused := h.useTool("none", "readAppTool", map[string]any{"name": "notes", "tool": "find_note", "arguments": map[string]any{"words": "x"}}); refused {
			t.Errorf("%s, the next try: %s", want, says)
		}
	}
	// What it offered before it turned them away does not come back when it is
	// down after that, as it does for everybody else.
	for _, away := range []bool{false, true} {
		now, played.away, played.down = now.Add(offersKept), map[string]bool{"notes": away}, map[string]bool{"notes": !away}
		h.useTool("none", "findOperation", map[string]any{"operation": "find_note"})
		now, played.away, played.down = now.Add(offersRest), nil, map[string]bool{"notes": true}
		if says, _ := h.useTool("none", "findOperation", map[string]any{"operation": "find_note"}); strings.Contains(says, `"tool":"find_note"`) == away {
			t.Errorf("down, turned away before %v: %s", away, says)
		}
	}
}

// Many it gets by their names: of 240 jobs in people's words a small model
// that saw nothing but the names of these 299 tools picked the right one first
// in 75 of 100 and among two in 87, a search by the words of the job first in
// 26 and among four in 51.
func TestAssistantInManyApps(t *testing.T) {
	h, played := inApps(t, "crm", "erp", "hr", "service")
	tools, size := h.toolsOf("none")
	if len(tools) > 34 || size > 35000 || tools["callAppTool"] == nil || tools["readAppTool"] == nil || tools["crm_findCompanies"] != nil {
		t.Fatalf("%d tools in %d bytes: %v", len(tools), size, slices.Sorted(maps.Keys(tools)))
	}
	// By their names an assistant picks the right one.
	reads, _ := field(tools["readAppTool"], "description").(string)
	does, _ := field(tools["callAppTool"], "description").(string)
	if !strings.Contains(reads, "\ncrm (Eigen CRM): exportPerson") || strings.Contains(reads, "addMoment") || !strings.Contains(does, "\nerp (Eigen ERP): acceptAccount,") || !strings.Contains(does, "createDocument") || strings.Contains(does, "findCompanies") {
		t.Errorf("the names: %s\n%s", reads, does)
	}
	hello, _ := field(h.mcp("none", "initialize", map[string]any{"protocolVersion": "2025-11-25"}), "instructions").(string)
	if !strings.Contains(hello, "[erp] Eigen ERP, quotes, invoices and expenses: A name") || len(hello) > 4500 {
		t.Errorf("the hello, %d bytes: %s", len(hello), hello)
	}

	for _, name := range []string{"createDocument", "erp createDocument", "erp_createDocument"} {
		if one, refused := h.useTool("none", "findOperation", map[string]any{"operation": name}); refused || !strings.Contains(one, `"tool":"createDocument"`) || strings.Contains(one, "…") {
			t.Errorf("%s: %s", name, one)
		}
	}
	// Several as a list, as some models write that, and what an app does not
	// have comes with what it has.
	if says, _ := h.useTool("none", "findOperation", map[string]any{"operation": []string{"crm addMoment", "crm_addMoments", "nosuch"}}); !strings.Contains(says, `"tool":"addMoment"`) || !strings.Contains(says, "has no tool addMoments. Take one it has: addMoment, ") || !strings.Contains(says, `no operation \"nosuch\"`) {
		t.Errorf("several, two of them unknown: %s", says)
	}
	if says, refused := h.useTool("none", "findOperation", map[string]any{"operation": "crm addMoments, nosuch"}); !refused || !strings.Contains(says, "Take one it has: addMoment, ") || !strings.Contains(says, "nosuch") {
		t.Errorf("two unknown: %v %s", refused, says)
	}
	if says, _ := h.useTool("none", "findOperation", map[string]any{"operation": "crm addMoment, inviteUser"}); !strings.Contains(says, `"tool":"addMoment"`) || !strings.Contains(says, `"operation":"inviteUser"`) {
		t.Errorf("two by their names: %s", says)
	}
	// What a tool does not take says what it does take, and reaches no app.
	before := len(played.asked)
	if says, refused := h.useTool("none", "callAppTool", map[string]any{"name": "crm", "tool": "createDeal", "arguments": map[string]any{"titel": "Tables"}}); !refused || !strings.Contains(says, "there is no titel (did you mean title?)") || !strings.Contains(says, "title?: null | string") || len(played.asked) != before {
		t.Errorf("wrong arguments: %s", says)
	}
	// At every depth, each at its place; what can mean only one thing is put
	// right on the way there.
	wrong := map[string]any{"customer": "Müller", "lines": []any{map[string]any{"titel": "Painting", "price": "1.200"}}}
	if says, refused := h.useTool("none", "callAppTool", map[string]any{"name": "erp", "tool": "createDocument", "arguments": wrong}); !refused || strings.Contains(says, "customer is text") ||
		!strings.Contains(says, "there is no lines[0].titel (did you mean lines[0].title?)") || !strings.Contains(says, "lines[0].price is text, not a number") || len(played.asked) != before {
		t.Errorf("wrong arguments in a line: %s", says)
	}
	near := map[string]any{"customer": `{"name":"Müller"}`, "lines": map[string]any{"title": "Painting", "price": "480", "unit": nil}, "note": nil}
	if says, refused := h.useTool("none", "callAppTool", map[string]any{"name": "erp", "tool": "createDocument", "arguments": near}); refused || !strings.Contains(says, `{"customer":{"name":"Müller"},"lines":[{"price":480,"title":"Painting"}]}`) {
		t.Errorf("nearly right: %s", says)
	}
	if says, refused := h.useTool("none", "callAppTool", map[string]any{"app": "crm", "tool": "createDeal", "arguments": map[string]any{"firm": 7}}); !refused || !strings.Contains(says, "companyId is missing") {
		t.Errorf("app stands for its name: %s", says)
	}
	if says, refused := h.useTool("none", "callAppTool", map[string]any{"system": "crm", "tool": "createDeal"}); !refused || !strings.Contains(says, "Call it again with name") {
		t.Errorf("a wrong name for one it needs: %s", says)
	}
	if says, refused := h.useTool("none", "readAppTool", map[string]any{"name": "erp", "tool": "createDocument"}); !refused || !strings.Contains(says, "callAppTool") {
		t.Errorf("a look that writes: %s", says)
	}
	// One with an old list goes on with it.
	if says, refused := h.useTool("none", "crm_findCompanies", map[string]any{"q": "Müller"}); refused || !strings.Contains(says, "Müller") {
		t.Errorf("by its old name: %s", says)
	}

	// What an app said holds while it starts again; one nobody knows yet is
	// named, and the search does not wait for it each time.
	played.down["erp"], played.down["hr"] = true, true
	h.server.toolOffers.forget([2]string{"uid-none-user", "hr"}, h.server.now())
	now := h.server.now().Add(offersKept)
	h.server.Now = func() time.Time { return now }
	before = len(played.asked)
	for range 2 {
		says, _ := h.useTool("none", "findOperation", map[string]any{"operation": "erp createDocument"})
		if !strings.Contains(says, `"tool":"createDocument"`) || !strings.Contains(says, "Eigen HR does not say now") {
			t.Errorf("while two apps are down: %s", says)
		}
	}
	if again := slices.DeleteFunc(slices.Clone(played.asked[before:]), func(s string) bool { return s != "hr tools/list" }); len(again) != 1 {
		t.Errorf("an app that is down was asked %d times", len(again))
	}

	// Who may not open an app finds nothing of it.
	h.server.Identity.(*fakeIdentity).access[[2]string{"none-user", "erp"}] = false
	now = now.Add(time.Hour)
	if says, _ := h.useTool("none", "findOperation", map[string]any{"operation": "createDocument"}); strings.Contains(says, `"takes"`) {
		t.Errorf("an app they may not open: %s", says)
	}
	if says, refused := h.useTool("none", "readAppTool", map[string]any{"name": "erp", "tool": "listDocuments"}); !refused || !strings.Contains(says, "may not open") {
		t.Errorf("a call there: %s", says)
	}

	// An agent finds the same for the person it works for.
	played.down = map[string]bool{}
	now = now.Add(time.Hour)
	code, body := h.do("GET", "/v0/operations?for=write+an+invoice", "agent", nil)
	if erp := nth(field(body, "apps"), 1); code != 200 || field(erp, "for") != "quotes, invoices and expenses" || !strings.Contains(field(erp, "does").(string), "createDocument") || !strings.Contains(field(erp, "reads").(string), "listDocuments") {
		t.Errorf("the agent: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/operations?operation=erp+createDocument", "agent", nil); code != 200 || !strings.Contains(field(nth(field(body, "inApps"), 0), "takes").(string), "customer") {
		t.Errorf("the agent, by its name: %d %v", code, body)
	}
}

// Someone from outside gets the tools of the apps they were let in to, and
// nothing to look for others with.
func TestGuestInApps(t *testing.T) {
	h, _ := inApps(t, "crm", "notes", "service")
	id := h.server.Identity.(*fakeIdentity)
	id.access = map[[2]string]bool{{"gwen", "service"}: true}
	id.users["gwen"] = keycloak.User{UID: "uid-gwen", Username: "gwen", Active: true, Groups: []string{cell.GuestGroup}}
	tools, _ := h.toolsOf("guest:gwen")
	theirs := 0
	for name := range tools {
		if strings.HasPrefix(name, "service_") {
			theirs++
		} else if name != "whoami" && name != "listMyApps" && name != "listInbox" {
			t.Errorf("a guest gets %s", name)
		}
	}
	if theirs != len(apptools.Of("service")) {
		t.Errorf("%d tools of the app they came for: %v", theirs, slices.Sorted(maps.Keys(tools)))
	}
	if says, refused := h.useTool("guest:gwen", "notes_find_note", nil); !refused {
		t.Errorf("an app they were not let in to: %s", says)
	}
}
