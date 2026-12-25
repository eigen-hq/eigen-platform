package api

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// reachWords say who opens an app of each reach, as people read it.
var reachWords = map[string]string{
	cellv1.AppReachAnyone:   "anyone who reaches the cell",
	cellv1.AppReachSignedIn: "only people signed in to the cell",
	cellv1.AppReachNetwork:  "only devices in the company network and the mesh",
}

// setReach proposes from where people open an app that runs (E-528):
// anyone, only people signed in to the cell, or only devices in the
// company's network and the mesh. It is a change like any other: an agent's
// that lets in nobody new applies itself (E-95), anything wider waits for a
// person.
func (s *Server) setReach(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req struct {
		Reach  string `json:"reach"`
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := reachFits(app, req.Reach); err != nil {
		return err
	}
	access := map[string]any{"reach": req.Reach}
	reason := fmt.Sprintf("open %s to %s", cmp.Or(app.Spec.Title, app.Name), reachWords[req.Reach])
	next := app.Spec
	next.Access.Reach = req.Reach
	if next.Open() && len(app.Spec.Access.Groups) > 0 {
		// No sign-in is left to check its groups: they go with it, in words.
		access["groups"] = nil
		reason += "; its groups " + strings.Join(s.titled(r.Context())(app.Spec.Access.Groups), ", ") + " no longer apply"
	}
	patch, err := json.Marshal(map[string]any{"access": access})
	if err != nil {
		return err
	}
	risk := "high"
	if app.Spec.Narrows(req.Reach) {
		risk = "low"
	}
	// Checked and tried on the cluster as every update is.
	return s.update(w, r, c, app, updateRequest{Patch: patch, Reason: cmp.Or(req.Reason, reason), risk: risk, pinned: true})
}

// reachFits says in plain words why an app cannot take a reach (E-519).
func reachFits(app *cellv1.App, reach string) error {
	title := cmp.Or(app.Spec.Title, app.Name)
	again := Step{Text: "Choose another reach.", Operation: "setReach"}
	switch {
	case reachWords[reach] == "":
		return &Error{Status: http.StatusBadRequest, Code: "reach-unknown", Msg: "Choose who opens the app",
			Detail: "reach is anyone, signedIn or network.", Next: []Step{again}}
	case app.Spec.Owner != "":
		return &Error{Status: http.StatusConflict, Code: "reach-personal", Msg: fmt.Sprintf("%s keeps the cell's sign-in", title),
			Detail: fmt.Sprintf("%s is %s's personal app: only they open it, through the cell's sign-in.", title, app.Spec.Owner),
			Next:   []Step{{Text: "Make it a company app first, then choose its reach.", Operation: "createDeploy"}}}
	case app.Block() || app.Spec.Access.Subdomain == "":
		return &Error{Status: http.StatusConflict, Code: "reach-no-web", Msg: fmt.Sprintf("%s has no web address", title),
			Detail: "Nobody opens it in a browser: the apps that use it reach it inside the cell."}
	case app.Spec.Reach() == reach:
		return &Error{Status: http.StatusConflict, Code: "reach-same", Msg: fmt.Sprintf("%s already opens to %s", title, reachWords[reach]),
			Detail: "Nothing to change.", Next: []Step{again}}
	}
	a := app.Spec.Access
	switch reach {
	case cellv1.AppReachNetwork:
		var past []string
		for _, p := range a.Ports {
			past = append(past, fmt.Sprintf("port %d", p.Port))
		}
		for _, h := range a.Hosts {
			if h.Kind == "tcp" {
				past = append(past, "the name "+h.Subdomain)
			}
		}
		if app.Spec.Needs.SFU != nil {
			past = append(past, "its call server's media ports")
		}
		if len(past) > 0 {
			return &Error{Status: http.StatusConflict, Code: "reach-open-ports", Msg: fmt.Sprintf("%s answers the internet past its web address", title),
				Detail: fmt.Sprintf("%s takes %s on the cell's address for its devices and calls; the limit to the company network covers only the web, so it would stay open there.", title, strings.Join(past, ", ")),
				Next:   []Step{{Text: "Take those away first, in its setup.", Operation: "setAppSetup"}, {Text: "Or let only people signed in to the cell open its web address.", Operation: "setReach"}}}
		}
	case cellv1.AppReachSignedIn:
		if a.Auth.Mode != "proxy" && (len(a.Clients) > 0 || len(a.Hosts) > 0) {
			what := "its apps on phones and computers"
			if len(a.Clients) == 0 {
				what = "the devices on its extra names"
			}
			return &Error{Status: http.StatusConflict, Code: "reach-clients", Msg: fmt.Sprintf("%s cannot stand behind the cell's sign-in", title),
				Detail: fmt.Sprintf("The cell's sign-in in front of %s would turn away %s, which sign in by themselves.", title, what),
				Next:   []Step{{Text: "Open it only in the company network and the mesh instead: its own sign-in stays.", Operation: "setReach"}}}
		}
	}
	return nil
}

// reachOf is how an app's view tells its reach: none for one nobody opens
// in a browser.
func reachOf(a *cellv1.App) string {
	if a.Block() || a.Spec.Access.Subdomain == "" {
		return ""
	}
	return a.Spec.Reach()
}
