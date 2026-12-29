package api

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// asksWaits lets each app name the tool that lists what waits in it.
func (h *harness) asksWaits(names ...string) {
	h.t.Helper()
	for _, name := range names {
		var a cellv1.App
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: name}, &a); err != nil {
			h.t.Fatal(err)
		}
		a.Spec.MCP.Waiting = "listWaiting"
		a.Status.URL = "https://" + name + ".example-apps.com"
		if err := h.kube.Update(context.Background(), &a); err != nil {
			h.t.Fatal(err)
		}
	}
}

// inboxOf is what waits for who, by title, in its order.
func (h *harness) inboxOf(token string) (titles []string, items map[string]any, body any) {
	h.t.Helper()
	code, body := h.do("GET", "/v0/inbox", token, nil)
	if code != 200 {
		h.t.Fatalf("listInbox as %s: %d %v", token, code, body)
	}
	items = map[string]any{}
	for _, it := range field(body, "items").([]any) {
		title := field(it, "title").(string)
		titles, items[title] = append(titles, title), it
	}
	return titles, items, body
}

// What waits in the apps is in the one inbox (E-1210): each person's own, the
// urgent first, with answers that are ready to call.
func TestWhatWaitsInApps(t *testing.T) {
	h, played := inApps(t, "crm", "service", "notes")
	h.asksWaits("crm", "service", "notes")
	crm := `{"tasks":[
		{"@type":"Task","uid":"proposal/12","title":"Send the offer to Berger","description":"It was finished yesterday.","updated":"2026-12-24T08:00:00Z","due":"2026-12-28T12:00:00","timeZone":"Europe/Berlin","links":{"open":{"href":"https://crm.example-apps.com/to/proposal/12"}},
		 "cell.internal:actions":[{"title":"Send it","tool":"acceptProposal","arguments":{"id":12}},{"title":"Not now","tool":"declineProposal","arguments":{"id":12}}]},
		{"@type":"Task","uid":"proposal/13","title":"Ask Weber how it went","priority":9,"updated":"2026-12-24T09:00:00Z","links":{"open":{"href":"https://evil.example/to/13"}},
		 "cell.internal:actions":[{"title":"Do it","tool":"nosuch","arguments":{}},{"title":"No","tool":"declineProposal","arguments":{"id":13}}]},
		{"@type":"Task","uid":"proposal/11","title":"Done long ago","progress":"completed"},
		{"uid":["no text"],"title":"Not to be read"}]}`
	played.waits = map[string]map[string]string{
		"crm":     {"admin-user": crm, "none-user": `{"tasks":[]}`},
		"service": {"admin-user": `{"tasks":[{"uid":"request/7","title":"Answer Mrs Koch","priority":1,"updated":"2026-12-20T08:00:00Z"}]}`, "none-user": `{"tasks":[{"uid":"request/7","title":"Answer Mrs Koch, she asked you"}]}`},
	}
	titles, items, body := h.inboxOf("admin")
	if !slices.Equal(titles, []string{"Answer Mrs Koch", "Send the offer to Berger", "Ask Weber how it went"}) || len(field(body, "unreached").([]any)) != 0 {
		t.Fatalf("the admin's: %v %v", titles, body)
	}
	if in := field(body, "apps"); field(body, "count") != 3.0 || field(nth(in, 0), "app") != "service" || field(nth(in, 0), "count") != 1.0 || field(nth(in, 1), "title") != "Eigen CRM" || field(nth(in, 1), "count") != 2.0 {
		t.Errorf("how many wait in each app: %v", in)
	}
	offer, yes := items["Send the offer to Berger"], nth(field(items["Send the offer to Berger"], "actions"), 0)
	if field(offer, "kind") != "app" || field(offer, "app") != "crm" || field(offer, "appTitle") != "Eigen CRM" || field(offer, "uid") != "proposal/12" || field(offer, "priority") != 5.0 ||
		field(offer, "due") != "2026-12-28T11:00:00Z" || field(offer, "url") != "https://crm.example-apps.com/to/proposal/12" || field(offer, "why") != "It was finished yesterday." || field(field(offer, "by"), "kind") != "app" {
		t.Errorf("one of them: %v", offer)
	}
	if field(yes, "operation") != "callAppTool" || field(yes, "answer") != "do" || field(yes, "label") != "Send it" || fmt.Sprint(field(yes, "params")) != "map[name:crm tool:acceptProposal]" || fmt.Sprint(field(yes, "body")) != "map[arguments:map[id:12]]" {
		t.Errorf("its answer: %v", yes)
	}
	// A page elsewhere is not opened, and without its first answer the second
	// would read like the recommendation.
	if weber := items["Ask Weber how it went"]; field(weber, "url") != "https://crm.example-apps.com" || len(field(weber, "actions").([]any)) != 0 {
		t.Errorf("one that names another's page and a tool there is not: %v", weber)
	}
	// Someone without a role gets their own, and so does their assistant.
	if titles := h.titles("none"); !slices.Equal(titles, []string{"Answer Mrs Koch, she asked you"}) {
		t.Errorf("someone without a role gets %v", titles)
	}
	if says, refused := h.useTool("none", "listInbox", nil); refused || !strings.Contains(says, "Answer Mrs Koch, she asked you") || strings.Contains(says, "how things were then") {
		t.Errorf("their assistant gets %s", says)
	}
	if err := h.kube.Create(context.Background(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: inboxLater}}); err != nil {
		t.Fatal(err)
	}
	// It is put off like anything else, by an id a ConfigMap takes.
	if code, body := h.do("POST", "/v0/inbox/snooze", "none", map[string]any{"item": h.first("none"), "until": h.server.now().Add(time.Hour)}); code != 200 || field(body, "count") != 0.0 {
		t.Errorf("putting it off: %d %v", code, body)
	}

	// What an app said counts for a moment, until something is done in it.
	asked := func() (n int) {
		played.mu.Lock()
		defer played.mu.Unlock()
		for _, a := range played.asked {
			if a == "crm tools/call listWaiting" {
				n++
			}
		}
		return n
	}
	before := asked()
	played.waits["crm"]["admin-user"] = `{"tasks":[]}`
	if titles, _, _ := h.inboxOf("admin"); len(titles) != 3 || asked() != before {
		t.Errorf("asked again at once: %v", titles)
	}
	if code, body := h.do("POST", "/v0/apps/crm/tools/acceptProposal", "admin", map[string]any{"arguments": map[string]any{"id": 12}}); code != 200 {
		t.Fatalf("the yes: %d %v", code, body)
	}
	if titles, _, _ := h.inboxOf("admin"); !slices.Equal(titles, []string{"Answer Mrs Koch"}) {
		t.Errorf("after the yes: %v", titles)
	}
}

