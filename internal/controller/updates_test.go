package controller

import (
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An app takes the catalog's newer version of its image once a night,
// while it asks for it, and never one that rolled back (E-380).
func TestCatalogUpdate(t *testing.T) {
	entry := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "memos"}, Spec: cellv1.AppSpec{Version: "26.11.3",
		Digests: map[string]cellv1.Digest{"26.11.3": "sha256:new"}, Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "neosmemo/memos"}}}}
	app := func(edit func(*cellv1.App)) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", UID: "u1"}, Spec: cellv1.AppSpec{AutoUpdate: true, Version: "26.11.1",
			Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "neosmemo/memos"}}}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
		if edit != nil {
			edit(a)
		}
		return a
	}
	entries := []cellv1.App{entry}
	if cell.CatalogUpdate(app(nil), nil, entries) == nil {
		t.Fatal("no update for an app that asks for it")
	}
	for why, edit := range map[string]func(*cellv1.App){
		"held":        func(a *cellv1.App) { a.Spec.AutoUpdate = false },
		"personal":    func(a *cellv1.App) { a.Spec.Owner = "anna" },
		"a copy":      func(a *cellv1.App) { a.Spec.CopyOf = &cellv1.CopyOf{App: "x"} },
		"not ready":   func(a *cellv1.App) { a.Status.Phase = cellv1.PhaseNeedsAttention },
		"newer":       func(a *cellv1.App) { a.Spec.Version = "26.12.0" },
		"other image": func(a *cellv1.App) { a.Spec.Source.Image.Repository = "other/memos" },
		"other tag":   func(a *cellv1.App) { a.Spec.Source.Image.Tag = "stable" },
		"a chart":     func(a *cellv1.App) { a.Spec.Source = cellv1.Source{Helm: &cellv1.HelmSource{Chart: "memos"}} },
	} {
		if cell.CatalogUpdate(app(edit), nil, entries) != nil {
			t.Errorf("update for an app that is %s", why)
		}
	}

	a := app(nil)
	change := func(phase cellv1.RunPhase, to string) cellv1.ChangeRequest {
		return cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{cell.LabelUpdateTo: to}},
			Spec: cellv1.ChangeRequestSpec{App: "notes"}, Status: cellv1.ChangeRequestStatus{Phase: phase}}
	}
	if !cell.UpdateDue(a, "26.11.3", []cellv1.ChangeRequest{change(cellv1.RunFailed, "26.11.3"), change(cellv1.RunRolledBack, "26.11.2")}) {
		t.Error("a failed backup or an older version that rolled back holds the update")
	}
	if cell.UpdateDue(a, "26.11.3", []cellv1.ChangeRequest{change(cellv1.RunRunning, "")}) || cell.UpdateDue(a, "26.11.3", []cellv1.ChangeRequest{change(cellv1.RunRolledBack, "26.11.3")}) {
		t.Error("an update while another change runs, or of a version that rolled back")
	}

	now := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	cr := &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionUpdate,
		Patch:     &apiextensionsv1.JSON{Raw: []byte(`{"version":"26.11.3","digests":{"26.11.3":"sha256:new"}}`)},
		Requester: cellv1.Requester{Kind: "Operator", Name: operatorName},
		Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyUpdates, At: ptr(metav1.NewTime(now)), AppUID: "u1"}}}
	if why := updatePolicy(cr, false, a, now.Add(time.Minute)); why != "" {
		t.Fatalf("the operator's update refused: %s", why)
	}
	held := app(func(a *cellv1.App) { a.Spec.AutoUpdate = false })
	wider := cr.DeepCopy()
	wider.Spec.Patch.Raw = []byte(`{"version":"26.11.3","access":{"groups":[]}}`)
	agent := cr.DeepCopy()
	agent.Spec.Requester.Kind = "Agent"
	for why, c := range map[string]struct {
		cr  *cellv1.ChangeRequest
		app *cellv1.App
		at  time.Time
	}{
		"held since":          {cr, held, now},
		"more than a version": {wider, a, now},
		"an agent's":          {agent, a, now},
		"stale":               {cr, a, now.Add(2 * time.Hour)},
	} {
		if updatePolicy(c.cr, false, c.app, c.at) == "" {
			t.Errorf("update by policy ran though %s", why)
		}
	}
}
