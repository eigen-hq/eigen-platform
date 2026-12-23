package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// cellHealth is what the operator last found in the platform and
// Kubernetes layers of the cell (E-212).
// Viewers and an agent working on one app get no detail, no task and no mail mark:
// they name other apps' pods, tasks and the cell's building blocks (E-63).
// The detail never quotes an app's own output. An agent working on one app
// sees no warning of another app (E-260).
func (s *Server) cellHealth(w http.ResponseWriter, r *http.Request, c *Caller) error {
	st, err := health.Load(r.Context(), s.Kube, time.Now())
	if err != nil {
		return err
	}
	app := taskOf(r.Context()).only()
	if app != "" {
		st.Findings = slices.DeleteFunc(st.Findings, func(f health.Finding) bool { return f.Layer == health.App && f.Component != app })
	}
	says, err := s.saysWhetherAllRuns(r.Context(), st, app)
	if err != nil {
		return err
	}
	var fine []string
	if app == "" { // a task about one app sees no other's findings
		fine = st.Fine()
	}
	if forViewer(c) || app != "" {
		for i := range st.Findings {
			st.Findings[i].Detail, st.Findings[i].Task, st.Findings[i].Warned = "", "", ""
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Says string `json:"says"`
		health.Status
		Fine []string `json:"fine,omitempty"`
	}{says, st, fine})
	return nil
}

// saysWhetherAllRuns is the cell's health in words (E-842), with the apps
// the list of apps shows, or only app.
func (s *Server) saysWhetherAllRuns(ctx context.Context, st health.Status, app string) (string, error) {
	var list cellv1.AppList
	if err := s.Kube.List(ctx, &list); err != nil {
		return "", err
	}
	titles := map[string]string{}
	var apps []health.AppState
	for i := range list.Items {
		a := &list.Items[i]
		titles[a.Name] = titleOf(a)
		if !listed(a, app) || a.Status.Phase == cellv1.PhasePaused || a.Status.Phase == cellv1.PhaseRemoving {
			continue
		}
		x := health.AppState{Title: titleOf(a), Busy: a.Status.Phase != cellv1.PhaseReady && a.Status.Phase != cellv1.PhaseNeedsAttention}
		// NeedsAttention alone can be a failed change on an app that runs,
		// and a missing certificate comes by itself (E-477).
		if ready := apimeta.FindStatusCondition(a.Status.Conditions, "Ready"); a.Status.Phase == cellv1.PhaseNeedsAttention {
			x.Down = ready == nil || ready.Status != metav1.ConditionTrue && !strings.HasPrefix(ready.Reason, "Certificate")
		}
		apps = append(apps, x)
	}
	return st.Says(apps, func(name string) string { return cmp.Or(titles[name], name) }), nil
}

// publicHealth is the cell's state in one word for an outside uptime check
// (E-212), without any detail: ok, degraded, or down when the operator
// stopped checking.
func (s *Server) publicHealth(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	state, code := "down", http.StatusServiceUnavailable
	st, err := health.Load(r.Context(), s.Kube, time.Now())
	if err != nil {
		s.log().Error("reading the cell's health", "error", err)
	} else if !st.Stale() {
		state, code = st.State, http.StatusOK
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(state + "\n"))
	return nil
}