// Whoever writes to people in the morning hears what waits for them while they
// are not here (E-1214), with a token that opens nothing else, and only for
// people who work here.
func TestWhatWaitsForSomebodyWhoIsNotHere(t *testing.T) {
	h, played := inApps(t, "crm", "service")
	h.asksWaits("crm")
	played.waits = map[string]map[string]string{"crm": {"admin-user": `{"tasks":[{"uid":"proposal/12","title":"Send the offer to Berger",
		"cell.internal:actions":[{"title":"Send it","tool":"acceptProposal","arguments":{"id":12}}]}]}`}}
	ctx := context.Background()
	ident := h.server.Identity.(*fakeIdentity)
	anna := whom{ID: ident.users["admin-user"].UID, Username: "admin-user"}
	items, quiet, err := h.server.waitsInApps(ctx, anna, "")
	if err != nil || len(quiet) != 0 || len(items) != 1 || items[0].Title != "Send the offer to Berger" || len(items[0].Actions) != 0 {
		t.Fatalf("what waits: %+v %v %v", items, quiet, err)
	}
	for i, token := range played.with {
		if token != "Bearer crm/waiting-token-for:"+anna.ID {
			t.Errorf("%s with %q", played.asked[i], token)
		}
	}
	// Back here, they get the buttons with it.
	if _, items, _ := h.inboxOf("admin"); len(field(items["Send the offer to Berger"], "actions").([]any)) != 1 {
		t.Errorf("on their start page: %v", items)
	}
	// An agent of theirs asks on their word, as in any app, or not at all.
	inTask := context.WithValue(ctx, proposalTaskKey{}, agentWork)
	for _, last := range []time.Duration{time.Minute, 30 * 24 * time.Hour} {
		h.server.waits, played.with = waitsCache{}, nil
		h.lastSaid(h.server.now().Add(-last))
		holds := last < goesOnFor
		items, quiet, err := h.server.waitsInApps(inTask, anna, "")
		if err != nil || (len(quiet) == 0) != holds || (len(items) == 1) != holds || slices.ContainsFunc(played.with, func(s string) bool { return strings.Contains(s, "/waiting-") }) {
			t.Errorf("for an agent, %s after their last word: %+v %v %v, with %v", last, items, quiet, err, played.with)
		}
	}
	for name, change := range map[string]func(*keycloak.User){
		"locked":       func(u *keycloak.User) { u.Active = false },
		"a machine":    func(u *keycloak.User) { u.Machine = true },
		"from outside": func(u *keycloak.User) { u.Groups = []string{GroupGuests} },
	} {
		h.server.waits = waitsCache{}
		was, before := ident.users["admin-user"], len(played.asked)
		u := was
		change(&u)
		ident.users["admin-user"] = u
		if items, _, err := h.server.waitsInApps(ctx, anna, ""); err != nil || len(items) != 0 || len(played.asked) != before {
			t.Errorf("%s: %+v %v, asked %v", name, items, err, played.asked[before:])
		}
		ident.users["admin-user"] = was
	}
}

