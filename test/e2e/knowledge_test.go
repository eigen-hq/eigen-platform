//go:build e2e

package e2e

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestKnowledgeLinks: an entry that names another's page is linked with it by
// itself, and a link a person removed stays away (E-466, E-467).
func TestKnowledgeLinks(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	entry := func(title, body string) string {
		e := admin.do(t, http.MethodPost, "/v0/context", map[string]any{"title": title, "body": body, "readers": []string{}}, http.StatusCreated)
		id := fmt.Sprint(field(e, "id"))
		t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/context/"+id, nil) })
		return id
	}
	a := entry("Contract with the test customer", "Signed in March.")
	b := entry("Meeting notes", "We spoke about https://"+tc.cfg.Host("console")+"/knowledge/"+a+" today.")
	links := func() []any {
		l, _ := field(admin.do(t, http.MethodGet, "/v0/context/"+a, nil, http.StatusOK), "links").([]any)
		return l
	}
	waitFor(t, 2*time.Minute, func() error {
		if l := links(); len(l) == 1 && field(l[0], "id") == b {
			t.Logf("linked: %v by %v", field(l[0], "why"), field(l[0], "by"))
			return nil
		}
		return fmt.Errorf("links of the contract: %v", links())
	})
	g := admin.do(t, http.MethodGet, "/v0/context/graph", nil, http.StatusOK)
	t.Logf("graph: %d entries, %d links", len(field(g, "entries").([]any)), len(field(g, "links").([]any)))
	admin.do(t, http.MethodDelete, "/v0/context/"+a+"/links/"+b, nil, http.StatusNoContent)
	time.Sleep(20 * time.Second)
	if l := links(); len(l) != 0 {
		t.Fatalf("a removed link is back: %v", l)
	}
}

// TestCapabilityMap: the map names the jobs of the catalog apps the cell runs
// (E-464).
func TestCapabilityMap(t *testing.T) {
	admin := newTestCell(t).adminAPI(t)
	raw, _ := json.Marshal(admin.do(t, http.MethodGet, "/v0/capabilities", nil, http.StatusOK))
	if m := string(raw); strings.Contains(m, `"basis":"catalog"`) && !strings.Contains(m, `"capability":"`) {
		t.Fatalf("the map names no job of a catalog app: %.2000s", m)
	}
}

// knowledgeSet holds what a small company wrote down, in German and English,
// and questions in other words than the entries that answer them. The entries
// about sick leave are the case that went wrong (E-489). "missed" marks what
// the small model does not get: it is logged, not failed.
//
//go:embed testdata/knowledge.json
var knowledgeSet []byte

// TestKnowledgeMeaning: with the model the cell runs, beside the whole guide
// and what else the cell holds, the entry that answers a question is among the
// first three, in German and English, and a question nothing answers shows
// next to nothing. The entry about the same is offered beside a note; a number
// finds its entry alone (E-482 to E-484, E-489). It leaves the search as it
// was; where nobody had chosen and nothing ran, as words only.
func TestKnowledgeMeaning(t *testing.T) {
	admin := newTestCell(t).adminAPI(t)
	setting := func() any { return admin.do(t, http.MethodGet, "/v0/knowledge-search", nil, http.StatusOK) }
	was := setting()
	t.Logf("before: %v", was)
	if field(was, "with") != "cell" {
		admin.do(t, http.MethodPut, "/v0/knowledge-search", map[string]any{"by": "cell"}, http.StatusOK)
		t.Cleanup(func() {
			by := field(was, "by")
			if by == "" {
				by = "off"
			}
			admin.call(t, http.MethodPut, "/v0/knowledge-search", map[string]any{"by": by})
		})
	}
	var set struct {
		Entries   []struct{ Title, Body string }
		Questions []struct {
			Q      string
			Want   []string
			Missed bool
		}
		Nothing []string
	}
	if err := json.Unmarshal(knowledgeSet, &set); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, e := range set.Entries {
		made := admin.do(t, http.MethodPost, "/v0/context", map[string]any{"title": e.Title, "body": e.Body, "readers": []string{}}, http.StatusCreated)
		id := fmt.Sprint(field(made, "id"))
		t.Cleanup(func() { admin.call(t, http.MethodDelete, "/v0/context/"+id, nil) })
		ids[e.Title] = id
	}
	policy, note := ids["Abwesenheit im Testbetrieb"], ids["Feeling unwell at the test company"]

	start := time.Now()
	waitFor(t, 15*time.Minute, func() error {
		if s := setting(); field(s, "state") != "on" {
			return fmt.Errorf("%v, %v%% read: %v %v", field(s, "state"), field(s, "read"), field(s, "problem"), field(s, "room"))
		}
		return nil
	})
	t.Logf("everything read after %s: %v", time.Since(start).Round(time.Second), setting())

	find := func(q string) []string {
		start := time.Now()
		var titles []string
		for _, h := range admin.do(t, http.MethodGet, "/v0/context?limit=20&q="+url.QueryEscape(q), nil, http.StatusOK).([]any) {
			titles = append(titles, fmt.Sprint(field(h, "title")))
		}
		t.Logf("%q (%s): %d, %q", q, time.Since(start).Round(time.Millisecond), len(titles), titles[:min(3, len(titles))])
		return titles
	}
	for _, q := range set.Questions {
		got := find(q.Q)
		switch found := slices.ContainsFunc(got[:min(3, len(got))], func(title string) bool { return slices.Contains(q.Want, title) }); {
		case !found && q.Missed:
			t.Logf("%q: still not among the first three: %q", q.Q, q.Want)
		case !found:
			t.Errorf("%q: none of %q among the first three: %q", q.Q, q.Want, got)
		}
	}
	for _, q := range set.Nothing {
		if got := find(q); len(got) > 3 {
			t.Errorf("%q has no answer here and shows %d: %q", q, len(got), got)
		}
	}
	if got := find("TST-90412"); !slices.Equal(got, []string{"TST-90412 Testkunde"}) {
		t.Errorf("a number finds more than its entry: %q", got)
	}
	offers := admin.do(t, http.MethodGet, "/v0/context/"+note+"/similar", nil, http.StatusOK)
	t.Logf("may belong to the note: %v", offers)
	if l, _ := offers.([]any); !slices.ContainsFunc(l, func(o any) bool { return field(o, "id") == policy }) {
		t.Error("the policy is not offered beside the note about the same")
	}
}
