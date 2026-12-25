//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// An app's lookup of an outside name shows on In and out within the
// meter's minute (E-512); an admin marks it expected; an auditor reads and
// changes nothing; a person without a role reads nothing (E-511).
func TestBoundary(t *testing.T) {
	notInWorld(t, "a pod there asks for names past the cell's meter")
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	app := testApp("outbound")
	admin.removed(t, app)
	t.Cleanup(func() { admin.removed(t, app) })
	install := admin.propose(t, admin, http.MethodPost, "/v0/apps", refApp(t, "whoami", map[string]any{"name": app, "subdomain": app}))
	admin.waitChange(t, install, 10*time.Minute, "Succeeded")
	// What the cell knew of the name stays after an app goes (E-512): the
	// lookups for 35 days, the names marked expected for the next app of
	// the name. This run starts from none marked and waits for its own
	// lookup.
	admin.do(t, http.MethodPut, "/v0/apps/"+app+"/expected-hosts", map[string]any{"hosts": []string{}}, http.StatusOK)
	start := time.Now()

	// The pod stays, so the meter ties its address to the app; removing
	// the app takes it along.
	kubectl(t, "-n", "app-"+app, "run", "e2e-looks-up", "--restart=Never", "--image=busybox:1.37", "--",
		"sh", "-c", "while true; do wget -q -T 5 -O /dev/null http://example.com; sleep 20; done")
	looked := func(c *apiClient) any {
		for _, a := range field(c.do(t, http.MethodGet, "/v0/boundary", nil, http.StatusOK), "apps").([]any) {
			if field(a, "name") != app {
				continue
			}
			for _, h := range field(a, "hosts").([]any) {
				if field(h, "host") == "example.com" {
					return h
				}
			}
		}
		return nil
	}
	waitFor(t, 5*time.Minute, func() error {
		last, _ := time.Parse(time.RFC3339, fmt.Sprint(field(looked(admin), "last")))
		if last.Before(start) {
			return fmt.Errorf("%s's lookup of example.com is not shown yet", app)
		}
		return nil
	})

	auditor := admin.account(t, "e2e-inout-auditor", e2ePassword, "cell-auditors")
	if h := looked(auditor); field(h, "expected") != false {
		t.Errorf("the auditor reads %v", h)
	}
	auditor.do(t, http.MethodPut, "/v0/apps/"+app+"/expected-hosts", map[string]any{"hosts": []string{"example.com"}}, http.StatusForbidden)
	admin.account(t, "e2e-inout-plain", e2ePassword).do(t, http.MethodGet, "/v0/boundary", nil, http.StatusForbidden)

	admin.do(t, http.MethodPut, "/v0/apps/"+app+"/expected-hosts", map[string]any{"hosts": []string{"example.com"}}, http.StatusOK)
	if h := looked(admin); field(h, "expected") != true || field(h, "new") != false {
		t.Errorf("marked expected: %v", h)
	}
}
