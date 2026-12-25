package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// searched is what who finds, in short: "app: title title".
func (h *harness) searched(token, q string) (said []string, body any) {
	h.t.Helper()
	code, body := h.do("GET", "/v0/me/search?q="+url.QueryEscape(q), token, nil)
	if code != 200 {
		h.t.Fatalf("searching for %s as %s: %d %v", q, token, code, body)
	}
	for _, a := range field(body, "apps").([]any) {
		line := field(a, "app").(string) + ":"
		for _, f := range field(a, "found").([]any) {
			title, _ := field(f, "title").(string)
			line += " " + title
		}
		said = append(said, line)
	}
	return said, body
}

// grantTools lets app search for its people, and use the tools of others.
func (h *harness) grantTools(app string, tools ...cellv1.AppTools) {
	h.t.Helper()
	var a cellv1.App
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: app}, &a); err != nil {
		h.t.Fatal(err)
	}
	a.Spec.Access.PlatformAPI, a.Spec.Access.AppTools = []string{"searchEverything"}, tools
	if err := h.kube.Update(context.Background(), &a); err != nil {
		h.t.Fatal(err)
	}
}

// "What is new with Weber?" names no app: all that have something about them
// answer, as the person who asks, beside what the company wrote down (E-1215).
func TestSearchEverything(t *testing.T) {
	h, played := inApps(t, "crm", "erp", "hr", "notes", "service")
	h.server.ContextIndex = &store.Memory{}
	for name, tools := range map[string][]string{"crm": {"findCompanies", "findPeople"}, "erp": {"listPartners"}, "notes": {"find_note"}, "service": {"writeFirst", "nosuch"}} {
		var a cellv1.App
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: name}, &a); err != nil {
			t.Fatal(err)
		}
		a.Spec.MCP.Search, a.Status.URL = tools, "https://"+name+".example-apps.com"
		if err := h.kube.Update(context.Background(), &a); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := h.do("POST", "/v0/context", "admin", map[string]any{"title": "Weber", "body": "Weber gets ten percent.", "readers": []string{"*"}}); code != 201 {
		t.Fatalf("writing it down: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/context", "admin", map[string]any{"title": "Guide: Weber", "body": "guide", "readers": []string{"*"}}); code != 201 {
		t.Fatalf("writing it down: %d %v", code, body)
	}
	played.finds = map[string]string{
		"crm findCompanies Weber": `{"companies":[{"id":7,"name":"Weber Maschinenbau","stage":"offer","note":"","tags":[],"url":"/to/company/7","at":"2026-12-20T08:00:00Z"},{"id":9,"name":"Weber & Sohn","url":"https://evil.example/9"}],"total":2}`,
		"crm findPeople Weber":    `{"people":[{"id":3,"name":"Eva Weber","company":"Weber Maschinenbau"}]}`,
		"erp listPartners Weber":  `{"partners":[{"id":4,"name":"Weber Maschinenbau","open":1240.50}]}`,
		"notes find_note Weber":   "One note: Weber calls on Monday.",
	}
	// The assistant asks in a sentence; the name alone is what the apps hold.
	said, body := h.searched("none", "Was gibt es Neues bei Weber?")
	if want := []string{"crm: Weber Maschinenbau Weber & Sohn Eva Weber", "erp: Weber Maschinenbau"}; !slices.Equal(said, want) {
		t.Fatalf("found %q, want %q", said, want)
	}
	first := nth(field(nth(field(body, "apps"), 0), "found"), 0)
	if field(first, "url") != "https://crm.example-apps.com/to/company/7" || field(first, "data") != nil || field(first, "tool") != nil {
		t.Errorf("a person gets %v", first)
	}
	if evil := nth(field(nth(field(body, "apps"), 0), "found"), 1); field(evil, "url") != nil {
		t.Errorf("a link elsewhere: %v", evil)
	}
	for _, x := range played.sought {
		if strings.HasSuffix(x, "Neues") || strings.HasSuffix(x, "gibt") {
			t.Errorf("asked for %q", x)
		}
	}
	// Their own assistant gets what leads on, and what nobody can show too.
	says, refused := h.useTool("assistant", "searchEverything", map[string]any{"q": "Weber"})
	var got any
	if _, rest, short := strings.Cut(says, "]\n"); short && strings.HasPrefix(says, "[in short") {
		says = rest
	}
	if err := json.Unmarshal([]byte(says), &got); err != nil || refused {
		t.Fatalf("an assistant gets %s", says)
	}
	apps := field(got, "apps")
	first = nth(field(nth(apps, 0), "found"), 0)
	if fmt.Sprint(field(first, "data")) != "map[at:2026-12-20T08:00:00Z id:7 stage:offer]" || field(first, "tool") != "findCompanies" || field(nth(apps, 0), "tools") != nil {
		t.Errorf("an assistant gets of a company: %v", first)
	}
	if len(apps.([]any)) != 3 || field(nth(field(nth(apps, 2), "found"), 0), "text") != "One note: Weber calls on Monday." || field(nth(field(got, "next"), 0), "operation") != "callAppTool" {
		t.Errorf("an assistant gets: %s", says)
	}
	if known := field(got, "known"); !strings.Contains(fmt.Sprint(known), "Weber") {
		t.Errorf("what is written down: %v", known)
	}
	// Nothing about them: that proves nothing yet.
	if says, _ := h.useTool("assistant", "searchEverything", map[string]any{"q": "Xaver"}); !strings.Contains(says, "No app holds these words") {
		t.Errorf("nothing found: %s", says)
	}
	// How something works here is asked of no app.
	n := len(played.sought)
	if said, _ := h.searched("none", "guide Weber"); len(said) != 0 || len(played.sought) != n {
		t.Errorf("the guide was looked for in %q", played.sought[n:])
	}
	for _, bad := range []string{"", "?q=", "?q=x&limit=50", "?q=x&app=No_App"} {
		if code, _ := h.do("GET", "/v0/me/search"+bad, "none", nil); code != 400 {
			t.Errorf("%q: %d", bad, code)
		}
	}

	// An app looks for them only where it may use the tools for them.
	h.grantTools("service")
	if said, body := h.searched("member-app:service", "Weber"); len(said) != 0 || !strings.Contains(fmt.Sprint(field(body, "known")), "Weber") {
		t.Errorf("an app without a word from an admin finds %q", said)
	}
	h.grantTools("service", cellv1.AppTools{App: "erp"}, cellv1.AppTools{App: "crm", Groups: []string{"sales"}})
	if said, _ := h.searched("member-app:service", "Weber"); !slices.Equal(said, []string{"erp: Weber Maschinenbau"}) {
		t.Errorf("an app that may use the ERP for all and the CRM for sales finds %q", said)
	}

	// An agent looks for the person who asked it. Their conversation is theirs
	// alone only once an app said something that is theirs.
	private := func() bool {
		var x cellv1.Task
		if err := h.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &x); err != nil {
			t.Fatal(err)
		}
		return x.Status.Private
	}
	if said, _ := h.searched("agent", "Xaver"); len(said) != 0 || private() {
		t.Errorf("an agent that found nothing: %q, private %v", said, private())
	}
	said, body = h.searched("agent", "Weber")
	if len(said) != 3 || !private() {
		t.Errorf("an agent finds %q, private %v", said, private())
	}
	if tools, _ := field(nth(field(body, "apps"), 0), "tools").(string); !strings.Contains(tools, "getCompany") || strings.Contains(tools, "createCompany") || strings.Contains(tools, "findCompanies") {
		t.Errorf("an agent hears of the app's tools: %q", tools)
	}

	// An app that is down hides none of the others.
	played.mu.Lock()
	played.down["erp"] = true
	played.mu.Unlock()
	said, body = h.searched("none", "Weber")
	if len(said) != 1 || fmt.Sprint(field(body, "unreached")) != "[map[app:erp title:Eigen ERP]]" {
		t.Errorf("with one down: %q, unreached %v", said, field(body, "unreached"))
	}
	// Who may not open an app hears nothing of it, not even that it is there.
	may := h.server.Identity.(*fakeIdentity).access
	may[[2]string{"none-user", "erp"}], may[[2]string{"none-user", "crm"}] = false, false
	now := h.server.now().Add(5 * time.Minute)
	h.server.Now = func() time.Time { return now }
	if said, body := h.searched("none", "Weber"); len(said) != 0 || len(field(body, "unreached").([]any)) != 0 {
		t.Errorf("without access: %q %v", said, body)
	}
}

func TestTellingWords(t *testing.T) {
	for q, want := range map[string]string{
		"Was gibt es Neues bei Weber?":                "Weber",
		"what's new with weber":                       "weber",
		"Weber":                                       "",
		"Müller Bau":                                  "Müller Bau",
		"Rechnung 2026-0031 an Bäckerei Sommer":       "2026-0031 Rechnung Bäckerei Sommer",
		"wann war der letzte Kontakt mit Hotel Adler": "Kontakt Hotel Adler letzte",
	} {
		if got := strings.Join(telling(q), " "); got != want {
			t.Errorf("%s: %q, want %q", q, got, want)
		}
	}
}