// first is the id of the first item of who's inbox.
func (h *harness) first(who string) string {
	_, _, body := h.inboxOf(who)
	return field(nth(field(body, "items"), 0), "id").(string)
}

// An app that hangs or fails keeps nobody from the others, and is named.
func TestAppsThatDoNotSayWhatWaits(t *testing.T) {
	t.Parallel()
	h, played := inApps(t, "crm", "service")
	h.asksWaits("crm", "service")
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	h.server.Now = func() time.Time { return now }
	one := func(title string) map[string]string {
		return map[string]string{"admin-user": `{"tasks":[{"uid":"1","title":"` + title + `"}]}`}
	}
	played.waits = map[string]map[string]string{"crm": one("In the CRM"), "service": one("In the service")}
	if titles, _, _ := h.inboxOf("admin"); len(titles) != 2 {
		t.Fatalf("both: %v", titles)
	}
	// One that turns somebody away is not down (E-1459): they read nothing of
	// it then, and all of it with the next look once it lets them in.
	turn := func(away bool) {
		played.mu.Lock()
		played.away = map[string]bool{"service": away}
		played.mu.Unlock()
	}
	turn(true)
	now = now.Add(time.Minute)
	if titles, _, body := h.inboxOf("admin"); !slices.Equal(titles, []string{"In the CRM"}) || fmt.Sprint(field(body, "unreached")) != "[map[app:service title:Eigen Service]]" {
		t.Errorf("turned away: %v", body)
	}
	turn(false)
	fails := func(down bool) {
		played.mu.Lock()
		played.down["service"] = down
		played.mu.Unlock()
	}
	fails(true)
	if titles := h.titles("admin"); !slices.Equal(titles, []string{"In the CRM"}) {
		t.Errorf("turned away, and down after that: %v", titles)
	}
	fails(false)
	turn(true)
	now = now.Add(time.Minute)
	h.titles("admin")
	turn(false)
	if titles := h.titles("admin"); len(titles) != 2 {
		t.Errorf("let in the next moment: %v", titles)
	}
	// While it is down its last answer stands in, for a while.
	fails(true)
	now = now.Add(time.Minute)
	if titles, _, body := h.inboxOf("admin"); len(titles) != 2 || len(field(body, "unreached").([]any)) != 0 {
		t.Errorf("a minute later: %v", body)
	}
	now = now.Add(waitsOld)
	if titles, _, body := h.inboxOf("admin"); !slices.Equal(titles, []string{"In the CRM"}) || fmt.Sprint(field(body, "unreached")) != "[map[app:service title:Eigen Service]]" {
		t.Errorf("once that is old: %v", body)
	}
	// One that hangs is waited for once, not by everyone who asks.
	hang := make(chan struct{})
	played.mu.Lock()
	played.down["service"], played.hangs = false, map[string]chan struct{}{"service": hang}
	played.mu.Unlock()
	now = now.Add(time.Minute)
	from := time.Now()
	if titles, _, body := h.inboxOf("admin"); len(titles) != 1 || len(field(body, "unreached").([]any)) != 1 || time.Since(from) > 2*waitsFor {
		t.Errorf("while it hangs, after %s: %v", time.Since(from), body)
	}
	now = now.Add(waitsFor)
	if from = time.Now(); len(h.titles("admin")) != 1 || time.Since(from) > waitsFor/2 {
		t.Errorf("the next one waited %s again", time.Since(from))
	}
	close(hang)
	for range 100 {
		if len(h.titles("admin")) == 2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("its late answer is lost")
}

func (h *harness) titles(who string) []string {
	titles, _, _ := h.inboxOf(who)
	return titles
}

// An app may show a person what waits for them, with the answers its manifest
// lets it give and no others.
func TestAnAppShowsWhatWaits(t *testing.T) {
	h, played := inApps(t, "crm", "notes")
	h.asksWaits("crm")
	played.waits = map[string]map[string]string{"crm": {"none-user": `{"tasks":[{"uid":"1","title":"Send it","cell.internal:actions":[{"title":"Send","tool":"acceptProposal","arguments":{"id":1}}]}]}`}}
	with := func(ops ...string) {
		t.Helper()
		var a cellv1.App
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "notes"}, &a); err != nil {
			t.Fatal(err)
		}
		a.Spec.Access.PlatformAPI = ops
		if err := h.kube.Update(context.Background(), &a); err != nil {
			t.Fatal(err)
		}
	}
	with("listInbox")
	if _, items, _ := h.inboxOf("member-app:notes"); len(field(items["Send it"], "actions").([]any)) != 0 {
		t.Errorf("an answer the app may not give: %v", items)
	}
	with("listInbox", "callAppTool")
	if _, items, _ := h.inboxOf("member-app:notes"); len(field(items["Send it"], "actions").([]any)) != 1 {
		t.Errorf("the answer it may give: %v", items)
	}
}

