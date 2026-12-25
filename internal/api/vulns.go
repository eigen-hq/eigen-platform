package api

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/vulns"
)

type vulnDatabase struct {
	// Built is when the cell's copy of the database was built upstream;
	// absent without one.
	Built *time.Time `json:"built,omitempty"`
	// Stale: too old to tell anything about what was reported since.
	Stale bool `json:"stale"`
	// Error is why the last nightly copy failed.
	Error string `json:"error,omitempty" said:"platform"`
	// Scanned is when the last scan of the images ended, ScanError why it
	// failed.
	Scanned   *time.Time `json:"scanned,omitempty"`
	ScanError string     `json:"scanError,omitempty" said:"platform"`
}

type vulnApp struct {
	App   string `json:"app"`
	Title string `json:"title"`
	// TakesUpdates: the app takes the catalog's updates by itself, in the
	// update window.
	TakesUpdates bool `json:"takesUpdates"`
	// Check is the last scan of what it runs; absent before the first.
	Check *cellv1.VulnCheck `json:"check,omitempty"`
	// Vulnerabilities are the app's from min up, only when one app is asked.
	Vulnerabilities []vulns.Vuln `json:"vulnerabilities,omitempty"`
}

// getVulnerabilities is the scan of the apps' images for known
// vulnerabilities (E-606): how fresh the database is, and each app with
// what was found; asked for one app, the vulnerabilities themselves.
func (s *Server) getVulnerabilities(w http.ResponseWriter, r *http.Request, c *Caller) error {
	q := r.URL.Query()
	only, min := q.Get("app"), cmp.Or(q.Get("min"), "high")
	if !slices.Contains(vulns.Severities, min) {
		return &Error{Status: http.StatusBadRequest, Msg: fmt.Sprintf("min %q is no severity", min), Detail: "It takes " + strings.Join(vulns.Severities, ", ") + "."}
	}
	asked := only
	if err := agentApp(r.Context(), c, &only); err != nil {
		return err
	}
	st, err := cell.ReadVulnState(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return err
	}
	out := struct {
		Database vulnDatabase `json:"database"`
		Apps     []vulnApp    `json:"apps"`
		Limits   string       `json:"limits" said:"platform"`
	}{Database: vulnDatabase{Stale: st.Stale(s.now()), Error: st.Error, ScanError: st.ScanError}, Apps: []vulnApp{},
		Limits: "Only vulnerabilities someone reported are known. Holes of the Linux kernel an image carries are left out: no app runs its own kernel. A fix in a newer package reaches the app with a version of the app that carries it."}
	if !st.Database.IsZero() {
		out.Database.Built = &st.Database
	}
	if !st.Scanned.IsZero() {
		out.Database.Scanned = &st.Scanned
	}
	for i := range apps.Items {
		a := &apps.Items[i]
		// A copy and a database on its own run nothing of a stranger's.
		if only != "" && a.Name != only || a.Spec.CopyOf != nil || a.Block() {
			continue
		}
		v := vulnApp{App: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), TakesUpdates: a.Spec.AutoUpdate, Check: a.Status.Vulnerabilities}
		if only != "" && v.Check != nil {
			list, err := s.appVulns(r, v.Check, min)
			if err != nil {
				return err
			}
			v.Vulnerabilities = list
		}
		out.Apps = append(out.Apps, v)
	}
	if asked != "" && len(out.Apps) == 0 {
		return &Error{Status: http.StatusNotFound, Msg: fmt.Sprintf("No app %s whose images are scanned", asked), Detail: "Copies and databases on their own are not scanned.",
			Next: []Step{{Text: "List the apps that are scanned.", Operation: "getVulnerabilities"}}}
	}
	// What needs a look first: fixable critical and high, then the most.
	rank := func(a vulnApp) (int32, int32) {
		if a.Check == nil {
			return 0, 0
		}
		return a.Check.Fixable.Critical*1000 + a.Check.Fixable.High, a.Check.Counts.Critical*1000 + a.Check.Counts.High
	}
	slices.SortStableFunc(out.Apps, func(a, b vulnApp) int {
		af, ac := rank(a)
		bf, bc := rank(b)
		return cmp.Or(cmp.Compare(bf, af), cmp.Compare(bc, ac), strings.Compare(a.App, b.App))
	})
	writeJSON(w, http.StatusOK, out)
	return nil
}

// appVulns reads the reports of the images of check from the registry and
// joins them, from severity min up.
func (s *Server) appVulns(r *http.Request, check *cellv1.VulnCheck, min string) ([]vulns.Vuln, error) {
	if s.Registry == nil {
		return nil, &Error{Status: http.StatusServiceUnavailable, Code: "no-builder", Msg: "This cell keeps no reports of its images",
			Detail: "It runs without the builder, which stores what the scan found."}
	}
	reports := map[string]vulns.Report{}
	for _, img := range check.Images {
		_, hex, ok := strings.Cut(img.Image, "@sha256:")
		if !ok || img.Unread != "" {
			continue
		}
		f, err := s.Registry.File(r.Context(), cell.VulnReports, hex, cell.VulnReportType)
		if errors.Is(err, oci.ErrPermanent) {
			continue
		}
		if err != nil {
			return nil, upstream(http.StatusBadGateway, err, "The report of %s cannot be read right now", img.Image)
		}
		var rep vulns.Report
		err = json.NewDecoder(f).Decode(&rep)
		_ = f.Close()
		if err != nil {
			return nil, fmt.Errorf("the report of %s: %w", img.Image, err)
		}
		reports[img.Image] = rep
	}
	list := slices.DeleteFunc(vulns.Group(reports), func(v vulns.Vuln) bool { return vulns.Rank(v.Severity) < vulns.Rank(min) })
	return list, nil
}
