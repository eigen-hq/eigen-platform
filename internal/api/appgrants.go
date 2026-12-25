package api

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// An app uses another app's tools for the person signed in to it, for the
// groups an admin names (E-529). The grant is the using app's
// access.appTools; the MCP gateway enforces it, and the used app applies
// that person's own rights.

// appToolsUse is one grant as people read it: the other app, its title,
// the groups, whether that app is in the cell and whether it offers tools
// now.
type appToolsUse struct {
	App    string   `json:"app"`
	Title  string   `json:"title"`
	Groups []string `json:"groups"`
	Here   bool     `json:"here"`
	Tools  bool     `json:"tools"`
}

// offersTools tells whether the gateway serves the app's tools now.
func offersTools(a *cellv1.App) bool {
	return a.Spec.MCP != nil && a.Status.MCPEndpoint != "" && a.DeletionTimestamp.IsZero()
}

// appToolsOf is what a uses of the apps and which of them use a.
func (s *Server) appToolsOf(a *cellv1.App, apps []cellv1.App) (uses, usedBy []appToolsUse) {
	uses, usedBy = []appToolsUse{}, []appToolsUse{}
	for _, t := range a.Spec.Access.AppTools {
		u := appToolsUse{App: t.App, Title: t.App, Groups: orEmpty(t.Groups)}
		if i := slices.IndexFunc(apps, func(b cellv1.App) bool { return b.Name == t.App }); i >= 0 {
			u.Title, u.Here, u.Tools = cmp.Or(apps[i].Spec.Title, t.App), true, offersTools(&apps[i])
		} else if all, err := s.catalog(); err == nil {
			// An app its maker named, not installed yet: people know it by the
			// catalog's name.
			if i := slices.IndexFunc(all, func(b cellv1.App) bool { return b.Name == t.App }); i >= 0 {
				u.Title = cmp.Or(all[i].Spec.Title, t.App)
			}
		}
		uses = append(uses, u)
	}
	for _, o := range apps {
		if !o.DeletionTimestamp.IsZero() {
			continue
		}
		for _, t := range o.Spec.Access.AppTools {
			if t.App == a.Name {
				usedBy = append(usedBy, appToolsUse{App: o.Name, Title: cmp.Or(o.Spec.Title, o.Name), Groups: orEmpty(t.Groups), Here: true, Tools: offersTools(a)})
			}
		}
	}
	return uses, usedBy
}

// checkAppTools refuses what next grants beyond app's spec now that
// cannot work: a using app without its own sign-in, an app it names that
// is itself, not there or offers no tools, a group the cell lacks. What
// it keeps stays, so a grant whose app went can still be narrowed.
func (s *Server) checkAppTools(ctx context.Context, app *cellv1.App, next *cellv1.AppSpec) error {
	title := cmp.Or(next.Title, app.Name)
	var groups []string
	for _, t := range next.Access.AppTools {
		i := slices.IndexFunc(app.Spec.Access.AppTools, func(b cellv1.AppTools) bool { return b.App == t.App })
		if i >= 0 && !slices.ContainsFunc(t.Groups, func(g string) bool { return !slices.Contains(app.Spec.Access.AppTools[i].Groups, g) }) {
			continue
		}
		if next.Access.Auth.Mode != "oidc" {
			return &Error{Status: http.StatusBadRequest, Code: "needs-own-sign-in", Msg: title + " cannot use other apps' tools",
				Detail: title + " signs people in through the cell's login, so it holds no token of theirs to hand on. Only an app with its own sign-in with cell accounts (auth oidc) can use another app as the person.",
				Next:   []Step{{Text: "Ask the makers of " + title + " for a sign-in with cell accounts (OpenID Connect)"}}}
		}
		if t.App == app.Name {
			return &Error{Status: http.StatusBadRequest, Code: "uses-itself", Msg: title + " needs no right to use its own tools",
				Next: []Step{{Text: "Name another app of the cell", Operation: "listApps"}}}
		}
		if i < 0 {
			var b cellv1.App
			err := s.Kube.Get(ctx, client.ObjectKey{Name: t.App}, &b)
			if apierrors.IsNotFound(err) || err == nil && !b.DeletionTimestamp.IsZero() {
				return &Error{Status: http.StatusBadRequest, Code: "no-such-app", Msg: "There is no app " + t.App + " in the cell",
					Next: []Step{{Text: "Pick one of the cell's apps", Operation: "listApps"}}}
			} else if err != nil {
				return err
			}
			if b.Spec.MCP == nil {
				bt := cmp.Or(b.Spec.Title, b.Name)
				return &Error{Status: http.StatusBadRequest, Code: "offers-no-tools", Msg: bt + " offers no tools to other apps",
					Detail: "Apps share data through their tools (MCP), which keep each app's own rights; " + bt + "'s manifest names none, so there is nothing " + title + " could call.",
					Next:   []Step{{Text: "Ask Ops whether " + bt + " has an MCP server", Operation: "createTask"}}}
			}
		}
		groups = append(groups, t.Groups...)
	}
	return s.groupsThere(ctx, groups)
}

// accessFits refuses a group the cell does not have among those next lets in
// anew: the app would wait for it and stay open to whoever could use it
// before.
func (s *Server) accessFits(ctx context.Context, app *cellv1.App, next []string) error {
	return s.groupsThere(ctx, slices.DeleteFunc(slices.Clone(next), func(g string) bool { return slices.Contains(app.Spec.Access.Groups, g) }))
}

// groupsThere refuses names of groups the cell does not have.
func (s *Server) groupsThere(ctx context.Context, names []string) error {
	if len(names) == 0 {
		return nil
	}
	all, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return identityError(err)
	}
	for _, name := range names {
		if !slices.ContainsFunc(all, func(g keycloak.Group) bool { return g.Name == name }) {
			return &Error{Status: http.StatusBadRequest, Code: "no-such-group", Msg: "There is no group " + name + " in the cell",
				Next: []Step{{Text: "Pick a department, team or group of the cell", Operation: "listGroups"}}}
		}
	}
	return nil
}

// setAppTools proposes the apps whose tools the app uses for people, the
// whole list (E-529).
func (s *Server) setAppTools(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req struct {
		AppTools *[]cellv1.AppTools `json:"appTools"`
		Reason   string             `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	// Only an explicit [] takes every grant away, never a forgotten field.
	if req.AppTools == nil {
		return errorf(http.StatusBadRequest, "appTools is required ([] stops the app using other apps)")
	}
	patch, err := json.Marshal(map[string]any{"access": map[string]any{"appTools": orEmpty(*req.AppTools)}})
	if err != nil {
		return err
	}
	return s.update(w, r, c, app, updateRequest{Patch: patch, Reason: cmp.Or(req.Reason, "set which other apps "+app.Name+" uses for people")})
}
