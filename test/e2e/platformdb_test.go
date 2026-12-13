//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// The platform database survives the loss of its primary (E-537), on a
// cell of two machines or more: the database operator promotes the
// standby, and a change through the API, which writes its audit row
// first, succeeds after a short failover, with no API pod started again.
// Run on such a cell: go test -tags e2e -run TestPlatformDatabaseFailover ./test/e2e/
func TestPlatformDatabaseFailover(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	cluster := func(path string) string {
		return kubectl(t, "-n", "cell-system", "get", "cluster", "cell-db", "-o", "jsonpath={"+path+"}")
	}
	if n := cluster(".status.readyInstances"); n != "2" {
		t.Skipf("the platform database runs %s instances: a standby needs a cell of two machines", n)
	}
	apiPods := func() string {
		return kubectl(t, "-n", "cell-system", "get", "pods", "-l", "app.kubernetes.io/name=cell-api", "-o",
			"jsonpath={range .items[*]}{.metadata.name}:{.status.containerStatuses[0].restartCount} {end}")
	}
	before := apiPods()
	primary := cluster(".status.currentPrimary")
	kubectl(t, "-n", "cell-system", "delete", "pod", primary, "--wait=false")
	killed := time.Now()
	waitFor(t, 3*time.Minute, func() error {
		now := cluster(".status.currentPrimary")
		return check(now != "" && now != primary, "no new primary yet (%s)", now)
	})
	var note any
	waitFor(t, 2*time.Minute, func() error {
		code, body := admin.call(t, http.MethodPost, "/v0/notes", map[string]any{"text": "failover at " + killed.UTC().Format(time.RFC3339)})
		note = body
		return check(code == http.StatusCreated, "a change after the failover: %d %v", code, body)
	})
	t.Logf("a change went through %s after the primary %s was killed; %s took over", time.Since(killed).Round(time.Second), primary, cluster(".status.currentPrimary"))
	if after := apiPods(); after != before {
		t.Errorf("the API pods started again: %s, before %s", after, before)
	}
	id := fmt.Sprint(field(note, "id"))
	admin.do(t, http.MethodDelete, "/v0/notes/"+id, nil, http.StatusNoContent)
	admin.do(t, http.MethodPost, "/v0/notes/"+id+"/purge", nil, http.StatusNoContent)
	// The old primary comes back as the standby.
	waitFor(t, 10*time.Minute, func() error {
		return check(cluster(".status.readyInstances") == "2", "the standby is not back yet: %s ready", cluster(".status.readyInstances"))
	})
}
