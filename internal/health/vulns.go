package health

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// checkVulns warns when the cell's vulnerability database is too old to
// tell anything, and names each app with a critical or high vulnerability
// that a newer package fixes, while the catalog has a newer version of the
// app that it does not take by itself (E-606): then an agent recommends
// the update. One that takes its updates by itself gets it in the update
// window, and one the catalog has nothing newer of has nothing to act on.
func checkVulns(ctx context.Context, rd client.Reader, now time.Time) []Result {
	var out []Result
	db := Result{ID: "vuln-db", Layer: Platform, Component: "vulnerability-scan", Severity: Warn, Notify: true}
	st, err := cell.ReadVulnState(ctx, rd)
	switch {
	case err != nil:
		db.Detail = "reading the state of the vulnerability scan: " + err.Error()
		out = append(out, db)
	case st.Tried.IsZero():
		// The first app gets its copy within minutes; without one there is
		// nothing to compare.
	case st.Database.IsZero():
		db.Grace = 6 * time.Hour
		db.Detail = "the cell has no copy of the vulnerability database yet, so no image is scanned: " + cmp.Or(st.Error, "the first one is being made")
		out = append(out, db)
	case st.Stale(now):
		db.Detail = "the cell's vulnerability database is from " + st.Database.UTC().Format(cell.Stamp) + "; vulnerabilities reported since go unnoticed. The nightly copy fails: " + cmp.Or(st.Error, "its job did not run")
		out = append(out, db)
	}
	var apps cellv1.AppList
	if err := rd.List(ctx, &apps); err != nil {
		return append(out, Result{ID: "vulns", Layer: Platform, Severity: Warn, Detail: "listing the apps: " + err.Error(), Keep: []string{"vulns/"}})
	}
	for _, a := range apps.Items {
		v := a.Status.Vulnerabilities
		if !v.Urgent() || v.Update == "" || a.Spec.AutoUpdate || a.DeletionTimestamp != nil {
			continue
		}
		out = append(out, Result{ID: "vulns/" + a.Name, Layer: App, Component: a.Name, Severity: Warn, Notify: true,
			Detail: fmt.Sprintf("%s, critical or high, %s a fix in a newer package; the catalog has version %s, which the app does not take by itself. getVulnerabilities lists them",
				count(v.Fixable.Critical+v.Fixable.High), has(v.Fixable.Critical+v.Fixable.High), v.Update)})
	}
	return out
}

func count(n int32) string {
	if n == 1 {
		return "1 known vulnerability"
	}
	return fmt.Sprintf("%d known vulnerabilities", n)
}

func has(n int32) string {
	if n == 1 {
		return "has"
	}
	return "have"
}
