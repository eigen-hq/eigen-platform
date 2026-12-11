//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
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