// A question about what somebody asked for waits for them, not for the admin.
func TestAQuestionAboutMyRequestWaits(t *testing.T) {
	at := metav1.NewTime(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	h := newHarness(t, &cellv1.Request{ObjectMeta: metav1.ObjectMeta{Name: "drawing"},
		Spec: cellv1.RequestSpec{Kind: cellv1.RequestApp, Person: cellv1.Requester{Kind: "Human", Name: "none-user", ID: "uid-none-user"}, What: "draw floor plans", For: "me"},
		Status: cellv1.RequestStatus{State: cellv1.RequestQuestion, Messages: []cellv1.RequestMessage{
			{At: at, By: "admin-user", Text: "For how many people?", Admin: true}, {At: at, By: "none-user", Text: "Not sure yet"}}}})
	_, items, _ := h.inboxOf("none")
	q := items["For how many people?"]
	if q == nil || field(q, "kind") != "question" || !strings.HasPrefix(fmt.Sprint(field(q, "why")), "About what you asked for: ") || field(field(q, "by"), "name") != "admin-user" {
		t.Fatalf("theirs: %v", items)
	}
	call := nth(field(q, "actions"), 0)
	if field(call, "operation") != "answerMyRequest" || fmt.Sprint(field(call, "params")) != "map[id:drawing]" || fmt.Sprint(field(call, "input")) != "[text]" {
		t.Errorf("its answer: %v", call)
	}
	if titles := h.titles("admin"); len(titles) != 0 {
		t.Errorf("the admin waits for them: %v", titles)
	}
}

// What an app answers is read as it comes: beside its text or in it, and an
// answer that is none is no empty list.
func TestReadingWhatWaits(t *testing.T) {
	app := installed("crm", "oidc")
	for name, c := range map[string]struct {
		says string
		n    int
		ok   bool
	}{
		"structured":    {`{"structuredContent":{"tasks":[{"uid":"1","title":"A"}]},"content":[{"type":"text","text":"one"}]}`, 1, true},
		"in its text":   {`{"content":[{"type":"text","text":"{\"tasks\":[]}"}]}`, 0, true},
		"no list":       {`{"structuredContent":{"items":[]}}`, 0, false},
		"words":         {`{"content":[{"type":"text","text":"Nothing waits."}]}`, 0, false},
		"it failed":     {`{"isError":true,"content":[{"type":"text","text":"{\"tasks\":[]}"}]}`, 0, false},
		"too many":      {`{"structuredContent":{"tasks":[` + strings.Repeat(`{"uid":"1","title":"A"},`, 99) + `{"uid":"1","title":"A"}]}}`, maxWaits, true},
		"without a uid": {`{"structuredContent":{"tasks":[{"title":"A"},{"uid":"2","title":" "}]}}`, 0, true},
	} {
		items, err := waitsOf(app, &appTools{}, json.RawMessage(c.says), time.UTC, time.Now())
		if len(items) != c.n || (err == nil) != c.ok {
			t.Errorf("%s: %d items, %v", name, len(items), err)
		}
	}
}
